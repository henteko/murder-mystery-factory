package web

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// テストプレイの会話ログ(testplay/<R>/tp<n>/log.md)を、卓の進行として読める形にする。

type playEntry struct {
	Time  string   `json:"time"`
	Kind  string   `json:"kind"` // note(GM のメモ・フェーズの区切り) / gm(GM の発言) / player(プレイヤーの発言) / join(プレイヤーの着席)
	From  string   `json:"from,omitempty"`
	To    []string `json:"to,omitempty"`  // GM の発言の宛先(キャラクターの id)
	All   bool     `json:"all,omitempty"` // 全員に同じ文面を送った
	Text  string   `json:"text"`
	Phase string   `json:"phase,omitempty"` // note のとき、フェーズの名前(自己紹介・調査・議論・投票)
	Same  []string `json:"same,omitempty"`  // GM の発言で、前に同じ文面を送った相手(同じ文面を 1 人ずつ送ったとき)
}

type playChar struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Img     string `json:"img,omitempty"`
	Culprit bool   `json:"culprit"`
}

type playView struct {
	Round   int            `json:"round"`
	Play    int            `json:"play"`
	Chars   []playChar     `json:"chars"`
	Entries []playEntry    `json:"entries"`
	Result  map[string]any `json:"result,omitempty"`
	Report  string         `json:"report,omitempty"`
	Start   string         `json:"start,omitempty"`
	End     string         `json:"end,omitempty"`
}

var (
	logHead   = regexp.MustCompile(`^## (\d\d:\d\d:\d\d) (.+)$`)
	joinRe    = regexp.MustCompile(`^\[([^\]]+)\] プレイヤー起動: (.+)$`)
	gmToRe    = regexp.MustCompile(`^GM → (\S+)$`)
	tpPrefix  = regexp.MustCompile(`^(r[0-9a-f]{4}-)?tp\d+-`)
	charTitle = regexp.MustCompile(`(?m)^#\s+(.+)$`)
)

func (s *Server) getPlay(w http.ResponseWriter, r *http.Request) {
	dir, ok := s.runDir(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	round, err1 := strconv.Atoi(r.PathValue("round"))
	play, err2 := strconv.Atoi(r.PathValue("play"))
	if err1 != nil || err2 != nil || round < 1 || play < 1 || round > 99 || play > 9 {
		http.NotFound(w, r)
		return
	}
	v, err := parsePlay(dir, round, play)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, v)
}

