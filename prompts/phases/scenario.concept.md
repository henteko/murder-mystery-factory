シナリオの **骨子** を作ります(YAML はまだ書きません)。

1. {{if gt .PrevAttempt 0}}前回の骨子は差し戻されています。`{{.RunDir}}/feedback/scenario.concept_review-{{.PrevAttempt}}.json` を読み、直すべき点をタスクに書く。{{else}}初回です。{{end}}
2. `concept-planner` を起動し、`{{.RunDir}}/scenario/concept.md` に骨子を書かせる。タスクには入力(人数・時間・舞台)と、差し戻しの指摘があればその要点とパスを書く。
3. `concept.md` ができていることを確かめる。

次のフェーズ: `scenario.concept_review`

**時間の制限**: このフェーズから最初の mmcheck 合格までは、合計 {{.ScenarioBudgetMinutes}} 分ほどの制限時間があります。骨子は短く要点だけでよいと伝えてください。
