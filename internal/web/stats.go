package web

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/config"
	"github.com/henteko/murder-mystery-factory/internal/state"
)

// ---- エージェントが mmcheck を使った回数 ----
//
// エージェント(マスターとサブエージェント)の会話記録(~/.claude/projects/<生成のディレクトリのスラッグ>/*.jsonl)から、
// Bash で mmcheck(または同じ検査をする mmf gate scenario)を呼んだ回数と、その結果に違反や条件の不足が出た回数を数える。

type mmcheckStats struct {
	Calls      int              `json:"calls"`      // エージェントが mmcheck を使った回数
	Violations int              `json:"violations"` // そのうち違反・条件の不足・書式の誤りが出た回数(エージェントが直したきっかけ)
	BySub      map[string]int   `json:"by_sub"`
	ByRole     []roleCount      `json:"by_role"`
	Codes      map[string]int   `json:"codes"`      // 出た規則のコード(呼び出しごとに 1 回)
	Unmet      map[string]int   `json:"unmet"`      // 満たさなかった合格条件
	GateRuns   int              `json:"gate_runs"`  // Go の mmcheck の検査の回数
	GateFails  int              `json:"gate_fails"` // そのうち差し戻した回数
	Sessions   int              `json:"sessions"`   // 読んだ会話記録の数
	Events     []violationEvent `json:"events"`     // 見つけて直したもの(時系列)
}

type roleCount struct {
	Role       string `json:"role"`
	Calls      int    `json:"calls"`
	Violations int    `json:"violations"`
}

// fileStats は会話記録 1 つ分の集計。
type fileStats struct {
	role   string
	calls  map[string]int // サブコマンド → 回数
	viols  int
	codes  map[string]int
	unmet  map[string]int
	events []violationEvent
	mtime  time.Time
	size   int64
}

