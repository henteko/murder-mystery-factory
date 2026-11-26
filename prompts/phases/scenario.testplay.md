テストプレイを **{{.Plays}} 回、並列に** 行い、判定まで済ませます。今回はラウンド {{.Round}} です。

1. GM を {{.Plays}} 人起動する(`--wait` は付けない)。名前は `tp1-gm`、`tp2-gm`。タスクには次を書く。
   - ラウンド番号 {{.Round}} と、何回目のプレイか(1 または 2)
   - 資料のディレクトリ `{{.RunDir}}/scenario/`
   - 制限時間 {{.TestplayMinutes}} 分(開始時刻を `date` で書き添える)
   - ログは `{{.MMF}} ask` / `{{.MMF}} note` が `{{.RunDir}}/testplay/{{.Round}}/tp<n>/log.md` に自動で残すこと
   - GM の報告の出力先 `{{.RunDir}}/testplay/{{.Round}}/tp<n>/gm-report.md`
2. `{{.MMF}} wait --run {{.RunDir}} --max {{.TestplayMinutes}}m30s tp1-gm tp2-gm` で待つ。時間を過ぎた GM は mmf が終了させる(プレイヤーも一緒に終わる)。
3. 判定役を {{.Plays}} 人並列に起動する(`judge1`、`judge2`、役割は `testplay-judge`)。タスクには次だけを書く。
   - 真相のパス `{{.RunDir}}/scenario/gm-guide.md` と `{{.RunDir}}/scenario/scenario.yaml`
   - ログ `{{.RunDir}}/testplay/{{.Round}}/tp<n>/log.md` と、あれば `gm-report.md`
   - 結果の出力先 `{{.RunDir}}/testplay/{{.Round}}/result-<n>.json`
   - GM が時間切れで終わった場合はそのこと
4. `{{.MMF}} wait --run {{.RunDir}} --max 15m judge1 judge2` で待ち、結果ファイルが 2 つあることを確かめる。

次のフェーズ: `scenario.testplay_check`(mmf が 2 回とも合格かを検査する)
