# mm-factory: マーダーミステリーのソフトウェアファクトリー(当日の参照用)

| ディレクトリ | 中身 |
|---|---|
| `requirements/` | mmcheck の合格条件ファイル。`hexagon-level-4p.req` はオタサーの姫レベル(4人用)。使い方と人数が違うときの目安は `requirements/README.md` |
| `pv-template/` | PV の型「証言の時計」(HyperFrames、ナレーションつき約45秒)。`pv.json` を書いて `tools/gen_voice.py`(Gemini TTS)→ `tools/build.py` → `npx hyperframes render`。イラストは `tools/gen_images.py`(Gemini)。見本は `pv-template/renders/pv-hexagon-house.mp4` |
| `bgm/` | Suno の BGM 6曲と、そのプロンプト・測定値(`SUNO_PROMPTS.md`) |

前提: mmcheck(murder-mystery-checker の `bin/mmcheck`)、Node.js(`npx hyperframes`)、Python 3、リポジトリのルートの `.env` の `GEMINI_API_KEY`。
