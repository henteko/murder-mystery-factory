PV の画像と声を作ります。

1. `pv-director` を起動し(名前は `pv-assets{{.Attempt}}` など)、`{{.RunDir}}/pv/` で次を実行させる。
   - `python3 tools/gen_images.py --force`(Gemini で `assets/img/` に画像)
   - `python3 tools/gen_voice.py`(Gemini TTS で `assets/voice/` に声)
   - 画像を目で見て、文字・血・武器・ネタバレの小道具が写っていないか確かめ、だめなものは `art/prompts.json` を直して作り直す
   - 差し戻しで来た場合は、最新の `{{.RunDir}}/feedback/pv.review-*` の要点もタスクに書く
2. `assets/img/` と `assets/voice/manifest.json` ができていることを確かめる。

次のフェーズ: `pv.build`
