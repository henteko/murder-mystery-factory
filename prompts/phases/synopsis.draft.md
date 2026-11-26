あらすじを書く、または直します。

1. {{if gt .PrevAttempt 0}}前回のあらすじは差し戻されています。`{{.RunDir}}/feedback/synopsis.review-{{.PrevAttempt}}-spoiler.json` と `-appeal.json` を読み、直すべき点をタスクに書く。{{else}}初回です。{{end}}
2. `synopsis-writer` を起動し、`{{.RunDir}}/synopsis.md` を書かせる。タスクには、使ってよい資料(全員が最初から知っている事前情報: GM 用解説の導入部分と、各キャラ資料の公開される部分)のパスと、差し戻しの要点を書く。
3. `synopsis.md` があることを確かめる。

次のフェーズ: `synopsis.review`
