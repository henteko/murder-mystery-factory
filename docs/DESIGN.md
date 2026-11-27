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
  yaml.draft → [Go: mmcheck] ─✗→ yaml.draft      ← シナリオの制限時間(既定 20 分)の対象はここまで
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
| シナリオの骨子作成〜 Go 側の mmcheck 合格 | 20 分(当初 10 分。反復をまたいだ実時間の合計) | giveup で終了 |
| テストプレイ 1 回 | 25 分(当初 10 分。下の §9 を参照) | その回は時間切れとして judge が判定する |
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
- 子は結果を決められたパスのファイルに書いて終わる。マスターは `mmf agent --wait` / `mmf wait` で待ち(中で `hc wait` を回す)、その後でファイルを読む。`blocked` や `error` で返った場合は画面の末尾が結果に入る。
- マスターも子も `--no-chrome --strict-mcp-config` で起動し、Chrome と MCP(claude.ai のコネクタを含む)のツールを外す。
- `mmf wait` が片付ける(kill する)のは、仕事を終えた(`done`・`idle`)か、すでに終了したエージェントだけ。`blocked`(許可の確認などで止まっている)・`error` のエージェントは残し、画面の末尾を返す。マスターが画面を見て、`mmf kill` で止めてからやり直す。
  - 以前は `blocked` も kill していた。2 回目の本番の実行(2026-11-26)では、GM が `$(cat …)` で文面を組み立てるコマンドで許可の確認に止まり、そこで GM とプレイヤーが kill されて、テストプレイ 1 回分の進行が失われた。
- GM は `$(...)` やヒアドキュメントで文面を組み立てない(`auto` の権限モードでも許可の確認が出て止まる)。長い文面はファイルに書いて `mmf ask --file` で、探索カードの本文は `mmf ask --attach` で渡す。

### 報告と遷移

- マスターは `logs/<反復>/report.json` に `{"next_phase", "summary"}` を書いて終わる。`state.json` を書くのは mmf だけ。
- mmf は `next_phase` が今のフェーズから選べるものかを確かめる。正しい報告がない反復が 3 回続いたら error で止める。
- レビューのフェーズで前に進むには、`feedback/<phase>-<attempt><接尾辞>.json` がすべて `"verdict": "pass"` でなければならない。そうでなければ mmf が差し戻す。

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
| | testplay-judge ×2 | 合否の判定 | 真相、ログのみ | `testplay/<R>/result-<n>.json` |
| あらすじ | synopsis-writer | 事前情報だけで書くあらすじ | 公開される資料 | `synopsis.md` |
| | spoiler-reviewer | ネタバレがないか(PV でも使う) | 成果物、真相 | `feedback/` |
| | synopsis-reviewer | 惹きつける力、分かりやすさ | あらすじのみ | `feedback/` |
| PV | pv-director | シナリオごとの構成の設計(`STORYBOARD.md`)、BGM 選び、Gemini で画像と音声、HyperFrames の HTML を書いて書き出し | あらすじ、公開情報 | `pv/` |
| | pv-reviewer | 静止画と音で確認。このシナリオならではの構成か、前の PV と同じ仕掛けでないか | 書き出した PV | `feedback/` |

## 8. Go 側の検査

| タイミング | 検査 |
|---|---|
| `scenario.yaml` の後(`scenario.check`) | `mmcheck check --format agent --strict` と `mmcheck stats --format agent --require ...` |
| `pv.build` の後(`pv.check`) | `npx hyperframes check`(ok、lint の error 0)、`renders/pv.mp4` があるか、尺 30〜75 秒、-17〜-13 LUFS、ピーク -0.5 dBTP 以下で音割れなし |
| `scenario.testplay` の後(`scenario.testplay_check`) | 判定の結果ファイルが 2 つあり、どちらも合格か |
| `final` | 上の検査をすべてやり直し、成果物(§2)がそろっているか確認する |

- 合格条件は `assets/requirements/hexagon-level-4p.req` を元にする。`size.players` は入力の人数に置き換え、規模の条件は人数に比例させる(`requirements/README.md` の目安)。
- 書式の誤り(mmcheck の終了コード 2)も不合格として `feedback/` に書く。

## 9. テストプレイ

