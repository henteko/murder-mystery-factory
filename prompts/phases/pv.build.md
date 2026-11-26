PV を組み立てて書き出します。

1. 差し戻しで来た場合は、最新の `{{.RunDir}}/feedback/pv.check-*.json` と `pv.review-*` を読み、要点をタスクに書く。
2. `pv-director` を起動し(名前は `pv-build{{.Attempt}}` など)、`{{.RunDir}}/pv/` で次を実行させる。
   - `python3 tools/build.py`
   - `{{.HF}} check --json`(ok で、lint の error が 0 になるまで直す。HTML は直接編集せず、`pv.json` と `assets/` を直す)
   - `{{.HF}} render --output renders/pv.mp4`
   - `{{.MMF}} gate pv --run {{.RunDir}}` で、mmf と同じ検査(尺 30〜75 秒、-17〜-13 LUFS、ピーク -0.5 dBTP 以下)に通ることを確かめる
3. `{{.RunDir}}/pv/renders/pv.mp4` があることを確かめる。

次のフェーズ: `pv.check`(mmf が検査する)
