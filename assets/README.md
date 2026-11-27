# mm-factory: マーダーミステリーのソフトウェアファクトリー(当日の参照用)

| ディレクトリ | 中身 |
|---|---|
| `requirements/` | mmcheck の合格条件ファイル。`hexagon-level-4p.req` はオタサーの姫レベル(4人用)。使い方と人数が違うときの目安は `requirements/README.md` |
| `pv-template/` | PV の道具箱(HyperFrames)。構成は決まっておらず、シナリオごとに絵コンテ・画像・声・HTML を作る。画像は `tools/gen_images.py`(Gemini)、声は `tools/gen_voice.py`(Gemini TTS)。決まりは `pv-template/README.md` |
| `pv-examples/` | 過去に作った PV の HTML。HyperFrames の書き方の参考(構成はまねしない) |
| `bgm/` | Suno の BGM 6曲と、そのプロンプト・測定値(`SUNO_PROMPTS.md`) |

前提: mmcheck(murder-mystery-checker の `bin/mmcheck`)、Node.js(`npx hyperframes`)、Python 3、リポジトリのルートの `.env` の `GEMINI_API_KEY`。
