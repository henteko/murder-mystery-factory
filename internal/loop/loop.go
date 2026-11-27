// Package loop は Ralph loop の本体。毎回まっさらな claude -p(マスター)を hc で起動し、
// マスターの報告を確かめて状態を進め、ゲートのフェーズでは Go が検査する。
package loop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/agent"
	"github.com/henteko/murder-mystery-factory/internal/config"
	"github.com/henteko/murder-mystery-factory/internal/gate"
	"github.com/henteko/murder-mystery-factory/internal/hcx"
	"github.com/henteko/murder-mystery-factory/internal/sfx"
	"github.com/henteko/murder-mystery-factory/internal/state"
	"github.com/henteko/murder-mystery-factory/prompts"
)

// Plays はテストプレイを何回(並列に)実行するか。
const Plays = 2

// Report はマスターが logs/<iter>/report.json に書く報告。
type Report struct {
	NextPhase string `json:"next_phase"`
	Summary   string `json:"summary"`
}

// Runner は 1 回の生成を回す。
type Runner struct {
	Cfg    config.Config
	RunDir string
	HC     hcx.HC
	Log    io.Writer
}

func (r *Runner) logf(format string, a ...any) {
	fmt.Fprintf(r.Log, "[%s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, a...))
}

// Run は done・giveup・error になるまで回す。
func (r *Runner) Run(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		st, err := state.Load(r.RunDir)
		if err != nil {
			return err
		}
		if st.Status != state.StatusRunning {
			r.logf("終了: %s %s", st.Status, st.Reason)
			return nil
		}
		if state.Gates[st.Phase] {
			r.runGate(st)
		} else if err := r.iterate(ctx, st); err != nil {
			return err
		}
		if err := st.Save(r.RunDir); err != nil {
			return err
		}
		r.commit(st)
	}
}

// ---- マスターの 1 反復 ----

