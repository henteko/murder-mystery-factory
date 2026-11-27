# murder-mystery-factory

プレイ人数・プレイ時間の目安・舞台設定から、矛盾のないマーダーミステリーのシナリオ一式・あらすじ・PV を自動で作るファクトリー。CLI は `mmf`。

- メインループは Ralph loop。Go の CLI が `claude -p`(マスター)を毎回まっさらな状態で呼び直し、マスターは [hc](#前提) で起動したサブエージェントに仕事を渡す
- シナリオの矛盾と複雑度は [mmcheck](https://github.com/henteko/murder-mystery-checker) で検査する。合否は LLM ではなく Go が決める
- テストプレイは、GM 役のエージェントがプレイヤー役のエージェントを人数分動かして行う
- PV は、シナリオごとにエージェントが構成から設計して HyperFrames で組み立てる。画像と声は Gemini で作る

設計は [docs/DESIGN.md](docs/DESIGN.md)。

## 前提

| もの | 用途 | 入手 |
|---|---|---|
| Go 1.25 以上 | `mmf` のビルド | https://go.dev/dl/ |
| [Claude Code](https://docs.claude.com/en/docs/claude-code)(`claude`) | マスターとサブエージェント。ログイン済みで、権限モード `auto` が使えること | `claude` を一度起動してログインする |
| hc(herdr-core) | サブエージェントを端末で動かし、親子関係を保つ | 各自で用意 |
| [mmcheck](https://github.com/henteko/murder-mystery-checker) | シナリオの矛盾と複雑度の検査 | clone して `make go`。`bin/mmcheck` を PATH に通すか、`MMF_MMCHECK` で場所を指定する(このリポジトリと同じフォルダに並べて clone すれば自動で見つかる) |
| Node.js | HyperFrames(`npx hyperframes`)で PV を組み立てる | https://nodejs.org/ |
| Python 3 | PV の画像・声・組み立ての補助スクリプト | — |
| ffmpeg(`ffprobe`) | PV の尺の検査 | — |
| npm(Node.js に付属) | PV の効果音を HyperFrames のパッケージから取り出す(初回だけネットが必要) | — |
| Gemini の API キー | PV の画像と声 | https://aistudio.google.com/ で発行し、`.env` に書く(下記) |

Claude と Gemini の API の利用料がかかる。1 回の生成で、エージェントを数十回起動する。

## はじめに

```sh
git clone https://github.com/henteko/murder-mystery-factory.git
cd murder-mystery-factory
go build -o bin/mmf ./cmd/mmf

cp .env.example .env     # GEMINI_API_KEY=... を書く(.env は git に入らない)
bin/mmf doctor           # 必要なものがそろっているか確かめる
```

`claude` でこのリポジトリのフォルダを一度開き、フォルダを trust しておく。サブエージェントは `runs/` の下で起動するので、trust されていないと確認画面で止まる。

### Gemini の API キー(`.env`)

キーはプロジェクトのルートの `.env` に書く。

```sh
GEMINI_API_KEY=...
```

PV の画像と声を作るスクリプト(`assets/pv-template/tools/gen_images.py`、`gen_voice.py`)が、自分のいる場所から上のフォルダへ `.env` を探して読む。生成の作業ディレクトリ(`runs/<id>/pv/`)はリポジトリの中にあるので、ルートの `.env` が見つかる。環境変数ではなくファイルにしているのは、エージェントが hc の端末で動き、`mmf` を起動したシェルの環境変数が届かないため。`mmf run` は、`.env` にキーがなければ生成を始めない。

## 使い方

```sh
# hc の端末の中で実行する(子エージェントの親子関係に必要)
hc run --name mmf bin/mmf run --players 4 --duration 120 --setting "吹雪で閉ざされた山奥のペンション"

bin/mmf status runs/<run-id>    # 状態と直近の遷移
bin/mmf resume runs/<run-id>    # 止まった(giveup・error・中断)生成を続ける
bin/mmf resume --scenario-budget 30m runs/<run-id>   # 制限時間を延ばして続ける(使った時間は引き継ぐ。0 から測るなら --reset-budget)
bin/mmf resume --more-entries scenario.testplay=4 runs/<run-id>   # 上限に達したフェーズを、今の回数からさらに 4 回まで許す
bin/mmf resume --goto synopsis.draft runs/<run-id>   # 途中のフェーズを合格したことにして、指定のフェーズから続ける(履歴に by: user で残る)
```

| オプション | 既定 | 意味 |
|---|---|---|
| `--scenario-budget` | `20m` | 骨子作成から最初の mmcheck 合格までの制限時間。超えたら giveup |
| `--testplay-limit` | `25m` | テストプレイ 1 回の制限時間 |
| `--master-model` / `--agent-model` / `--player-model` | opus / opus / sonnet | モデル |
| `--permission-mode` | `auto` | マスターとサブエージェントの claude の権限モード |
| `--config` | — | 設定ファイル(JSON)。項目は `runs/<id>/config.json` と同じ |

| 環境変数 | 意味 |
|---|---|
| `MMF_MMCHECK` | mmcheck の場所(PATH や並べた clone で見つからないとき) |
| `MMF_ASSETS` | `assets/` の場所(リポジトリのルート以外で実行するとき) |

### ブラウザで見る・始める

```sh
bin/mmf serve          # http://127.0.0.1:8765/ を開く
```

- **進み具合**: フェーズ(入った回数と上限)、最近の遷移、動いているエージェント、検査とレビューの指摘(must / should と直し方)、エージェントが mmcheck を使った回数と、見つけて直したものの時系列、やり直しの回数
- **テストプレイ**: テストプレイの会話を卓の進行として読める(フェーズの帯、GM とキャラクターの発言、密談、PV の肖像)。「最初から再生」で 1 通ずつ流れる。犯人と判定は表示を切り替えられる
- **成果物**: あらすじ、PV(動画と画像)、GM 用解説、キャラ資料、探索カード、シナリオの YAML と mmcheck の読み(explain)

「新しい生成」から生成を始め、「止める」「再開する」もここからできる。生成はそれぞれ hc の端末(`mmf-<id の末尾 4 文字>`)で動くので、`mmf serve` を止めても続く。`mmf serve` 自体は hc の外で動かしてよい。待ち受けはこのパソコンの中(127.0.0.1)だけ。

## 成果物

`runs/<run-id>/` の中:

| パス | 中身 |
|---|---|
| `scenario/scenario.yaml` | シナリオ(mmcheck の対象) |
| `scenario/handouts/*.md` | キャラ資料 |
| `scenario/cards/*.md` | 探索カード |
| `scenario/gm-guide.md` | GM 用解説 |
| `synopsis.md` | あらすじ |
| `pv/renders/pv.mp4` | PV(設計は `pv/STORYBOARD.md`) |

経緯は `progress.md`(マスターの作業ログ)、`mmf.log`(ループのログ)、`state.json`(遷移の履歴)、`feedback/`(検査とレビューの結果)、`logs/<反復>/`(マスターのプロンプトと出力、サブエージェントに渡したタスク)、`testplay/`(テストプレイの会話と判定)。反復ごとの状態は `runs/<id>/.history`(作業ツリーの外に置いた git)に commit される。

```sh
git --git-dir=runs/<id>/.history --work-tree=runs/<id> log --oneline
```

## 構成

| パス | 中身 |
|---|---|
| `cmd/mmf/` | CLI。`run` `resume` `status` `serve` `doctor` と、マスター・エージェント用の `agent` `wait` `kill` `player` `ask` `note` `gate` |
| `internal/loop/` | Ralph loop。マスターの起動、報告の確認、ゲート、制限時間と上限 |
| `internal/gate/` | Go 側の検査(mmcheck、テストプレイ、レビュー、PV、最終) |
| `internal/agent/` | hc でのサブエージェント・プレイヤーの起動と、テストプレイの中継 |
| `internal/state/` | フェーズと遷移、`state.json` |
| `internal/hcx/` | hc の呼び出し |
| `internal/web/` | `mmf serve` のダッシュボード(画面はバイナリに埋め込み) |
| `prompts/` | マスター(`master.md`、`phases/`)とエージェント(`agents/`)のプロンプト。バイナリに埋め込まれる |
| `assets/pv-template/` | PV の道具箱(画像と声を作るスクリプト、決まり)。生成ごとに `runs/<id>/pv/` にコピーし、構成と HTML はシナリオごとに作る |
| `assets/pv-examples/` | 過去に作った PV の HTML(HyperFrames の書き方の参考) |
| `assets/bgm/` | PV の BGM 6 曲(Suno で作成。利用条件は `LICENSE.md`)と、そのプロンプト・測定値(`SUNO_PROMPTS.md`) |
| `assets/requirements/` | mmcheck の合格条件(4 人用の基準。人数に合わせて `mmf` が調整する) |

## 開発

```sh
go test ./...
```

## ライセンス

コード、プロンプト、PV の道具箱と例(HTML・スクリプト・文書)は [Apache License 2.0](LICENSE)。

同梱している BGM(`assets/bgm/*.mp3`)は Apache License 2.0 の対象外で、[assets/bgm/LICENSE.md](assets/bgm/LICENSE.md) の条件に従う([Suno](https://suno.com/) の有料プランで作成)。

PV の効果音は同梱していない。[Pixabay](https://pixabay.com/sound-effects/) の素材([Pixabay Content License](https://pixabay.com/service/license-summary/))で、素材を単体で再配布することが禁じられているため。`mmf` が生成のときに、npm から HyperFrames のパッケージ(`hyperframes@0.9.92`)を取得し、そこに同梱されている同じ効果音を取り出して `.cache/sfx/` に置く(`mmf doctor` でも用意できる)。
