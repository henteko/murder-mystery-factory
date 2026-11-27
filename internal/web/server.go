// Package web は、生成の進み具合・成果物・指摘をブラウザで見て、生成を始めたり止めたりするための
// localhost の Web サーバー(mmf serve)。状態はすべて runs/<id>/ のファイルから読む。
package web

import (
	"bufio"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/henteko/murder-mystery-factory/internal/hcx"
	"github.com/henteko/murder-mystery-factory/internal/state"
)

//go:embed static
var static embed.FS

// Server は mmf serve の本体。
type Server struct {
	RunsDir string // runs/ の絶対パス
	WorkDir string // mmf を起動するときの作業ディレクトリ(リポジトリ)
	MMF     string // mmf のバイナリ
	HC      hcx.HC
}

// Handler は HTTP のハンドラを返す。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("GET /api/runs/{id}", s.getRun)
	mux.HandleFunc("GET /api/runs/{id}/files/{path...}", s.getFile)
	mux.HandleFunc("GET /api/runs/{id}/plays/{round}/{play}", s.getPlay)
	mux.HandleFunc("POST /api/runs", s.guard(s.startRun))
	mux.HandleFunc("POST /api/runs/{id}/resume", s.guard(s.resumeRun))
	mux.HandleFunc("POST /api/runs/{id}/stop", s.guard(s.stopRun))
	return mux
}

// guard は、書き込みの API を同じページからの呼び出しだけに絞る。
// 独自のヘッダーは、ほかのサイトのページからはプリフライトなしに送れないため。
func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-MMF") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

// ---- 一覧 ----

