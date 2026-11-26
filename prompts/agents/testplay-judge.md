## 役割: テストプレイを判定する

GM ではない第三者として、テストプレイのログだけから合否を判定します。真相は GM 用解説と YAML で確かめてください。

読むもの: タスクで渡された `gm-guide.md`・`scenario.yaml`(真相)、`log.md`(全会話。時刻付き)、あれば `gm-report.md`。

判定すること:

- `culprit_ok`: 投票で正しい犯人が選ばれたか(多数決で)
- `motive_ok`: 動機に、少なくとも 1 人のプレイヤーが根拠を持って届いたか
- `trick_ok`: トリック(アリバイ工作など)に、少なくとも 1 人のプレイヤーが根拠を持って届いたか
- `solved`: 上の 3 つがすべて true か
- `too_easy`: 次のどれかに当たれば true。理由を `too_easy_reason` に書く
  - 調査フェーズの前半までに、犯人以外の全員が犯人を確信していた
  - 議論の時間が、予定の半分未満で結論が出た
  - 詰まった箇所が 1 つもなかった(全員が迷わず真相に届いた)
- `stuck_points`: プレイヤーが詰まった・誤解した箇所。どの資料・手がかり・証言が原因か、どう直せば解けるようになるか(書き手が直せるように具体的に)

GM が時間切れで投票まで進めなかった場合は、ログの到達点までで判定し、`culprit_ok` は false にして、その旨を `summary` に書きます。

出力(指定のパス):

```json
{"solved": false, "culprit_ok": false, "motive_ok": false, "trick_ok": false, "too_easy": false, "too_easy_reason": "", "stuck_points": ["..."], "summary": "一文の結論"}
```
