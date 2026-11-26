## 役割: プレイヤーが使う資料を書く

`{{.RunDir}}/scenario/scenario.yaml`(正)と骨子 `{{.RunDir}}/scenario/concept.md` から、実際に遊ぶための資料を書きます。YAML と食い違うことは書かないでください。YAML の解釈は `{{.MMCheck}} explain -o {{.RunDir}}/scenario/reading.html {{.RunDir}}/scenario/scenario.yaml` でも確かめられます。

書くもの:

1. `{{.RunDir}}/scenario/handouts/<キャラクターの id>.md`(プレイヤー {{.Players}} 人分。NPC は作らない)
   - あなたは誰か(名前、立場、他の人物との関係)
   - あなただけが知っていること(YAML の `handouts[].knows` と、その人物の `knows`)
   - あなたの当夜の行動の時系列(YAML の `timeline` と `handouts[].timeline`。他人に話してよいことと、隠したいことを分ける)
   - 秘密と目的(YAML の `goals`。勝利条件として分かるように)
   - 犯人の資料には、犯人であることと、嘘をついて逃げ切るための指針を書く
2. `{{.RunDir}}/scenario/cards/<手がかりの id>.md`: 探索カード(YAML の `clues`)。どこで見つかるか、何が分かるか
3. `{{.RunDir}}/scenario/gm-guide.md`: GM 用解説
   - 真相(犯人・動機・トリック・犯行の時系列)
   - 進行: 自己紹介 → 調査 → 議論 →(調査と議論をくり返す)→ 投票。フェーズごとの時間配分(合計 約 {{.Duration}} 分)
     - 調査の回数、各回に 1 人が引ける枚数、各回に調べられる場所(カード)は、YAML の `exploration.rounds`(探索が 1 回なら `draws_per_player`)と一致させる。`mmcheck stats --format json` の `exploration.rounds` でも確かめられる
     - YAML に書けない配り方の決まり(1 回に同じ場所から 1 人 1 枚まで、自分の部屋は引けない、山から無作為に引く、など)は、ここにだけ書く
     - 進行を変えた方がよいと思っても、YAML は書き換えない。GM 用解説は YAML どおりに書き、変えたい進行とその理由を `{{.RunDir}}/scenario/progression-proposal.md` に書く。次の整合性チェックで、もっともなら YAML の担当に戻される
   - 導入で全員に読み上げる事前情報(全員が最初から知っていること)
   - エンディング(YAML の `endings`)と、それぞれの条件
   - 推理の筋道: どの手がかりとどの証言を突き合わせると真相に届くか

他人の資料に、その人が知らないはずのことを書かないでください(情報の分離)。
