シナリオを mmcheck の YAML(`{{.RunDir}}/scenario/scenario.yaml`)として書く、または直します。

1. 直す理由を集める。`{{.RunDir}}/feedback/` の中で、まだ反映していない最新のもの(`scenario.check-*`、`scenario.consistency-*`、`scenario.review-*`、`scenario.testplay_check-*`、`testplay/*/result-*.json`)を確かめる。どれを読むべきかは `state.json` の履歴(どこから戻ってきたか)と `progress.md` で判断する。
2. `scenario-writer` を起動する。タスクには次を書く。
   - 骨子のパス `{{.RunDir}}/scenario/concept.md`
   - 直すべき点の要点と、根拠になる feedback のパス(初回なら「新しく書く」)
   - すでに YAML がある場合は、全部を書き直すのではなく直すこと
3. `scenario.yaml` があることを確かめる。合否は次のフェーズで mmf が検査する。

次のフェーズ: `scenario.check`(mmf が mmcheck で検査する)

{{if not .ScenarioPassed}}**時間の制限**: 最初の mmcheck 合格まで、合計約 {{.ScenarioBudgetMinutes}} 分の制限時間があります(使った時間は `state.json` の `scenario_budget_used` 秒)。scenario-writer には、`{{.MMF}} gate scenario --run {{.RunDir}}` で自分で検査しながら、合格を最優先に急ぐよう伝えてください。{{end}}
