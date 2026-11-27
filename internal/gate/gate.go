// Package gate は Go 側の検査(mmcheck、テストプレイの結果、レビューの結果、PV、最終成果物)。
// 結果は runs/<id>/feedback/ に JSON で書き、次の反復のマスターとエージェントが読む。
package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/config"
)

// Result は 1 回の検査の結果。
type Result struct {
	Gate    string         `json:"gate"`
	OK      bool           `json:"ok"`
	Summary string         `json:"summary"`
	Target  string         `json:"target,omitempty"` // 失敗したときに戻すべきフェーズ
	Details map[string]any `json:"details,omitempty"`
}

// Write は feedback/<name>.json に結果を書く。
func (r Result) Write(runDir, name string) (string, error) {
	dir := filepath.Join(runDir, "feedback")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, name+".json")
	b, _ := json.MarshalIndent(r, "", "  ")
	return p, os.WriteFile(p, append(b, '\n'), 0o644)
}

// ---- mmcheck ----

// base4p は assets/requirements/hexagon-level-4p.req(オタサーの姫レベル、4 人用)と同じ条件。
// 人数に比例させる条件は scaled で人数に合わせる(requirements/README.md の目安)。
var base4p = []string{
	"check.errors==0",
	"check.warnings==0",
	"padding.total==0",
	"complexity.version==1",
	"size.players==4",
	"size.events>=70",
	"size.events<=110",
	"size.locations>=8",
	"size.locations<=14",
	"timeline.encounters>=8",
	"size.claims>=15",
	"knowledge.secrets>=2",
	"size.goals>=8",
	"count(branching.goal_conflicts)>=4",
	"size.endings>=3",
	"branching.entropy_bits>=1.2",
	"axis.branching>=60",
	"score>=45",
	"knowledge.min_solution_sources>=2",
	"exploration.clue_only>=1",
}

var scaled = map[string]bool{
	"size.events": true, "timeline.encounters": true, "size.claims": true,
	"size.goals": true, "count(branching.goal_conflicts)": true,
}

// Requirements は人数に合わせた合格条件。
func Requirements(players int) []string {
	out := make([]string, 0, len(base4p))
	for _, r := range base4p {
		op := ""
		for _, o := range []string{">=", "<=", "=="} {
			if strings.Contains(r, o) {
				op = o
				break
			}
		}
		parts := strings.SplitN(r, op, 2)
		key, val := parts[0], parts[1]
		switch {
		case key == "size.players":
			out = append(out, fmt.Sprintf("size.players==%d", players))
		case scaled[key] && players != 4:
			v, _ := strconv.ParseFloat(val, 64)
			n := v * float64(players) / 4
			if op == ">=" {
				n = math.Ceil(n)
			} else {
				n = math.Floor(n)
			}
			out = append(out, fmt.Sprintf("%s%s%d", key, op, int(n)))
		default:
			out = append(out, r)
		}
	}
	return out
}

