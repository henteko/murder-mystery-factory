# murder-mystery-factory 設計

入力(プレイ人数・プレイ時間の目安・舞台設定)から、矛盾のないマーダーミステリーのシナリオ一式・あらすじ・PV を自動で作るファクトリー。

## 1. 基本方針

- **メインループは Ralph loop。** Go の CLI(`mmf`)が `claude -p` を毎回まっさらなコンテキストで呼び直す。状態はすべてファイル(`runs/<run-id>/`)に置く。
- **1 反復 = 1 つの仕事。** マスターは `state.json` を読み、今のフェーズの「次の一手」を 1 つだけ進めて終了する。例外はテストプレイで、1 反復の中で最後まで回し切る。
- **マスターは判断役、Go は門番。** mmcheck や PV の機械的な検査は Go が実行して `feedback/` に書く。マスターが「合格した」と自己申告して先に進むことはできない。
- **サブエージェントはすべて hc で起動する。**
- **レビュー役には成果物だけを渡す。** 書き手の思考過程は見せない。毎回新しいセッションで起動する。

## 2. 入力と最終成果物

入力: `--players N --duration <分> --setting <舞台設定>`

最終成果物(`runs/<run-id>/` の中):

| 成果物 | パス |
|---|---|
| シナリオ(mmcheck の対象) | `scenario/scenario.yaml` |
| キャラ資料 | `scenario/handouts/<char>.md` |
| 探索カード | `scenario/cards/*.md` |
| GM 用解説(真相・進行) | `scenario/gm-guide.md` |
| あらすじ | `synopsis.md` |
| PV | `pv/renders/pv.mp4` |

## 3. 全体構成

```
mmf (Go CLI) ─ Ralph loop
 │  loop:
 │    1. state.json を読む。done / giveup なら終了
 │    2. フェーズの制限時間・試行回数の上限を確認(超えたら giveup)
 │    3. hc run --name mmf-master-<n> claude -p < prompts/master.md
 │         ※ 必ず hc 経由で起動する(§6 の検証結果)
 │    4. マスターが成果物を更新していれば Go が検査 → feedback/ に書く
 │    5. 反復のログを保存し、git commit
 ▼
master (claude -p、1 反復につき 1 つの仕事)
 ├─ state.json・progress.md・feedback/ を読み、次の一手を決める
 ├─ 必要なサブエージェントを hc run --bg で起動し、hc wait --children all で待つ
 ├─ サブエージェントの結果はファイルで受け取る(hc send では受け取れない。§6)
 └─ state.json・progress.md を更新して終了 → 子のターミナルも自動で終わる
```

## 4. フェーズと状態遷移

```
scenario:
  concept → concept.review ─✗→ concept
     ↓✓
  yaml.draft → [Go: mmcheck] ─✗→ yaml.draft      ← 10 分の制限時間の対象はここまで
     ↓✓
  handouts → consistency ─✗→ handouts / yaml.draft
     ↓✓
  review ─✗→ yaml.draft
     ↓✓
  testplay(2 回を並列に、1 反復で回し切る) → judge ─✗→ yaml.draft
     ↓✓(2 回とも合格)
synopsis: draft → spoiler-review + review ─✗→ draft
pv:       plan → assets → build → [Go: PV の検査] → review + spoiler-review ─✗→ plan / build
final:    [Go: 全成果物を再検査] ─✗→ 該当フェーズへ戻す / ✓→ DONE
```

差し戻し(✗)の理由は必ず `feedback/<phase>-<attempt>.json` に書き、次の反復のマスターと書き手はそれを読んで直す。

## 5. 打ち切りと上限

| 対象 | 上限 | 超えたとき |
|---|---|---|
| シナリオの骨子作成〜 Go 側の mmcheck 合格 | 10 分(反復をまたいだ実時間の合計) | giveup で終了 |
| テストプレイ 1 回 | 10 分(固定) | その回は時間切れとして judge が判定する |
| あらすじ・PV の差し戻し | フェーズごとに N 回(初期値は 3 回) | giveup で終了 |
| 1 反復の `claude -p` | 実時間のタイムアウト(Go の `context.WithTimeout`) | 強制終了し、次の反復で再開する |

