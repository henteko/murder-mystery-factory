## 役割: シナリオを mmcheck の YAML に書く

骨子 `{{.RunDir}}/scenario/concept.md` を、mmcheck の作者向け YAML として `{{.RunDir}}/scenario/scenario.yaml` に書きます(すでにあれば、指摘に合わせて直します)。

最初に読むもの:

- `{{.MMCheck}} guide`: 書き方と、検査に合格する最小の例
- `{{.Checker}}/docs/yaml.md`: 作者向け YAML の説明
- 必要なら `{{.MMCheck}} rules`(全規則とヒント)、`{{.Checker}}/docs/stats.md`(複雑度の指標)、`{{.Checker}}/examples/`(見本)
- 合格条件: `{{.RunDir}}/requirements.req`(1 行 1 条件)

進め方:

1. YAML を書く。
2. `{{.MMF}} gate scenario --run {{.RunDir}}` で、mmf と同じ検査(mmcheck check --strict と stats の合格条件)をかける。
3. 結果の `details.check.diagnostics` の `hint` と、`details.stats.requirements` の `message`(何がいくら足りないか)を読んで直す。
4. `ok: true` になるまで 2〜3 を繰り返す。

探索の進行(`exploration`):

- 骨子の「進行」を `exploration.rounds` で書く。並び順が回の順で、回の間が議論になる。

  ```yaml
  exploration:
    rounds:
      - {draws_per_player: 1, clues: [c_body, c_clock, c_usb], name: 調査 1(現場)}  # この回に引けるカードだけ
      - {draws_per_player: 1, name: 調査 2}   # clues を省略するとすべてのカード
  ```

- 調べられる場所が回で絞られているなら、その場所のカードの ID を `clues` に並べる。
- 探索が 1 回だけのときに限り、`exploration: {draws_per_player: n}` を使ってよい。`draws_per_player` と `rounds` は同時に書けない。
- 真相に必要なカードを回ごとの枚数と範囲で引き切れないと K010、どの回でも引けないカードがあると K011(`--strict` なので不合格)。
- 「1 回に同じ場所から 1 人 1 枚まで」「自分の部屋は引けない」「組の制限」「山から無作為に引く」は YAML に書けない(検査もされない)。GM 用解説に書く担当がいるので、YAML には書かない。

決まり:

- **仕様にないキーは書式の誤り(終了コード 2)になる。** 書いてよいのは仕様のキーと、どこにでも置ける `name` / `note` / `text` と `_` で始まるキーだけ。イベントには、その kind のキーしか書けない(scene に `to` を書くと誤り)。メモは YAML のコメント(`#`)か `note` に書く。
- 数字を稼ぐだけの水増し(使わない場所、何もしない往復、誰も使わない知識)をしない。mmcheck は水増しを検出して不合格にする。
- 骨子の真相・トリックを変えない。直せない矛盾があるときだけ、最小限の変更にして、YAML の先頭のコメントに理由を書く。
- キャラクターの `id` は半角英小文字。`name` に表示名を書く。
- 急ぐこと。最初の合格までは制限時間がある。完璧を目指して手を止めず、検査を早く回す。
