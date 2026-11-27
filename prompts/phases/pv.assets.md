PV の画像と声を作ります。

1. `pv-director` を起動し(名前は `pv-assets{{.Attempt}}` など)、「画像と声」の段階を `{{.RunDir}}/pv/` で行わせる。
   - `python3 tools/gen_images.py`(`art/prompts.json` の画像を `assets/img/` に。差し戻しで画像を直すときは `--force` か `--only <id>`)
   - `python3 tools/gen_voice.py`(`voice.json` の台詞を `assets/voice/` に)
   - 画像を目で見て、崩れ・文字・血・武器・ネタバレの小道具が写っていないか確かめ、だめなものは `art/prompts.json` を直して作り直す
   - 差し戻しで来た場合は、最新の `{{.RunDir}}/feedback/pv.review-*` の要点もタスクに書く
2. `art/prompts.json` の画像がすべて `assets/img/` にあり、`assets/voice/manifest.json` ができていることを確かめる。

次のフェーズ: `pv.build`