すべての値は設定ファイルかフラグで変えられるようにする。giveup の後にどうするか(やり直す、時間を延ばす)は、運用しながら決める。

## 6. hc の検証結果(2026-11-26)

| 確かめたこと | 結果 |
|---|---|
| Go が `claude -p` を直接起動した場合 | マスターは呼び出し元の `$HC_TERMINAL_ID` を引き継ぐ。子の親が Go 側のターミナルになってしまう → **使わない** |
| `hc run --name <master> claude -p ...` で起動した場合 | マスターに専用のターミナル ID が付き、子の `parent` はマスターになる |
| hc の外(`$HC_TERMINAL_ID` なし)から起動した場合 | 子に親が付かない → `mmf` 自身も hc の中で動かす前提にする |
| マスターが終わったとき | 子も終わる(exit 129、少し遅れて非同期に)。子を片付ける処理は不要だが、念のため Go 側でも `mmf-*` の残りを確認する |
| マスターの `hc wait --children all` | 子が `done` になると返る。子が `blocked`(trust の確認画面など)でも返るので、異常を検知できる |
| 子から `claude -p` のマスターへの `hc send` | **届かない。** 画面に表示されるだけで、マスターへの入力にはならない → **子の結果はファイルで受け取る** |
| 子の cwd が trust されていない場合 | 子が「trust this folder」の確認画面で止まる → 子の cwd はリポジトリの中(trust 済み)に置く |

### ここから決まる決まり

- サブエージェント(子)は `claude`(対話型)で起動し、最初のタスクは `hc run` の引数で渡す。
- 子は結果を決められたパスのファイルに書いて終わる。マスターは `hc wait --children all` で待ち、その後でファイルを読む。`hc wait` が `blocked` や `error` を返した場合は `hc read` で画面を確認し、`feedback/` に記録する。
- 子は対話型なので、マスターの子同士(GM ↔ プレイヤー)の `hc send` は届く。テストプレイの中継はこれで行う。

## 7. エージェント一覧

| フェーズ | エージェント | 役割 | 渡すもの | 結果の出力先 |
|---|---|---|---|---|
| シナリオ | concept-planner | トリック・動機・人物相関・秘密の骨子 | 入力 | `scenario/concept.md` |
| | concept-reviewer | 面白さ、既存作(特にオタサーの姫)との類似、人数に合っているか | 骨子のみ | `feedback/` |
| | scenario-writer | YAML を書く／直す(`mmcheck guide` を参照) | 骨子、feedback | `scenario/scenario.yaml` |
| | handout-writer | キャラ資料・探索カード・GM 用解説 | YAML | `scenario/handouts/` ほか |
| | consistency-reviewer | YAML と資料の食い違い(`mmcheck explain` を使う) | YAML、資料 | `feedback/` |
| | scenario-reviewer | 推理できるか、手がかりの公平さ、ドラマ性 | 資料一式 | `feedback/` |
| | testplay-gm ×2 | テストプレイの進行。プレイヤーを起動して中継する | 全資料 | `testplay/<n>/log.md` |
| | player ×N ×2 | 自分のキャラとしてプレイする。犯人役は逃げ切りを目指す | 自分の資料だけ | (GM 経由) |
| | testplay-judge | 合否の判定 | 真相、ログのみ | `testplay/<n>/result.json` |
| あらすじ | synopsis-writer | 事前情報だけで書くあらすじ | 公開される資料 | `synopsis.md` |
| | spoiler-reviewer | ネタバレがないか(PV でも使う) | 成果物、真相 | `feedback/` |
| | synopsis-reviewer | 惹きつける力、分かりやすさ | あらすじのみ | `feedback/` |
| PV | pv-director | `pv.json`、BGM 選び、Gemini で画像と音声、ビルド | あらすじ、公開情報 | `pv/` |
| | pv-reviewer | 静止画と音で確認(`pv-template/REVIEW.md` の観点) | 書き出した PV | `feedback/` |

