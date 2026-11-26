package gate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRequirements4pIsBase(t *testing.T) {
	if got := Requirements(4); !slices.Equal(got, base4p) {
		t.Fatalf("4 人のときは hexagon-level-4p.req と同じであるべき: %v", got)
	}
}

// ~/Desktop/mm-factory にある元の合格条件ファイルと一致していること(あれば)。
func TestRequirementsMatchesFile(t *testing.T) {
	home, _ := os.UserHomeDir()
	reqs, err := LoadRequirements(filepath.Join(home, "Desktop/mm-factory/requirements/hexagon-level-4p.req"))
	if err != nil {
		t.Skip(err)
	}
	if !slices.Equal(reqs, base4p) {
		t.Fatalf("元のファイルと違う:\n%v\n%v", reqs, base4p)
	}
}

func TestRequirementsScaled(t *testing.T) {
	got := Requirements(3)
	for _, want := range []string{"size.players==3", "size.events>=53", "size.events<=82", "size.goals>=6", "count(branching.goal_conflicts)>=3", "timeline.encounters>=6", "size.locations>=8"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s がない: %v", want, got)
		}
	}
}

func TestReviews(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "feedback"), 0o755)
	os.WriteFile(filepath.Join(dir, "feedback", "x-1-a.json"), []byte(`{"verdict":"pass"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "feedback", "x-1-b.json"), []byte(`{"verdict":"fail"}`), 0o644)
	if ok, _ := Reviews(dir, "x", 1, []string{"-a"}); !ok {
		t.Error("a は pass")
	}
	if ok, _ := Reviews(dir, "x", 1, []string{"-a", "-b"}); ok {
		t.Error("b が fail")
	}
	if ok, _ := Reviews(dir, "x", 2, []string{"-a"}); ok {
		t.Error("2 回目のファイルはない")
	}
}

func TestTestplay(t *testing.T) {
	dir := t.TempDir()
	d := filepath.Join(dir, "testplay", "1")
	os.MkdirAll(d, 0o755)
	good := `{"culprit_ok":true,"motive_ok":true,"trick_ok":true,"too_easy":false}`
	os.WriteFile(filepath.Join(d, "result-1.json"), []byte(good), 0o644)
	if r := Testplay(dir, 1, 2); r.OK {
		t.Error("2 回目がないのに合格")
	}
	os.WriteFile(filepath.Join(d, "result-2.json"), []byte(`{"culprit_ok":true,"motive_ok":true,"trick_ok":true,"too_easy":true,"too_easy_reason":"早い"}`), 0o644)
	if r := Testplay(dir, 1, 2); r.OK {
		t.Error("簡単すぎるのに合格")
	}
	os.WriteFile(filepath.Join(d, "result-2.json"), []byte(good), 0o644)
	if r := Testplay(dir, 1, 2); !r.OK {
		t.Error(r.Summary)
	}
}
