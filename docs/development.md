# 開発

## 準備

Linux か macOS（x64・arm64）と、次の 2 つが要る。ほかの道具は mise が入れる。

- [mise](https://mise.jdx.dev/) 2026.11.15 以上
- GNU Make

```sh
mise trust          # 初回だけ。mise.toml を読んでから流す
mise install        # mise.toml の道具と Node を mise.lock の sha256 と照らして入れる
lefthook install    # 初回だけ。commit・push の前の検査を入れる
make web-install    # web の依存を入れる
```

- シェルで mise を有効にする（`mise activate`）か、`mise exec -- make dev`・`mise exec -- git commit` のように付けて流す。付けないと、PATH にある別の版の道具で進む
- mise.toml・mise.lock・`.node-version` が変わったら `mise install` を流し直す
- workflow の `uses:` を変えるときは、gh と拡張（`gh extension install github/gh-actions-lock`）も要る

mise の設定ファイルはコマンドを動かせる。`mise trust` はディレクトリ単位で覚え、あとから中身が変わっても聞き直さない。
ほかの人の変更を取り込むときは、mise.toml・mise.lock と、増えた mise の設定ファイルを読む。
`~/.config/mise/config.toml` の `[settings]` に `paranoid = true` を書くと、変わるたびに聞かれる。

## make のターゲット

リポジトリの最上位で流す（別の場所からは `make -C <repo>`）。

```sh
# 画面
make dev              # 依存が古ければ入れ直し、開発サーバーを http://localhost:5173/ に立てる
make build            # 配信用のビルド（apps/web/.cloudflare/output）
make web-preview      # 配信用のビルドを Workers のランタイムで開く

# 公開（docs/deploy.md）
make deploy-check     # ビルドし、何も送らずに公開の設定を確かめる（認証は要らない）
make deploy           # ビルドして公開する。ふだんは main へのマージで Web deploy が公開する

# 検査
make lint             # Go の整形の確かめ・vet・golangci-lint（fmt・vet・golangci）
make go-build test    # Go のビルドとテスト
make govulncheck      # Go の既知の脆弱性（ネットが要る。CI では毎週も流す）
make web-fmt-check web-lint web-typecheck web-test
make web-fmt          # web を整形する
make ci-lint          # workflow とシェル（actionlint・shellcheck・sh-fmt-check・zizmor）
make sh-fmt           # シェルを整形する
make lychee           # .md のリンク切れ（リポジトリの中のファイルと見出しだけ）
make renovate-check   # renovate.json の検査（ネットが要る）
GITHUB_AUTH_TOKEN="$(gh auth token)" make scorecard   # 本家の main と GitHub の設定の点検（OpenSSF Scorecard）

# WASM
make wasm smoke wasm-size            # TinyGo でビルドし、入口と大きさを確かめる
make wasm-std smoke-std              # 標準の Go でビルドし、入口を確かめる
make wasm-std wasm-gc check-gc       # 使用中のメモリが GC に回収されて形が壊れないかを見る

# 時間のかかるもの
make web-e2e-install web-e2e         # e2e（web-e2e-install は初回と Playwright を上げたとき）
make mutation                        # Go のミューテーションテスト
make mutation-diff MUTATION_BASE=main
make web-mutation                    # web のミューテーションテスト
make web-mutation-diff MUTATION_BASE=main
                                     # どれも MUTATION_SHARD=1/6 のように付けると、分けた 1 台分だけを流す

# 片付け
make clean web-clean                 # WASM の成果物と、web の成果物・テストの結果を消す
```

- 開発サーバーは IPv6 の `::1` だけで待ち受けるので、`127.0.0.1` では開けない
- 画面用の WASM だけを消すときは `make clean WASM_DIR=apps/web/public/wasm`。`WASM_DIR` は環境変数では渡せない

## commit と push の前の検査

`lefthook.yml` が Makefile のターゲットを流す。

- commit の前: 変わった側（Go か web）の整形の確かめと、web の lint。`.github` かシェルを変えたら `make ci-lint`、`.md` を変えたら `make lychee`
- push の前: Go の vet・lint・テストと、`make ci-lint`・`make lychee`、web の型検査・テストを毎回すべて流す
- コミットの 1 行目と push 先のブランチ名が[決まり](conventions.md#pr-の形)に合うかも、commit と push のたびに確かめる
- commit に入れていない変更も含めて、作業ツリー全体を見る
- ミューテーション・e2e・WASM は CI だけで流す

## PR の CI

変えたファイルに関わる workflow だけが動き、`All checks passed`（`.github/workflows/pr-gate.yml`）がその全部を待って、1 つでも通らなければ落ちる。
`PR lint` は、タイトル・ブランチ名・コミットの 1 行目を見る。fork・Dependabot・Renovate からの PR では飛ばす。タイトルを直すと自動で流れ直す。
CodeQL は GitHub の既定の設定で動くので、ここには含まない。
`Web preview` と `Web preview cleanup` は、失敗してもマージを止めないよう、結果を見ない（[PR のプレビュー](deploy.md#pr-のプレビュー)）。
落ちた workflow を流し直したときは、終わってから `All checks passed` も流し直す。

## npm の install スクリプト

承認していないスクリプトがあると `make web-install` が止まる。変更の中身を見てから承認する。

```sh
npm ci --prefix ./apps/web --ignore-scripts
npm approve-scripts --prefix ./apps/web <pkg>
make web-install
```

## e2e

`make web-e2e` は配信用のビルドを作り直し、本物のコアで画面を試す（`apps/web/e2e`、Playwright）。

| project | 使うもの | 流すもの |
| --- | --- | --- |
| `chromium` | Chromium | すべて。指の操作は、スマホの大きさの画面で試す |
| `iphone` | WebKit に iPhone の画面の大きさとタッチ | 主な流れ（`phone.spec.ts`）と、数字を選ぶシート（`touch.spec.ts`） |

- 片方だけを流すときは `E2E_PROJECT=iphone make web-e2e`。CI は 2 つの job に分けて並列に流す
- 指で回す・広げる・はじく動きは、本物の指の動きを送れる Chromium だけで試す（`finger.spec.ts`）
- 本物の iPhone ではないので、下から出るキーボードや、Safari の伸び縮みする帯は確かめられない
- 127.0.0.1 の 4319 番を使う。ぶつかるときは `E2E_PORT=4400 make web-e2e`
- Linux で OS のライブラリが足りなければ `cd apps/web && npx playwright install-deps chromium webkit`（sudo を使う）
- 失敗の結果は `apps/web/playwright-report/` と `apps/web/test-results/` に残る。CI では artifact の `playwright-report-<project>` に上がる

## ミューテーションテスト

Go は gomu（`tools/cmd/mutation`）、web は Stryker（`apps/web/scripts/web-mutation.ts`）で流す。しきい値と、ファイルを外すときの決まりは[決まり](conventions.md#テスト)にある。

- CI は、PR で差分だけ、毎日（Go は 03:00、web は 03:30 JST）全体を流す。どちらも複数台に分け、最後の summary が、対象のすべてをちょうど 1 台ずつが受け持ったかを確かめる
- 差分版はコミット済みの変更だけを見る
- Go の差分版は変えた Go のコードだけを流すので、テストだけを弱めた変更は見逃す。web の差分版は、モジュールの読み込み時に動くコードの変異を点に数えない。どちらも毎日の全体で見つける
- PR では前の回の結果を使い回す。push で取り消された回の結果は残らない
- gomu は一時の場所に入れて動かすので、`TMPDIR` が noexec なら別の場所に向ける