// LoadRequirements は合格条件ファイル(1 行 1 件)を読む。
func LoadRequirements(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for l := range strings.SplitSeq(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}

// Scenario は scenario/scenario.yaml に mmcheck check と mmcheck stats をかける。
func Scenario(cfg config.Config, runDir string) Result {
	yaml := filepath.Join(runDir, "scenario", "scenario.yaml")
	r := Result{Gate: "scenario", Target: "scenario.yaml", Details: map[string]any{}}
	if _, err := os.Stat(yaml); err != nil {
		r.Summary = "scenario/scenario.yaml がありません"
		return r
	}
	reqs, err := LoadRequirements(filepath.Join(runDir, "requirements.req"))
	if err != nil {
		r.Summary = "requirements.req を読めません: " + err.Error()
		return r
	}

	checkOut, checkCode := run(context.Background(), "", cfg.MMCheck, "check", "--format", "agent", "--strict", yaml)
	r.Details["check"] = rawOrString(checkOut)
	r.Details["check_exit"] = checkCode

	args := []string{"stats", "--format", "agent"}
	for _, q := range reqs {
		args = append(args, "--require", q)
	}
	args = append(args, yaml)
	statsOut, statsCode := run(context.Background(), "", cfg.MMCheck, args...)
	// stats の全体は大きいので、合否と条件だけを残す。全体は別ファイルに書く。
	var st map[string]any
	if json.Unmarshal(statsOut, &st) == nil {
		_ = os.WriteFile(filepath.Join(runDir, "scenario", "stats.json"), statsOut, 0o644)
		delete(st, "stats")
		r.Details["stats"] = st
	} else {
		r.Details["stats"] = string(statsOut)
	}
	r.Details["stats_exit"] = statsCode

	r.OK = checkCode == 0 && statsCode == 0
	switch {
	case r.OK:
		r.Summary = "mmcheck check と stats の条件をすべて満たしました"
	case checkCode == 2 || statsCode == 2:
		r.Summary = "YAML の書式の誤り(mmcheck の終了コード 2)。check の input_error を見て直してください"
	default:
		var failed []string
		if checkCode != 0 {
			failed = append(failed, "check(矛盾あり)")
		}
		if statsCode != 0 {
			failed = append(failed, "stats(合格条件を満たさない)")
		}
		r.Summary = "不合格: " + strings.Join(failed, "、")
	}
	return r
}

// ---- テストプレイ ----

// TestplayResult は testplay-judge が書く result-<n>.json。
type TestplayResult struct {
	Solved        bool     `json:"solved"`
	CulpritOK     bool     `json:"culprit_ok"`
	MotiveOK      bool     `json:"motive_ok"`
	TrickOK       bool     `json:"trick_ok"`
	TooEasy       bool     `json:"too_easy"`
	TooEasyReason string   `json:"too_easy_reason"`
	StuckPoints   []string `json:"stuck_points"`
	Summary       string   `json:"summary"`
}

// Pass はテストプレイの合格条件(解けて、簡単すぎない)。
func (t TestplayResult) Pass() bool {
	return t.CulpritOK && t.MotiveOK && t.TrickOK && !t.TooEasy
}

// Testplay は testplay/<round>/result-1.json と result-2.json を確かめる。
func Testplay(runDir string, round, plays int) Result {
	r := Result{Gate: "testplay", Target: "scenario.yaml", Details: map[string]any{}}
	var bad []string
	for i := 1; i <= plays; i++ {
		p := filepath.Join(runDir, "testplay", strconv.Itoa(round), fmt.Sprintf("result-%d.json", i))
		b, err := os.ReadFile(p)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%d 回目: 結果ファイルがありません(%s)", i, rel(runDir, p)))
			continue
		}
		var t TestplayResult
		if err := json.Unmarshal(b, &t); err != nil {
			bad = append(bad, fmt.Sprintf("%d 回目: 結果ファイルを読めません: %v", i, err))
			continue
		}
		r.Details[fmt.Sprintf("play%d", i)] = t
		if !t.Pass() {
			var why []string
			if !t.CulpritOK {
				why = append(why, "犯人に届かない")
			}
			if !t.MotiveOK {
				why = append(why, "動機に届かない")
			}
			if !t.TrickOK {
				why = append(why, "トリックに届かない")
			}
			if t.TooEasy {
				why = append(why, "簡単すぎる("+t.TooEasyReason+")")
			}
			bad = append(bad, fmt.Sprintf("%d 回目: %s", i, strings.Join(why, "、")))
		}
	}
	r.OK = len(bad) == 0
	if r.OK {
		r.Summary = fmt.Sprintf("テストプレイ %d 回すべて合格", plays)
	} else {
		r.Summary = "不合格: " + strings.Join(bad, " / ")
	}
	return r
}

// ---- レビュー ----

// Review は reviewer が書く feedback/<phase>-<attempt><suffix>.json。
type Review struct {
	Verdict string `json:"verdict"` // pass / fail
	Target  string `json:"target"`  // 直すべき対象(書き手が読む)
	Issues  []any  `json:"issues"`
	Summary string `json:"summary"`
}

// Reviews は、前に進むのに必要なレビューがすべて pass かを確かめる。
func Reviews(runDir, phase string, attempt int, suffixes []string) (bool, string) {
	var bad []string
	for _, s := range suffixes {
		name := fmt.Sprintf("%s-%d%s.json", phase, attempt, s)
		b, err := os.ReadFile(filepath.Join(runDir, "feedback", name))
		if err != nil {
			bad = append(bad, "feedback/"+name+" がありません")
			continue
		}
		var rv Review
		if err := json.Unmarshal(b, &rv); err != nil {
			bad = append(bad, "feedback/"+name+" を読めません")
			continue
		}
		if rv.Verdict != "pass" {
			bad = append(bad, "feedback/"+name+" が pass ではありません("+rv.Verdict+")")
		}
	}
	if len(bad) > 0 {
		return false, strings.Join(bad, " / ")
	}
	return true, ""
}

// ---- PV ----

