骨子をレビューします。

1. `concept-reviewer` を起動する。タスクには骨子のパス `{{.RunDir}}/scenario/concept.md` と、結果の出力先 `{{.RunDir}}/feedback/scenario.concept_review-{{.Attempt}}.json` だけを書く(書き手の意図や、あなたの感想は渡さない)。
2. 結果ファイルを読む。

次のフェーズ:
- `verdict` が `pass` → `scenario.yaml`
- `fail` → `scenario.concept`

**時間の制限**: 最初の mmcheck 合格までの制限時間の中です。レビューは手早く、と伝えてください。
