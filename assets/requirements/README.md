# 合格条件ファイル

`mmcheck stats --require '<条件>'` に渡す条件を、1行に1件ずつ書いたもの。コメントは書けない(すべての行を条件として渡す)。

```sh
args=(); while read -r l; do args+=(--require "$l"); done < hexagon-level-4p.req
mmcheck stats --format agent "${args[@]}" scenario.yaml
# 終了コード 0 = すべて満たす / 1 = 満たさない条件あり(requirements[].message に不足) / 2 = 入力・条件式の誤り
```

条件式の文法と指標の意味は、mmcheck リポジトリの `docs/stats.md`。

## hexagon-level-4p.req: オタサーの姫レベル(4人用)

`examples/hexagon-house`(オタサーの姫殺人事件〜六角館の殺人編〜)の実測値を基準にした条件。

| 条件 | オタサーの姫 | 意図 |
|---|---|---|
| `check.errors==0` / `check.warnings==0` | 4 / 2 | 矛盾がない(原作より厳しく) |
| `padding.total==0` | 3 | 数字を稼ぐだけの水増しがない(原作より厳しく) |
| `complexity.version==1` | 1 | 複雑度の式の版を固定する |
| `size.players==4` | 4 | **入力のプレイ人数に置き換える** |
| `size.events` 70〜110 | 90 | 規模(上限も置く) |
| `size.locations` 8〜14 | 11 | 規模 |
| `timeline.encounters>=8` | 11 | 人物が居合わせる場面の多さ |
| `size.claims>=15` | 19 | 時刻付きの証言を突き合わせる推理 |
| `knowledge.secrets>=2` | 2 | 隠したい秘密を持つ人物 |
| `size.goals>=8` | 9 | 1人あたり2つ以上の目的 |
| `count(branching.goal_conflicts)>=4` | 5 | プレイヤー同士の対立 |
| `size.endings>=3` | 3 | 複数の結末 |
| `branching.entropy_bits>=1.2` | 1.40 | 結末が1つに偏らない |
| `axis.branching>=60` | 67.3 | 分岐の総合 |
| `score>=45` | 49.8 | 複雑度の下限 |
| `knowledge.min_solution_sources>=2` | 1 | 真相の知識を1経路の見落としで失わない(原作の弱点を塞ぐ) |
| `exploration.clue_only>=1` | 2 | 探索カードを引かないと真相に届かない(探索に意味を持たせる) |

## 人数が4人でないとき

`size.players` は入力の人数にする。規模の条件(イベント数・ゴール数・対立・遭遇)は人数に比例させるのが目安(例: 3人ならイベント 55〜85、ゴール 6 以上、対立 3 以上、遭遇 6 以上)。

## まだ条件にできていないこと

- **プレイ時間と期間・密度**: 指標にプレイ時間はない。オタサーの姫は約15時間の話で、1人1時間あたりのイベントは 1.57。短い期間に出来事を詰め込みすぎないよう、`timeline.events_per_player_hour<=4` のような上限を足すのが目安。
- **推理として解けるか・面白いか**: mmcheck は測れない。テストプレイエージェントとレビューエージェントで確かめる。