func (r *Runner) iterate(ctx context.Context, st *state.State) error {
	phase := st.Phase
	if n := st.Attempts[phase]; n > r.Cfg.MaxEntries(phase) {
		st.Stop(state.StatusGiveup, fmt.Sprintf("%s に入った回数が上限(%d 回)を超えました", phase, r.Cfg.MaxEntries(phase)))
		return nil
	}
	timeout := r.Cfg.IterationLimit.Duration
	budgeted := state.BudgetPhases[phase] && !st.ScenarioPassed
	if budgeted {
		left := r.Cfg.ScenarioBudget.Duration - time.Duration(st.ScenarioBudgetUsed*float64(time.Second))
		if left <= 0 {
			st.Stop(state.StatusGiveup, fmt.Sprintf("シナリオ作成が制限時間(%s)内に mmcheck に合格しませんでした", r.Cfg.ScenarioBudget))
			return nil
		}
		timeout = min(timeout, left)
	}
	if phase == state.PVPlan {
		if err := r.preparePV(); err != nil {
			return err
		}
	}

	st.Iteration++
	if err := st.Save(r.RunDir); err != nil {
		return err
	}
	iterDir := filepath.Join(r.RunDir, "logs", fmt.Sprintf("%03d", st.Iteration))
	if err := os.MkdirAll(iterDir, 0o755); err != nil {
		return err
	}
	reportPath := filepath.Join(iterDir, "report.json")
	prompt, err := r.masterPrompt(st, reportPath)
	if err != nil {
		return err
	}
	promptPath := filepath.Join(iterDir, "master-prompt.md")
	if err := os.WriteFile(promptPath, []byte(prompt), 0o644); err != nil {
		return err
	}

	r.logf("反復 %d: %s(%d 回目)タイムアウト %s", st.Iteration, phase, st.Attempt(), timeout.Round(time.Second))
	start := time.Now()
	runErr := r.runMaster(ctx, st, iterDir, promptPath, timeout)
	elapsed := time.Since(start).Seconds()
	if budgeted {
		st.ScenarioBudgetUsed += elapsed
	}
	env := agent.Env{Cfg: r.Cfg, RunDir: r.RunDir, State: st, HC: r.HC}
	if n := env.Cleanup(); n > 0 {
		r.logf("残っていた端末を %d 個終了しました", n)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if runErr != nil {
		r.logf("マスターが正常に終わりませんでした: %v", runErr)
		if budgeted && errors.Is(runErr, context.DeadlineExceeded) {
			st.Stop(state.StatusGiveup, fmt.Sprintf("シナリオ作成が制限時間(%s)内に mmcheck に合格しませんでした", r.Cfg.ScenarioBudget))
			return nil
		}
	}

	rep, err := readReport(reportPath)
	if err != nil || !state.Allowed(phase, rep.NextPhase) {
		if err == nil {
			err = fmt.Errorf("%s から %q へは進めません(選べるのは %v)", phase, rep.NextPhase, state.Next[phase])
		}
		st.BadReports++
		r.logf("マスターの報告が正しくありません(%d 回目): %v", st.BadReports, err)
		r.writeMMFFeedback(st, fmt.Sprintf("反復 %d のマスターの報告が正しくありませんでした: %v", st.Iteration, err))
		if st.BadReports >= r.Cfg.MaxBadReports {
			st.Stop(state.StatusError, "マスターが正しい報告を書きませんでした: "+err.Error())
		}
		return nil
	}
	st.BadReports = 0

	next, note := rep.NextPhase, rep.Summary
	// レビューのフェーズで前に進むときは、レビューの結果ファイルがすべて pass でなければならない。
	if sufs, ok := state.Reviews[phase]; ok && state.IsForward(phase, next) {
		if pass, why := gate.Reviews(r.RunDir, phase, st.Attempt(), sufs); !pass {
			back := state.Next[phase][1]
			r.logf("レビューが合格していないので %s へは進めません: %s → %s へ戻します", next, why, back)
			note = "mmf: レビュー未合格のため差し戻し: " + why
			next = back
		}
	}
	r.logf("反復 %d: %s → %s(%.0f 秒)%s", st.Iteration, phase, next, elapsed, oneLine(note))
	st.Move(next, "master", note, elapsed)
	return nil
}

func (r *Runner) masterPrompt(st *state.State, reportPath string) (string, error) {
	env := agent.Env{Cfg: r.Cfg, RunDir: r.RunDir, State: st}
	vars := env.Vars(map[string]any{
		"ReportPath":     reportPath,
		"NextPhases":     state.Next[st.Phase],
		"Round":          st.Attempts[state.ScenarioTestplay],
		"Plays":          Plays,
		"PrevAttempt":    st.Attempt() - 1,
		"ScenarioPassed": st.ScenarioPassed,
	})
	playbook, err := prompts.Render("phases/"+st.Phase+".md", vars)
	if err != nil {
		return "", err
	}
	vars["Playbook"] = playbook
	return prompts.Render("master.md", vars)
}

func (r *Runner) runMaster(ctx context.Context, st *state.State, iterDir, promptPath string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ms := fmt.Sprint(int(timeout.Milliseconds()))
	script := `cd "$1" || exit 1
export BASH_DEFAULT_TIMEOUT_MS="$9" BASH_MAX_TIMEOUT_MS="$9"
exec "$2" -p --no-chrome --strict-mcp-config --model "$3" --permission-mode "$4" --add-dir "$5" --add-dir "$6" --output-format stream-json --verbose < "$7" > "$8/stream.jsonl" 2> "$8/stderr.log"`
	env := agent.Env{Cfg: r.Cfg, RunDir: r.RunDir, State: st}
	name := env.TermName(fmt.Sprintf("master-%d", st.Iteration))
	code, err := r.HC.RunWait(ctx, hcx.RunOpts{
		Name: name, Cwd: r.RunDir, NoNotify: true,
		Labels: map[string]string{"mmf": st.RunID, "role": "master"},
	}, "/bin/sh", "-c", script, "mmf-master",
		r.RunDir, r.Cfg.Claude, r.Cfg.MasterModel, r.Cfg.PermissionMode,
		r.Cfg.Assets, filepath.Dir(filepath.Dir(r.Cfg.MMCheck)),
		promptPath, iterDir, ms)
	if err == nil && code != 0 {
		err = fmt.Errorf("マスターの claude が終了コード %d で終わりました(%s/stderr.log)", code, iterDir)
	}
	return err
}

func readReport(p string) (*Report, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("報告 %s がありません", p)
	}
	var rep Report
	if err := json.Unmarshal(b, &rep); err != nil {
		return nil, fmt.Errorf("報告を読めません: %w", err)
	}
	return &rep, nil
}

func (r *Runner) writeMMFFeedback(st *state.State, msg string) {
	res := gate.Result{Gate: "mmf", OK: false, Summary: msg}
	_, _ = res.Write(r.RunDir, fmt.Sprintf("mmf-iter-%03d", st.Iteration))
}

// ---- ゲート ----

func (r *Runner) runGate(st *state.State) {
	phase, attempt := st.Phase, st.Attempt()
	var res gate.Result
	switch phase {
	case state.ScenarioCheck:
		res = gate.Scenario(r.Cfg, r.RunDir)
	case state.ScenarioTestplayCheck:
		res = gate.Testplay(r.RunDir, st.Attempts[state.ScenarioTestplay], Plays)
	case state.PVCheck:
		res = gate.PV(r.Cfg, r.RunDir)
	case state.Final:
		res = gate.Final(r.Cfg, r.RunDir, st.Input.Players)
	}
	p, _ := res.Write(r.RunDir, fmt.Sprintf("%s-%d", phase, attempt))
	r.logf("検査 %s(%d 回目): %s →%s", phase, attempt, okNG(res.OK), oneLine(res.Summary))

	switch {
	case phase == state.Final && res.OK:
		st.Stop(state.StatusDone, res.Summary)
		_ = os.WriteFile(filepath.Join(r.RunDir, "DONE"), []byte(deliverables()), 0o644)
	case res.OK:
		if phase == state.ScenarioCheck {
			st.ScenarioPassed = true
		}
		st.Move(passNext[phase], "gate", res.Summary, 0)
	default:
		if phase == state.ScenarioCheck && !st.ScenarioPassed &&
			st.ScenarioBudgetUsed >= r.Cfg.ScenarioBudget.Seconds() {
			st.Stop(state.StatusGiveup, fmt.Sprintf("シナリオ作成が制限時間(%s)内に mmcheck に合格しませんでした(最後の結果: %s)", r.Cfg.ScenarioBudget, rel(r.RunDir, p)))
			return
		}
		target := res.Target
		if target == "" || !strings.Contains(target, ".") {
			target = state.ScenarioYAML
		}
		st.Move(target, "gate", res.Summary, 0)
	}
}

