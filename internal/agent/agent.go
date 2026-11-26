// Package agent はサブエージェント(対話型の claude)を hc で起動し、待ち、テストプレイの会話を中継する。
// マスターや GM は mmf agent / mmf player / mmf ask / mmf wait を通してこれを使う。
package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/config"
	"github.com/henteko/murder-mystery-factory/internal/hcx"
	"github.com/henteko/murder-mystery-factory/internal/state"
	"github.com/henteko/murder-mystery-factory/prompts"
)

// Env は 1 回の生成の中でエージェントを扱うための環境。
type Env struct {
	Cfg    config.Config
	RunDir string
	State  *state.State
	HC     hcx.HC
}

// Prefix は端末名の接頭辞(生成ごとに一意)。
func (e Env) Prefix() string {
	id := e.State.RunID
	if len(id) > 4 {
		id = id[len(id)-4:]
	}
	return "r" + id + "-"
}

// TermName は短い名前に接頭辞を付ける。すでに付いていればそのまま。
func (e Env) TermName(short string) string {
	if strings.HasPrefix(short, e.Prefix()) {
		return short
	}
	return e.Prefix() + short
}

var nameRe = regexp.MustCompile(`^[a-z0-9_-]{1,24}$`)

// IsolationFlags は、マスターとエージェントから Chrome と MCP のツールを外すオプション。
// --tools "" では MCP のツールが残るため(プレイヤーが Chrome で file:// を開けば他人の資料を読めてしまう)。
var IsolationFlags = []string{"--no-chrome", "--strict-mcp-config"}

// Vars はプロンプトのテンプレートに渡す値。
func (e Env) Vars(extra map[string]any) map[string]any {
	v := map[string]any{
		"RunDir":                e.RunDir,
		"RunID":                 e.State.RunID,
		"Phase":                 e.State.Phase,
		"Attempt":               e.State.Attempt(),
		"Iteration":             e.State.Iteration,
		"Players":               e.State.Input.Players,
		"Duration":              e.State.Input.Duration,
		"Setting":               e.State.Input.Setting,
		"MMF":                   e.Cfg.MMF,
		"MMCheck":               e.Cfg.MMCheck,
		"Assets":                e.Cfg.Assets,
		"Checker":               filepath.Dir(filepath.Dir(e.Cfg.MMCheck)),
		"HF":                    "npx --yes hyperframes@" + e.Cfg.HFVersion,
		"TestplayMinutes":       int(e.Cfg.TestplayLimit.Minutes()),
		"ScenarioBudgetMinutes": int(e.Cfg.ScenarioBudget.Minutes()),
	}
	for k, x := range extra {
		v[k] = x
	}
	return v
}

// SpawnOpts はサブエージェントの起動オプション。
type SpawnOpts struct {
	Role  string // prompts/agents/<role>.md
	Name  string // 短い名前
	Task  string // 今回のタスク
	Cwd   string // 省略時は RunDir
	Model string // 省略時は AgentModel
}

// Spawn は対話型の claude をバックグラウンドで起動し、最初のメッセージとしてタスクを渡す。
func (e Env) Spawn(o SpawnOpts) (*hcx.Launch, error) {
	if !nameRe.MatchString(o.Name) {
		return nil, fmt.Errorf("名前は a-z 0-9 - _ の 24 文字以内にしてください: %q", o.Name)
	}
	role, err := prompts.Render("agents/"+o.Role+".md", e.Vars(nil))
	if err != nil {
		return nil, err
	}
	common, err := prompts.Render("agents/_common.md", e.Vars(map[string]any{"Role": o.Role, "Name": e.TermName(o.Name)}))
	if err != nil {
		return nil, err
	}
	msg := common + "\n\n" + role + "\n\n## 今回のタスク\n\n" + strings.TrimSpace(o.Task) + "\n"
	cwd := o.Cwd
	if cwd == "" {
		cwd = e.RunDir
	}
	model := o.Model
	if model == "" {
		model = e.Cfg.AgentModel
	}
	if err := e.saveLaunch(o.Name, msg); err != nil {
		return nil, err
	}
	argv := []string{e.Cfg.Claude, "--model", model, "--permission-mode", e.Cfg.PermissionMode}
	argv = append(argv, IsolationFlags...)
	argv = append(argv, e.addDirs()...)
	argv = append(argv, "--", msg)
	return e.HC.RunBG(hcx.RunOpts{
		Name: e.TermName(o.Name), Cwd: cwd,
		Labels: map[string]string{"mmf": e.State.RunID, "role": o.Role},
	}, argv...)
}

