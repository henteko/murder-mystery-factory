# PV の道具箱

マーダーミステリーのシナリオから PV(1920×1080、30fps、MP4、30〜75 秒)を作るための道具と決まり。生成ごとに `runs/<id>/pv/` にコピーされる。

**構成は決まっていない。** 何を仕掛けにし、どんな場面をどの順に見せ、画面に何を描くかは、そのシナリオを読んでその場で決める。道具箱にあるのは、画像と声を作るスクリプト、BGM と効果音、検査の決まりだけ。

## 作るもの

| ファイル | 中身 | 書く段階 |
|---|---|---|
| `STORYBOARD.md` | この PV の設計(下の「絵コンテ」) | 台本 |
| `art/prompts.json` | 画像の指示(Gemini) | 台本 |
| `voice.json` | 声の台詞(Gemini TTS) | 台本 |
| `assets/img/*.png` | `python3 tools/gen_images.py` で作る | 画像と声 |
| `assets/voice/*.wav`、`manifest.json` | `python3 tools/gen_voice.py` で作る | 画像と声 |
| `index.html`、`compositions/*.html` | HyperFrames の作品。自分で書く | 組み立て |
| `renders/pv.mp4` | 書き出し | 組み立て |

## 絵コンテ(`STORYBOARD.md`)

最初の行は `仕掛け: <この PV だけの見せ方を 1 行で>`。次の項目を書く。

- **仕掛け**: このシナリオの何を見せれば遊びたくなるか。シナリオ自身の世界の物・道具・言葉から取る(舞台の象徴、事件の起き方、謎の形、人間関係、探索の進み方など)。どのシナリオにも当てはまる見せ方は避ける
- **場面**: 順番、それぞれのおおよその秒数、画面に出るもの、動き、声と字幕、効果音。場面の数も長さも自由
- **見た目**: 色(3〜4 色)、書体(Google Fonts の名前)、画面の質感。シナリオの舞台に合わせる
- **音**: BGM の曲と、その曲を選んだ理由。効果音を鳴らす瞬間
- **ネタバレの確認**: 見せる情報がすべて事前情報(ハンドアウトで全員が最初から知っていること)か公の証言であること

## 道具

### 画像: `art/prompts.json` → `python3 tools/gen_images.py [--force] [--only id,id]`

```json
{
  "model": "gemini-3.1-flash-image",
  "style": "全画像に共通の絵柄・光・色。No text, no letters, no watermark. No blood, no gore, no weapons. を必ず含める",
  "images": [
    {"id": "scene_a", "aspect": "16:9", "prompt": "…"},
    {"id": "person_a", "aspect": "1:1", "prompt": "…"},
    {"id": "person_b", "ref": "person_a", "aspect": "1:1", "prompt": "in exactly the same art style, lighting and background as the reference image: …"}
  ]
}
```

- 何を何枚描くかは絵コンテで決める(背景、場所、小道具、人物、模様など)。`aspect` は `16:9`・`9:16`・`1:1`・`4:3`・`3:4` など
- `"ref"` を付けると、その画像を参考にして絵柄をそろえる(人物の肖像は 1 人目を参考にする)
- 文字・血・武器・凶器や秘密につながる小道具は描かせない。文字は HTML で載せる
- 画像は作ったら必ず Read で見て、崩れ・不要な文字・ネタバレがないか確かめる

### 声: `voice.json` → `python3 tools/gen_voice.py [--force]`

```json
{"speed": 1.15, "lines": [{"id": "n1", "voice": "Charon", "text": "…"}, {"id": "c-aoi", "voice": "Kore", "text": "…"}]}
```

- 台詞の数、ナレーターの有無、キャラクターが話すかどうかは絵コンテで決める
- **本文だけを渡す。** 「低く読んで」のような指示を本文に書くと、指示まで読み上げる。読み方は声の種類と句読点で調整する(「……」で間、「、」で区切り)。固有名詞や難読語はひらがなで書く
- 声の名前は Gemini TTS のもの。低い男性 `Charon`・`Orus`・`Fenrir`、明るい男性 `Puck`、落ち着いた男性 `Enceladus`、女性 `Kore`・`Aoede`・`Leda`・`Zephyr`・`Despina` など
- 各台詞は前後の無音を切り、-16 LUFS にそろえ、`speed` 倍に速める(音の高さは保つ)。1 文 2〜4.5 秒が目安
- **長さは `assets/voice/manifest.json` の `duration`(秒)。** 時間割は声の長さから決める(声が時計)。声が重ならないように置く

### BGM: `assets/bgm/bgm-0N.mp3`(6 曲)

曲の雰囲気・BPM・`offset`(最初の拍の秒数)・`rate`(120 / BPM)は `<assets>/bgm/SUNO_PROMPTS.md` の表にある。ナレーションの下に敷くなら `data-volume` 0.4 前後。声がないなら 0.8〜1.15。

```html
<audio id="bgm" class="clip" src="assets/bgm/bgm-03.mp3" data-start="0" data-duration="<全体の秒数>"
  data-media-start="<offset>" data-track-index="20" data-volume="0.4" data-fade-in="0.3" data-fade-out="2"></audio>
```

### 効果音: `assets/sfx/*.mp3`

一覧と長さ・使いどころは `assets/sfx/manifest.json`(impact-bass・whoosh・riser・glitch・pop・click・chime など)。山場に合わせて数個だけ鳴らす。鳴らしすぎない。

## HyperFrames で組み立てる

- 書き方の決まり(`data-composition-id`、`data-start`・`data-duration`・`data-track-index`、`class="clip"`、`window.__timelines`、子の作品 `data-composition-src`、変数)は、使えるなら `/hyperframes` と `/hyperframes-core` のスキル、なければ `npx hyperframes docs <topic>`。この道具箱の `CLAUDE.md` も読む
- 動いている例が `<assets>/pv-examples/` にある。**書き方の参考にするだけで、構成・見た目はまねしない**
- `npx hyperframes check --json` が ok で lint の error 0 になるまで直す
- `npx hyperframes snapshot --at 1,4,8,…` で静止画を作り、Read で見る。文字のはみ出し・重なり・読めない文字・真っ黒な画面がないか
- `npx hyperframes render --output renders/pv.mp4`
- `npx hyperframes audio renders/pv.mp4 --json` で音を測る

## 検査の決まり(mmf が確かめる)

- `npx hyperframes check` が ok、lint の error 0
- 尺 30〜75 秒(45 秒前後がよい)
- 音量 -17〜-13 LUFS、ピーク -0.5 dBTP 以下、音割れなし。声を -16 LUFS にそろえ、BGM と効果音を声より下に置けば、ほぼ入る

## 文言と画面の決まり

- **ネタバレ禁止**: 犯人、秘密の中身、凶器、犯行時刻の手がかりは、画面にも声にも出さない。誰が嘘をついているかも示さない(シナリオの `solution_facts`・`conceals` の知識と、真相のイベントに関わる証言は使わない)
- 終わりの方でタイトルを見せ、最後に人数・プレイ時間・舞台を見せる
- 文字は 1 画面に 1〜2 行。読ませる文字は、読み終わるまで止める
- 字幕を付けるなら、声と同じ文を、声と同じ時間だけ
- 避けるもの: 暗い無地の背景に小さな要素が浮かぶだけの画面 / 意味のない光・粒子・グロー / 全部が下からフェードで入る / カードの横並び / 読ませている文字が動き続ける / ロゴの隅置き
