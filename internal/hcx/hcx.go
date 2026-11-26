// Package hcx は hc(herdr-core)の呼び出しをまとめる。
package hcx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// HC は hc のバイナリ。
type HC struct{ Bin string }

// RunOpts は hc run のオプション。
type RunOpts struct {
	Name     string
	Cwd      string
	Labels   map[string]string
	BG       bool
	NoNotify bool
	NoParent bool // 親を付けない(起動した側が終わっても続く)
}

func (o RunOpts) args() []string {
	a := []string{"run", "--json"}
	if o.BG {
		a = append(a, "--bg")
	}
	if o.Name != "" {
		a = append(a, "--name", o.Name)
	}
	if o.Cwd != "" {
		a = append(a, "--cwd", o.Cwd)
	}
	for k, v := range o.Labels {
		a = append(a, "--label", k+"="+v)
	}
	if o.NoNotify {
		a = append(a, "--no-notify")
	}
	if o.NoParent {
		a = append(a, "--no-parent")
	}
	return a
}

// RunWait は argv をバックグラウンドの端末で起動し、端末が終わる(state が finished になる)まで待つ。
// ctx が切れたら端末を kill する。
//
// hc run の前面実行は使わない。中身が claude のとき、プログラムが動いている途中で
// 正常終了として戻ることがあったため(2026-11-26 に観察)。
func (h HC) RunWait(ctx context.Context, o RunOpts, argv ...string) (exitCode int, err error) {
	l, err := h.RunBG(o, argv...)
	if err != nil {
		return -1, err
	}
	t := l.Address
	if t == "" {
		t = o.Name
	}
	for {
		if ctx.Err() != nil {
			_ = h.Kill(t)
			return -1, ctx.Err()
		}
		info, err := h.Get(t)
		if err == nil && info.State != "live" {
			if info.ExitCode != nil {
				return *info.ExitCode, nil
			}
			return -1, fmt.Errorf("%s は終了コードなしで終わりました(%s)", o.Name, info.Reason)
		}
		wait := 30 * time.Second
		if dl, ok := ctx.Deadline(); ok {
			wait = max(time.Second, min(wait, time.Until(dl)))
		}
		_, _ = h.Wait(t, wait)
	}
}

// Launch は hc run --bg の結果。
type Launch struct {
	Address      string `json:"address"`
	Name         string `json:"name"`
	Parent       string `json:"parent"`
	State        string `json:"state"`
	FirstMessage *struct {
		Sent   bool   `json:"sent"`
		Reason string `json:"reason"`
	} `json:"first_message,omitempty"`
}

// RunBG は hc run --bg で argv を起動する。
func (h HC) RunBG(o RunOpts, argv ...string) (*Launch, error) {
	o.BG = true
	out, err := h.output(append(o.args(), argv...)...)
	if err != nil {
		return nil, err
	}
	var l Launch
	if err := json.Unmarshal(lastJSON(out), &l); err != nil {
		return nil, fmt.Errorf("hc run の出力を読めません: %w: %s", err, tail(string(out), 500))
	}
	return &l, nil
}

// WaitResult は hc wait の結果。
type WaitResult struct {
	Terminal string          `json:"terminal"`
	Reason   string          `json:"reason"` // status / exit / timeout / message / children
	Status   json.RawMessage `json:"status"`
	Ended    bool            `json:"ended"`
	ExitCode *int            `json:"exit_code"`
}

// StatusWord は status を "done" "blocked" のような 1 語にする。
func (w WaitResult) StatusWord() string {
	var s string
	if json.Unmarshal(w.Status, &s) == nil {
		return s
	}
	var o struct {
		State string `json:"state"`
	}
	if json.Unmarshal(w.Status, &o) == nil {
		return o.State
	}
	return ""
}

// Wait は hc wait <t> --timeout <sec>。
func (h HC) Wait(t string, timeout time.Duration) (*WaitResult, error) {
	sec := max(1, int(timeout.Seconds()))
	out, err := h.output("wait", t, "--json", "--timeout", strconv.Itoa(sec))
	if err != nil && len(out) == 0 {
		return nil, err
	}
	var w WaitResult
	if e := json.Unmarshal(lastJSON(out), &w); e != nil {
		return nil, fmt.Errorf("hc wait の出力を読めません: %w: %s", e, tail(string(out), 500))
	}
	return &w, nil
}

// Info は hc get の結果の一部。
type Info struct {
	Address  string          `json:"address"`
	Name     string          `json:"name"`
	Parent   string          `json:"parent"`
	State    string          `json:"state"` // live / finished
	Status   json.RawMessage `json:"status"`
	Cwd      string          `json:"cwd"`
	ExitCode *int            `json:"exit_code"`
	Reason   string          `json:"reason"`
	Argv     []string        `json:"argv"`
}

// StatusWord は status の 1 語。
func (i Info) StatusWord() string { return WaitResult{Status: i.Status}.StatusWord() }

// Get は hc get <t>。
func (h HC) Get(t string) (*Info, error) {
	out, err := h.output("get", t, "--json")
	if err != nil {
		return nil, err
	}
	var i Info
	if err := json.Unmarshal(lastJSON(out), &i); err != nil {
		return nil, err
	}
	return &i, nil
}

// Send は hc send <t> <text>。wait なら相手のターンが終わるまで待つ。
func (h HC) Send(t, text string, wait bool, timeout time.Duration) ([]byte, error) {
	a := []string{"send", "--json"}
	if wait {
		a = append(a, "--wait", "--timeout", strconv.Itoa(max(1, int(timeout.Seconds()))))
	}
	a = append(a, t, text)
	return h.output(a...)
}

// Read は hc read <t> --lines n。
func (h HC) Read(t string, lines int) (string, error) {
	out, err := h.output("read", t, "--lines", strconv.Itoa(lines))
	return string(out), err
}

// Kill は hc kill <t>。
func (h HC) Kill(t string) error {
	_, err := h.output("kill", t)
	return err
}

// LsEntry は hc ls の 1 行。
type LsEntry struct {
	Address string            `json:"address"`
	Name    string            `json:"name"`
	State   string            `json:"state"`
	Status  json.RawMessage   `json:"status"`
	Agent   string            `json:"agent"`
	Cwd     string            `json:"cwd"`
	Labels  map[string]string `json:"labels"`
}

// StatusWord は status の 1 語。
func (e LsEntry) StatusWord() string { return WaitResult{Status: e.Status}.StatusWord() }

// Ls は生きている端末の一覧。
func (h HC) Ls() ([]LsEntry, error) {
	out, err := h.output("ls", "--json")
	if err != nil {
		return nil, err
	}
	var list []LsEntry
	if err := json.Unmarshal(lastJSON(out), &list); err != nil {
		var wrapped struct {
			Terminals []LsEntry `json:"terminals"`
		}
		if e := json.Unmarshal(lastJSON(out), &wrapped); e != nil {
			return nil, err
		}
		list = wrapped.Terminals
	}
	return list, nil
}

func (h HC) output(args ...string) ([]byte, error) {
	cmd := exec.Command(h.Bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("hc %s: %w: %s", args[0], err, strings.TrimSpace(tail(stderr.String()+string(out), 1000)))
	}
	return out, nil
}

// lastJSON は出力の中の最後の JSON の値を取り出す(前に案内の行が出ることがあるため)。
func lastJSON(b []byte) []byte {
	b = bytes.TrimSpace(b)
	if json.Valid(b) {
		return b
	}
	lines := bytes.Split(b, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if l := bytes.TrimSpace(lines[i]); json.Valid(l) && len(l) > 0 {
			return l
		}
	}
	return b
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
