---
name: pre-pr
description: PR を出す前に、変えた場所に合う検査を選んで実行し、タイトルと本文を整える。「PR を出して」「PR の準備をして」「push の前に確かめて」と言われたときに使う
---

# PR の前の確認

決まりは `docs/development/conventions.md`、変更した場所ごとの検査は `CONTRIBUTING.md` にある。先に両方を読む。

1. 変えたものを見る
   - `git fetch https://github.com/rymiyamoto/plate-forge.git main`（fork でも本家の main と比べるため、origin は使わない）
   - `git status --short`（コミットしていない変更があれば、入れるかをユーザーに聞く）
   - `git diff --stat FETCH_HEAD...HEAD` と `git log --oneline FETCH_HEAD..HEAD`
2. `CONTRIBUTING.md` の表から、変えた場所に当たる検査を選ぶ
3. 選んだ検査を実行する
   - 落ちたら直して再実行する。直すのに頼まれた範囲を越えるなら、ユーザーに聞く
   - ミューテーションテストと e2e は実行せず、CI に任せる
4. 差分を `docs/development/conventions.md` と照合する。lint が見ない、コメント・ライセンスの表示・ドキュメントの直し漏れを見る
5. タイトルと本文を `docs/development/conventions.md` の形で書く
   - 概要には、何がどう変わるかを書く
   - 補足には、確かめていないこと（実機での印刷など）と、レビューで見てほしいことを書く
6. 実行した検査の結果と、タイトル・本文をユーザーに見せる
7. 確認が取れたら push して PR を作る。確認の前に、push・PR の作成・コメントの投稿をしない
