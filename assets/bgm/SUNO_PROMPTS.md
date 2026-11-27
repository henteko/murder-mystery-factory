# Suno の BGM プロンプト

PV(`../pv-template` の道具箱)で使う BGM。ファクトリーは、シナリオの舞台と雰囲気に合う1曲をこの中から選ぶ。

## 共通の約束

- **インストのみ**(Suno の Instrumental をオン)
- **120 BPM・4/4拍子**: 1拍 = 0.5 秒、1小節 = 2 秒。PV のカットはこの拍に合わせる
- **構成**: 静かな導入 → 盛り上がり → 一番の山場 → 短く終わる。PV は曲の冒頭から使うので、**前半30〜40秒の中に山場が来る** ものを選ぶ
- 生成されたら、冒頭40秒を聞いて、山場が来ているか、途中でボーカルが入っていないかを確かめる。良いものを `bgm-XX-<名前>.mp3` の名前でこのディレクトリに置き、下の「選んだ曲」の表に山場の秒数を書く

Suno の入力欄ごとに書いている。**Style of Music** と **Exclude Styles** はそのまま貼る。**Lyrics** 欄には構成のタグだけを貼る(Instrumental でもタグは曲の構成の指示として効く)。

### Lyrics 欄(全曲共通)

```
[Intro]
[Instrumental: quiet, sparse, suspense]
[Build]
[Instrumental: rising tension, percussion enters]
[Climax]
[Instrumental: full ensemble, big hits]
[Outro]
[Instrumental: sudden stop, single final hit]
[End]
```

### Exclude Styles(全曲共通)

```
vocals, singing, choir lyrics, rap, spoken word, EDM drop, happy pop, lo-fi
```

---

## bgm-01 孤島・洋館のクローズドサークル(シリアス)

オタサーの姫のような、閉じた館で一夜に起きる事件。

```
cinematic mystery trailer, dark orchestral, low string ostinato, pizzicato, ticking clock percussion, music box motif, taiko hits, brass swells, tense and elegant, 120 BPM, D minor, instrumental
```

## bgm-02 学園ミステリー(切なさ)

放課後の学校。青春と喪失。

```
Japanese anime mystery trailer, piano ostinato, string section, soft synth arpeggio, school bell chime motif, bittersweet and tense, gradual build to emotional climax, 120 BPM, A minor, instrumental
```

## bgm-03 コミカルで不穏(サークル・オタク文化)

笑えるのに、どこか怖い。オタサーの姫の空気に一番近い。

```
quirky dark comedy mystery, chiptune lead mixed with harpsichord and pizzicato strings, playful but ominous, sudden stops and stabs, toy piano, bouncy bass, 120 BPM, E minor, instrumental
```

## bgm-04 和風(旅館・村・神社)

因習や言い伝えが絡む事件。

```
Japanese traditional mystery trailer, shamisen, koto, shakuhachi, taiko drums, eerie low drones, wind chimes, tense and haunting, building to powerful taiko climax, 120 BPM, D minor, instrumental
```

## bgm-05 現代サスペンス(都市・企業・SNS)

現代が舞台の、スピード感のある事件。

```
modern thriller trailer, pulsing synth bass, hybrid orchestral, ticking hi-hat, deep braams, risers, glitch textures, cold and urgent, 120 BPM, F minor, instrumental
```

## bgm-06 感動・余韻(真相が切ない話)

事件の裏に悲しい理由がある話。

```
emotional mystery trailer, solo piano opening, warm strings, slow build, cello melody, gentle percussion entering, bittersweet and cinematic, 120 BPM, C minor, instrumental
```

---

## 選んだ曲

`npx hyperframes beats <曲> --json` と `npx hyperframes audio <曲> --json` で測った値。PV の `<audio>` には、`offset`(最初の拍の秒数)を `data-media-start` に、`rate`(120 / BPM。120 BPM に揃える再生速度)を拍に合わせたいときだけ `data-playback-rate` に書く。音量は、声がないとき `data-volume` 1.15 で完成品が約 -16.5 LUFS になった(bgm-01 で測定)。ナレーションの下に敷くなら 0.4 前後。

| ファイル | プロンプト | 長さ | BPM | offset | rate | 音量(LUFS) | 合う舞台・雰囲気 |
|---|---|---|---|---|---|---|---|
| `bgm-01.mp3` | bgm-01 | 124.8 s | 120.0 | 0.075 | 1 | -16.0 | 館・孤島・山荘、シリアス |
| `bgm-02.mp3` | bgm-02 | 168.1 s | 125.0 | 0.135 | 0.96 | -15.0 | 学園、切なさ |
| `bgm-03.mp3` | bgm-03 | 110.8 s | 122.4 | 0.225 | 0.98 | -15.2 | コミカルで不穏、サークル |
| `bgm-04.mp3` | bgm-04 | 198.2 s | 120.0 | 2.505 | 1 | -14.6 | 和風(冒頭 2.5 秒は無音なので offset で飛ばす) |
| `bgm-05.mp3` | bgm-05 | 137.2 s | 120.0 | 0.095 | 1 | -14.6 | 現代サスペンス |
| `bgm-06.mp3` | bgm-06 | 180.0 s | 122.4 | 0.125 | 0.98 | -16.0 | 感動・余韻 |

**耳では確かめていない**: テンポと音量は測ったが、曲調・ボーカルの有無・冒頭 40 秒の盛り上がりは聞いていない。
