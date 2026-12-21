# 道具の版

- 道具の版の出どころは mise.toml と mise.lock（Node は `.node-version`）だけ。CI は mise を入れず、TinyGo と golangci-lint は `.github/scripts/tool-pin.sh` で mise.lock の linux-x64 の URL と sha256 を読んで入れ、TinyGo の job と `Verify mise pins` の Go の系列も mise.toml から読む。gh actions-lock も Dependabot も見ないので手で上げる
- CI の verify-lockfile の `Verify mise pins`（`tools/cmd/check-mise-versions`。手元ではリポジトリの中で `go -C tools run ./cmd/check-mise-versions`）は、mise.toml の形（`[tools]` は `名前 = "数字の版"` で backend を書かない、`[settings]` は今の 3 つを値まで決めてある）、mise.lock の backend・URL のホストとパス・sha256 の形・版の系列、知っている名前のほかの mise の設定ファイル、workflow・Makefile（GNUmakefile・makefile も）・tools/ の Go のコード（_test.go を除く）での TinyGo・golangci-lint の版・sha256・URL の直書き、別の入れ方（`go install …golangci-lint@`・golangci-lint-action・GOTOOLCHAIN（取得を止める `GOTOOLCHAIN=local` だけは通す）、packages/core/go.mod・tools/go.mod の toolchain 行）、setup-go・setup-node に版を直に渡すもの（`go-version` は mise.toml から読んだ steps の出力か `go-version-file`、Node は `node-version-file` だけ）、mise.toml の版と Makefile の `GOLANGCI_LINT_MINOR`・2 つの go.mod の go 行・lefthook.yml の `min_version` のずれ、min_version を上書きできる lefthook の設定（lefthook.yml のほかの `lefthook.yaml`・`.lefthook.yml`・`.config/lefthook.yml`・`lefthook-local.yml` などをコミットしたもの、lefthook.yml の `extends`・`remotes`・`<<`）を落とす。mise.lock は CI が道具を入れるときと同じ tool-pin.sh で確かめる。変数に分けて書いた版や apt で入れるものまでは追えないので、網羅はできない。この検査は必須のチェックになっている（ruleset の必須は `Verify actions.lock` と `Verify mise pins`。job 名で結び付くので、名前を変えるときは ruleset も直す）
- 版を上げるときは mise.toml（Node は `.node-version`）を直し、`mise lock` で mise.lock を作り直してから `mise install` する。ほかに直すもの:
  - TinyGo: docs/tech-selection.md の「実装時の注意」の版、docs/setup.md の「必要なもの」とその下の行の版、ほかに版を書いたコメント（`git grep -n 'TinyGo 0\.'` で探す。packages/core/cmd/wasm/main.go の recover のように、版で挙動が変わり得るものは確かめ直す）。mise.lock の TinyGo の checksum は、TinyGo が checksum を公開していないので mise のサービス（`checksum_source = "mise-versions"`）から来る。`gh api repos/tinygo-org/tinygo/releases/tags/v<版> --jq '.assets[] | "\(.name) \(.digest)"'` で GitHub のリリースの digest を出し、mise.lock の 4 つの checksum と手で照らす
  - golangci-lint: docs/setup.md の「必要なもの」と docs/development.md の `make lint` の行の版。系列が変わるなら Makefile の `GOLANGCI_LINT_MINOR` と `.golangci.yml`
  - Go: mise.toml の `go` は 1.27 のように系列で書く。パッチの版は手元が mise.lock、CI（TinyGo の job）はその時点の最新の 1.27.x。ほかの job は packages/core/go.mod の版で動かす（tools/go.mod の go 行も同じ版にする）
  - Node.js: パッチの版は手元が mise.lock、CI はその時点の最新
  - jq: CI は runner に入っているものを使う
  - lefthook: lefthook.yml の `min_version`（ずれると `Verify mise pins` が落とす）と docs/setup.md の「必要なもの」の版。CI では入れないが、`Verify mise pins` が mise.toml のすべての道具を tool-pin.sh に通すので、tool-pin.sh の case は要る
- CI でも mise の版で入れる道具を足すときは、tool-pin.sh の case に backend と URL の形を足す
- gomu は tools/cmd/mutation/gomu.go の `gomuPackage`（@v0.3.0）と sum.golang.org で版と中身が決まるので mise では扱わない
- gomu の版は `gomuPackage` で固定していて、Dependabot は見ないので手で上げる
- gh と gh の拡張の gh actions-lock（`gh extension install github/gh-actions-lock`）は mise では入れない
