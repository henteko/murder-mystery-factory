// mmf は murder-mystery-factory の CLI。
//
//	mmf run --players 4 --duration 180 --setting "孤島の洋館"   生成を始める(hc の端末の中で実行する)
//	mmf resume <run>                                          止まった生成を続ける
//	mmf status <run>                                          状態を表示する
//
// 以下はマスターとエージェントが使う補助コマンド。
//
//	mmf agent  --role R --name N --task T [--wait]   サブエージェントを起動する
//	mmf wait   [--max 秒] <name>...                  サブエージェントを待つ
//	mmf kill   <name>...                             サブエージェントを止める
//	mmf player --round R --tp N --char C --name N --handout F   テストプレイのプレイヤーを起動する
//	mmf ask    --round R --tp N --name N [--file F] [--attach F]... [<メッセージ>]  プレイヤーに話しかけて返答を得る
//	mmf note   --round R --tp N <メモ>                テストプレイのログにメモを残す
//	mmf gate   scenario|pv                           Go 側の検査を実行して結果を表示する
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/agent"
	"github.com/henteko/murder-mystery-factory/internal/config"
	"github.com/henteko/murder-mystery-factory/internal/gate"
	"github.com/henteko/murder-mystery-factory/internal/hcx"
	"github.com/henteko/murder-mystery-factory/internal/loop"
	"github.com/henteko/murder-mystery-factory/internal/sfx"
	"github.com/henteko/murder-mystery-factory/internal/state"
	"github.com/henteko/murder-mystery-factory/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmds := map[string]func([]string) error{
		"run": cmdRun, "resume": cmdResume, "status": cmdStatus,
		"agent": cmdAgent, "wait": cmdWait, "player": cmdPlayer, "ask": cmdAsk, "note": cmdNote,
		"gate": cmdGate, "serve": cmdServe, "kill": cmdKill, "doctor": cmdDoctor,
	}
	f, ok := cmds[os.Args[1]]
	if !ok {
		usage()
		os.Exit(2)
	}
	if err := f(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "mmf:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `使い方:
  mmf run --players 4 --duration 180 --setting "孤島の洋館" [--scenario-budget 10m] [--testplay-limit 10m]
  mmf resume [--scenario-budget 30m] [--reset-budget] [--testplay-limit 25m] [--more-entries phase=n]... [--goto phase] <run>
  mmf status <run>
  mmf serve [--addr 127.0.0.1:8765]     ブラウザで進み具合を見て、生成を始める
  mmf doctor                            動かすのに必要なものがそろっているか確かめる
補助(マスターとエージェント用): agent, wait, kill, player, ask, note, gate
`)
}

// ---- run / resume / status ----

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	players := fs.Int("players", 4, "プレイ人数")
	duration := fs.Int("duration", 180, "プレイ時間の目安(分)")
	setting := fs.String("setting", "", "舞台設定(例: 学校、クローズドサークル)")
	runsDir := fs.String("runs", "runs", "生成ごとの作業ディレクトリを置く場所(trust 済みのディレクトリの中にする)")
	cfgPath := fs.String("config", "", "設定ファイル(JSON)。省略時は既定値")
	budget := fs.Duration("scenario-budget", 0, "骨子作成から最初の mmcheck 合格までの制限時間(既定 20m)")
	tpLimit := fs.Duration("testplay-limit", 0, "テストプレイ 1 回の制限時間(既定 25m)")
	master := fs.String("master-model", "", "マスターのモデル")
	agentModel := fs.String("agent-model", "", "サブエージェントのモデル")
	playerModel := fs.String("player-model", "", "プレイヤーのモデル")
	perm := fs.String("permission-mode", "", "claude の --permission-mode(既定 auto)")
	runID := fs.String("id", "", "生成の ID(省略時は日時から作る。mmf serve が使う)")
	_ = fs.Parse(args)
	if *setting == "" {
		return errors.New("--setting を指定してください")
	}
	if *players < 2 || *players > 10 {
		return errors.New("--players は 2〜10 にしてください")
	}

	cfg := config.Default()
	if *cfgPath != "" {
		c, err := config.Load(*cfgPath)
		if err != nil {
			return err
		}
		cfg = c
	}
	if *budget > 0 {
		cfg.ScenarioBudget.Duration = *budget
	}
	if *tpLimit > 0 {
		cfg.TestplayLimit.Duration = *tpLimit
	}
	setIf(&cfg.MasterModel, *master)
	setIf(&cfg.AgentModel, *agentModel)
	setIf(&cfg.PlayerModel, *playerModel)
	setIf(&cfg.PermissionMode, *perm)
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := requireHC(); err != nil {
		return err
	}
	if err := requireGeminiKey(*runsDir); err != nil {
		return err
	}

	id := *runID
	if id == "" {
		id = time.Now().Format("20060102-150405") + "-" + randHex(2)
	} else if !validRunID(id) {
		return fmt.Errorf("生成の ID は英数字と - だけで書いてください: %q", id)
	}
	abs, err := filepath.Abs(*runsDir)
	if err != nil {
		return err
	}
	runDir := filepath.Join(abs, id)
	for _, d := range []string{"scenario/handouts", "scenario/cards", "feedback", "testplay", "logs"} {
		if err := os.MkdirAll(filepath.Join(runDir, d), 0o755); err != nil {
			return err
		}
	}
	in := state.Input{Players: *players, Duration: *duration, Setting: *setting}
	if err := writeJSON(filepath.Join(runDir, "input.json"), in); err != nil {
		return err
	}
	if err := cfg.Save(filepath.Join(runDir, "config.json")); err != nil {
		return err
	}
	reqs := gate.Requirements(*players)
	if cfg.RequirementsFile != "" {
		if reqs, err = gate.LoadRequirements(cfg.RequirementsFile); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(runDir, "requirements.req"), []byte(strings.Join(reqs, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	progress := fmt.Sprintf("# 作業ログ %s\n\n入力: %d 人、約 %d 分、舞台「%s」\n\n", id, *players, *duration, *setting)
	if err := os.WriteFile(filepath.Join(runDir, "progress.md"), []byte(progress), 0o644); err != nil {
		return err
	}
	if err := state.New(id, in).Save(runDir); err != nil {
		return err
	}
	fmt.Println("生成を始めます:", runDir)
	return runLoop(runDir, cfg)
}

func cmdResume(args []string) error {
	fs := flag.NewFlagSet("resume", flag.ExitOnError)
	budget := fs.Duration("scenario-budget", 0, "シナリオの制限時間を変える(使った時間は引き継ぐ。例: 30m)")
	reset := fs.Bool("reset-budget", false, "シナリオの制限時間の使った時間を 0 に戻す")
	tpLimit := fs.Duration("testplay-limit", 0, "テストプレイ 1 回の制限時間を変える(例: 25m)")
	gotoPhase := fs.String("goto", "", "このフェーズから再開する(例: synopsis.draft)。途中のフェーズは合格したことにする")
	var extra entriesFlag
	fs.Var(&extra, "more-entries", "フェーズに入れる回数の上限を、今の回数 + n にする(例: scenario.testplay=4)。何度でも指定できる")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return errors.New("mmf resume [--scenario-budget 30m] [--reset-budget] <run>")
	}
	runDir, err := resolveRun(fs.Arg(0))
	if err != nil {
		return err
	}
	cfg, err := config.Load(filepath.Join(runDir, "config.json"))
	if err != nil {
		return err
	}
	if err := requireHC(); err != nil {
		return err
	}
	st, err := state.Load(runDir)
	if err != nil {
		return err
	}
	if *budget > 0 {
		cfg.ScenarioBudget.Duration = *budget
	}
	if *tpLimit > 0 {
		cfg.TestplayLimit.Duration = *tpLimit
	}
	for phase, n := range extra {
		if cfg.MaxPhaseEntries == nil {
			cfg.MaxPhaseEntries = map[string]int{}
		}
		cfg.MaxPhaseEntries[phase] = st.Attempts[phase] + n
		fmt.Printf("%s の上限: %d 回(今 %d 回)\n", phase, cfg.MaxPhaseEntries[phase], st.Attempts[phase])
	}
	if err := cfg.Save(filepath.Join(runDir, "config.json")); err != nil {
		return err
	}
	if st.Status != state.StatusRunning {
		// giveup・error から続ける場合は、上限の数え方をリセットする。
		fmt.Printf("%s(%s)から再開します\n", st.Status, st.Reason)
		st.Status, st.Reason, st.BadReports = state.StatusRunning, "", 0
		st.Attempts[st.Phase] = 1
	}
	if *reset {
		st.ScenarioBudgetUsed = 0
	}
	if *gotoPhase != "" {
		if !slices.Contains(state.Ordered, *gotoPhase) {
			return fmt.Errorf("知らないフェーズです: %s", *gotoPhase)
		}
		fmt.Printf("%s から %s へ移します\n", st.Phase, *gotoPhase)
		st.Move(*gotoPhase, "user", "利用者の指示で移動(途中のフェーズは合格したことにする)", 0)
		st.Status, st.Reason = state.StatusRunning, ""
		if slices.Index(state.Ordered, *gotoPhase) > slices.Index(state.Ordered, state.ScenarioCheck) {
			st.ScenarioPassed = true
		}
	}
	if err := st.Save(runDir); err != nil {
		return err
	}
	fmt.Printf("シナリオの制限時間: %s(使用済み %.0f 秒)\n", cfg.ScenarioBudget, st.ScenarioBudgetUsed)
	return runLoop(runDir, cfg)
}

func runLoop(runDir string, cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logf, err := os.OpenFile(filepath.Join(runDir, "mmf.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logf.Close()
	r := &loop.Runner{Cfg: cfg, RunDir: runDir, HC: hcx.HC{Bin: cfg.HC}, Log: io.MultiWriter(os.Stdout, logf)}
	if err := r.Run(ctx); err != nil {
		return err
	}
	return cmdStatus([]string{runDir})
}

func cmdStatus(args []string) error {
	if len(args) < 1 {
		return errors.New("mmf status <run>")
	}
	runDir, err := resolveRun(args[0])
	if err != nil {
		return err
	}
	st, err := state.Load(runDir)
	if err != nil {
		return err
	}
	fmt.Printf("run:      %s\n", runDir)
	fmt.Printf("status:   %s %s\n", st.Status, st.Reason)
	fmt.Printf("phase:    %s(%d 回目)\n", st.Phase, st.Attempt())
	fmt.Printf("反復:     %d\n", st.Iteration)
	fmt.Printf("シナリオの制限時間: %.0f 秒使用(合格済み: %v)\n", st.ScenarioBudgetUsed, st.ScenarioPassed)
	n := len(st.History)
	for _, h := range st.History[max(0, n-8):] {
		fmt.Printf("  %s #%d %s → %s [%s] %s\n", h.At.Format("15:04:05"), h.Iteration, h.From, h.To, h.By, short(h.Note))
	}
	return nil
}

// ---- doctor ----

// cmdDoctor は、mmf を動かすのに必要なものがそろっているかを確かめる。
func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	runsDir := fs.String("runs", "runs", "生成の置き場所(.env はここから上のフォルダで探す)")
	_ = fs.Parse(args)
	cfg := config.Default()
	ok := true
	line := func(good bool, name, val, fix string) {
		mark := "OK "
		if !good {
			mark, ok = "NG ", false
		}
		fmt.Printf("%s %-12s %s\n", mark, name, val)
		if !good && fix != "" {
			fmt.Printf("    → %s\n", fix)
		}
	}
	exists := func(p string) bool {
		if p == "" {
			return false
		}
		_, err := os.Stat(p)
		return err == nil
	}
	line(exists(cfg.Claude), "claude", cfg.Claude, "Claude Code を入れて、claude でログインしてください: https://docs.claude.com/en/docs/claude-code")
	line(exists(cfg.HC), "hc", cfg.HC, "herdr-core(hc)を入れてください")
	line(exists(cfg.MMCheck), "mmcheck", cfg.MMCheck, "https://github.com/henteko/murder-mystery-checker を clone して make go し、bin/mmcheck を PATH に通すか MMF_MMCHECK で指定してください")
	line(exists(cfg.Npx), "npx", cfg.Npx, "Node.js を入れてください(HyperFrames を npx で動かします)")
	if exists(cfg.Npx) {
		line(config.NodeWorks(cfg.Npx), "node", filepath.Join(filepath.Dir(cfg.Npx), "node"), "node が起動しません(Homebrew の更新でライブラリが合わなくなったときは brew reinstall node)")
	}
	line(exists(cfg.FFprobe), "ffprobe", cfg.FFprobe, "ffmpeg を入れてください")
	py, _ := exec.LookPath("python3")
	line(py != "", "python3", py, "Python 3 を入れてください")
	line(exists(filepath.Join(cfg.Assets, "pv-template")), "assets", cfg.Assets, "リポジトリのルートで実行するか、MMF_ASSETS で assets/ の場所を指定してください")
	if dir, err := sfx.Ensure(cfg.Assets, cfg.HFVersion, cfg.NpxPath()); err != nil {
		line(false, "効果音", err.Error(), "ネットにつながる状態で mmf doctor をもう一度実行してください(npm で HyperFrames のパッケージを取得します)")
	} else {
		line(true, "効果音", dir+"(HyperFrames のパッケージから取り出したもの)", "")
	}
	keyErr := requireGeminiKey(*runsDir)
	keyMsg := "見つかりました(値は表示しません)"
	if keyErr != nil {
		keyMsg = "見つかりません"
	}
	line(keyErr == nil, ".env", keyMsg, "cp .env.example .env して、GEMINI_API_KEY を書いてください")
	inHC := os.Getenv("HC_TERMINAL_ID") != ""
	hcMsg := "この端末は hc の中です"
	if !inHC {
		hcMsg = "この端末は hc の外です(mmf run は hc の端末の中で実行してください。mmf serve は外でも動きます)"
	}
	fmt.Printf("%s %-12s %s\n", map[bool]string{true: "OK ", false: "-- "}[inHC], "hc の中", hcMsg)
	if !ok {
		return errors.New("足りないものがあります")
	}
	fmt.Println("mmf を動かす準備ができています")
	return nil
}

// ---- serve ----

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8765", "待ち受けるアドレス(このパソコンの中だけにする)")
	runsDir := fs.String("runs", "runs", "生成ごとの作業ディレクトリを置く場所")
	mmfBin := fs.String("mmf", "", "生成を始めるときに使う mmf(省略時はこのバイナリ。試験用)")
	_ = fs.Parse(args)
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("--addr はこのパソコンの中のアドレス(127.0.0.1 か localhost)にしてください")
	}
	abs, err := filepath.Abs(*runsDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return err
	}
	wd, _ := os.Getwd()
	self, _ := os.Executable()
	if *mmfBin != "" {
		self = *mmfBin
	}
	cfg := config.Default()
	if cfg.HC == "" {
		return errors.New("hc が見つかりません")
	}
	s := &web.Server{RunsDir: abs, WorkDir: wd, MMF: self, HC: hcx.HC{Bin: cfg.HC}}
	fmt.Printf("mmf のダッシュボード: http://%s/\n生成の置き場所: %s\n", *addr, abs)
	srv := &http.Server{Addr: *addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

// ---- 補助コマンド(マスターとエージェント用) ----

func cmdAgent(args []string) error {
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ(省略時は今いる場所から探す)")
	role := fs.String("role", "", "エージェントの役割(prompts/agents/<role>.md)")
	name := fs.String("name", "", "端末の短い名前")
	task := fs.String("task", "", "今回のタスク")
	taskFile := fs.String("task-file", "", "今回のタスク(ファイル)")
	cwd := fs.String("cwd", "", "作業ディレクトリ(省略時は生成のディレクトリ)")
	wait := fs.Bool("wait", false, "終わるまで待ち、結果を表示する")
	maxWait := fs.Duration("max", 50*time.Minute, "--wait の上限。過ぎたら終了させる")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	t := *task
	if *taskFile != "" {
		b, err := os.ReadFile(*taskFile)
		if err != nil {
			return err
		}
		t = string(b)
	}
	if *role == "" || *name == "" || strings.TrimSpace(t) == "" {
		return errors.New("--role、--name、--task(または --task-file)を指定してください")
	}
	l, err := env.Spawn(agent.SpawnOpts{Role: *role, Name: *name, Task: t, Cwd: *cwd})
	if err != nil {
		return err
	}
	if l.FirstMessage != nil && !l.FirstMessage.Sent {
		return fmt.Errorf("%s を起動しましたが、タスクを渡せませんでした: %s", l.Name, l.FirstMessage.Reason)
	}
	if !*wait {
		return printJSON(l)
	}
	return printJSON(env.Wait([]string{*name}, *maxWait, false))
}

func cmdWait(args []string) error {
	fs := flag.NewFlagSet("wait", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ")
	maxWait := fs.Duration("max", 50*time.Minute, "上限。過ぎたら終了させる")
	keep := fs.Bool("keep", false, "終わった端末を残す")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("待つ端末の名前を指定してください")
	}
	return printJSON(env.Wait(fs.Args(), *maxWait, *keep))
}

func cmdPlayer(args []string) error {
	fs := flag.NewFlagSet("player", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ")
	round := fs.Int("round", 0, "テストプレイのラウンド")
	tp := fs.Int("tp", 0, "何回目のプレイか(1 か 2)")
	char := fs.String("char", "", "キャラクターの id")
	name := fs.String("name", "", "端末の短い名前(例: tp1-p1)")
	handout := fs.String("handout", "", "渡すキャラ資料のパス")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	if *round < 1 || *tp < 1 || *char == "" || *name == "" || *handout == "" {
		return errors.New("--round、--tp、--char、--name、--handout を指定してください")
	}
	l, err := env.SpawnPlayer(*round, *tp, *char, *name, *handout)
	if err != nil {
		return err
	}
	return printJSON(l)
}

func cmdAsk(args []string) error {
	fs := flag.NewFlagSet("ask", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ")
	round := fs.Int("round", 0, "テストプレイのラウンド")
	tp := fs.Int("tp", 0, "何回目のプレイか")
	name := fs.String("name", "", "プレイヤーの端末の短い名前")
	timeout := fs.Duration("timeout", 3*time.Minute, "返答を待つ上限")
	file := fs.String("file", "", "メッセージをこのファイルから読む")
	var attach multiFlag
	fs.Var(&attach, "attach", "このファイルの中身をメッセージの後ろに付ける(探索カードなど。何度でも指定できる)")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	msg := strings.Join(fs.Args(), " ")
	if *file != "" {
		b, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		msg = strings.TrimSpace(msg + "\n\n" + string(b))
	} else if msg == "-" {
		b, _ := io.ReadAll(os.Stdin)
		msg = string(b)
	}
	for _, a := range attach {
		b, err := os.ReadFile(a)
		if err != nil {
			return err
		}
		msg = strings.TrimSpace(msg) + "\n\n" + strings.TrimSpace(string(b))
	}
	if *round < 1 || *tp < 1 || *name == "" || strings.TrimSpace(msg) == "" {
		return errors.New("--round、--tp、--name とメッセージを指定してください")
	}
	reply, err := env.Ask(*round, *tp, *name, msg, *timeout)
	if err != nil {
		return err
	}
	fmt.Println(reply)
	return nil
}

func cmdKill(args []string) error {
	fs := flag.NewFlagSet("kill", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("止めるエージェントの名前を指定してください")
	}
	return printJSON(env.Kill(fs.Args()))
}

func cmdNote(args []string) error {
	fs := flag.NewFlagSet("note", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ")
	round := fs.Int("round", 0, "テストプレイのラウンド")
	tp := fs.Int("tp", 0, "何回目のプレイか")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	if *round < 1 || *tp < 1 || fs.NArg() == 0 {
		return errors.New("--round、--tp とメモを指定してください")
	}
	env.Note(*round, *tp, strings.Join(fs.Args(), " "))
	return nil
}

func cmdGate(args []string) error {
	fs := flag.NewFlagSet("gate", flag.ExitOnError)
	run := fs.String("run", "", "生成のディレクトリ")
	_ = fs.Parse(args)
	env, err := loadEnv(*run)
	if err != nil {
		return err
	}
	var res gate.Result
	switch fs.Arg(0) {
	case "scenario":
		res = gate.Scenario(env.Cfg, env.RunDir)
	case "pv":
		res = gate.PV(env.Cfg, env.RunDir)
	default:
		return errors.New("mmf gate scenario|pv")
	}
	if err := printJSON(res); err != nil {
		return err
	}
	if !res.OK {
		os.Exit(1)
	}
	return nil
}

// ---- 補助 ----

// multiFlag は何度でも指定できる文字列のオプション。
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// entriesFlag は --more-entries phase=n の集まり。
type entriesFlag map[string]int

func (e *entriesFlag) String() string { return fmt.Sprint(map[string]int(*e)) }

func (e *entriesFlag) Set(v string) error {
	phase, num, ok := strings.Cut(v, "=")
	var n int
	if _, err := fmt.Sscan(num, &n); !ok || err != nil || n < 1 {
		return fmt.Errorf("phase=n の形で指定してください: %q", v)
	}
	if !slices.Contains(state.Ordered, phase) {
		return fmt.Errorf("知らないフェーズです: %s", phase)
	}
	if *e == nil {
		*e = entriesFlag{}
	}
	(*e)[phase] = n
	return nil
}

func loadEnv(run string) (agent.Env, error) {
	runDir, err := resolveRun(run)
	if err != nil {
		return agent.Env{}, err
	}
	cfg, err := config.Load(filepath.Join(runDir, "config.json"))
	if err != nil {
		return agent.Env{}, err
	}
	st, err := state.Load(runDir)
	if err != nil {
		return agent.Env{}, err
	}
	return agent.Env{Cfg: cfg, RunDir: runDir, State: st, HC: hcx.HC{Bin: cfg.HC}}, nil
}

// resolveRun は生成のディレクトリを決める。空なら今いる場所から上へ state.json を探す。
func resolveRun(run string) (string, error) {
	if run == "" {
		run = os.Getenv("MMF_RUN")
	}
	if run != "" {
		if _, err := os.Stat(filepath.Join(run, "state.json")); err != nil {
			if _, err2 := os.Stat(filepath.Join("runs", run, "state.json")); err2 == nil {
				run = filepath.Join("runs", run)
			} else {
				return "", fmt.Errorf("%s に state.json がありません", run)
			}
		}
		return filepath.Abs(run)
	}
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "state.json")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("生成のディレクトリが分かりません。--run を指定してください")
		}
		dir = parent
	}
}

// requireGeminiKey は、PV の画像と声に使う GEMINI_API_KEY が、生成の置き場所から上のフォルダの .env にあるかを確かめる。
// エージェントは hc の端末で動き、mmf の環境変数は届かないため、.env に書いてもらう。
func requireGeminiKey(runsDir string) error {
	abs, err := filepath.Abs(runsDir)
	if err != nil {
		return err
	}
	for d := abs; ; d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, ".env")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				l = strings.TrimPrefix(strings.TrimSpace(l), "export ")
				if v, ok := strings.CutPrefix(strings.TrimSpace(l), "GEMINI_API_KEY="); ok && strings.Trim(strings.TrimSpace(v), `"'`) != "" {
					return nil
				}
			}
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return errors.New("GEMINI_API_KEY が見つかりません。プロジェクトのルートに .env を作り、GEMINI_API_KEY=... を書いてください(.env.example を参照)。PV の画像と声を作るのに使います")
}

func requireHC() error {
	if os.Getenv("HC_TERMINAL_ID") == "" {
		return errors.New("mmf は hc の端末の中で実行してください(例: hc run --name mmf mmf run ...)。子エージェントの親子関係に必要です")
	}
	return nil
}

func setIf(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}

func validRunID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func short(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if r := []rune(s); len(r) > 100 {
		return string(r[:100]) + "…"
	}
	return s
}
