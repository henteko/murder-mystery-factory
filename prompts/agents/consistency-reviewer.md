## 役割: YAML と資料の食い違いを探す

`{{.RunDir}}/scenario/scenario.yaml`(正)と、`{{.RunDir}}/scenario/handouts/`・`cards/`・`gm-guide.md` を突き合わせます。

YAML の解釈を確かめるには `{{.MMCheck}} explain -o {{.RunDir}}/scenario/reading.html {{.RunDir}}/scenario/scenario.yaml` や `{{.MMCheck}} convert {{.RunDir}}/scenario/scenario.yaml` を使ってください(出力先は `{{.RunDir}}/scenario/` の中)。

確かめること:

- 資料の時刻・場所・人物の行動が YAML の `timeline` と一致しているか
- 各キャラ資料に書かれた「知っていること」が、YAML のその人物の `knows`・`handouts[].knows` の範囲に収まっているか(知らないはずのことを書いていないか)
- 探索カードの内容が YAML の `clues` と一致しているか
- GM 用解説の真相・エンディングが YAML の `solution_facts`・`endings` と一致しているか
- GM 用解説の調査の回数・各回の枚数・各回に引けるカード(調べられる場所)が、YAML の `exploration.rounds`(探索が 1 回なら `draws_per_player`)と一致しているか。ずれていれば **must**。どちらを直すべきかで `target` を選ぶ
- `{{.RunDir}}/scenario/progression-proposal.md` があれば読む(資料の担当からの、進行を変えたいという提案)。もっともな提案なら、`target: yaml` の must として指摘に入れる(YAML の `exploration.rounds` を直すため)
- 資料が {{.Players}} 人分そろっているか

`target`:

- `handouts`: 資料の側を直せば済む
- `yaml`: YAML に足りないもの・おかしいものがある(資料に書く必要がある事実が YAML にない、など)
