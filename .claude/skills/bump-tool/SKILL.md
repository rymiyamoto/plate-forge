---
name: bump-tool
description: mise で入れる道具（TinyGo・Go・golangci-lint・lefthook・Node.js）の版を上げる。「TinyGo を上げて」「golangci-lint の新しい版にして」「道具の版を更新して」と言われたときに使う
argument-hint: "<道具> [版]"
---

# 道具の版を上げる

対象: $ARGUMENTS

直す場所と確かめることは、すべて `docs/tool-versions.md` にある。先に読む。

1. 道具と版を決める
   - 版の指定がなければ、公式のリリースを見て候補を出し、ユーザーに選んでもらう
   - 今の版からのリリースノートを読み、このリポジトリに効く変更を書き出す
   - Go は、TinyGo が受け付ける系列かを先に見る
2. `docs/tool-versions.md` の「上げ方」を上から順に進める。上げるのは 1 度に 1 つの道具だけ
3. 同じ文書の「ほかに直すもの」のうち、その道具の節を 1 つずつ済ませる
4. `git diff mise.lock` で、頼まれていない道具の版が動いていないか、URL が公式の配布元のままかを見る
5. 検査を 1 つずつ流す

   | 道具 | 流すもの |
   | --- | --- |
   | すべて | `go -C tools run ./cmd/check-mise-versions` |
   | TinyGo | `make wasm smoke wasm-size`、`make wasm-std wasm-gc check-gc` |
   | Go | `make lint go-build test`、`make wasm smoke` |
   | golangci-lint | `make golangci` |
   | Node.js | `make web-install web-typecheck web-lint web-test`、`make wasm smoke` |
   | lefthook | `lefthook validate` |

6. 上げた版、効く変更、流した検査、確かめられなかったことをユーザーに伝える。PR にするときは `pre-pr` のスキルで進める
