---
name: bump-tool
description: mise で入れる道具（TinyGo・Go・golangci-lint・lefthook・Node.js・actionlint・shellcheck・shfmt・zizmor・scorecard・lychee）の版を上げるか、Renovate の更新の PR を仕上げる。「TinyGo を上げて」「golangci-lint の新しい版にして」「道具の版を更新して」と言われたときに使う
argument-hint: "<道具> [版]"
---

# 道具の版を上げる

対象: $ARGUMENTS

直す場所と確かめることは、すべて `docs/development/tool-versions.md` にある。先に読む。

1. 道具と版を決める
   - Renovate の PR が出ていれば、その版にし、そのブランチで進める
   - 版の指定も PR もなければ、公式のリリースから公開後 7 日たった候補を出し、ユーザーに選んでもらう
   - 今の版からのリリースノートを読み、このリポジトリに効く変更を書き出す
   - Go は、TinyGo が受け付ける系列かを先に見る
2. `docs/development/tool-versions.md` の「上げ方」を上から順に進める。上げるのは 1 度に 1 つの道具だけ
3. 同じ文書の「ほかに直すもの」のうち、その道具の節を 1 つずつ済ませる
4. `git diff mise.lock` で、頼まれていない道具の版が動いていないか、URL が公式の配布元のままかを見る
5. 「上げ方」の表から、「すべて」の行とその道具の行の検査を流す
6. 上げた版、効く変更、流した検査、確かめられなかったことをユーザーに伝える。PR にするときは `pre-pr` のスキルで進める
