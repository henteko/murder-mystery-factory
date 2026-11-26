YAML と資料の食い違いを確かめます。

1. `consistency-reviewer` を起動する。タスクには YAML・資料・カード・GM 用解説のパスと、結果の出力先 `{{.RunDir}}/feedback/scenario.consistency-{{.Attempt}}.json` だけを書く。
2. 結果ファイルを読む。

次のフェーズ:
- `pass` → `scenario.review`
- `fail` で、直すのが資料の側(`target` が `handouts`)→ `scenario.handouts`
- `fail` で、YAML の側に問題がある(`target` が `yaml`)→ `scenario.yaml`
