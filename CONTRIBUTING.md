# コントリビュートの手引き

不具合の報告と修正、機能の提案と追加、ドキュメントの修正を受け付けている。
不具合と要望は [Issue](https://github.com/rymiyamoto/plate-forge/issues/new/choose) に書く。
脆弱性は公開の Issue に書かず、[脆弱性の報告](SECURITY.md)に沿って送る。

## 動かす

Linux か macOS（x64・arm64）と、[mise](https://mise.jdx.dev/) 2026.11.15 以上、GNU Make、git が必要。Go・TinyGo・Node.js などは mise が入れる。

```sh
git clone https://github.com/<自分のアカウント>/plate-forge.git   # fork したもの
cd plate-forge
mise trust                  # mise.toml を読んでから実行する
mise install
mise exec -- make dev       # http://localhost:5173/ で開く
```

commit と push の前に検査を実行するフックは、`mise exec -- lefthook install` で入る。シェルで mise を有効にしていなければ、そのあとは `mise exec -- git commit`・`mise exec -- git push` を使う。
詳しくは[開発](docs/development/setup.md)にある。

## 変更した場所ごとの検査

web の検査の前に `make web-install` を実行する。シェルで mise を有効にしていなければ、どれも先頭に `mise exec --` を付ける。

| 変更した場所 | 実行するもの |
| --- | --- |
| `packages/core`・`tools` | `make lint go-build test` |
| `packages/core` の警告のコード | 上に加えて `make web-test`（画面の文言とそろっているかを確認する） |
| Go の依存、`mise.toml` の Go | `make govulncheck` |
| `apps/web` | `make web-fmt-check web-lint web-typecheck web-test` |
| `.github`・`*.sh` | `make ci-lint`（シェルの整形は `make sh-fmt`） |
| `.github/ISSUE_TEMPLATE/bug_report.yml` | 上に加えて `make web-test`（ヘルプのリンクが渡す欄の id とそろっているかを確認する） |
| `.github/workflows` の `uses:` | `gh actions-lock` でロックを作り直す（gh と拡張の入れ方は[準備](docs/development/setup.md#準備)） |
| `.github/scripts/naming*.sh` | `sh .github/scripts/naming_test.sh` と `sh .github/scripts/pr-type-label_test.sh` |
| `.github/scripts/pr-check*.sh` | `sh .github/scripts/pr-check-targets_test.sh` と `sh .github/scripts/pr-check-result_test.sh` |
| `.github/scripts/pr-type-label*.sh` | `sh .github/scripts/pr-type-label_test.sh` |
| `.github/scripts/preview-files*.sh` | `sh .github/scripts/preview-files_test.sh` |
| `.golangci.yml` | `make golangci` |
| `renovate.json` | `make renovate-check` |
| `mise.toml`・`mise.lock`・`lefthook.yml`・`Makefile`・`go.mod`・`.github` | `make test` と `go -C tools run ./cmd/check-mise-versions` |
| `.md`、ファイルの移動・削除 | `make lychee` |
| `.gomuignore` だけ | なし（CI のミューテーションテストで確認する） |

WASM のビルドの確認、e2e、ミューテーションテストは CI で実行するので、手元で実行しなくてもよい。

## 印刷に関わる変更

Bambu Lab A1 mini がなくても PR は出せる。
寸法・はめ合い・色替え・3MF の読み込みのように、実機や Bambu Studio でしか確認できない変更は、何を確認して何を確認していないかを PR の「補足」に書く。

## PR を出す

1. main からブランチを切り、[決まり](docs/development/conventions.md)に沿って直す
2. タイトルは「type: 日本語の要約」、本文は「## 概要」と「## 補足」にする（[PR の形](docs/development/conventions.md#pr-の形)）
3. main に向けて PR を出す

出したあとの流れ:

- fork からの PR の CI は、メンテナーが承認するまで動かない。承認待ちと表示されていても、何もしなくてよい
- CI が落ちたら、ログを確認して直し、同じブランチに push する
- fork からの PR にはラベルが自動で付かない。自分で付ける必要はない
- レビューのあと、メンテナーがマージする
