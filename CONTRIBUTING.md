# コントリビュートの手引き

不具合の報告と修正、機能の提案と追加、ドキュメントの直しを受け付けている。
不具合と要望は [Issue](https://github.com/rymiyamoto/plate-forge/issues/new/choose) に書く。
脆弱性は公開の Issue に書かず、[脆弱性の報告](SECURITY.md)に沿って送る。

## 動かす

Linux か macOS（x64・arm64）と、[mise](https://mise.jdx.dev/) 2026.11.15 以上、GNU Make、git が要る。Go・TinyGo・Node.js などは mise が入れる。

```sh
git clone https://github.com/<自分のアカウント>/plate-forge.git   # fork したもの
cd plate-forge
mise trust                  # mise.toml を読んでから流す
mise install
mise exec -- make dev       # http://localhost:5173/ で開く
```

commit と push の前に検査を流すフックは、`mise exec -- lefthook install` で入る。シェルで mise を有効にしていなければ、そのあとは `mise exec -- git commit`・`mise exec -- git push` で流す。
詳しくは[開発](docs/development.md)にある。

## 変えた場所ごとの検査

web の検査の前に `make web-install` を流す。シェルで mise を有効にしていなければ、どれも頭に `mise exec --` を付ける。

| 変えた場所 | 流すもの |
| --- | --- |
| `packages/core`・`tools` | `make lint go-build test` |
| `packages/core` の警告のコード | 上に加えて `make web-test`（画面の文言とそろっているかを見る） |
| Go の依存、`mise.toml` の Go | `make govulncheck` |
| `apps/web` | `make web-fmt-check web-lint web-typecheck web-test` |
| `.github`・`*.sh` | `make ci-lint`（シェルの整形は `make sh-fmt`） |
| `.github/ISSUE_TEMPLATE/bug_report.yml` | 上に加えて `make web-test`（ヘルプのリンクが渡す欄の id とそろっているかを見る） |
| `.github/workflows` の `uses:` | `gh actions-lock` でロックを作り直す（gh と拡張の入れ方は[準備](docs/development.md#準備)） |
| `.github/scripts/naming*.sh` | `sh .github/scripts/naming_test.sh` と `sh .github/scripts/pr-type-label_test.sh` |
| `.github/scripts/pr-gate*.sh` | `sh .github/scripts/pr-gate_test.sh` |
| `.github/scripts/pr-type-label*.sh` | `sh .github/scripts/pr-type-label_test.sh` |
| `.github/scripts/preview-files*.sh` | `sh .github/scripts/preview-files_test.sh` |
| `.golangci.yml` | `make golangci` |
| `renovate.json` | `make renovate-check` |
| `mise.toml`・`mise.lock`・`.node-version`・`lefthook.yml`・`Makefile`・`go.mod`・`.github` | `make test` と `go -C tools run ./cmd/check-mise-versions` |
| `.md`、ファイルの移動・削除 | `make lychee` |
| `.gomuignore` だけ | なし（CI のミューテーションテストが見る） |

WASM のビルドの確かめ、e2e、ミューテーションテストは CI で流れるので、手元で流さなくてもよい。

## 印刷に関わる変更

Bambu Lab A1 mini が無くても PR は出せる。
寸法・はめ合い・色替え・3MF の読み込みのように、実機や Bambu Studio でしか確かめられない変更は、何を確かめて何を確かめていないかを PR の「補足」に書く。

## PR を出す

1. main からブランチを切り、[決まり](docs/conventions.md)に沿って直す
2. タイトルは「type: 日本語の要約」、本文は「## 概要」と「## 補足」にする（[PR の形](docs/conventions.md#pr-の形)）
3. main に向けて PR を出す

出したあとの流れ:

- fork からの PR の CI は、メンテナーが承認するまで走らない。承認待ちの表示のままでも、することはない
- CI が落ちたら、ログを見て直し、同じブランチに push する
- fork からの PR にはラベルが自動で付かない。自分で付ける必要はない
- レビューのあと、メンテナーがマージする
