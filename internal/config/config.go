// Package config は mmf の設定(外部ツールのパス、モデル、制限時間、上限)を持つ。
package config

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Config は 1 回の生成で使う設定。runs/<id>/config.json に保存され、再開時にも同じ値を使う。
type Config struct {
	// 外部ツール
	MMCheck   string `json:"mmcheck"` // mmcheck のバイナリ
	Assets    string `json:"assets"`  // PV の型・BGM・合格条件(リポジトリの assets/)
	Claude    string `json:"claude"`  // claude のバイナリ
	HC        string `json:"hc"`      // hc のバイナリ
	MMF       string `json:"mmf"`     // mmf 自身(エージェントが呼ぶ)
	Npx       string `json:"npx"`
	FFprobe   string `json:"ffprobe"`
	HFVersion string `json:"hyperframes_version"` // npx hyperframes@<version>

	// モデルと権限
	MasterModel    string `json:"master_model"`
	AgentModel     string `json:"agent_model"`
	PlayerModel    string `json:"player_model"`
	PermissionMode string `json:"permission_mode"` // マスターとエージェントの claude に渡す

	// 制限時間と上限
	ScenarioBudget  Duration       `json:"scenario_budget"`   // 骨子〜最初の mmcheck 合格まで
	TestplayLimit   Duration       `json:"testplay_limit"`    // テストプレイ 1 回
	IterationLimit  Duration       `json:"iteration_limit"`   // 1 反復(マスター 1 回)の上限
	MaxPhaseEntries map[string]int `json:"max_phase_entries"` // フェーズに入れる回数の上限
	DefaultMaxEntry int            `json:"default_max_entries"`
	MaxBadReports   int            `json:"max_bad_reports"` // マスターが正しい報告を書かなかった回数の上限(連続)

	// 合格条件ファイル。空なら人数に合わせて作る
	RequirementsFile string `json:"requirements_file,omitempty"`
}

// Duration は JSON に "10m" のように書ける time.Duration。
type Duration struct{ time.Duration }

func (d Duration) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	d.Duration = v
	return nil
}

// Default は既定の設定を返す。外部ツールは PATH と既定の場所から探す。
func Default() Config {
	self, _ := os.Executable()
	return Config{
		MMCheck:        firstExisting(os.Getenv("MMF_MMCHECK"), lookPath("mmcheck"), siblingMMCheck(self)),
		Assets:         findAssets(self),
		Claude:         lookPath("claude"),
		HC:             lookPath("hc"),
		MMF:            self,
		Npx:            WorkingNpx(),
		FFprobe:        lookPath("ffprobe"),
		HFVersion:      "0.9.92",
		MasterModel:    "opus",
		AgentModel:     "opus",
		PlayerModel:    "sonnet",
		PermissionMode: "auto",
		ScenarioBudget: Duration{20 * time.Minute},
		TestplayLimit:  Duration{25 * time.Minute},
		IterationLimit: Duration{60 * time.Minute},
		// scenario.yaml に戻るたびに、資料・整合性・レビュー・mmcheck も 1 周するので、
		// それらの上限は scenario.yaml の上限より大きくしておく(既定の 15)。
		// シナリオの作り直しの実質的な歯止めは scenario.yaml と scenario.testplay の上限。
		MaxPhaseEntries: map[string]int{
			"scenario.concept":  5,
			"scenario.yaml":     12,
			"scenario.testplay": 4,
			"synopsis.draft":    4,
			"pv.plan":           4,
			"pv.assets":         4,
			"pv.build":          6,
		},
		DefaultMaxEntry: 15,
		MaxBadReports:   3,
	}
}

// MaxEntries はフェーズに入れる回数の上限。
func (c Config) MaxEntries(phase string) int {
	if n, ok := c.MaxPhaseEntries[phase]; ok {
		return n
	}
	return c.DefaultMaxEntry
}

