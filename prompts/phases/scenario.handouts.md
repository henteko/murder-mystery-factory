YAML から、プレイヤーが実際に使う資料を作ります(または、YAML や指摘に合わせて直します)。

1. 直す理由を確かめる。`state.json` の履歴で、YAML が直された後か、`scenario.consistency` から差し戻されたかを見る。差し戻しなら最新の `{{.RunDir}}/feedback/scenario.consistency-*.json` を読む。
2. `handout-writer` を起動し、次を書かせる(YAML が変わったなら全部を見直させる)。
   - `{{.RunDir}}/scenario/handouts/<キャラクターの id>.md`: プレイヤーごとの資料({{.Players}} 人分。NPC の分は作らない)
   - `{{.RunDir}}/scenario/cards/<手がかりの id>.md`: 探索カード
   - `{{.RunDir}}/scenario/gm-guide.md`: GM 用解説(真相、進行、フェーズごとの時間配分、エンディング)
3. ファイルがそろっていることを確かめる(資料が {{.Players}} 件、カードが 1 件以上、GM 用解説)。

次のフェーズ: `scenario.consistency`
