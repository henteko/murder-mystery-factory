シナリオの中身(推理できるか、公平か、面白いか)をレビューします。

1. `scenario-reviewer` を起動する。タスクには資料一式のパス(`{{.RunDir}}/scenario/` の下)と、結果の出力先 `{{.RunDir}}/feedback/scenario.review-{{.Attempt}}.json` だけを書く。
2. 結果ファイルを読む。

次のフェーズ:
- `pass` → `scenario.testplay`
- `fail` で `target` が `yaml`(筋・手がかり・時系列の問題)→ `scenario.yaml`
- `fail` で `target` が `handouts`(書き方・伝わり方の問題)→ `scenario.handouts`