type runSummary struct {
	ID         string      `json:"id"`
	Input      state.Input `json:"input"`
	Status     string      `json:"status"`
	Reason     string      `json:"reason,omitempty"`
	Phase      string      `json:"phase"`
	PhaseLabel string      `json:"phase_label,omitempty"`
	Iteration  int         `json:"iteration"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	Title      string      `json:"title,omitempty"`
	Live       bool        `json:"live"` // この生成の端末が動いているか
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	ents, _ := os.ReadDir(s.RunsDir)
	live := s.liveTerminals()
	var out []runSummary
	for _, e := range ents {
		if !e.IsDir() || !validID(e.Name()) {
			continue
		}
		dir := filepath.Join(s.RunsDir, e.Name())
		st, err := state.Load(dir)
		if err != nil {
			// mmf が state.json を書く前(起動の直後)
			if starting(dir) {
				out = append(out, runSummary{ID: e.Name(), Status: "starting", Live: true})
			}
			continue
		}
		out = append(out, runSummary{
			ID: st.RunID, Input: st.Input, Status: st.Status, Reason: st.Reason, Phase: st.Phase,
			PhaseLabel: phaseLabels[st.Phase],
			Iteration:  st.Iteration, CreatedAt: st.CreatedAt, UpdatedAt: st.UpdatedAt,
			Title: scenarioTitle(dir), Live: len(runTerminals(live, st.RunID)) > 0,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	writeJSON(w, out)
}

// ---- 詳細 ----

type phaseInfo struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Group    string `json:"group"`
	Gate     bool   `json:"gate"`
	Attempts int    `json:"attempts"`
	Max      int    `json:"max"`
	State    string `json:"state"` // done / current / todo
}

type feedbackInfo struct {
	Name    string    `json:"name"`
	Phase   string    `json:"phase"`
	Attempt int       `json:"attempt"`
	Kind    string    `json:"kind"` // gate / review / mmf
	OK      bool      `json:"ok"`
	Verdict string    `json:"verdict"`
	Target  string    `json:"target,omitempty"`
	Summary string    `json:"summary"`
	Must    int       `json:"must"`
	Should  int       `json:"should"`
	Issues  []any     `json:"issues,omitempty"`
	ModTime time.Time `json:"mtime"`
}

type playInfo struct {
	Round  int            `json:"round"`
	Play   int            `json:"play"`
	Log    string         `json:"log,omitempty"`
	Report string         `json:"report,omitempty"`
	Result map[string]any `json:"result,omitempty"`
	Notes  []string       `json:"notes,omitempty"` // GM のメモ(フェーズの区切りなど)
	Lines  int            `json:"lines"`
}

type fileInfo struct {
	Path  string    `json:"path"`
	Size  int64     `json:"size"`
	MTime time.Time `json:"mtime"`
	Kind  string    `json:"kind"` // text / video / image / json / yaml / md
}

type terminalInfo struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Status string `json:"status"`
}

type runDetail struct {
	runSummary
	Phases    []phaseInfo    `json:"phases"`
	History   []state.Event  `json:"history"`
	Feedback  []feedbackInfo `json:"feedback"`
	Plays     []playInfo     `json:"plays"`
	Artifacts []fileInfo     `json:"artifacts"`
	Terminals []terminalInfo `json:"terminals"`
	Progress  string         `json:"progress"`
	Log       string         `json:"log"`
	Budget    map[string]any `json:"budget"`
	Done      bool           `json:"done"`
	MMCheck   mmcheckStats   `json:"mmcheck"`
	Redos     []redoInfo     `json:"redos"`
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dir, ok := s.runDir(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	st, err := state.Load(dir)
	if err != nil {
		if starting(dir) {
			writeJSON(w, runDetail{runSummary: runSummary{ID: id, Status: "starting", Live: true}, Log: tailFile(filepath.Join(dir, "mmf.log"), 60)})
			return
		}
		http.NotFound(w, r)
		return
	}
	cfg := readConfig(dir)
	live := s.liveTerminals()
	d := runDetail{
		runSummary: runSummary{
			ID: st.RunID, Input: st.Input, Status: st.Status, Reason: st.Reason, Phase: st.Phase,
			Iteration: st.Iteration, CreatedAt: st.CreatedAt, UpdatedAt: st.UpdatedAt,
			Title: scenarioTitle(dir),
		},
		History:  lastN(st.History, 80),
		Progress: readFile(filepath.Join(dir, "progress.md"), 200_000),
		Log:      tailFile(filepath.Join(dir, "mmf.log"), 120),
		Budget: map[string]any{
			"used_seconds":   st.ScenarioBudgetUsed,
			"limit":          cfg.ScenarioBudget,
			"passed":         st.ScenarioPassed,
			"testplay_limit": cfg.TestplayLimit,
		},
	}
	_, err = os.Stat(filepath.Join(dir, "DONE"))
	d.Done = err == nil
	d.Phases = phases(st, cfg)
	d.Feedback = feedback(dir)
	d.Plays = plays(dir)
	d.Artifacts = artifacts(dir)
	d.MMCheck = mmcheckUsage(dir)
	placeEvents(d.MMCheck.Events, st)
	d.Redos = redos(st)
	for _, t := range runTerminals(live, st.RunID) {
		d.Terminals = append(d.Terminals, t)
	}
	d.Live = len(d.Terminals) > 0
	writeJSON(w, d)
}

var phaseLabels = map[string]string{
	state.ScenarioConcept:       "骨子",
	state.ScenarioConceptReview: "骨子のレビュー",
	state.ScenarioYAML:          "YAML",
	state.ScenarioCheck:         "mmcheck",
	state.ScenarioHandouts:      "資料",
	state.ScenarioConsistency:   "整合性チェック",
	state.ScenarioReview:        "シナリオのレビュー",
	state.ScenarioTestplay:      "テストプレイ",
	state.ScenarioTestplayCheck: "テストプレイの判定",
	state.SynopsisDraft:         "あらすじ",
	state.SynopsisReview:        "あらすじのレビュー",
	state.PVPlan:                "PV の台本",
	state.PVAssets:              "画像と声",
	state.PVBuild:               "組み立て",
	state.PVCheck:               "PV の検査",
	state.PVReview:              "PV のレビュー",
	state.Final:                 "最終検査",
}

func phases(st *state.State, cfg configView) []phaseInfo {
	cur := slices.Index(state.Ordered, st.Phase)
	var out []phaseInfo
	for i, p := range state.Ordered {
		ps := "todo"
		switch {
		case st.Status == state.StatusDone:
			ps = "done"
		case i < cur:
			ps = "done"
		case i == cur:
			ps = "current"
		}
		out = append(out, phaseInfo{
			Name: p, Label: phaseLabels[p], Group: strings.SplitN(p, ".", 2)[0],
			Gate: state.Gates[p], Attempts: st.Attempts[p], Max: cfg.maxEntries(p), State: ps,
		})
	}
	return out
}

var fbName = regexp.MustCompile(`^(.+?)-(\d+)(-[a-z]+)?\.json$`)

func feedback(dir string) []feedbackInfo {
	files, _ := filepath.Glob(filepath.Join(dir, "feedback", "*.json"))
	var out []feedbackInfo
	for _, f := range files {
		base := filepath.Base(f)
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var raw map[string]any
		if json.Unmarshal(b, &raw) != nil {
			continue
		}
		st, _ := os.Stat(f)
		fi := feedbackInfo{Name: base, ModTime: st.ModTime()}
		if m := fbName.FindStringSubmatch(base); m != nil {
			fi.Phase = m[1]
			fi.Attempt, _ = strconv.Atoi(m[2])
		}
		if strings.HasPrefix(base, "mmf-iter-") {
			fi.Phase, fi.Kind = "mmf", "mmf"
		}
		if v, ok := raw["verdict"].(string); ok {
			fi.Kind = "review"
			fi.Verdict = v
			fi.OK = v == "pass"
			fi.Target, _ = raw["target"].(string)
			if issues, ok := raw["issues"].([]any); ok {
				fi.Issues = issues
				for _, it := range issues {
					if m, ok := it.(map[string]any); ok {
						switch m["severity"] {
						case "must":
							fi.Must++
						case "should":
							fi.Should++
						}
					}
				}
			}
		} else {
			if fi.Kind == "" {
				fi.Kind = "gate"
			}
			fi.OK, _ = raw["ok"].(bool)
			if fi.OK {
				fi.Verdict = "pass"
			} else {
				fi.Verdict = "fail"
			}
			fi.Target, _ = raw["target"].(string)
		}
		fi.Summary, _ = raw["summary"].(string)
		out = append(out, fi)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out
}

func plays(dir string) []playInfo {
	var out []playInfo
	rounds, _ := filepath.Glob(filepath.Join(dir, "testplay", "*"))
	for _, rd := range rounds {
		round, err := strconv.Atoi(filepath.Base(rd))
		if err != nil {
			continue
		}
		for play := 1; play <= 4; play++ {
			p := playInfo{Round: round, Play: play}
			tp := filepath.Join(rd, fmt.Sprintf("tp%d", play))
			found := false
			if _, err := os.Stat(filepath.Join(tp, "log.md")); err == nil {
				p.Log = rel(dir, filepath.Join(tp, "log.md"))
				p.Notes, p.Lines = gmNotes(filepath.Join(tp, "log.md"))
				found = true
			}
			if _, err := os.Stat(filepath.Join(tp, "gm-report.md")); err == nil {
				p.Report = rel(dir, filepath.Join(tp, "gm-report.md"))
				found = true
			}
			if b, err := os.ReadFile(filepath.Join(rd, fmt.Sprintf("result-%d.json", play))); err == nil {
				_ = json.Unmarshal(b, &p.Result)
				found = true
			}
			if found {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Round != out[j].Round {
			return out[i].Round > out[j].Round
		}
		return out[i].Play < out[j].Play
	})
	return out
}

// gmNotes はテストプレイのログから GM のメモの 1 行目を拾う。
func gmNotes(p string) ([]string, int) {
	f, err := os.Open(p)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	var notes []string
	n := 0
	next := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "## ") {
			n++
			next = strings.Contains(l, "GM のメモ")
			if next {
				notes = append(notes, strings.TrimPrefix(strings.SplitN(l, " GM", 2)[0], "## "))
			}
			continue
		}
		if next && strings.TrimSpace(l) != "" {
			notes[len(notes)-1] += " " + truncate(strings.TrimSpace(l), 160)
			next = false
		}
	}
	return notes, n
}

// artifacts は画面で見せる成果物の一覧。
func artifacts(dir string) []fileInfo {
	patterns := []string{
		"scenario/concept.md", "scenario/scenario.yaml", "scenario/gm-guide.md",
		"scenario/handouts/*.md", "scenario/cards/*.md", "scenario/reading.html",
		"synopsis.md",
		"pv/STORYBOARD.md", "pv/voice.json", "pv/pv.json", "pv/art/prompts.json", "pv/assets/img/*", "pv/renders/*.mp4",
		"requirements.req", "DONE",
	}
	var out []fileInfo
	for _, pat := range patterns {
		ms, _ := filepath.Glob(filepath.Join(dir, pat))
		sort.Strings(ms)
		for _, m := range ms {
			st, err := os.Stat(m)
			if err != nil || st.IsDir() {
				continue
			}
			out = append(out, fileInfo{Path: rel(dir, m), Size: st.Size(), MTime: st.ModTime(), Kind: kindOf(m)})
		}
	}
	return out
}

func kindOf(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".mp4", ".webm", ".mov":
		return "video"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return "image"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".md":
		return "md"
	case ".html":
		return "html"
	}
	return "text"
}

// ---- ファイル ----

func (s *Server) getFile(w http.ResponseWriter, r *http.Request) {
	dir, ok := s.runDir(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	p := r.PathValue("path")
	clean := filepath.Clean("/" + p)
	if strings.Contains(p, "..") || strings.HasPrefix(clean, "/.history") {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	full := filepath.Join(dir, clean)
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	realDir, _ := filepath.EvalSymlinks(dir)
	if !strings.HasPrefix(real, realDir+string(os.PathSeparator)) {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	switch kindOf(full) {
	case "md", "yaml", "text", "json":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	case "html":
		// 生成物の HTML はスクリプトを動かさずに見せる
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	http.ServeFile(w, r, full)
}

// ---- 開始・再開・停止 ----

type startReq struct {
	Players        int    `json:"players"`
	Duration       int    `json:"duration"`
	Setting        string `json:"setting"`
	ScenarioBudget string `json:"scenario_budget"`
	TestplayLimit  string `json:"testplay_limit"`
	MasterModel    string `json:"master_model"`
	AgentModel     string `json:"agent_model"`
	PlayerModel    string `json:"player_model"`
}

var modelRe = regexp.MustCompile(`^[a-z0-9.\-\[\]]{1,64}$`)

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var q startReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q); err != nil {
		httpErr(w, http.StatusBadRequest, "入力を読めません: "+err.Error())
		return
	}
	q.Setting = strings.TrimSpace(q.Setting)
	if q.Setting == "" || len([]rune(q.Setting)) > 200 {
		httpErr(w, http.StatusBadRequest, "舞台設定を 200 字以内で入れてください")
		return
	}
	if q.Players < 2 || q.Players > 10 {
		httpErr(w, http.StatusBadRequest, "プレイ人数は 2〜10 にしてください")
		return
	}
	if q.Duration < 30 || q.Duration > 600 {
		httpErr(w, http.StatusBadRequest, "プレイ時間は 30〜600 分にしてください")
		return
	}
	id := time.Now().Format("20060102-150405") + "-" + randHex(2)
	args := []string{"run", "--id", id, "--runs", s.RunsDir,
		"--players", strconv.Itoa(q.Players), "--duration", strconv.Itoa(q.Duration), "--setting", q.Setting}
	for _, o := range []struct{ flag, v string }{
		{"--scenario-budget", q.ScenarioBudget}, {"--testplay-limit", q.TestplayLimit},
	} {
		if o.v == "" {
			continue
		}
		if _, err := time.ParseDuration(o.v); err != nil {
			httpErr(w, http.StatusBadRequest, o.flag+" の値が正しくありません(例: 20m)")
			return
		}
		args = append(args, o.flag, o.v)
	}
	for _, o := range []struct{ flag, v string }{
		{"--master-model", q.MasterModel}, {"--agent-model", q.AgentModel}, {"--player-model", q.PlayerModel},
	} {
		if o.v == "" {
			continue
		}
		if !modelRe.MatchString(o.v) {
			httpErr(w, http.StatusBadRequest, o.flag+" の値が正しくありません")
			return
		}
		args = append(args, o.flag, o.v)
	}
	// mmf が state.json を書くまでの間も一覧に出すため、先にディレクトリと印を作る。
	dir := filepath.Join(s.RunsDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.WriteFile(filepath.Join(dir, ".starting"), []byte(time.Now().Format(time.RFC3339)), 0o644)
	if err := s.launch(id, "", args); err != nil {
		_ = os.RemoveAll(dir)
		httpErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

type resumeReq struct {
	Goto           string `json:"goto"`
	ScenarioBudget string `json:"scenario_budget"`
	TestplayLimit  string `json:"testplay_limit"`
	MoreEntries    string `json:"more_entries"` // phase=n
}

func (s *Server) resumeRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dir, ok := s.runDir(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if len(runTerminals(s.liveTerminals(), id)) > 0 {
		httpErr(w, http.StatusConflict, "この生成はまだ動いています。止めてから再開してください")
		return
	}
	var q resumeReq
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q)
	args := []string{"resume"}
	if q.Goto != "" {
		if !slices.Contains(state.Ordered, q.Goto) {
			httpErr(w, http.StatusBadRequest, "知らないフェーズです: "+q.Goto)
			return
		}
		args = append(args, "--goto", q.Goto)
	}
	for _, o := range []struct{ flag, v string }{
		{"--scenario-budget", q.ScenarioBudget}, {"--testplay-limit", q.TestplayLimit},
	} {
		if o.v == "" {
			continue
		}
		if _, err := time.ParseDuration(o.v); err != nil {
			httpErr(w, http.StatusBadRequest, o.flag+" の値が正しくありません(例: 30m)")
			return
		}
		args = append(args, o.flag, o.v)
	}
	if q.MoreEntries != "" {
		ph, n, ok := strings.Cut(q.MoreEntries, "=")
		if _, err := strconv.Atoi(n); !ok || err != nil || !slices.Contains(state.Ordered, ph) {
			httpErr(w, http.StatusBadRequest, "上限の追加は phase=n の形で書いてください")
			return
		}
		args = append(args, "--more-entries", q.MoreEntries)
	}
	args = append(args, dir)
	if err := s.launch(id, "-r"+randHex(1), args); err != nil {
		httpErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

func (s *Server) stopRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.runDir(id); !ok {
		http.NotFound(w, r)
		return
	}
	ls, _ := s.HC.Ls()
	killed := map[string]bool{}
	kill := func(addr string) {
		if !killed[addr] && s.HC.Kill(addr) == nil {
			killed[addr] = true
		}
	}
	// mmf 本体の端末を先に止め(マスターと子は親と一緒に終わる)、残りも片付ける。
	for _, t := range ls {
		if t.State == "live" && (t.Name == mmfTermName(id) || strings.HasPrefix(t.Name, mmfTermName(id)+"-")) {
			kill(t.Address)
		}
	}
	for _, t := range ls {
		if t.State == "live" && strings.HasPrefix(t.Name, termPrefix(id)) {
			kill(t.Address)
		}
	}
	// mmf serve 以外から起動された mmf 本体は、引数に生成の ID を含むものを探して止める。
	for _, t := range ls {
		if t.State != "live" || killed[t.Address] || strings.HasPrefix(t.Name, termPrefix(id)) {
			continue
		}
		if info, err := s.HC.Get(t.Address); err == nil && argvMentions(info.Argv, id) {
			kill(t.Address)
		}
	}
	n := len(killed)
	writeJSON(w, map[string]int{"killed": n})
}

func (s *Server) launch(id, suffix string, args []string) error {
	_, err := s.HC.RunBG(hcx.RunOpts{
		Name: mmfTermName(id) + suffix, Cwd: s.WorkDir, NoParent: true,
		Labels: map[string]string{"mmf": id, "role": "mmf"},
	}, append([]string{s.MMF}, args...)...)
	return err
}

// ---- 端末 ----

func (s *Server) liveTerminals() []hcx.LsEntry {
	ls, _ := s.HC.Ls()
	var out []hcx.LsEntry
	for _, t := range ls {
		if t.State == "live" {
			out = append(out, t)
		}
	}
	return out
}

// termPrefix は mmf がこの生成の端末に付ける接頭辞(agent.Env.Prefix と同じ)。
func termPrefix(id string) string {
	short := id
	if len(short) > 4 {
		short = short[len(short)-4:]
	}
	return "r" + short + "-"
}

// mmfTermName は mmf serve が mmf 本体を起動する端末の名前。
func mmfTermName(id string) string {
	short := id
	if len(short) > 4 {
		short = short[len(short)-4:]
	}
	return "mmf-" + short
}

var roleRe = regexp.MustCompile(`^r[0-9a-f]{4}-(.+)$`)

func runTerminals(live []hcx.LsEntry, id string) []terminalInfo {
	var out []terminalInfo
	for _, t := range live {
		switch {
		case t.Name == mmfTermName(id) || strings.HasPrefix(t.Name, mmfTermName(id)+"-"):
			out = append(out, terminalInfo{Name: t.Name, Role: "mmf", Status: t.StatusWord()})
		case strings.HasPrefix(t.Name, termPrefix(id)):
			role := t.Name
			if m := roleRe.FindStringSubmatch(t.Name); m != nil {
				role = m[1]
			}
			out = append(out, terminalInfo{Name: t.Name, Role: role, Status: t.StatusWord()})
		}
	}
	return out
}

func argvMentions(argv []string, id string) bool {
	for _, a := range argv {
		if strings.Contains(a, id) {
			return true
		}
	}
	return false
}

// ---- 補助 ----

type configView struct {
	ScenarioBudget  string         `json:"scenario_budget"`
	TestplayLimit   string         `json:"testplay_limit"`
	MaxPhaseEntries map[string]int `json:"max_phase_entries"`
	DefaultMaxEntry int            `json:"default_max_entries"`
}

func (c configView) maxEntries(p string) int {
	if state.Gates[p] && p != state.ScenarioCheck {
		return 0
	}
	if n, ok := c.MaxPhaseEntries[p]; ok {
		return n
	}
	return c.DefaultMaxEntry
}

func readConfig(dir string) configView {
	var c configView
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (s *Server) runDir(id string) (string, bool) {
	if !validID(id) {
		return "", false
	}
	dir := filepath.Join(s.RunsDir, id)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", false
	}
	return dir, true
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func validID(id string) bool { return idRe.MatchString(id) }

// starting は mmf serve が起動した直後で、まだ state.json がない生成か。
func starting(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, ".starting"))
	return err == nil && time.Since(st.ModTime()) < 2*time.Minute
}

var titleRe = regexp.MustCompile(`(?m)^#\s+(.+)$`)

// scenarioTitle は、あらすじか骨子の最初の見出しをタイトルとして使う。
func scenarioTitle(dir string) string {
	for _, p := range []string{"synopsis.md", "scenario/concept.md"} {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			continue
		}
		if m := titleRe.FindSubmatch(b); m != nil {
			t := strings.TrimSpace(string(m[1]))
			t = strings.TrimPrefix(t, "骨子:")
			t = strings.TrimPrefix(t, "骨子:")
			return strings.TrimSpace(t)
		}
	}
	return ""
}

func readFile(p string, max int) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	if len(b) > max {
		b = b[len(b)-max:]
	}
	return string(b)
}

func tailFile(p string, lines int) string {
	s := readFile(p, 400_000)
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(ls) > lines {
		ls = ls[len(ls)-lines:]
	}
	return strings.Join(ls, "\n")
}

func lastN[T any](xs []T, n int) []T {
	if len(xs) > n {
		return xs[len(xs)-n:]
	}
	return xs
}

func rel(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func httpErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
