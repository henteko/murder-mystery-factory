package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain は、MMF_MMCHECK がなければ、このリポジトリと並べて clone した mmcheck を使う。
func TestMain(m *testing.M) {
	if os.Getenv("MMF_MMCHECK") == "" {
		p, _ := filepath.Abs(filepath.Join("..", "..", "..", "murder-mystery-checker", "bin", "mmcheck"))
		if _, err := os.Stat(p); err == nil {
			os.Setenv("MMF_MMCHECK", p)
		}
	}
	os.Exit(m.Run())
}

// エージェントが整形して表示した mmcheck の結果から、違反と条件の不足を拾えること。
func TestLooseFindingsAgentFormats(t *testing.T) {
	if len(mmcheckRules()) == 0 {
		t.Skip("mmcheck がありません")
	}
	// コードと箇所だけ + 条件の不足の文だけ
	res := `H004 [{'name': 'character', 'value': 'kenta'}, {'name': 'fact', 'value': 'f_alive_2120'}]
K009 [{'name': 'cards', 'value': '18'}, {'name': 'draws', 'value': '15'}]
{"complexity_version": 1, "failed": 5}
check.errors = 5 で、== 0 を満たしません
size.events = 45 で、>= 53 を満たしません`
	got := strings.Join(parseFindings(res), "\n")
	for _, want := range []string{"[H004] ハンドアウトに知りえない情報が書かれている(character=kenta, fact=f_alive_2120)", "[K009]", "check.errors = 5 で、== 0 を満たしません", "size.events = 45 で、>= 53 を満たしません"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が拾えていない:\n%s", want, got)
		}
	}
	// 説明とヒントだけ(コードが None)
	res2 := "ok False\nNone ハンドアウトに知りえない情報が書かれている | ハンドアウトの knows から知りえない知識を外すか、知るイベントを足す\nNone 死亡した人が行動している | 死亡より前にイベントを移すか、そのイベントを消す"
	got2 := strings.Join(parseFindings(res2), "\n")
	for _, want := range []string{"[H004]", "[T010]"} {
		if !strings.Contains(got2, want) {
			t.Errorf("%q が拾えていない:\n%s", want, got2)
		}
	}
}
