// Package state は 1 回の生成の状態(runs/<id>/state.json)を扱う。state.json を書くのは Go だけ。
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// 生成全体の状態。
const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusGiveup  = "giveup"
	StatusError   = "error"
)

// Input は生成の入力。
type Input struct {
	Players  int    `json:"players"`
	Duration int    `json:"duration_minutes"` // プレイ時間の目安(分)
	Setting  string `json:"setting"`          // 舞台設定
}

// State は runs/<id>/state.json の中身。
type State struct {
	RunID     string         `json:"run_id"`
	Input     Input          `json:"input"`
	Phase     string         `json:"phase"`
	Status    string         `json:"status"`
	Reason    string         `json:"reason,omitempty"` // giveup・error の理由
	Iteration int            `json:"iteration"`
	Attempts  map[string]int `json:"attempts"` // フェーズに入った回数(今いるフェーズを含む)

	ScenarioPassed     bool    `json:"scenario_passed"`      // mmcheck に一度でも合格したか
	ScenarioBudgetUsed float64 `json:"scenario_budget_used"` // 秒
	BadReports         int     `json:"bad_reports"`          // マスターが正しい報告を書かなかった回数(連続)

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	History   []Event   `json:"history"`
}

// Event は 1 回の遷移の記録。
type Event struct {
	Iteration int       `json:"iteration"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	By        string    `json:"by"` // master / gate / mmf
	Note      string    `json:"note,omitempty"`
	Seconds   float64   `json:"seconds,omitempty"`
	At        time.Time `json:"at"`
}

// New は最初の状態を作る。
func New(runID string, in Input) *State {
	now := time.Now()
	return &State{
		RunID:     runID,
		Input:     in,
		Phase:     ScenarioConcept,
		Status:    StatusRunning,
		Attempts:  map[string]int{ScenarioConcept: 1},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// Attempt は今いるフェーズの何回目か(1 から)。
func (s *State) Attempt() int {
	if n := s.Attempts[s.Phase]; n > 0 {
		return n
	}
	return 1
}

// Move は次のフェーズへ移る。
func (s *State) Move(to, by, note string, seconds float64) {
	s.History = append(s.History, Event{
		Iteration: s.Iteration, From: s.Phase, To: to, By: by, Note: note, Seconds: seconds, At: time.Now(),
	})
	s.Phase = to
	if s.Attempts == nil {
		s.Attempts = map[string]int{}
	}
	s.Attempts[to]++
}

// Stop は生成を終える。
func (s *State) Stop(status, reason string) {
	s.Status = status
	s.Reason = reason
	s.History = append(s.History, Event{
		Iteration: s.Iteration, From: s.Phase, To: status, By: "mmf", Note: reason, At: time.Now(),
	})
}

// Path は runDir の state.json のパス。
func Path(runDir string) string { return filepath.Join(runDir, "state.json") }

// Load は state.json を読む。
func Load(runDir string) (*State, error) {
	b, err := os.ReadFile(Path(runDir))
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("state.json: %w", err)
	}
	if s.Attempts == nil {
		s.Attempts = map[string]int{}
	}
	return &s, nil
}

// Save は state.json を書く(一時ファイルに書いてから置き換える)。
func (s *State) Save(runDir string) error {
	s.UpdatedAt = time.Now()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := Path(runDir) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, Path(runDir))
}
