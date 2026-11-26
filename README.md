# murder-mystery-factory

プレイ人数・プレイ時間の目安・舞台設定から、矛盾のないマーダーミステリーのシナリオ一式・あらすじ・PV を自動で作るファクトリー。CLI は `mmf`。

設計は [docs/DESIGN.md](docs/DESIGN.md)。

## 前提

- `claude`(Claude Code)、`hc`(herdr-core)
- mmcheck: `~/dev/murder-mystery-checker/bin/mmcheck`
- PV の型・BGM・合格条件: `~/Desktop/mm-factory/`
- Node.js(`npx hyperframes`)、Python 3、ffprobe、Gemini の API キー(`~/.gemini.env`)

## 使い方

```sh
go build -o bin/mmf ./cmd/mmf

# hc の端末の中で実行する(子エージェントの親子関係に必要)
hc run --name mmf bin/mmf run --players 4 --duration 180 --setting "吹雪の山荘"

bin/mmf status runs/<run-id>    # 状態と直近の遷移
bin/mmf resume runs/<run-id>    # 止まった(giveup・error・中断)生成を続ける
bin/mmf resume --scenario-budget 30m runs/<run-id>   # 制限時間を延ばして続ける(使った時間は引き継ぐ。0 から測るなら --reset-budget)
bin/mmf resume --more-entries scenario.testplay=4 runs/<run-id>   # 上限に達したフェーズを、今の回数からさらに 4 回まで許す
bin/mmf resume --goto synopsis.draft runs/<run-id>   # 途中のフェーズを合格したことにして、指定のフェーズから続ける(履歴に by: user で残る)
```

### ブラウザで見る・始める

```sh
bin/mmf serve          # http://127.0.0.1:8765/ を開く
```

生成ごとに、フェーズの進み具合(入った回数と上限)、エージェントが mmcheck を使った回数(役割別・サブコマンド別、違反や不足を見つけて直した回数、Go の検査で差し戻した回数)、エージェントが mmcheck で見つけて直したものの時系列(規則・箇所・ヒント・満たさなかった条件と、そのときのエージェントの説明)、やり直しの回数(差し戻した段階と戻した先)、最近の遷移、動いているエージェント、検査とレビューの指摘(must / should と直し方)、テストプレイの判定と会話、成果物の一覧、マスターの作業ログを見られる。「テストプレイ」タブでは、テストプレイの会話を卓の進行として読める(フェーズの帯、GM とキャラクターの発言、密談、PV の肖像。「最初から再生」で 1 通ずつ流れる。犯人と判定は表示を切り替えられる)。「成果物」タブでは、あらすじ・PV(動画と画像)・GM 用解説・キャラ資料・探索カード(全部を並べても読める)・シナリオの YAML と mmcheck の読み(explain)を、読みやすい形で見られる。実行中は 3 秒ごとに更新する。

「新しい生成」から生成を始め、「止める」「再開する」(フェーズの指定、制限時間の変更、上限の追加)もここからできる。生成はそれぞれ hc の端末(`mmf-<id の末尾 4 文字>`)で動くので、`mmf serve` を止めても続く。`mmf serve` 自体は hc の外で動かしてよい。待ち受けはこのパソコンの中(127.0.0.1)だけ。

生成ごとの作業ディレクトリは `runs/<run-id>/`。trust 済みのこのリポジトリの中に置く(外に置くと、サブエージェントが trust の確認画面で止まる)。

| オプション | 既定 | 意味 |
|---|---|---|
| `--scenario-budget` | `10m` | 骨子作成から最初の mmcheck 合格までの制限時間。超えたら giveup |
| `--testplay-limit` | `25m` | テストプレイ 1 回の制限時間 |
| `--master-model` / `--agent-model` / `--player-model` | opus / opus / sonnet | モデル |
| `--permission-mode` | `auto` | マスターとサブエージェントの claude の権限モード |
| `--config` | — | 設定ファイル(JSON)。項目は `runs/<id>/config.json` と同じ |

## 成果物

`runs/<run-id>/` の中:

| パス | 中身 |
|---|---|
| `scenario/scenario.yaml` | シナリオ(mmcheck の対象) |
| `scenario/handouts/*.md` | キャラ資料 |
| `scenario/cards/*.md` | 探索カード |
| `scenario/gm-guide.md` | GM 用解説 |
| `synopsis.md` | あらすじ |
| `pv/renders/pv.mp4` | PV |

経緯は `progress.md`(マスターの作業ログ)、`mmf.log`(ループのログ)、`state.json`(遷移の履歴)、`feedback/`(検査とレビューの結果)、`logs/<反復>/`(マスターのプロンプトと出力、サブエージェントに渡したタスク)、`testplay/`(テストプレイの会話と判定)。反復ごとの状態は `runs/<id>/.history`(作業ツリーの外に置いた git)に commit される。

```sh
git --git-dir=runs/<id>/.history --work-tree=runs/<id> log --oneline
```

## 構成

| パス | 中身 |
|---|---|
| `internal/web/` | `mmf serve` のダッシュボード(画面はバイナリに埋め込み) |
| `cmd/mmf/` | CLI。`run` `resume` `status` `serve` と、マスター・エージェント用の `agent` `wait` `player` `ask` `note` `gate` |
| `internal/loop/` | Ralph loop。マスターの起動、報告の確認、ゲート、制限時間と上限 |
| `internal/gate/` | Go 側の検査(mmcheck、テストプレイ、レビュー、PV、最終) |
| `internal/agent/` | hc でのサブエージェント・プレイヤーの起動と、テストプレイの中継 |
| `internal/state/` | フェーズと遷移、`state.json` |
| `internal/hcx/` | hc の呼び出し |
| `prompts/` | マスター(`master.md`、`phases/`)とエージェント(`agents/`)のプロンプト。バイナリに埋め込まれる |

## 開発

```sh
go test ./...
```