// PV は pv/ に hyperframes check をかけ、pv/renders/pv.mp4 の尺と音量を確かめる。
func PV(cfg config.Config, runDir string) Result {
	pv := filepath.Join(runDir, "pv")
	mp4 := filepath.Join(pv, "renders", "pv.mp4")
	r := Result{Gate: "pv", Target: "pv.build", Details: map[string]any{}}
	var bad []string
	hf := "hyperframes@" + cfg.HFVersion

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	npx := cfg.NpxPath()
	out, code := runEnv(ctx, pv, config.NpxEnv(npx), npx, "--yes", hf, "check", "--json")
	var chk struct {
		OK   bool `json:"ok"`
		Lint struct {
			ErrorCount int `json:"errorCount"`
		} `json:"lint"`
	}
	if json.Unmarshal(lastJSON(out), &chk) != nil {
		bad = append(bad, fmt.Sprintf("hyperframes check の結果を読めません(終了コード %d): %s", code, tailStr(string(out), 800)))
	} else {
		r.Details["hyperframes_check"] = map[string]any{"ok": chk.OK, "lint_errors": chk.Lint.ErrorCount}
		if !chk.OK || chk.Lint.ErrorCount > 0 {
			bad = append(bad, fmt.Sprintf("hyperframes check が ok ではありません(lint の error %d 件)", chk.Lint.ErrorCount))
		}
	}

	if _, err := os.Stat(mp4); err != nil {
		bad = append(bad, "pv/renders/pv.mp4 がありません")
	} else {
		out, _ := run(context.Background(), "", cfg.FFprobe, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", mp4)
		d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		r.Details["duration"] = d
		if err != nil || d < 30 || d > 75 {
			bad = append(bad, fmt.Sprintf("尺が 30〜75 秒の範囲外です(%.1f 秒)", d))
		}
		ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel2()
		aout, _ := runEnv(ctx2, pv, config.NpxEnv(npx), npx, "--yes", hf, "audio", "renders/pv.mp4", "--json")
		var au struct {
			Items []struct {
				Loudness struct {
					LUFS     float64 `json:"lufsIntegrated"`
					TruePeak float64 `json:"truePeakDb"`
					Clipping struct {
						Count int `json:"count"`
					} `json:"clipping"`
				} `json:"loudness"`
			} `json:"items"`
		}
		if json.Unmarshal(lastJSON(aout), &au) != nil || len(au.Items) == 0 {
			bad = append(bad, "hyperframes audio の結果を読めません")
		} else {
			l := au.Items[0].Loudness
			r.Details["lufs"] = l.LUFS
			r.Details["true_peak_db"] = l.TruePeak
			r.Details["clipping"] = l.Clipping.Count
			if l.LUFS < -17 || l.LUFS > -13 {
				bad = append(bad, fmt.Sprintf("音量が -17〜-13 LUFS の範囲外です(%.1f)", l.LUFS))
			}
			if l.TruePeak > -0.5 || l.Clipping.Count > 0 {
				bad = append(bad, fmt.Sprintf("ピークが高いか音割れがあります(%.1f dBTP、音割れ %d)", l.TruePeak, l.Clipping.Count))
			}
		}
	}
	r.OK = len(bad) == 0
	if r.OK {
		r.Summary = "PV の検査に合格"
	} else {
		r.Summary = "不合格: " + strings.Join(bad, " / ")
	}
	return r
}

// ---- 最終成果物 ----

// Final は最終成果物がそろっていて、すべての検査に合格するかを確かめる。
func Final(cfg config.Config, runDir string, players int) Result {
	r := Result{Gate: "final", Details: map[string]any{}}
	if s := Scenario(cfg, runDir); !s.OK {
		r.Target, r.Summary = "scenario.yaml", "シナリオ: "+s.Summary
		r.Details["scenario"] = s
		return r
	}
	need := []struct{ path, target string }{
		{"scenario/gm-guide.md", "scenario.handouts"},
		{"synopsis.md", "synopsis.draft"},
	}
	for _, n := range need {
		if !nonEmpty(filepath.Join(runDir, n.path)) {
			r.Target, r.Summary = n.target, n.path+" がありません"
			return r
		}
	}
	if c := countFiles(filepath.Join(runDir, "scenario", "handouts"), ".md"); c < players {
		r.Target, r.Summary = "scenario.handouts", fmt.Sprintf("キャラ資料が %d 件しかありません(%d 人分必要)", c, players)
		return r
	}
	if c := countFiles(filepath.Join(runDir, "scenario", "cards"), ".md"); c < 1 {
		r.Target, r.Summary = "scenario.handouts", "探索カードがありません"
		return r
	}
	if p := PV(cfg, runDir); !p.OK {
		r.Target, r.Summary = "pv.build", "PV: "+p.Summary
		r.Details["pv"] = p
		return r
	}
	r.OK, r.Summary = true, "最終成果物がそろい、すべての検査に合格"
	return r
}

// ---- 補助 ----

func run(ctx context.Context, dir, bin string, args ...string) ([]byte, int) {
	return runEnv(ctx, dir, nil, bin, args...)
}

// runEnv は env(nil なら今の環境変数)で bin を動かす。
func runEnv(ctx context.Context, dir string, env []string, bin string, args ...string) ([]byte, int) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		code = -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		if out.Len() == 0 {
			return errb.Bytes(), code
		}
	}
	return out.Bytes(), code
}

func rawOrString(b []byte) any {
	if json.Valid(b) {
		return json.RawMessage(b)
	}
	return string(b)
}

func lastJSON(b []byte) []byte {
	b = bytes.TrimSpace(b)
	if i := bytes.IndexByte(b, '{'); i > 0 && !json.Valid(b) {
		b = b[i:]
	}
	return b
}

func nonEmpty(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

func countFiles(dir, ext string) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			n++
		}
	}
	return n
}

func rel(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}

func tailStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