// violationEvent は、エージェントが mmcheck で違反・不足を見つけた 1 回分。
type violationEvent struct {
	At        time.Time `json:"at"`
	Role      string    `json:"role"`
	Findings  []string  `json:"findings"`         // 見つけたもの(規則のコード・説明・箇所・ヒント、満たさなかった条件)
	Remark    string    `json:"remark,omitempty"` // 見つけた直後にエージェントが書いたこと(どう直すか)
	Iteration int       `json:"iteration,omitempty"`
	Phase     string    `json:"phase,omitempty"`
	PhaseName string    `json:"phase_label,omitempty"`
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
		for _, ev := range fs.events {
			ev.Role = fs.role
			out.Events = append(out.Events, ev)
		}
	}
	sort.Slice(out.Events, func(i, j int) bool { return out.Events[i].At.Before(out.Events[j].At) })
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
	var pending *violationEvent   // 説明をまだ拾っていない違反
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	lines := 0
	for sc.Scan() {
		lines++
		var o struct {
			Type      string    `json:"type"`
			Timestamp time.Time `json:"timestamp"`
			Message   struct {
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
			Text      string          `json:"text"`
		}
		if json.Unmarshal(o.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			if pending != nil && o.Type == "assistant" && b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				pending.Remark = truncate(strings.Join(strings.Fields(b.Text), " "), 240)
				pending = nil
			}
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
					pending = nil // 次の検査に移ったので、前の違反の説明はもう拾わない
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
				var found []string
				if checked {
					found = parseFindings(res)
				}
				if checked && (violated(res) || len(found) > 0) {
					fs.viols++
					if len(found) == 0 {
						found = []string{"違反・不足あり(詳しい内容は読めませんでした)"}
					}
					fs.events = append(fs.events, violationEvent{At: o.Timestamp, Findings: found})
					pending = &fs.events[len(fs.events)-1]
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

// parseFindings は mmcheck(または mmf gate)の出力から、見つかった違反と満たさなかった条件を文章にする。
// 出力が JSON ならそこから読み、エージェントが整形して表示したものなら表示から拾う。
func parseFindings(res string) []string {
	if obj := firstJSON(res); obj != nil {
		if f := jsonFindings(obj); len(f) > 0 {
			return f
		}
	}
	return looseFindings(res)
}

func firstJSON(s string) map[string]any {
	i := strings.IndexByte(s, '{')
	for tries := 0; i >= 0 && tries < 20; tries++ {
		var m map[string]any
		if json.NewDecoder(strings.NewReader(s[i:])).Decode(&m) == nil {
			return m
		}
		j := strings.IndexByte(s[i+1:], '{')
		if j < 0 {
			break
		}
		i += 1 + j
	}
	return nil
}

func jsonFindings(obj map[string]any) []string {
	var out []string
	srcs := []map[string]any{obj}
	if det, ok := obj["details"].(map[string]any); ok {
		for _, k := range []string{"check", "stats"} {
			if m, ok := det[k].(map[string]any); ok {
				srcs = append(srcs, m)
			}
		}
	}
	for _, src := range srcs {
		if ds, ok := src["diagnostics"].([]any); ok {
			for _, x := range ds {
				d, _ := x.(map[string]any)
				var args []string
				if as, ok := d["args"].([]any); ok {
					for _, a := range as {
						if am, ok := a.(map[string]any); ok {
							args = append(args, fmt.Sprintf("%v=%v", am["name"], am["value"]))
						}
					}
				}
				line := fmt.Sprintf("[%v] %v", d["code"], d["message"])
				if len(args) > 0 {
					line += "(" + strings.Join(args, ", ") + ")"
				}
				if h, _ := d["hint"].(string); h != "" {
					line += " → " + h
				}
				out = append(out, line)
			}
		}
		if ie, ok := src["input_error"].(map[string]any); ok {
			out = append(out, fmt.Sprintf("[書式の誤り] %v(%v)", ie["message"], ie["path"]))
		}
		if rs, ok := src["requirements"].([]any); ok {
			for _, x := range rs {
				r, _ := x.(map[string]any)
				if ok, _ := r["ok"].(bool); ok {
					continue
				}
				if m, _ := r["message"].(string); m != "" {
					out = append(out, "[条件の不足] "+m)
				} else {
					out = append(out, fmt.Sprintf("[条件の不足] %v", r["expr"]))
				}
			}
		}
	}
	return dedupe(out)
}

var (
	looseDiag = regexp.MustCompile(`['"]code['"]:\s*['"]([A-Z]\d{3})['"][^{}]*?['"]message['"]:\s*['"]([^'"]+)['"]`)
	looseHint = regexp.MustCompile(`['"]hint['"]:\s*['"]([^'"]+)['"]`)
	looseArg  = regexp.MustCompile(`['"]name['"]:\s*['"]([^'"]+)['"],\s*['"]value['"]:\s*['"]([^'"]+)['"]`)
	looseReq  = regexp.MustCompile(`['"]expr['"]:\s*['"]([^'"]+)['"],\s*['"]message['"]:\s*['"]([^'"]+)['"]`)
	looseText = regexp.MustCompile(`(?m)^(?:error|warning)\s+([A-Z]\d{3})\s+(.+)$`)
	looseNG   = regexp.MustCompile(`(?m)^\s*(?:NG|FAIL|✗)\s+(.+)$`)
	// 「H004 [{'name': 'character', 'value': 'kenta'}, ...]」のように、コードと箇所だけを並べた形
	looseCodeArgs = regexp.MustCompile(`\b([A-Z]\d{3})\b[\s:]*(\[\{[^\]]*\])`)
	// 「check.errors = 5 で、== 0 を満たしません」のように、条件の不足の文だけを並べた形
	looseReqText = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.()]*) = (-?[0-9.]+) で、([^\n]+?) を満たしません`)
)

func looseFindings(res string) []string {
	var out []string
	ms := looseDiag.FindAllStringSubmatchIndex(res, -1)
	for k, m := range ms {
		code, msg := res[m[2]:m[3]], res[m[4]:m[5]]
		end := min(len(res), m[1]+600)
		if k+1 < len(ms) && ms[k+1][0] < end {
			end = ms[k+1][0] // 次の違反の手前まで
		}
		tail := res[m[0]:end]
		var args []string
		for _, a := range looseArg.FindAllStringSubmatch(tail, 4) {
			args = append(args, a[1]+"="+a[2])
		}
		line := "[" + code + "] " + msg
		if len(args) > 0 {
			line += "(" + strings.Join(args, ", ") + ")"
		}
		if h := looseHint.FindStringSubmatch(tail); h != nil {
			line += " → " + h[1]
		}
		out = append(out, line)
	}
	for _, m := range looseReq.FindAllStringSubmatch(res, -1) {
		out = append(out, "[条件の不足] "+m[2])
	}
	for _, m := range looseText.FindAllStringSubmatch(res, -1) {
		out = append(out, "["+m[1]+"] "+strings.TrimSpace(m[2]))
	}
	for _, m := range looseNG.FindAllStringSubmatch(res, -1) {
		out = append(out, "[条件の不足] "+strings.TrimSpace(m[1]))
	}

	// コードがすでに拾えたもの(同じ違反を二重に数えないため)
	got := map[string]bool{}
	for _, x := range out {
		if len(x) > 6 && x[0] == '[' && x[5] == ']' {
			got[x[1:5]] = true
		}
	}
	rules := mmcheckRules()
	// コードと箇所だけの形: 説明とヒントは mmcheck rules から補う
	for _, m := range looseCodeArgs.FindAllStringSubmatch(res, -1) {
		code := m[1]
		r, known := rules[code]
		if !known {
			continue
		}
		var args []string
		for _, a := range looseArg.FindAllStringSubmatch(m[2], 6) {
			args = append(args, a[1]+"="+a[2])
		}
		line := "[" + code + "] " + r.Message
		if len(args) > 0 {
			line += "(" + strings.Join(args, ", ") + ")"
		}
		if r.Hint != "" {
			line += " → " + r.Hint
		}
		out = append(out, line)
		got[code] = true
	}
	// 説明だけの形: mmcheck rules の説明の文が出力にあれば、そのコードとヒントを補う
	for code, r := range rules {
		if got[code] || r.Message == "" || !strings.Contains(res, r.Message) {
			continue
		}
		line := "[" + code + "] " + r.Message
		if r.Hint != "" {
			line += " → " + r.Hint
		}
		out = append(out, line)
		got[code] = true
	}
	// 条件の不足の文だけの形
	for _, m := range looseReqText.FindAllString(res, -1) {
		out = append(out, "[条件の不足] "+strings.TrimSpace(m))
	}
	return dedupe(out)
}

// ruleInfo は mmcheck rules の 1 件。
type ruleInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

var (
	rulesOnce sync.Once
	rulesMap  map[string]ruleInfo
)

// mmcheckRules は mmcheck rules の一覧(コード → 説明・ヒント)。最初に 1 度だけ読む。
func mmcheckRules() map[string]ruleInfo {
	rulesOnce.Do(func() {
		rulesMap = map[string]ruleInfo{}
		bin := config.Default().MMCheck
		if bin == "" {
			return
		}
		out, err := exec.Command(bin, "rules", "--format", "json").Output()
		if err != nil {
			return
		}
		var list []ruleInfo
		if json.Unmarshal(out, &list) != nil {
			return
		}
		for _, r := range list {
			rulesMap[r.Code] = r
		}
	})
	return rulesMap
}

func dedupe(xs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range xs {
		x = truncate(x, 300)
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	if len(out) > 10 {
		out = append(out[:10], fmt.Sprintf("ほか %d 件", len(out)-10))
	}
	return out
}

// placeEvents は、見つけた時刻から、そのときの反復とフェーズを当てる。
func placeEvents(evs []violationEvent, st *state.State) {
	for i := range evs {
		evs[i].Iteration, evs[i].Phase = st.Iteration, st.Phase
		for _, h := range st.History {
			if h.At.After(evs[i].At) {
				evs[i].Iteration, evs[i].Phase = h.Iteration, h.From
				break
			}
		}
		evs[i].PhaseName = phaseLabels[evs[i].Phase]
	}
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