var passNext = map[string]string{
	state.ScenarioCheck:         state.ScenarioHandouts,
	state.ScenarioTestplayCheck: state.SynopsisDraft,
	state.PVCheck:               state.PVReview,
}

func deliverables() string {
	return `最終成果物
- scenario/scenario.yaml      シナリオ(mmcheck の対象)
- scenario/handouts/*.md      キャラ資料
- scenario/cards/*.md         探索カード
- scenario/gm-guide.md        GM 用解説
- synopsis.md                 あらすじ
- pv/renders/pv.mp4           PV
`
}

// ---- 準備と記録 ----

// preparePV は PV の道具箱を pv/ にコピーする(シナリオに固有の画像・声・書き出しは除く)。構成と HTML は pv-director がシナリオごとに作る。
func (r *Runner) preparePV() error {
	dst := filepath.Join(r.RunDir, "pv")
	if _, err := os.Stat(dst); err == nil {
		if ms, _ := filepath.Glob(filepath.Join(dst, "assets", "sfx", "*.mp3")); len(ms) == 0 {
			return sfx.CopyTo(r.Cfg.Assets, r.Cfg.HFVersion, r.Cfg.NpxPath(), filepath.Join(dst, "assets", "sfx"))
		}
		return nil
	}
	src := filepath.Join(r.Cfg.Assets, "pv-template")
	if out, err := exec.Command("cp", "-R", src, dst).CombinedOutput(); err != nil {
		return fmt.Errorf("PV の道具箱をコピーできません: %v: %s", err, out)
	}
	for _, d := range []string{"renders", "assets/img", "assets/voice", ".hyperframes", "tools/__pycache__"} {
		_ = os.RemoveAll(filepath.Join(dst, d))
	}
	for _, d := range []string{"renders", "assets/img", "assets/voice"} {
		_ = os.MkdirAll(filepath.Join(dst, d), 0o755)
	}
	// BGM は 6 曲すべてを候補として置く。
	bgms, _ := filepath.Glob(filepath.Join(r.Cfg.Assets, "bgm", "*.mp3"))
	for _, b := range bgms {
		_ = exec.Command("cp", b, filepath.Join(dst, "assets", "bgm")).Run()
	}
	// 効果音はリポジトリに入れていないので、HyperFrames のパッケージから取り出して置く。
	if err := sfx.CopyTo(r.Cfg.Assets, r.Cfg.HFVersion, r.Cfg.NpxPath(), filepath.Join(dst, "assets", "sfx")); err != nil {
		return fmt.Errorf("PV の効果音を用意できません: %w", err)
	}
	return nil
}

// commit は runs/<id>/.history(作業ツリーの外の git)に反復ごとの状態を記録する。
// runs/<id> を普通の git リポジトリにすると、claude が別のプロジェクトとみなして trust の確認で止まるため。
func (r *Runner) commit(st *state.State) {
	gitDir := filepath.Join(r.RunDir, ".history")
	git := func(args ...string) error {
		cmd := exec.Command("git", append([]string{"--git-dir=" + gitDir, "--work-tree=" + r.RunDir}, args...)...)
		cmd.Dir = r.RunDir
		return cmd.Run()
	}
	if _, err := os.Stat(gitDir); err != nil {
		if err := exec.Command("git", "init", "-q", "--bare", gitDir).Run(); err != nil {
			return
		}
		_ = exec.Command("git", "--git-dir="+gitDir, "config", "core.bare", "false").Run()
		_ = os.MkdirAll(filepath.Join(gitDir, "info"), 0o755)
		_ = os.WriteFile(filepath.Join(gitDir, "info", "exclude"),
			[]byte("/.history\nnode_modules/\n.hyperframes/\n__pycache__/\n"), 0o644)
	}
	_ = git("add", "-A")
	last := ""
	if n := len(st.History); n > 0 {
		h := st.History[n-1]
		last = fmt.Sprintf("%s → %s", h.From, h.To)
	}
	_ = git("-c", "user.name=mmf", "-c", "user.email=mmf@localhost", "commit", "-q", "--allow-empty",
		"-m", fmt.Sprintf("iter %d: %s", st.Iteration, last))
}

func okNG(ok bool) string {
	if ok {
		return "合格"
	}
	return "不合格"
}

func oneLine(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	if s != "" {
		s = " " + s
	}
	return s
}

func rel(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}
