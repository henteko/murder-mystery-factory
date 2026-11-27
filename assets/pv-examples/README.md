# PV の例

過去に作った PV の HyperFrames の作品(HTML)。**HyperFrames の書き方の参考にするだけ。** 構成・場面・見た目・言い回しはまねせず、PV はシナリオごとに一から設計する(`../pv-template/README.md`)。

| フォルダ | シナリオ | 仕掛け |
|---|---|---|
| `testimony-clock/` | オタサーの姫殺人事件〜六角館の殺人編〜 | 時計が事件の時刻へ変わり、巻き戻して、容疑者の時刻付きの証言を赤い糸の時間軸に並べる |

画像・声・BGM・効果音は入っていないので、このフォルダのままでは書き出せない。見るところ:

- `index.html`: 親の作品。子の作品(`data-composition-src`)を時間で並べ、声・効果音・BGM の `<audio>` を置く
- `compositions/*.html`: 子の作品。`<template>` の中に、場面の HTML、CSS、GSAP のタイムライン(`window.__timelines["<id>"]`)。変数(`data-composition-variables`)を親から渡す
- `compositions/captions.html`: 声に合わせた字幕
