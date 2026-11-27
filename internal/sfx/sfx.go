// Package sfx は PV の効果音を用意する。
//
// 効果音は Pixabay の素材(HyperFrames の npm パッケージに同梱されているもの)で、Pixabay Content License は
// 素材を単体で再配布することを禁じているため、このリポジトリには入れていない。使う人の手元で、
// npm から HyperFrames のパッケージを取得して取り出し、キャッシュ(<リポジトリ>/.cache/sfx/)に置く。
package sfx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/henteko/murder-mystery-factory/internal/config"
)

// srcInPackage は HyperFrames のパッケージの中の効果音の場所。
const srcInPackage = "package/dist/skills/media-use/audio/assets/sfx"

// Dir は効果音のキャッシュの場所。assets の隣の .cache/sfx/hyperframes-<version>。
func Dir(assets, hfVersion string) string {
	return filepath.Join(filepath.Dir(assets), ".cache", "sfx", "hyperframes-"+hfVersion)
}

// Ensure は効果音をキャッシュに用意し、その場所を返す。すでにあれば何もしない。
func Ensure(assets, hfVersion, npx string) (string, error) {
	dir := Dir(assets, hfVersion)
	if ready(dir) {
		return dir, nil
	}
	npm := filepath.Join(filepath.Dir(npx), "npm")
	if _, err := os.Stat(npm); err != nil {
		if p, err := exec.LookPath("npm"); err == nil {
			npm = p
		} else {
			return "", fmt.Errorf("npm が見つかりません(効果音を HyperFrames のパッケージから取り出すのに使います)")
		}
	}
	tmp, err := os.MkdirTemp("", "mmf-sfx-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	pkg := "hyperframes@" + hfVersion
	cmd := exec.Command(npm, "pack", pkg, "--silent", "--pack-destination", tmp)
	cmd.Dir = tmp
	cmd.Env = config.NpxEnv(npm) // npm は「#!/usr/bin/env node」なので、隣の node で動かす
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("npm pack %s に失敗しました: %v: %s", pkg, err, strings.TrimSpace(string(out)))
	}
	tgzs, _ := filepath.Glob(filepath.Join(tmp, "*.tgz"))
	if len(tgzs) == 0 {
		return "", fmt.Errorf("npm pack %s のファイルが見つかりません", pkg)
	}
	if out, err := exec.Command("tar", "-xzf", tgzs[0], "-C", tmp, srcInPackage).CombinedOutput(); err != nil {
		return "", fmt.Errorf("効果音を取り出せません: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	src := filepath.Join(tmp, srcInPackage)
	ents, err := os.ReadDir(src)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !(strings.HasSuffix(name, ".mp3") || name == "CREDITS.md" || name == "manifest.json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return "", err
		}
	}
	if !ready(dir) {
		return "", fmt.Errorf("%s に効果音が入っていません", pkg)
	}
	return dir, nil
}

// CopyTo は効果音を dst(PV の assets/sfx)にコピーする。
func CopyTo(assets, hfVersion, npx, dst string) error {
	dir, err := Ensure(assets, hfVersion, npx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, filepath.Base(f)), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func ready(dir string) bool {
	ms, _ := filepath.Glob(filepath.Join(dir, "*.mp3"))
	_, err := os.Stat(filepath.Join(dir, "CREDITS.md"))
	return len(ms) > 0 && err == nil
}
