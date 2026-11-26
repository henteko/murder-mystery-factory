package loop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/henteko/murder-mystery-factory/internal/config"
)

// PV の型のコピーに、BGM 6 曲と、HyperFrames のパッケージから取り出した効果音が入ること。
func TestPreparePV(t *testing.T) {
	cfg := config.Default()
	assets, _ := filepath.Abs(filepath.Join("..", "..", "assets"))
	cfg.Assets = assets
	if cfg.Npx == "" {
		t.Skip("npx がありません")
	}
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm がありません")
	}
	r := &Runner{Cfg: cfg, RunDir: t.TempDir()}
	if err := r.preparePV(); err != nil {
		t.Fatal(err)
	}
	pv := filepath.Join(r.RunDir, "pv")
	for _, f := range []string{"index.html", "tools/gen_images.py", "assets/sfx/pop.mp3", "assets/sfx/impact-bass-1.mp3", "assets/sfx/CREDITS.md"} {
		if _, err := os.Stat(filepath.Join(pv, f)); err != nil {
			t.Errorf("%s がありません", f)
		}
	}
	if bgms, _ := filepath.Glob(filepath.Join(pv, "assets", "bgm", "*.mp3")); len(bgms) != 6 {
		t.Errorf("BGM が %d 曲(6 曲のはず)", len(bgms))
	}
}
