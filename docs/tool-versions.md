# 道具の版

| 道具 | 版の場所 | 上げ方 |
| --- | --- | --- |
| Go・TinyGo・golangci-lint・lefthook・actionlint・shellcheck・shfmt・zizmor | mise.toml と mise.lock | 手で上げる |
| Node.js | `.node-version` と mise.lock | 手で上げる |
| gomu | `tools/cmd/mutation/gomu.go` の `gomuPackage` | 手で上げる |
| `packages/core` の Go の依存 | `packages/core/go.mod` | 手で上げる |
| GitHub Actions・npm・`tools/` の Go の依存 | それぞれの定義ファイル | Dependabot（毎週） |

CI は mise を使わず、`.github/scripts/tool-pin.sh` で mise.toml と mise.lock を読んで TinyGo・golangci-lint・actionlint・shellcheck・shfmt・zizmor を入れる。Go と Node.js は、系列の中のその時点の最新が入る。
`Verify mise pins` が、版の直書きや書き写した版のずれを落とす。手元では `go -C tools run ./cmd/check-mise-versions` で流せる。

## 上げ方

1. mise.toml（Node.js は `.node-version`）の版を直す
2. `mise lock` で mise.lock を作り直す。系列の中のパッチだけを上げるときは `mise lock --bump <道具>`
3. mise.lock に linux-x64・linux-arm64・macos-x64・macos-arm64 の URL と sha256 がそろっているかを見て、`mise install` で入れる
4. 下の「ほかに直すもの」を済ませ、検査を流す

| 道具 | 流すもの |
| --- | --- |
| すべて | `make test` と `go -C tools run ./cmd/check-mise-versions` |
| TinyGo | `make wasm smoke wasm-size`、`make wasm-std wasm-gc check-gc` |
| Go | `make lint go-build`、`make wasm smoke` |
| golangci-lint | `make golangci` |
| Node.js | `make web-install web-fmt-check web-lint web-typecheck web-test`、`make wasm smoke` |
| lefthook | `lefthook validate` |
| actionlint・shellcheck・shfmt・zizmor | `make ci-lint` |

## ほかに直すもの

### TinyGo・shellcheck・shfmt

mise.lock の値が配布元でなく mise のサービスから来る（`checksum_source = "mise-versions"`）。GitHub のリリースの digest と手で照らす。

```sh
gh api repos/<持ち主>/<リポジトリ>/releases/tags/v<版> --jq '.assets[] | "\(.name) \(.digest)"'
```

### TinyGo

- `git grep -n 'TinyGo 0\.'` で版を書いたコメントと docs を探し、挙動が変わっていないかを確かめて直す
- [TinyGo の制約](tech-selection.md#tinygo-の制約)を確かめ直す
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

mise.toml に書いた道具は、CI で入れないものも含めて `Verify mise pins` が `tool-pin.sh` に通す。
`tool-pin.sh` の case に backend と URL の形を足し、`tools/internal/toolpin` のテストの `tools()` にも足す。
CI で入れる道具は、`tools/cmd/check-mise-versions` の `ciTools`（`pins.go`）と、版の直書きを見る正規表現（`hardcode.go`）にも足す。

## 必須のチェック

ruleset で必須にしているのは `Verify actions.lock` と `Verify mise pins`。job の名前で結び付くので、名前を変えるときは ruleset も直す。