- 2 回を並列に実行し、2 回とも合格で通す。ターミナル名は `tp<n>-gm`、`tp<n>-p<i>` にして衝突させない。
- 進行はシナリオのフェーズ(自己紹介 → 調査 → 議論 → 投票)に沿って GM が仕切る。終了条件は投票完了か 25 分。
- GM は探索カードを一度にまとめて配らず、探索の回数も減らさない(探索 1 回目 → 議論 → 探索 2 回目 → 議論)。時間が足りないときは議論の往復の回数で調整する。

当初は 1 回 10 分にしていた。最初の本番の実行(2026-11-26)では、GM が 10 分に収めるために探索 2 回分のカード 16 枚を一度に配り、議論も 2 往復に縮めた。その結果、カードを配った直後の最初の発言で手がかりがすべて公開され、8 回中 6 回が「簡単すぎる」で不合格になった。そこで 25 分に延ばし、段階的に配ることを GM に守らせることにした。
- プレイヤー同士の密談も GM が中継し、中継した内容はすべてログに残す。
- 終了後、GM がプレイヤーのセッションをすべて終了させる(マスターが終われば自動でも終わる)。

判定(testplay-judge):

- **解けない**: 投票で犯人を外した、または動機・トリックに届かなかった → 不合格
- **簡単すぎる**: シナリオの作りの欠陥に限る。探索カードが出る前(資料と最初の発言だけ)で犯人以外の全員が犯人を確信した、またはカード 1 枚・証言 1 つだけで犯人か犯行時刻・トリックが確定した → 不合格
- 時間の早さや「詰まった箇所がない」は合否に使わない。`stuck_points` は改善の参考として残す

当初は「調査フェーズの前半までに全員が確信」「議論が予定の半分未満で決着」「詰まった箇所が 1 つもない」も不合格にしていた。しかし最初の本番の実行では、10 回中 9 回が犯人・動機・トリックのすべてに届き、8 回が「簡単すぎる」で落ちた。シナリオを 5 回難しくしても変わらなかった。LLM のプレイヤーは情報を忘れず機械的に突き合わせるので、人間より速く迷わず解く。このため LLM のテストプレイは「解けない」の検出には使えるが、時間や詰まり具合で「簡単すぎる」を測ると、人間には難しすぎるシナリオに向かってしまう。そこで「簡単すぎる」は作りの欠陥だけに絞った。
- `result.json`: `{solved, culprit_ok, motive_ok, trick_ok, too_easy, too_easy_reason, stuck_points[]}`

### 情報の分離(2026-11-26 に検証)

プレイヤーが他人の資料を読めないようにする。

- プレイヤーは `--tools "" --no-chrome --strict-mcp-config --disable-slash-commands` で起動する。`--tools ""` だけでは MCP のツール(Chrome など)が残り、`file://` で他人の資料を読める恐れがあった。これらを付けると、API に渡るツールの一覧が空になることを記録で確かめた。
- 資料は最初のメッセージに本文として渡す。プレイヤーの cwd(`testplay/<R>/tp<n>/players/<char>/`)は空。
- プレイヤーはツールを持たないので、返答は GM が受け取りに行く。`mmf ask` が `hc send --wait` で話しかけ、プレイヤーの会話記録(`~/.claude/projects/<cwd のスラッグ>/*.jsonl`)から最新のターンの返答を読む。会話は `mmf ask` / `mmf note` が `log.md` に時刻付きで自動で残すので、GM が時間切れで終了させられてもログは残る。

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
    ├── pv/                 # assets/pv-template をコピーして作る
    ├── logs/<iter>/        # claude -p の stream-json、子の画面ログ
    └── DONE
```

## 11. 外部の依存

- mmcheck: PATH、`MMF_MMCHECK`、またはこのリポジトリと並べて clone した `murder-mystery-checker/bin/mmcheck`
- PV の道具箱・BGM・合格条件: リポジトリの `assets/`(`pv-template/`、`bgm/`、`requirements/`)。PV の構成は決まっておらず、pv-director がシナリオごとに設計して HTML まで書く。`assets/pv-examples/` は HyperFrames の書き方の参考
- HyperFrames(`npx hyperframes`)、Python 3、Gemini(リポジトリのルートの `.env` の `GEMINI_API_KEY`。エージェントは hc の端末で動き、起動した側の環境変数が届かないため、ファイルで渡す)
- hc(herdr-core)。`mmf` 自身も hc のターミナルの中で動かす