func (e Env) addDirs() []string {
	var a []string
	for _, d := range []string{e.Cfg.Assets, filepath.Dir(filepath.Dir(e.Cfg.MMCheck))} {
		if d != "" && d != "." {
			a = append(a, "--add-dir", d)
		}
	}
	return a
}

// saveLaunch は起動時のメッセージを logs/ に残す(後で調整するため)。
func (e Env) saveLaunch(name, msg string) error {
	dir := filepath.Join(e.RunDir, "logs", fmt.Sprintf("%03d", e.State.Iteration))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "agent-"+name+".md"), []byte(msg), 0o644)
}

// WaitOutcome はサブエージェントを待った結果。
type WaitOutcome struct {
	Name   string `json:"name"`
	Status string `json:"status"` // done / blocked / error / exited / timeout
	Screen string `json:"screen,omitempty"`
}

// Wait は名前の端末がすべて止まるまで待つ。max を過ぎたら kill する。
// 仕事を終えた(done・idle)端末は kill して片付ける(keep なら残す)。
// blocked(許可の確認などで止まっている)・error の端末は kill せずに残し、画面の末尾を返す。
// 呼び出した側が画面を見て、続けさせるか `mmf kill` で止めるかを決める。
func (e Env) Wait(names []string, max time.Duration, keep bool) []WaitOutcome {
	deadline := time.Now().Add(max)
	out := make([]WaitOutcome, len(names))
	for i, n := range names {
		t := e.TermName(n)
		out[i] = WaitOutcome{Name: t}
		for {
			left := time.Until(deadline)
			if left <= 0 {
				out[i].Status = "timeout"
				out[i].Screen = e.screen(t)
				_ = e.HC.Kill(t)
				break
			}
			w, err := e.HC.Wait(t, minDur(left, 300*time.Second))
			if err != nil {
				out[i].Status = "error"
				out[i].Screen = err.Error()
				break
			}
			if w.Reason == "timeout" || w.Reason == "message" {
				continue
			}
			st := w.StatusWord()
			if w.Reason == "exit" || st == "" {
				st = "exited"
			}
			out[i].Status = st
			finished := st == "done" || st == "idle" || st == "exited"
			if !finished || st == "exited" {
				out[i].Screen = e.screen(t)
			}
			if finished && !keep {
				_ = e.HC.Kill(t)
			}
			break
		}
	}
	return out
}

// Kill は名前の端末を止める。
func (e Env) Kill(names []string) []WaitOutcome {
	out := make([]WaitOutcome, len(names))
	for i, n := range names {
		t := e.TermName(n)
		out[i] = WaitOutcome{Name: t, Status: "killed"}
		if err := e.HC.Kill(t); err != nil {
			out[i].Status, out[i].Screen = "error", err.Error()
		}
	}
	return out
}

func (e Env) screen(t string) string {
	s, _ := e.HC.Read(t, 40)
	return tail(s, 3000)
}

// ---- テストプレイ ----

// PlayerDir はプレイヤーの作業ディレクトリ(自分の資料以外を置かない)。
func (e Env) PlayerDir(round, tp int, char string) string {
	return filepath.Join(e.RunDir, "testplay", fmt.Sprint(round), fmt.Sprintf("tp%d", tp), "players", char)
}

// LogPath はテストプレイの会話ログ。
func (e Env) LogPath(round, tp int) string {
	return filepath.Join(e.RunDir, "testplay", fmt.Sprint(round), fmt.Sprintf("tp%d", tp), "log.md")
}

// SpawnPlayer はプレイヤーを起動する。ツールは渡さず、資料は最初のメッセージに本文で渡す。
func (e Env) SpawnPlayer(round, tp int, char, name, handoutPath string) (*hcx.Launch, error) {
	if !nameRe.MatchString(name) {
		return nil, fmt.Errorf("名前は a-z 0-9 - _ の 24 文字以内にしてください: %q", name)
	}
	handout, err := os.ReadFile(handoutPath)
	if err != nil {
		return nil, err
	}
	dir := e.PlayerDir(round, tp, char)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	msg, err := prompts.Render("agents/player.md", e.Vars(map[string]any{"Char": char, "Handout": string(handout)}))
	if err != nil {
		return nil, err
	}
	if err := e.saveLaunch(name, msg); err != nil {
		return nil, err
	}
	e.appendLog(round, tp, fmt.Sprintf("## %s [%s] プレイヤー起動: %s\n\n", now(), name, char))
	return e.HC.RunBG(hcx.RunOpts{
		Name: e.TermName(name), Cwd: dir,
		Labels: map[string]string{"mmf": e.State.RunID, "role": "player", "char": char},
	}, append(append([]string{e.Cfg.Claude, "--model", e.Cfg.PlayerModel, "--tools", ""}, IsolationFlags...),
		"--disable-slash-commands", "--", msg)...)
}

