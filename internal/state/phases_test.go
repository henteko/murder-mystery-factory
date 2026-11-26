package state

import (
	"testing"

	"github.com/henteko/murder-mystery-factory/prompts"
)

func TestPhasesConsistent(t *testing.T) {
	known := map[string]bool{}
	for _, p := range Ordered {
		known[p] = true
	}
	for from, tos := range Next {
		if !known[from] {
			t.Errorf("Next の %s が Ordered にない", from)
		}
		for _, to := range tos {
			if !known[to] {
				t.Errorf("%s → %s: 知らないフェーズ", from, to)
			}
		}
	}
	for _, p := range Ordered {
		_, master := Next[p]
		if master == Gates[p] {
			t.Errorf("%s はマスターのフェーズかゲートのどちらか一方であるべき", p)
		}
		if master && !prompts.Exists("phases/"+p+".md") {
			t.Errorf("%s の手順書 prompts/phases/%s.md がない", p, p)
		}
	}
	for p, sufs := range Reviews {
		if len(Next[p]) < 2 || len(sufs) == 0 {
			t.Errorf("レビューのフェーズ %s には前進と差し戻しの両方が必要", p)
		}
	}
}

func TestMove(t *testing.T) {
	s := New("x", Input{Players: 4})
	s.Move(ScenarioConceptReview, "master", "", 1)
	s.Move(ScenarioConcept, "master", "", 1)
	if s.Attempt() != 2 || s.Phase != ScenarioConcept {
		t.Fatalf("attempt=%d phase=%s", s.Attempt(), s.Phase)
	}
}