// Validate は外部ツールがそろっているかを確かめる。
func (c Config) Validate() error {
	for name, p := range map[string]string{
		"mmcheck": c.MMCheck, "claude": c.Claude, "hc": c.HC, "mmf": c.MMF,
		"npx": c.Npx, "ffprobe": c.FFprobe,
	} {
		if p == "" {
			return fmt.Errorf("%s が見つかりません", name)
		}
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("%s が見つかりません: %s", name, p)
		}
	}
	if _, err := os.Stat(filepath.Join(c.Assets, "pv-template")); err != nil {
		return fmt.Errorf("PV の型が見つかりません: %s/pv-template(リポジトリのルートで実行するか、MMF_ASSETS で assets/ の場所を指定してください)", c.Assets)
	}
	return nil
}

// Load は path の設定を読む。
func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save は path に設定を書く。
func (c Config) Save(path string) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// findAssets は、リポジトリの assets/ を探す。MMF_ASSETS、今いる場所の assets/、mmf のバイナリの 1 つ上の assets/ の順。
func findAssets(self string) string {
	cands := []string{os.Getenv("MMF_ASSETS")}
	if wd, err := os.Getwd(); err == nil {
		cands = append(cands, filepath.Join(wd, "assets"))
	}
	if self != "" {
		cands = append(cands, filepath.Join(filepath.Dir(filepath.Dir(self)), "assets"))
	}
	for _, c := range cands {
		if c == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c, "pv-template")); err == nil {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	if len(cands) > 1 {
		return cands[1]
	}
	return "assets"
}

// siblingMMCheck は、このリポジトリと並べて murder-mystery-checker を clone した場合の mmcheck。
func siblingMMCheck(self string) string {
	if self == "" {
		return ""
	}
	repo := filepath.Dir(filepath.Dir(self))
	return filepath.Join(filepath.Dir(repo), "murder-mystery-checker", "bin", "mmcheck")
}

func lookPath(name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// WorkingNpx は、PATH(と、よくある node の置き場所)の中から、隣の node が実際に起動する npx を探す。
// npx は「#!/usr/bin/env node」で動くので、Homebrew の node の更新でライブラリが壊れた node が PATH の先にあると、
// npx が動かない。そういう npx は飛ばし、動く node と組みになった npx を選ぶ。見つからなければ PATH の最初の npx。
func WorkingNpx() string {
	seen := map[string]bool{}
	dirs := filepath.SplitList(os.Getenv("PATH"))
	// hc の端末の PATH は、ふだんのシェルの PATH と違うことがあるので、よくある置き場所も探す
	home, _ := os.UserHomeDir()
	for _, g := range []string{
		"/opt/homebrew/opt/node@*/bin", "/usr/local/opt/node@*/bin",
		filepath.Join(home, ".local/share/mise/installs/node/*/bin"),
		filepath.Join(home, ".nvm/versions/node/*/bin"),
		filepath.Join(home, ".volta/bin"),
	} {
		m, _ := filepath.Glob(g)
		dirs = append(dirs, m...)
	}
	for _, d := range dirs {
		p := filepath.Join(d, "npx")
		if seen[p] {
			continue
		}
		seen[p] = true
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if NodeWorks(p) {
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
			return p
		}
	}
	return lookPath("npx")
}

// NpxPath は、使う npx。設定の npx の隣の node が起動しなければ(Homebrew の更新で壊れたなど)、動く npx を探し直す。
func (c Config) NpxPath() string {
	if c.Npx != "" && NodeWorks(c.Npx) {
		return c.Npx
	}
	if w := WorkingNpx(); w != "" {
		return w
	}
	return c.Npx
}

// NodeWorks は、npx の隣の node が起動するか。
func NodeWorks(npx string) bool {
	node := filepath.Join(filepath.Dir(npx), "node")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, node, "--version").Run() == nil
}

// NpxEnv は、npx を、その隣の node で動かすための環境変数(PATH の先頭に npx のフォルダを置く)。
func NpxEnv(npx string) []string {
	env := os.Environ()
	dir := filepath.Dir(npx)
	for i, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			env[i] = "PATH=" + dir + string(os.PathListSeparator) + strings.TrimPrefix(e, "PATH=")
			return env
		}
	}
	return append(env, "PATH="+dir)
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
