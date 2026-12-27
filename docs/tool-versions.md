# 道具の版

| 道具 | 版の場所 | 上げ方 |
| --- | --- | --- |
| TinyGo・golangci-lint・lefthook・actionlint・shellcheck・shfmt・zizmor・scorecard・lychee | mise.toml と mise.lock | Renovate |
| Go と Node.js の系列の中のパッチ | mise.lock | Renovate |
| Go の系列 | mise.toml と mise.lock | Renovate（Dependency Dashboard で承認すると PR が出る）。mise.lock は手で作り直す |
| Node.js の系列 | mise.toml と mise.lock | Renovate。mise.lock は手で作り直す |
| CI で使う mise 本体 | `.github/scripts/mise-install.sh`（sha256 も） | Renovate |
| gomu・govulncheck | `tools/cmd/mutation/gomu.go`・`tools/cmd/gocheck/vuln.go` | Renovate |
| npm・Go の依存 | `apps/web/package.json`・各 go.mod | Renovate |
| npm の `overrides` | `apps/web/package.json` | 脆弱性の修正だけ Renovate。通常の更新は[出さない](#更新の-pr) |
| GitHub Actions | workflow と actions.lock | Dependabot |

CI も `.github/scripts/mise-install.sh` で mise 本体と job に要るツールを入れ、mise.lock のバージョンを使う。例外は次の job で、setup-go で `tools/go.mod` の go 行の系列の最新を入れる。

- `Go test`、`Go lint` の go vet、`WASM build` の標準の Go: サポートする最古の Go での確認を兼ねる
- `Verify mise pins`: 検査を動かす Go を、検査の前の mise.lock から入れないため

`Verify mise pins` は、mise.toml と mise.lock の形（決まった配布元の URL・sha256・4 つの platform・知らないキーが無いこと）、バージョンの直書き、書き写したバージョンのずれを確認する。`Web deploy` も公開の前に同じ検査を実行し、失敗したら公開しない。手元では `go -C tools run ./cmd/check-mise-versions` で流せる。

## 更新の PR

Renovate（`renovate.json`）と Dependabot（`.github/dependabot.yml`）が毎週 PR を出す。自動マージはしない。
待っている更新と承認待ちは、Renovate が作る Issue「Dependency Dashboard」に並ぶ。
npm の `overrides` には、通常の更新の PR を出さない。Renovate は範囲の中の更新を `npm install <名前>@<版>` で行うので、package.json に無い依存が package-lock.json の直下の `dependencies` に紛れ込み、`npm ci` でも落ちない。

Renovate の PR では、CI のほかに次を見る。

- 「Artifact update problem」が付いていたら、ロックが直っていない。そのブランチで手で直す
- 道具: 下の「上げ方」の 3 と「ほかに直すもの」。Go と Node.js の系列の PR は mise.lock が古いままなので `Verify mise pins` が落ちる。そのブランチで 2 から進める
- npm: 新しい install スクリプトがあると CI の `make web-install` が止まる。[中身を見て承認する](development.md#npm-の-install-スクリプト)
- Go の依存: go.mod の go 行が動いていないか
- 脆弱性の修正: ロックのバージョンが alert の修正バージョンと同じか。待ちはバージョンでなく名前で外れるので、範囲で決まる `overrides` と間接の依存には、公開から 7 日たっていない、もっと新しいバージョンが入ることがある。`overrides` の修正では、上の紛れ込みが無いかも見る

GitHub の Dependabot alerts と security updates は有効のままにする。脆弱性の修正が Renovate と Dependabot の両方から来たら、片方を閉じる。

## 待ち期間

公開から 7 日たっていない版は、Renovate と手元の npm（`apps/web/.npmrc` の `min-release-age`、単位は日）で止める。
`npm ci` には掛からない。`npm install` で若い版を指すと、落ちるか終わらなくなる。

脆弱性の修正:

- npm と Go の依存（間接も）、gomu・govulncheck、GitHub Actions は、待たずに PR が出る
- 間接の npm は、修正版が親の求める範囲の外だと PR が出ず、alert にエラーが付くだけ。親を上げるか `overrides` で直す
- mise のツールと Go・Node.js は通常どおり 7 日待つ。急ぐなら[手で上げる](#上げ方)。Go の標準ライブラリの脆弱性は、mise.lock の Go を上げるまで CI の `Go vuln` が失敗する

待ちを外して PR が出るのは直すパッケージだけなので、一緒に上がる npm の依存が若いと、ロックが直らないか、OS ごとの本体が抜ける。
そのときと手で急ぐときは、package.json を直し、要る名前だけ待ちを外す。範囲の中で直る間接の依存なら、下の `install` を `audit fix` にする。

```sh
npm install --prefix ./apps/web --package-lock-only --min-release-age-exclude='oxlint,@oxlint/*'   # 例。OS ごとの本体も書く
git diff apps/web/package-lock.json   # 直すのに要るものだけが動き、本体が抜けていないか
make web-install
```

`ETARGET` で落ちたら、出た名前が要るものかを見て足す。

## 上げ方

1. mise.toml のバージョンを直す
2. `mise lock` で mise.lock を作り直す。系列の中のパッチだけを上げるときは `mise lock --bump <道具>`
3. mise.lock に linux-x64・linux-arm64・macos-x64・macos-arm64 の URL と sha256 がそろっているかを見て、`mise install` で入れる
4. 下の「ほかに直すもの」を済ませ、検査を流す

`mise lock` は、別の配布元の URL や、すべてのツールで欠けた platform を直さない。mise.lock の検査の失敗が残ったら、消して作り直す。`-p` を付けないと、使わない platform も書かれて失敗する。

```sh
rm mise.lock
mise lock -p linux-x64,linux-arm64,macos-x64,macos-arm64
git diff mise.lock   # ほかのツールも、系列の中のパッチが上がることがある
```

| 道具 | 流すもの |
| --- | --- |
| すべて | `make test` と `go -C tools run ./cmd/check-mise-versions` |
| TinyGo | `make wasm smoke wasm-size`、`make wasm-std wasm-gc check-gc` |
| Go | `make lint go-build`、`make wasm smoke` |
| golangci-lint | `make golangci` |
| Node.js | `make web-install web-fmt-check web-lint web-typecheck web-test`、`make wasm smoke` |
| lefthook | `lefthook validate` |
| actionlint・shellcheck・shfmt・zizmor | `make ci-lint` |
| scorecard | `GITHUB_AUTH_TOKEN="$(gh auth token)" make scorecard` |
| lychee | `make lychee` |

## ほかに直すもの

### TinyGo・shellcheck・shfmt・scorecard・lychee

mise.lock の値が配布元でなく mise のサービスから来る（`checksum_source = "mise-versions"`）。GitHub のリリースの digest と手で照らす（lychee のタグは `lychee-v<版>`）。

```sh
gh api repos/<持ち主>/<リポジトリ>/releases/tags/v<版> --jq '.assets[] | "\(.name) \(.digest)"'
```

### TinyGo

- `git grep -n 'TinyGo 0\.'` で版を書いたコメントと docs を探し、挙動が変わっていないかを確かめて直す
- [TinyGo の制約](design/tech-selection.md#tinygo-の制約)を確かめ直す
- `make wasm-gc` が落ちたら、`tools/cmd/wasmtool/gc.go` の `editGC` を新しいソースに合わせる
- `make wasm-std wasm-gc check-gc` が通ったら、`tools/cmd/wasmtool/build.go` の `linkFlags` を外し、TinyGo のキャッシュを空にして流し、今度は落ちることを確かめる
  - 外しても落ちなければ [tinygo#7260](https://github.com/tinygo-org/tinygo/issues/7260) を見る。直っていればフラグと見張り（`packages/core/cmd/wasm/internal/gcprobe`）を外し、直っていなければ見張りを壊れる形に作り直す
- `apps/web/public/THIRD_PARTY_LICENSES.txt` を見直す

### Go

- mise.toml には `1.27` のように系列で書く。TinyGo が受け付ける系列にする（TinyGo 0.42.0 は 1.25〜1.27）
- `tools/go.mod` の go 行は `1.26` のように系列で書く。CI の setup-go が読むので、`1.26.0` と書くとパッチの版が固定される
- `packages/core/go.mod` の go 行は `1.26.0` と書く。golang.org/x/image の go 行がこの形で、`1.26` はそれより古いとみなされる
- 2 つの go 行の系列は手でそろえる

### golangci-lint

- 系列が変わるなら Makefile の `GOLANGCI_LINT_MINOR` も直す
- 増えた linter の指摘は[決まり](conventions.md#lint)に沿って直す

### lefthook

- `lefthook.yml` の `min_version` をそろえる

## 道具を足す

mise.toml に書いたツールは、CI で入れないものも含めて `Verify mise pins` が確認する。
`tools/internal/misepin/lock.go` の `sources` に backend と URL の形を足し、テストが読む `testdata/valid.toml`・`testdata/valid.lock` にも足す。
CI で入れるツールは、`tools/cmd/check-mise-versions` の `ciTools`（`pins.go`）と、バージョンの直書きを見る正規表現（`hardcode.go`）にも足す。

mise を上げて `mise lock` が新しいキーや値を書くようになると、`Verify mise pins` が失敗する。mise がそれをどう使うかを確かめてから `lock.go` に足す。

## 必須のチェック

ruleset で必須にしているのは `Verify actions.lock`・`Verify mise pins`・`All checks passed`・`Check title`・`Check branch name`・`Check commit subjects`。job の名前で結び付くので、名前を変えるときは ruleset も直す。
