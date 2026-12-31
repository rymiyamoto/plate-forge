# 決まり

## PR の形

- ブランチ名は `type/snake_case`（例 `feat/strict_csp`）。`/` の後は小文字の英数字の単語を `_` で 2〜4 個つなぐ。例外は `main`・`renovate/…`・`dependabot/…` だけ
- `claude/…` は内容が分からないので使わない。クラウドのスレッドが自動で付けた名前は、決まりに合う名前に変えてから push する
- コミットと PR のタイトルは「type: 日本語の要約」。`feat(web)!: …` のように scope と `!` も書ける
- type は `feat`・`fix`・`refactor`・`perf`・`test`・`docs`・`ci`・`chore`・`revert`。小文字で書き、コロンの後に半角スペースを入れる
- git が作る `Merge …`・`Revert "…"`・`Reapply "…"` は、コミットの 1 行目ではそのままでよい。PR のタイトルでは使えない
- `fixup!`・`squash!`・`amend!` のコミットは手元では作れるが、CI で落ちるので、PR を出す前に元のコミットにまとめる
- GitHub の Revert ボタンが作るブランチ名とタイトルは決まりに合わない。手元で `revert/…` のブランチを切って戻す
- ブランチ名・コミットの 1 行目・タイトルの形は、手元のフックと CI（`PR lint`）が `.github/scripts/naming.sh` でチェックする。要約が日本語かどうかは見ない
- push 済みのコミットの 1 行目が CI で落ちたら、マージ前の自分の PR のブランチに限り、1 行目を直して `git push --force-with-lease` してよい。それ以外で force push はしない
- コミットは意味のまとまりごとに分ける
- PR の本文は「## 概要」と「## 補足」に分ける
- squash でマージする
- ラベルは CI が付ける。type はタイトル（`.github/scripts/pr-type-label.sh`）、領域は変更したパス（`.github/labeler.yml`）で決まる。fork からの PR には付かない

## 置き場所

- 公開するものは `apps/`、そこから使うものは `packages/`、手元と CI で実行する Go のツールは `tools/` に置く
- 依存は一方向にする。層と向きは[構成と依存の向き](../design/architecture.md)にあり、逆向きの import は lint でエラーになる
- 検査用のツールは、Go なら `tools/cmd/<名前>`、web なら `apps/web/scripts` に TS で書く。Makefile は呼び出しの入口にとどめる
- Go のツールは標準の `flag` で書き、cobra などは使わない
- `.github/scripts/mise-install.sh` は Go を入れる前に動くので、シェルのままにする
- `.github/scripts/naming.sh` もシェルにする。Go を入れない job で動かし、commit のたびに Go のビルドを待たずに済ませるため
- workflow は対象ごとに分け、ファイル名は `<対象>-<すること>.yml`、`name:` は同じ語順の英語にする（`go-lint.yml` は `Go lint`）
- PR で実行する検査は `pr-check.yml` から呼び出す（[検査を足す](setup.md#検査を足す)）
- WASM（`core.wasm` と `wasm_exec.js`）はビルドのたびに作り、コミットしない

## コメントとドキュメント

- 日本語で書く
- コメントに書くのは、理由・前提・単位・外部の制約だけ。コードを読めば分かることは書かない
- Go のドキュメントコメントを識別子の名前で始めない
- ドキュメントには決まり・理由・手順を短く書き、実装の細部はコードに任せる。同じことは 1 か所に書いてリンクする

## 画面の文言

- 日本のアプリで普通に使う用語（変更・削除・印刷・入力・設定）を使い、1 文を短くする
- 「。」は使わない
- コアの英語のメッセージや例外の内容など、内部のメッセージは出さない

## テスト

- テーブル駆動で書く（Go は `[]struct` と `t.Run`、web は `it.each`・`test.each`）
- ミューテーションテストのしきい値は 85%。実行した分の合計とファイルごとの両方に適用する
- 変異のあるファイルを `.gomuignore` か生成コードの目印で対象から外すには、`tools/cmd/mutation/scope.go` の `noMutantFiles` に理由を付けて足す。さらに、メンテナーがレビューで承認し、PR に `mutation-ignore-reviewed` のラベルを付ける
- 型や定数だけで変異のないファイルは、理由を付けて Go は `noMutantFiles`、web は `apps/web/scripts/mutation-per-file.ts` の `noMutants` に足す

## lint

- Go の linter はすべて有効にし、合わないものだけ `.golangci.yml` で理由を付けて外す
- workflow は actionlint と zizmor、シェルは shellcheck と shfmt（インデントはタブ）でチェックする
- ドキュメントのリンクは lychee でチェックする。対象はリポジトリ内のファイルと見出しだけで、外部の URL は見ない
- zizmor の `unpinned-uses` で落ちたら、SHA に書き換えず、バージョン表記のまま `gh actions-lock` を実行する（[バージョンの書き方](#ツールと依存のバージョン)）
- 指摘は除外せず、まずコードで直す。`//nolint`・`oxlint-disable`・`shellcheck disable`・`zizmor: ignore` には対象の規則と理由を書く

## ツールと依存のバージョン

- バージョンは mise.toml と mise.lock（CI で使う mise 本体は `.github/scripts/mise-install.sh`）だけに書き、ほかの CI のファイルや Makefile に直書きしない。上げ方は[ツールのバージョン](tool-versions.md)
- npm の依存は `apps/web/package.json` に `^` を付けずバージョンを固定して書く（`make web-lint` と CI の `Web lint` で確認する）。`overrides` だけは、間接の依存の脆弱性を避ける下限なので範囲で書く
- リポジトリに書くバージョンは、公開から 7 日たったものにする。脆弱性の修正で急ぐときは[待ち期間](tool-versions.md#待ち期間)
- workflow の `uses:` は `@v7.0.1` のようなバージョンで書く。変えたら `gh actions-lock` で `.github/workflows/actions.lock` を作り直してコミットする
- npm の依存の install スクリプトは承認制（[承認のしかた](setup.md#npm-の-install-スクリプト)）
- コアには、リフレクションを多用するライブラリを入れない

## WASM の大きさ

- `core.wasm` の上限は `tools/cmd/wasmtool/size.go` の `sizeLimit`。超えると CI が落ちる
- 機能追加で増えたなら、同じ PR で今の大きさに 2 割弱の余裕を足した値に上げ、増えた理由を PR に書く
- 心当たりがなければ、上げる前に `packages/core/cmd/wasm/main.go` の `_ "bytes"` の import の順と、増えた依存を疑う

## ライセンスの表示

- `core.wasm`・`wasm_exec.js`・画面のバンドルに入る第三者のコードは、著作権表示とライセンスの全文を `apps/web/public/THIRD_PARTY_LICENSES.txt` に載せる。画面と一緒に公開し、画面からリンクする
- 第三者のコードを増やすときと TinyGo を上げるときに見直す。CI がチェックするのは package.json の `dependencies` の分だけ
- LLVM の compiler-rt も入るが、Apache-2.0 の LLVM 例外があるので表示は不要
- MIT と両立しないもの（GPL など）は取り込まない
- フォントのライセンスは[同梱しているフォント](../design/fonts.md)