// Ask はプレイヤーに話しかけ、返答を返す。会話はログに残す。
func (e Env) Ask(round, tp int, name, message string, timeout time.Duration) (string, error) {
	t := e.TermName(name)
	info, err := e.HC.Get(t)
	if err != nil {
		return "", err
	}
	// 起動直後の最初のターン(資料を読む)が終わるのを待つ。
	if st := info.StatusWord(); st == "working" || st == "" {
		_, _ = e.HC.Wait(t, timeout)
	}
	tdir, err := transcriptDir(info.Cwd)
	if err != nil {
		return "", err
	}
	before := countUserTurns(tdir)
	e.appendLog(round, tp, fmt.Sprintf("## %s GM → %s\n\n%s\n\n", now(), name, strings.TrimSpace(message)))
	if _, err := e.HC.Send(t, message, true, timeout); err != nil {
		return "", err
	}
	var reply string
	for i := 0; i < 40; i++ { // 記録の書き込みを最大 20 秒待つ
		if r, ok := lastReply(tdir, before); ok {
			reply = r
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if reply == "" {
		reply = "(返答を記録から読めませんでした。画面の末尾)\n" + e.screen(t)
	}
	e.appendLog(round, tp, fmt.Sprintf("## %s %s\n\n%s\n\n", now(), name, strings.TrimSpace(reply)))
	return reply, nil
}

// Note は GM のメモ(フェーズの区切り、投票結果など)をログに残す。
func (e Env) Note(round, tp int, text string) {
	e.appendLog(round, tp, fmt.Sprintf("## %s GM のメモ\n\n%s\n\n", now(), strings.TrimSpace(text)))
}

func (e Env) appendLog(round, tp int, s string) {
	p := e.LogPath(round, tp)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(s)
}

// transcriptDir は claude が cwd の会話を記録するディレクトリ(~/.claude/projects/<slug>)。
func transcriptDir(cwd string) (string, error) {
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = real
	}
	slug := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(cwd, "-")
	return filepath.Join(home, ".claude", "projects", slug), nil
}

// newestJSONL は dir の中で一番新しい .jsonl。
func newestJSONL(dir string) string {
	ents, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	sort.Slice(ents, func(i, j int) bool {
		a, _ := os.Stat(ents[i])
		b, _ := os.Stat(ents[j])
		return a.ModTime().After(b.ModTime())
	})
	if len(ents) == 0 {
		return ""
	}
	return ents[0]
}

type tline struct {
	Type    string `json:"type"`
	Message struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// turns は記録を「人の発言」ごとに区切り、各ターンのアシスタントの文章を返す。
func turns(dir string) [][]string {
	p := newestJSONL(dir)
	if p == "" {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var l tline
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		switch l.Type {
		case "user":
			if isHumanText(l.Message.Content) {
				out = append(out, nil)
			}
		case "assistant":
			if len(out) == 0 {
				out = append(out, nil)
			}
			out[len(out)-1] = append(out[len(out)-1], texts(l.Message.Content)...)
		}
	}
	return out
}

func countUserTurns(dir string) int { return len(turns(dir)) }

// lastReply は before 番目より後のターンの返答。返答がまだなければ false。
func lastReply(dir string, before int) (string, bool) {
	ts := turns(dir)
	if len(ts) <= before {
		return "", false
	}
	last := ts[len(ts)-1]
	if len(last) == 0 {
		return "", false
	}
	return strings.Join(last, "\n"), true
}

func isHumanText(c json.RawMessage) bool {
	var s string
	if json.Unmarshal(c, &s) == nil {
		return true
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(c, &blocks) == nil {
		for _, b := range blocks {
			if b.Type == "tool_result" {
				return false
			}
		}
		return len(blocks) > 0
	}
	return false
}

func texts(c json.RawMessage) []string {
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(c, &blocks) != nil {
		var s string
		if json.Unmarshal(c, &s) == nil && s != "" {
			return []string{s}
		}
		return nil
	}
	var out []string
	for _, b := range blocks {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			out = append(out, b.Text)
		}
	}
	return out
}

// Cleanup はこの生成の端末で残っているものを kill する。
func (e Env) Cleanup() int {
	list, err := e.HC.Ls()
	if err != nil {
		return 0
	}
	n := 0
	for _, t := range list {
		if t.State == "live" && (t.Labels["mmf"] == e.State.RunID || strings.HasPrefix(t.Name, e.Prefix())) {
			if e.HC.Kill(t.Address) == nil {
				n++
			}
		}
	}
	return n
}

func now() string { return time.Now().Format("15:04:05") }

func minDur(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
