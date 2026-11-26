package prompts

import (
	"io/fs"
	"strings"
	"testing"
)

func vars() map[string]any {
	return map[string]any{
		"RunDir": "/r", "RunID": "id", "Phase": "scenario.yaml", "Attempt": 2, "Iteration": 3,
		"Players": 4, "Duration": 180, "Setting": "学校", "MMF": "/bin/mmf", "MMCheck": "/c/bin/mmcheck",
		"Assets": "/f", "Checker": "/c", "HF": "npx hyperframes", "TestplayMinutes": 10, "ScenarioBudgetMinutes": 20,
		"ReportPath": "/r/logs/003/report.json", "NextPhases": []string{"a", "b"}, "Round": 1, "Plays": 2,
		"PrevAttempt": 1, "ScenarioPassed": false, "Playbook": "PB", "Role": "x", "Name": "n",
		"Char": "alice", "Handout": "資料",
	}
}

// すべてのテンプレートが、mmf が渡す変数だけで描画できること(missingkey=error)。
func TestRenderAll(t *testing.T) {
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		out, err := Render(p, vars())
		if err != nil {
			t.Errorf("%s: %v", p, err)
		}
		if strings.Contains(out, "<no value>") {
			t.Errorf("%s: <no value> が含まれる", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
