あらすじを 2 人で並列にレビューします。

1. 次の 2 人を並列に起動し、`{{.MMF}} wait` で待つ。
   - `spoiler-reviewer`(名前 `spoiler`): あらすじ `{{.RunDir}}/synopsis.md` と、真相 `{{.RunDir}}/scenario/gm-guide.md`・`{{.RunDir}}/scenario/scenario.yaml`。出力先 `{{.RunDir}}/feedback/synopsis.review-{{.Attempt}}-spoiler.json`
   - `synopsis-reviewer`(名前 `appeal`): あらすじ `{{.RunDir}}/synopsis.md` **だけ**(真相は渡さない)。入力の人数・時間・舞台も書く。出力先 `{{.RunDir}}/feedback/synopsis.review-{{.Attempt}}-appeal.json`
2. 2 つの結果ファイルを読む。

次のフェーズ:
- 両方 `pass` → `pv.plan`
- どちらかが `fail` → `synopsis.draft`
