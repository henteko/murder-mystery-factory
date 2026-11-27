PV を 2 人で並列にレビューします。

1. 次の 2 人を並列に起動し、`{{.MMF}} wait` で待つ。
   - `pv-reviewer`(名前 `pvrev`): `{{.RunDir}}/pv/`(書き出し `renders/pv.mp4`、`STORYBOARD.md`、`voice.json`、`assets/img/`)と、あらすじ `{{.RunDir}}/synopsis.md`。真相は渡さない。出力先 `{{.RunDir}}/feedback/pv.review-{{.Attempt}}-pv.json`
   - `spoiler-reviewer`(名前 `spoiler`): `{{.RunDir}}/pv/STORYBOARD.md`、`voice.json`、`art/prompts.json`、`assets/img/`、画面の文字(`index.html`、`compositions/*.html`)と、真相 `{{.RunDir}}/scenario/gm-guide.md`・`{{.RunDir}}/scenario/scenario.yaml`。出力先 `{{.RunDir}}/feedback/pv.review-{{.Attempt}}-spoiler.json`
2. 2 つの結果ファイルを読む。

次のフェーズ:
- 両方 `pass` → `final`(mmf が最終検査をする)
- `fail` のとき、直す場所に合わせて戻す: 構成・台本・文言・BGM → `pv.plan`、画像・声 → `pv.assets`、組み立て・タイミング・画面の作り → `pv.build`