func parsePlay(dir string, round, play int) (*playView, error) {
	tp := filepath.Join(dir, "testplay", strconv.Itoa(round), fmt.Sprintf("tp%d", play))
	f, err := os.Open(filepath.Join(tp, "log.md"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	v := &playView{Round: round, Play: play}

	// 生のログを見出しごとに区切る
	type raw struct {
		time, head string
		body       []string
	}
	var raws []raw
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 32<<20)
	for sc.Scan() {
		l := sc.Text()
		if m := logHead.FindStringSubmatch(l); m != nil && isLogHead(m[2]) {
			raws = append(raws, raw{time: m[1], head: m[2]})
			continue
		}
		if len(raws) > 0 {
			raws[len(raws)-1].body = append(raws[len(raws)-1].body, l)
		}
	}

	seen := map[string]bool{}
	for _, rw := range raws {
		text := strings.TrimSpace(strings.Join(rw.body, "\n"))
		switch {
		case joinRe.MatchString(rw.head):
			m := joinRe.FindStringSubmatch(rw.head)
			id := strings.TrimSpace(m[2])
			if !seen[id] {
				seen[id] = true
				v.Chars = append(v.Chars, charInfo(dir, id))
			}
			v.Entries = append(v.Entries, playEntry{Time: rw.time, Kind: "join", From: id})
		case rw.head == "GM のメモ":
			v.Entries = append(v.Entries, playEntry{Time: rw.time, Kind: "note", Text: text, Phase: phaseOfNote(text)})
		case gmToRe.MatchString(rw.head):
			to := charID(gmToRe.FindStringSubmatch(rw.head)[1])
			// 直前の GM の発言と同じ文面で、数秒以内なら、宛先をまとめる(全員への一斉送信)
			if n := len(v.Entries); n > 0 {
				last := &v.Entries[n-1]
				if last.Kind == "gm" && last.Text == text && within(last.Time, rw.time, 5) {
					last.To = append(last.To, to)
					continue
				}
			}
			v.Entries = append(v.Entries, playEntry{Time: rw.time, Kind: "gm", To: []string{to}, Text: text})
		default:
			id := charID(rw.head)
			v.Entries = append(v.Entries, playEntry{Time: rw.time, Kind: "player", From: id, Text: text})
		}
	}
	firstTo := map[string][]string{} // GM の文面 → 最初に送った相手
	for i := range v.Entries {
		e := &v.Entries[i]
		if e.Kind != "gm" {
			continue
		}
		if len(v.Chars) > 1 && len(e.To) >= len(v.Chars) {
			e.All = true
		}
		if prev, ok := firstTo[e.Text]; ok && len([]rune(e.Text)) > 40 {
			e.Same = prev
		} else {
			firstTo[e.Text] = e.To
		}
	}
	if len(raws) > 0 {
		v.Start, v.End = raws[0].time, raws[len(raws)-1].time
	}
	if b, err := os.ReadFile(filepath.Join(dir, "testplay", strconv.Itoa(round), fmt.Sprintf("result-%d.json", play))); err == nil {
		_ = json.Unmarshal(b, &v.Result)
	}
	if _, err := os.Stat(filepath.Join(tp, "gm-report.md")); err == nil {
		v.Report = rel(dir, filepath.Join(tp, "gm-report.md"))
	}
	return v, nil
}

// isLogHead は「## 時刻 …」の行が mmf の書いた見出しか(発言の中の Markdown の見出しではないか)。
func isLogHead(h string) bool {
	return h == "GM のメモ" || joinRe.MatchString(h) || gmToRe.MatchString(h) || tpPrefix.MatchString(h)
}

func charID(name string) string { return tpPrefix.ReplaceAllString(strings.TrimSpace(name), "") }

func charInfo(dir, id string) playChar {
	c := playChar{ID: id, Name: id}
	if b, err := os.ReadFile(filepath.Join(dir, "scenario", "handouts", id+".md")); err == nil {
		if m := charTitle.FindSubmatch(b); m != nil {
			t := strings.TrimSpace(string(m[1]))
			c.Culprit = strings.Contains(t, "犯人です") || strings.Contains(t, "あなたが犯人")
			t = regexp.MustCompile(`^(ハンドアウト|キャラクター資料)[:：]\s*`).ReplaceAllString(t, "")
			t = regexp.MustCompile(`[(（].*$`).ReplaceAllString(t, "")
			if t = strings.TrimSpace(t); t != "" {
				c.Name = t
			}
		}
	}
	for _, ext := range []string{".png", ".jpg", ".webp"} {
		p := filepath.Join("pv", "assets", "img", id+ext)
		if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
			c.Img = p
			break
		}
	}
	return c
}

var phaseWords = []struct{ word, phase string }{
	{"投票", "投票"}, {"議論", "議論"}, {"調査", "調査"}, {"探索", "調査"}, {"自己紹介", "自己紹介"}, {"導入", "自己紹介"},
}

func phaseOfNote(t string) string {
	first := strings.SplitN(t, "\n", 2)[0]
	if len([]rune(first)) > 40 {
		first = string([]rune(first)[:40])
	}
	for _, p := range phaseWords {
		if strings.Contains(first, p.word) && (strings.Contains(first, "開始") || strings.Contains(first, "始")) {
			return p.phase
		}
	}
	return ""
}

func within(a, b string, sec int) bool {
	ta, e1 := time.Parse("15:04:05", a)
	tb, e2 := time.Parse("15:04:05", b)
	if e1 != nil || e2 != nil {
		return false
	}
	d := tb.Sub(ta)
	return d >= 0 && d <= time.Duration(sec)*time.Second
}
