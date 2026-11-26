PV の台本と画像の指示を書きます。PV の型は `{{.RunDir}}/pv/`(`{{.MMFactory}}/pv-template` のコピー)にあります。

1. {{if gt .PrevAttempt 0}}差し戻されています。最新の `{{.RunDir}}/feedback/pv.review-*-pv.json`・`-spoiler.json`・`pv.check-*.json` を読み、直すべき点をタスクに書く。{{else}}初回です。{{end}}
2. `pv-director` を起動し(名前は `pv-plan{{.Attempt}}` など)、次を書かせる。
   - `{{.RunDir}}/pv/art/prompts.json`: キービジュアル 1 枚、被害者、容疑者の肖像
   - `{{.RunDir}}/pv/pv.json`: あらすじのナレーション、証言、声、文言、BGM
   - タスクには、あらすじ `{{.RunDir}}/synopsis.md`、資料 `{{.RunDir}}/scenario/`、入力(人数・時間・舞台)、差し戻しの要点を書く。このフェーズでは画像・声の生成とレンダリングはしないと伝える
3. 2 つのファイルができていることを確かめる。

次のフェーズ: `pv.assets`
