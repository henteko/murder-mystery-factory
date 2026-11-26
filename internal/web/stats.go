package web

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/state"
)

// ---- エージェントが mmcheck を使った回数 ----
//
// エージェント(マスターとサブエージェント)の会話記録(~/.claude/projects/<生成のディレクトリのスラッグ>/*.jsonl)から、
// Bash で mmcheck(または同じ検査をする mmf gate scenario)を呼んだ回数と、その結果に違反や条件の不足が出た回数を数える。

type mmcheckStats struct {
	Calls      int            `json:"calls"`      // エージェントが mmcheck を使った回数
	Violations int            `json:"violations"` // そのうち違反・条件の不足・書式の誤りが出た回数(エージェントが直したきっかけ)
	BySub      map[string]int `json:"by_sub"`
	ByRole     []roleCount    `json:"by_role"`
	Codes      map[string]int `json:"codes"`      // 出た規則のコード(呼び出しごとに 1 回)
	Unmet      map[string]int `json:"unmet"`      // 満たさなかった合格条件
	GateRuns   int            `json:"gate_runs"`  // Go の mmcheck の検査の回数
	GateFails  int            `json:"gate_fails"` // そのうち差し戻した回数
	Sessions   int            `json:"sessions"`   // 読んだ会話記録の数
}

type roleCount struct {
	Role       string `json:"role"`
	Calls      int    `json:"calls"`
	Violations int    `json:"violations"`
}

// fileStats は会話記録 1 つ分の集計。
type fileStats struct {
	role  string
	calls map[string]int // サブコマンド → 回数
	viols int
	codes map[string]int
	unmet map[string]int
	mtime time.Time
	size  int64
}

var (
	statsMu    sync.Mutex
	statsCache = map[string]*fileStats{} // パス → 集計(更新時刻と大きさが同じなら使い回す)
)

var (
	roleRe2  = regexp.MustCompile(`murder-mystery-factory(?:\(マーダーミステリーを自動で作る工程\))?の \*\*([a-z-]+)\*\*`)
	subRe    = regexp.MustCompile(`mmcheck\s+(check|stats|explain|convert|guide|rules)\b`)
	gateRe   = regexp.MustCompile(`\bmmf\s+gate\s+scenario\b|/mmf\s+gate\s+scenario\b`)
	okFalse  = regexp.MustCompile(`"ok":\s*false|'ok': False|\bok False\b`)
	errCount = regexp.MustCompile(`(\d+) errors?, (\d+) warnings?`)
	codeRe   = regexp.MustCompile(`["']code["']:\s*["']([A-Z]\d{3})["']`)
	unmetRe  = regexp.MustCompile(`\{[^{}]*["']expr["']:\s*["']([^"']+)["'][^{}]*["']ok["']:\s*(?:false|False)`)
)

func transcriptDir(runDir string) string {
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(runDir); err == nil {
		runDir = real
	}
	slug := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(runDir, "-")
	return filepath.Join(home, ".claude", "projects", slug)
}

func mmcheckUsage(runDir string) mmcheckStats {
	out := mmcheckStats{BySub: map[string]int{}, Codes: map[string]int{}, Unmet: map[string]int{}}
	byRole := map[string]*roleCount{}
	files, _ := filepath.Glob(filepath.Join(transcriptDir(runDir), "*.jsonl"))
	for _, f := range files {
		fs := scanTranscript(f)
		if fs == nil {
			continue
		}
		out.Sessions++
		n := 0
		for sub, c := range fs.calls {
			out.BySub[sub] += c
			n += c
		}
		if n == 0 {
			continue
		}
		out.Calls += n
		out.Violations += fs.viols
		for k, v := range fs.codes {
			out.Codes[k] += v
		}
		for k, v := range fs.unmet {
			out.Unmet[k] += v
		}
		rc := byRole[fs.role]
		if rc == nil {
			rc = &roleCount{Role: fs.role}
			byRole[fs.role] = rc
		}
		rc.Calls += n
		rc.Violations += fs.viols
	}
	for _, rc := range byRole {
		out.ByRole = append(out.ByRole, *rc)
	}
	sort.Slice(out.ByRole, func(i, j int) bool { return out.ByRole[i].Calls > out.ByRole[j].Calls })

	// Go の検査(mmcheck)の回数と、差し戻した回数
	gates, _ := filepath.Glob(filepath.Join(runDir, "feedback", "scenario.check-*.json"))
	for _, g := range gates {
		out.GateRuns++
		var r struct {
			OK bool `json:"ok"`
		}
		if b, err := os.ReadFile(g); err == nil && json.Unmarshal(b, &r) == nil && !r.OK {
			out.GateFails++
		}
	}
	return out
}

