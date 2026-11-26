# PV の型「証言の時計」(ナレーションつき)

マーダーミステリーのシナリオから、約45秒の PV(1920×1080、30fps、MP4)を作る型。見本は `renders/pv-hexagon-house.mp4`(オタサーの姫殺人事件〜六角館の殺人編〜、47秒)。

**流れ**(場面の切り替えに稲光)

1. **あらすじ**: 館の夜景にナレーター(字幕つき)。「六角形の館」で館を六角形の線で囲み、「五人だけ」で全員の顔が並ぶ
2. **事件**: 時計 01:29。ナレーションが「死んだ」と言う瞬間に 01:30 に変わり赤く光る。被害者の肖像
3. **巻き戻し**: 時計が 01:30 から 1件目の証言の時刻まで逆回転し、そのまま1枚目のカードの時刻になる
4. **証言**: 赤い糸の時間軸に沿ってカードが1枚ずつ。**容疑者が自分の声で** 証言し、言い終わると「秘密 ████」の黒塗りが押される
5. **集束**: 引いて糸の全体。各証言から赤い弧が事件の時刻に集まる
6. **嘘** →(稲光)**タイトル**(ナレーターが読む)→ **エンドカード**「犯人は、この中にいる。」と容疑者の顔・人数・時間・舞台

筋立ての3案は `STORYLINES.md`、見た目と時間の仕様は `SPEC.md`、確認の記録は `REVIEW.md`。

## 当日のファクトリーの手順

```sh
cd pv-template                        # シナリオごとにこのディレクトリをコピーして使う
# 1. art/prompts.json を書く(キービジュアル1枚 + 被害者 + 容疑者の肖像)
python3 tools/gen_images.py --force   # Gemini(Nano Banana 2)で assets/img/<id>.png
# 2. pv.json を書く(あらすじ・台詞・証言・声・文言・BGM)
python3 tools/gen_voice.py            # Gemini TTS(gemini-3.8-flash-tts)で assets/voice/<id>.wav と manifest.json
python3 tools/build.py                # 声の長さから時間割を決め、index.html と compositions/*.html を作る
# 3. 検査して、レンダリング
npx hyperframes check --json          # ok: true、lint の errors 0
npx hyperframes snapshot --review     # 静止画をレビューエージェントに見せる
npx hyperframes render --output renders/pv.mp4
npx hyperframes audio renders/pv.mp4 --json   # -16〜-14 LUFS、ピーク -1 dBTP 以下
```

**HTML は直接編集しない。** 変えるのは `art/prompts.json`、`pv.json`、`assets/` だけ。`gen_voice.py` は本文と声が変わった台詞だけ作り直す。

## pv.json

| キー | 中身 |
|---|---|
| `key_visual` | 背景の画像(16:9) |
| `voices.narrator` | ナレーターの声(Gemini TTS の声の名前。見本は `Charon`: 低い男性の声) |
| `voices.speed` | 全部の声を何倍速にするか(音の高さは変えない)。見本は **1.15**。変えても TTS は呼び直さず、`assets/voice/base/` の元の声から作り直す |
| `narration.opening` | **あらすじ**。1文ずつの配列(見本は3文)。最後の文で全員の顔が並び、2文目で館を六角形で囲む |
| `narration.hook` | 事件の一文。`hook.flip_word` の語を読む瞬間に時計が変わる(見本は「死」) |
| `narration.rewind` / `payoff` / `lie` / `title` / `end` | 巻き戻し・集束・嘘・タイトル・エンドカードで読む文。`lie` と `title` と `end` は画面の大きな文字と同じ内容にする(字幕は出さない) |
| `hook` | 日付の行、直前の時刻、事件の時刻、被害者の肖像・名前、`flip_word` |
| `testimonies` | 証言 1〜6 件。時刻・名前・証言・肖像・**声**(`voice`)。**時刻順** に並べる |
| `mark_time` / `mark_label` | 時間軸の終点(事件の時刻と、その説明) |
| `secret_label` | 黒塗りの札の文字(見本は「秘密」) |
| `lie` | 「この中の誰かが、/ 嘘 / をついている」。`word` だけ赤く、ナレーションがその語を読む瞬間に落ちる |
| `title` / `subtitle` | タイトル。副題はナレーションが副題を読む瞬間に出る |
| `tagline`, `players`, `playtime`, `setting` | エンドカード |
| `hexagon`(省略可) | 館を囲む六角形の中心と大きさ `{"cx", "cy", "r"}`。キービジュアルの建物の位置に合わせる(見本は省略 = 810, 450, 400) |
| `bgm` | `{src, offset, rate, volume}`。値は `../bgm/SUNO_PROMPTS.md` の表。ナレーションの下に敷くので **volume 0.4** |

### 声(Gemini TTS)

- **本文だけを渡す。** 「低く読んで」のような指示を本文に書くと、指示まで読み上げる(試して確かめた)。読み方は声の種類と句読点で調整する: 「……」で間、「、」で区切り
- 見本の声: ナレーター `Charon`、カイチョウ `Orus`、シメジ `Puck`、クロセ `Enceladus`、ウシロカワダ `Fenrir`
- 各台詞は前後の無音を切り、-16 LUFS にそろえ(`assets/voice/base/`)、`voices.speed` 倍に速める(`assets/voice/`)
- 見本の声は耳で聞いて読み間違いがないことを確かめた。固有名詞や難読語はひらがなで書くと確実

### 文言の決まり

- **ネタバレ禁止**: 犯人、秘密の中身、凶器、犯行時刻の手がかりは、画面にも声にも出さない。誰の証言が嘘かも示さない(mmcheck のシナリオの `solution_facts`・`conceals` の知識、真相のイベントに関わる証言は使わない)
- **あらすじ** は事前情報(全員が最初から知っていること)だけで書く。1文 20字程度、3文
- **証言** は各容疑者のハンドアウトの時刻付きの証言(`claims`)から、公の場で言える1行。**20字以内**

## art/prompts.json

- `style` は全画像に共通(絵柄、光、色。文字・血・武器を描かない指示を含む)
- 肖像は `"ref": "<被害者の id>"` で絵柄を揃える。参考画像を先に作る
- キービジュアルは上の 1/3 に空を残し、建物を画面の中央やや左に置く(六角形の線とタイトルのため)
- 凶器・秘密につながる小道具は描かせない
