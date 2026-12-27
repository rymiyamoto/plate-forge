# 決まり

## PR の形

- ブランチ名は `type/snake_case`（例 `feat/strict_csp`）。`/` の後は小文字の英数字の語を `_` で 2〜4 語つなぐ。例外は `main`・`renovate/…`・`dependabot/…` だけ
- `claude/…` は中身が分からないので使わない。クラウドのスレッドが自動で付けた名前は、決まりに合う名前へ変えてから push する
- コミットと PR のタイトルは「type: 日本語の要約」。`feat(web)!: …` のように scope と `!` も書ける
- type は `feat`・`fix`・`refactor`・`perf`・`test`・`docs`・`ci`・`chore`・`revert`。小文字で書き、コロンの後に半角の空白を置く
- git が作る `Merge …`・`Revert "…"`・`Reapply "…"` は、コミットの 1 行目ではそのままでよい。PR のタイトルでは使えない
- `fixup!`・`squash!`・`amend!` のコミットは手元では作れるが、CI で落ちるので、PR を出す前に元のコミットにまとめる
- GitHub の Revert ボタンが作るブランチ名とタイトルは決まりに合わない。手元で `revert/…` のブランチを切って戻す
- ブランチ名・コミットの 1 行目・タイトルの形は、手元のフックと CI（`PR lint`）が `.github/scripts/naming.sh` で確かめる。要約が日本語かは見ない
- push 済みのコミットの 1 行目が CI で落ちたら、マージ前の自分の PR のブランチに限り、1 行目を直して `git push --force-with-lease` してよい。ほかの理由では force push しない
- コミットは 1 つの意味ごとに分ける
- PR の本文は「## 概要」と「## 補足」に分ける
- squash でマージする
- ラベルは CI が付ける。type はタイトルから（`.github/scripts/pr-type-label.sh`）、領域は変わったパスから（`.github/labeler.yml`）決まる。fork からの PR には付かない

## 置き場所

- 配るものは `apps/`、それらが使うものは `packages/`、手元と CI で流す Go の道具は `tools/` に置く
- 依存は一方向にする。層と向きは[構成と依存の向き](architecture.md)にあり、lint が逆向きの import を落とす
- 検査の道具は、Go のものを `tools/cmd/<名前>`、web のものを `apps/web/scripts` の TS に書く。Makefile は入口だけにする
- Go の道具は標準の `flag` で書き、cobra などは使わない
- `.github/scripts/tool-pin.sh` は Go を入れる前に動くので、シェルのままにする
- `.github/scripts/naming.sh` もシェルにする。Go を入れない job で動かし、commit のたびに Go のビルドを待たせないため
- workflow は対象ごとに分け、ファイル名は `<対象>-<すること>.yml`、`name:` は同じ並びの英語にする（`go-lint.yml` は `Go lint`）
- WASM（`core.wasm` と `wasm_exec.js`）はビルドのたびに作り、コミットしない

## コメントとドキュメント

- 日本語で書く
- コメントに書くのは、なぜそうするか・前提・単位・外の制約だけ。コードから読めることは書かない
- Go のドキュメントコメントを識別子の名前で始めない
- ドキュメントには決まり・理由・手順を短く書き、実装の細部はコードに任せる。同じことは 1 か所に書いてリンクする

## 画面の文言

- 日本のアプリで普通に使う用語（変更・削除・印刷・入力・設定）で、1 文を短く書く
- 「。」は使わない
- コアの英語の文や例外の中身など、内部の文は出さない

## テスト

- テーブル駆動で書く（Go は `[]struct` と `t.Run`、web は `it.each`・`test.each`）
- ミューテーションテストのしきい値は 85%。流した合計とファイルごとの両方に掛ける
- `.gomuignore` か生成コードの印で変異のあるファイルを外すには、`tools/cmd/mutation/scope.go` の `noMutantFiles` に理由を付けて足す。加えて、メンテナーがレビューで認めて PR に `mutation-ignore-reviewed` のラベルを付ける
- 型や定数だけで変異の無いファイルは、理由を付けて Go は `noMutantFiles`、web は `apps/web/scripts/mutation-per-file.ts` の `noMutants` に足す

## lint

- Go の linter は全部有効にし、合わないものだけ `.golangci.yml` で理由を付けて外す
- workflow は actionlint と zizmor、シェルは shellcheck と shfmt（字下げはタブ）で見る
- ドキュメントのリンクは lychee で、リポジトリの中のファイルと見出しだけを見る。外の URL は見ない
- zizmor の `unpinned-uses` で落ちたら、SHA で書かずに版のまま `gh actions-lock` を流す（[版の書き方](#道具と依存の版)）
- 指摘は、外す前にまずコードで直す。`//nolint`・`oxlint-disable`・`shellcheck disable`・`zizmor: ignore` には対象の規則と理由を書く

## 道具と依存の版

- 版は mise.toml と mise.lock（Node は `.node-version`）だけに書き、CI や Makefile に直書きしない。上げ方は[道具の版](tool-versions.md)
- npm の依存は `apps/web/package.json` に `^` を付けず版を固定して書く。`overrides` だけは、間接の依存の脆弱性を避ける下限なので範囲で書く
- リポジトリに書く版は、公開から 7 日たったものにする。脆弱性の修正で急ぐときは[待ち期間](tool-versions.md#待ち期間)
- workflow の `uses:` は `@v7.0.1` のような版で書く。変えたら `gh actions-lock` で `.github/workflows/actions.lock` を作り直してコミットする
- npm の依存の install スクリプトは承認制（[承認のし方](development.md#npm-の-install-スクリプト)）
- コアには、リフレクションを多用するライブラリを入れない

## WASM の大きさ

- `core.wasm` の上限は `tools/cmd/wasmtool/size.go` の `sizeLimit`。超えると CI が落ちる
- 機能を足して正当に増えたときは、同じ PR で今の大きさに 2 割弱の余裕を足した値へ上げ、増えた理由を PR に書く
- 心当たりが無ければ、上げる前に `packages/core/cmd/wasm/main.go` の `_ "bytes"` の import の順と、増えた依存を疑う

## ライセンスの表示

- `core.wasm`・`wasm_exec.js`・画面のバンドルに入る他者のコードは、著作権と許諾の全文を `apps/web/public/THIRD_PARTY_LICENSES.txt` に置く。画面と一緒に配り、画面からリンクする
- 入るものを増やすときと TinyGo を上げるときに見直す。CI が見るのは package.json の `dependencies` の分だけ
- LLVM の compiler-rt も入るが、Apache-2.0 の LLVM 例外で表示は要らない
- MIT と両立しないもの（GPL など）は取り込まない
- フォントの許諾は[同梱しているフォント](fonts.md)