func scanTranscript(path string) *fileStats {
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	statsMu.Lock()
	if c, ok := statsCache[path]; ok && c.mtime.Equal(st.ModTime()) && c.size == st.Size() {
		statsMu.Unlock()
		return c
	}
	statsMu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	fs := &fileStats{role: "", calls: map[string]int{}, codes: map[string]int{}, unmet: map[string]int{}, mtime: st.ModTime(), size: st.Size()}
	uses := map[string][]string{} // tool_use の id → 呼んだサブコマンド
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	lines := 0
	for sc.Scan() {
		lines++
		var o struct {
			Type    string `json:"type"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &o) != nil {
			continue
		}
		if fs.role == "" && o.Type == "user" && lines < 60 {
			if t := contentText(o.Message.Content); t != "" {
				if m := roleRe2.FindStringSubmatch(t); m != nil {
					fs.role = m[1]
				} else if strings.Contains(t, "あなたは murder-mystery-factory のマスター") {
					fs.role = "master"
				}
			}
		}
		var blocks []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
		}
		if json.Unmarshal(o.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			switch {
			case b.Type == "tool_use" && b.Name == "Bash":
				var in struct {
					Command string `json:"command"`
				}
				_ = json.Unmarshal(b.Input, &in)
				var subs []string
				for _, m := range subRe.FindAllStringSubmatch(in.Command, -1) {
					subs = append(subs, m[1])
				}
				if gateRe.MatchString(in.Command) {
					subs = append(subs, "gate scenario")
				}
				if len(subs) > 0 {
					uses[b.ID] = subs
				}
			case b.Type == "tool_result" && uses[b.ToolUseID] != nil:
				res := strings.ReplaceAll(contentText(b.Content), `\"`, `"`)
				subs := uses[b.ToolUseID]
				checked := false
				for _, s := range subs {
					fs.calls[s]++
					if s == "check" || s == "stats" || s == "gate scenario" || s == "convert" {
						checked = true
					}
				}
				if checked && violated(res) {
					fs.viols++
					seen := map[string]bool{}
					for _, m := range codeRe.FindAllStringSubmatch(res, -1) {
						if !seen[m[1]] {
							fs.codes[m[1]]++
							seen[m[1]] = true
						}
					}
					for _, m := range unmetRe.FindAllStringSubmatch(res, -1) {
						if !seen["u:"+m[1]] {
							fs.unmet[m[1]]++
							seen["u:"+m[1]] = true
						}
					}
				}
				delete(uses, b.ToolUseID)
			}
		}
	}
	if fs.role == "" {
		fs.role = "その他"
	}
	statsMu.Lock()
	statsCache[path] = fs
	statsMu.Unlock()
	return fs
}

func violated(out string) bool {
	if okFalse.MatchString(out) || strings.Contains(out, `"input_error"`) {
		return true
	}
	if m := errCount.FindStringSubmatch(out); m != nil && (m[1] != "0" || m[2] != "0") {
		return true
	}
	return false
}

func contentText(c json.RawMessage) string {
	var s string
	if json.Unmarshal(c, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(c, &blocks) == nil {
		var b strings.Builder
		for _, x := range blocks {
			b.WriteString(x.Text)
			b.WriteString("\n")
		}
		return b.String()
	}
	return ""
}

// ---- やり直しの回数 ----

type redoInfo struct {
	From  string         `json:"from"`
	Label string         `json:"label"`
	Count int            `json:"count"`
	To    map[string]int `json:"to"` // 戻した先 → 回数
	Last  string         `json:"last,omitempty"`
}

// redos は遷移の履歴から、前のフェーズへ戻した(差し戻した)回数をフェーズごとに数える。
func redos(st *state.State) []redoInfo {
	by := map[string]*redoInfo{}
	for _, h := range st.History {
		fi, ti := slices.Index(state.Ordered, h.From), slices.Index(state.Ordered, h.To)
		if fi < 0 || ti < 0 || ti >= fi || h.By == "user" {
			continue
		}
		r := by[h.From]
		if r == nil {
			r = &redoInfo{From: h.From, Label: phaseLabels[h.From], To: map[string]int{}}
			by[h.From] = r
		}
		r.Count++
		r.To[phaseLabels[h.To]]++
		r.Last = truncate(h.Note, 200)
	}
	var out []redoInfo
	for _, p := range state.Ordered {
		if r := by[p]; r != nil {
			out = append(out, *r)
		}
	}
	return out
}
