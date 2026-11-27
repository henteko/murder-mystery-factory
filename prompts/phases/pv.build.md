PV を組み立てて書き出します。

1. 差し戻しで来た場合は、最新の `{{.RunDir}}/feedback/pv.check-*.json` と `pv.review-*` を読み、要点をタスクに書く。
2. `pv-director` を起動し(名前は `pv-build{{.Attempt}}` など)、「組み立てと書き出し」の段階を `{{.RunDir}}/pv/` で行わせる。
   - `STORYBOARD.md` に沿って `index.html` と `compositions/*.html` を書く(時間割は `assets/voice/manifest.json` の声の長さから)
   - `{{.HF}} check --json`(ok で、lint の error が 0 になるまで直す)
   - `{{.HF}} snapshot --at …` で場面ごとの静止画を作って見て、はみ出し・重なり・読めない文字・真っ黒な画面を直す
   - `{{.HF}} render --output renders/pv.mp4`
   - `{{.MMF}} gate pv --run {{.RunDir}}` で、mmf と同じ検査(尺 30〜75 秒、-17〜-13 LUFS、ピーク -0.5 dBTP 以下)に通ることを確かめる
3. `{{.RunDir}}/pv/renders/pv.mp4` があることを確かめる。

次のフェーズ: `pv.check`(mmf が検査する)