## 8. Go 側の検査

| タイミング | 検査 |
|---|---|
| `yaml.draft` の後 | `mmcheck check --format agent --strict` と `mmcheck stats --format agent --require ...` |
| `pv.build` の後 | `npx hyperframes check`、mp4 があるか、尺、LUFS |
| `final` | 上の検査をすべてやり直し、成果物(§2)がそろっているか確認する |

- 合格条件は `~/Desktop/mm-factory/requirements/hexagon-level-4p.req` を元にする。`size.players` は入力の人数に置き換え、規模の条件は人数に比例させる(`requirements/README.md` の目安)。
- 書式の誤り(mmcheck の終了コード 2)も不合格として `feedback/` に書く。

## 9. テストプレイ

- 2 回を並列に実行し、2 回とも合格で通す。ターミナル名は `tp<n>-gm`、`tp<n>-p<i>` にして衝突させない。
- 進行はシナリオのフェーズ(自己紹介 → 調査 → 議論 → 投票)に沿って GM が仕切る。終了条件は投票完了か 10 分。
- プレイヤー同士の密談も GM が中継し、中継した内容はすべてログに残す。
- 終了後、GM がプレイヤーのセッションをすべて終了させる(マスターが終われば自動でも終わる)。

判定(testplay-judge):

- **解けない**: 投票で犯人を外した、または動機・トリックに届かなかった → 不合格
- **簡単すぎる**: 調査フェーズの前半までに全員が犯人を確信した、議論の時間の半分未満で結論が出た、詰まった箇所が 1 つもない、のどれか → 不合格
- `result.json`: `{solved, culprit_ok, motive_ok, trick_ok, too_easy, too_easy_reason, stuck_points[]}`

### 情報の分離(未検証)

プレイヤーが他人の資料を読めないようにする。

- プレイヤーには `--tools ""` で組み込みツールを渡さず、資料は最初のメッセージに本文として渡す。
- GM への返答は `hc send` で行う必要がある。Bash を許すと `cat` で他人の資料を読めてしまうので、返答の手段は実装のときに検証して決める。候補は「GM が `hc send --wait` の後に `hc read` で返答を読む」方式。
- プレイヤーの cwd には自分の資料以外を置かない。trust 済みのディレクトリに置く必要がある点(§6)と両立させる。

## 10. ディレクトリ構成

```
murder-mystery-factory/
├── cmd/mmf/main.go
├── internal/
│   ├── loop/        # Ralph loop、制限時間、上限
│   ├── gate/        # mmcheck・PV の検査
│   ├── state/       # state.json の読み書き
│   └── hcx/         # hc の呼び出し(マスターの起動、残ったターミナルの掃除)
├── prompts/
│   ├── master.md
│   └── agents/<agent>.md   # §7 の各エージェント
├── docs/DESIGN.md
└── runs/<run-id>/
    ├── input.json
    ├── state.json          # phase, attempt, フェーズごとの経過時間, status
    ├── progress.md         # 作業ログ(人間とマスター向け)
    ├── feedback/
    ├── scenario/
    ├── testplay/<n>/
    ├── synopsis.md
    ├── pv/                 # ~/Desktop/mm-factory/pv-template をコピーして作る
    ├── logs/<iter>/        # claude -p の stream-json、子の画面ログ
    └── DONE
```

## 11. 外部の依存

- mmcheck: `~/dev/murder-mystery-checker/bin/mmcheck`
- PV の型・BGM・合格条件: `~/Desktop/mm-factory/`(`pv-template/`、`bgm/`、`requirements/`)
- HyperFrames(`npx hyperframes`)、Python 3、Gemini(`~/.gemini.env` の `GEMINI_API_KEY`)
- hc(herdr-core)。`mmf` 自身も hc のターミナルの中で動かす
