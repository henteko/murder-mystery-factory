PV を設計し、台本と画像の指示を書きます。PV の道具箱は `{{.RunDir}}/pv/`(`{{.Assets}}/pv-template` のコピー)にあります。PV の構成は決まっておらず、シナリオごとに設計します。

1. {{if gt .PrevAttempt 0}}差し戻されています。最新の `{{.RunDir}}/feedback/pv.review-*-pv.json`・`-spoiler.json`・`pv.check-*.json` を読み、直すべき点をタスクに書く。{{else}}初回です。{{end}}
2. `pv-director` を起動し(名前は `pv-plan{{.Attempt}}` など)、「台本」の段階を行わせる。次を書かせる。
   - `{{.RunDir}}/pv/STORYBOARD.md`: このシナリオだけの仕掛け(1 行目 `仕掛け: …`)、場面と秒数、見た目、音、ネタバレの確認
   - `{{.RunDir}}/pv/art/prompts.json`: 絵コンテに必要な画像
   - `{{.RunDir}}/pv/voice.json`: 声の台詞
   - タスクには、あらすじ `{{.RunDir}}/synopsis.md`、資料 `{{.RunDir}}/scenario/`、入力(人数・時間・舞台)、差し戻しの要点を書く。このフェーズでは画像・声の生成とレンダリングはしないと伝える
3. 3 つのファイルができていて、`STORYBOARD.md` の 1 行目が `仕掛け:` で始まることを確かめる。

次のフェーズ: `pv.assets`
