package config

import "testing"

// scenario.yaml に戻るたびに 1 周するフェーズの上限は、scenario.yaml の上限以上であること。
func TestLoopPhaseLimits(t *testing.T) {
	c := Default()
	y := c.MaxEntries("scenario.yaml")
	for _, p := range []string{"scenario.check", "scenario.handouts", "scenario.consistency", "scenario.review"} {
		if c.MaxEntries(p) < y {
			t.Errorf("%s の上限 %d が scenario.yaml の上限 %d より小さい", p, c.MaxEntries(p), y)
		}
	}
}
