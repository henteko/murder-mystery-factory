package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTranscriptReply(t *testing.T) {
	dir := t.TempDir()
	lines := `{"type":"user","message":{"role":"user","content":"資料です"}}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"資料を読みました"}]}}
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"自己紹介を"}]}}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"..."}]}}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"私はアリスです"}]}}
`
	os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(lines), 0o644)
	if n := countUserTurns(dir); n != 2 {
		t.Fatalf("turns=%d", n)
	}
	r, ok := lastReply(dir, 1)
	if !ok || r != "私はアリスです" {
		t.Fatalf("reply=%q ok=%v", r, ok)
	}
	if _, ok := lastReply(dir, 2); ok {
		t.Fatal("まだ返答はない")
	}
}

func TestTranscriptDirSlug(t *testing.T) {
	d, _ := transcriptDir("/Users/x/dev/murder-mystery-factory/runs/a_b.c")
	if filepath.Base(d) != "-Users-x-dev-murder-mystery-factory-runs-a-b-c" {
		t.Fatal(d)
	}
}
