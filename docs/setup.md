# 手元で動かす準備

## 必要なもの

[mise](https://mise.jdx.dev/) 2026.11.15 以上（mise.lock の lockfile_version 5 と `locked` のため。mise.toml の `min_version` で止まる）、GNU Make。Go 1.27 系（go.mod が 1.26、TinyGo 0.42 が 1.27 まで）、TinyGo 0.42.0、Node.js 26、golangci-lint 2.16.0、jq 1.8.2、lefthook 2.3.3 は mise で入れる。
TinyGo は[技術選定](tech-selection.md)で挙動を確かめた 0.42.0 にそろえている（上げるときは確かめ直す）。

```sh
mise trust          # 初回だけ。mise.toml を読み込ませる
mise install        # mise.toml（Node は .node-version）の版を、mise.lock の sha256 と照らして入れる
lefthook install    # 初回だけ。commit・push の前の検査（lefthook.yml）を .git/hooks に入れる
make web-install    # web の依存を入れる（push の前の web の検査に要る）
```

シェルで mise を有効にしていなければ（`mise activate`）、`mise exec -- make lint` のように mise の道具を PATH の先にして流す。git の hooks も PATH の lefthook・go・node を使うので、mise を有効にしたシェルか `mise exec -- git commit` で commit・push する。

## mise.lock の対応 OS

mise.lock は linux-x64・linux-arm64・macos-x64・macos-arm64 の 4 つの URL と sha256 を持つ（ほかの OS・CPU では `mise lock` で足す）。`mise.toml` は `locked = true` なので、mise.lock に無い版は入れずに止まる。

## mise の安全について

mise の設定ファイルはコマンドを動かせる。

- mise は mise.toml のほかにも、`.mise.toml`・`mise.local.toml`・`mise.<env>.toml`・`.config/mise.toml`・`.config/mise/config.toml`・`mise/config.toml`・`.miserc.toml`・`.tool-versions`・`mise-tasks/` などを、今いるディレクトリから上に向かって探して読む。`[env]` の `_.source`・`[hooks]`・`[tasks]` はシェルのコマンドを動かせる
- `mise trust` はディレクトリ単位で覚え、取り込んだ変更で設定ファイルの中身が変わっても聞き直さずに読む。TTY の無い実行（Claude やスクリプトからの `mise exec`・`mise install`）では、聞かずに trust することもある
- そのため、取り込む差分の mise.toml・mise.lock・mise の設定ファイルは読む（mise.lock は url と checksum が変わっていないか）。心配なら手元の全体設定（`~/.config/mise/config.toml`）の `[settings]` に `paranoid = true` を入れると、設定ファイルの中身が変わるたびに trust し直しを求められる（paranoid では `.node-version` も別に `mise trust .node-version` する）
- CI の検査（[道具の版](tool-versions.md)の `Verify mise pins`）は、mise.toml の形・mise.lock の URL と sha256 の形・知っている名前の設定ファイルを見るが、mise が読むファイルの名前は版で増えるので網羅はできない

入れ終わったら、ふだんは `make dev` で始める。ほかのターゲットは[make のターゲット](commands.md)にある。
