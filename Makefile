# Go コアのテストと検査、WASM のビルド、web（Vite）の開発とビルド。GO・GO_TEST_FLAGS・TINYGO・NODE・NPM は引数でも環境変数でも渡せる。
# WASM_DIR は消したり上書きしたりする場所を決めるので、引数でだけ受ける（make wasm WASM_DIR=web/public/wasm）。
# GO・TINYGO は PATH 上のコマンド名か絶対パス（core に移って動かすので相対パスは不可）。
# TinyGo は GO でなく PATH 上の go を使う
GO ?= go
GO_TEST_FLAGS ?=
TINYGO ?= tinygo
NODE ?= node
NPM ?= npm
WASM_DIR ?= bin/wasm
# $ を含む値は make が展開して別のコマンドが走りうるので、展開する前に止める
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value TINYGO)$(value NODE)$(value NPM)),)
$(error GO・GO_TEST_FLAGS・TINYGO・NODE・NPM に $$ は使えない)
endif

# レシピはカレントディレクトリからの相対パスで動くので、リポジトリの最上位以外では止める
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif
IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f core/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }

# 空のままだと "cd core && test ./..." がシェル組み込みの test になり、黙って成功する
require = $(if $(strip $($(1))),,$(error $(1) が空))
have = command -v $(1) >/dev/null || { echo "$(1) が見つからない" >&2; exit 1; }

# WASM_DIR は展開する前に、環境変数から来たもの・$ を含むもの・空・~ で始まるもの（シェルが展開していない）を止める
require_wasm_dir = \
	$(if $(filter environment%,$(origin WASM_DIR)),$(error WASM_DIR は make の引数で渡す（make wasm WASM_DIR=...）)) \
	$(if $(findstring $$,$(value WASM_DIR)),$(error WASM_DIR に $$ は使えない)) \
	$(if $(strip $(value WASM_DIR)),,$(error WASM_DIR が空)) \
	$(if $(filter ~%,$(firstword $(value WASM_DIR))),$(error WASM_DIR が ~ で始まっている。絶対パスで渡す))
SQ := '
WASM_DIR_SH = '$(subst $(SQ),$(SQ)\$(SQ)$(SQ),$(WASM_DIR))'

# 複数行のレシピは && でつなぐ（macOS の make 3.81 は -e を付けられない）
SHELL := /bin/sh
# smoke はビルドの成果物を見るので、-j でも make wasm smoke と書いた順に動かす
.NOTPARALLEL:

# 成果物 $(1) が core のソースより古ければ、ビルドし直すよう $(2) を示して止める。
# mtime だけを見る（*_test.go を除く .go・go.mod・go.sum）
fresh = newer="$$(find core \( \( -name '*.go' ! -name '*_test.go' \) -o -name go.mod -o -name go.sum \) -newer "$(1)" -print)" && \
	{ [ -z "$$newer" ] || { echo "$(1) が core のソースより古い。先に make $(2) を流す" >&2; exit 1; }; }

.PHONY: lint fmt vet go-build test wasm wasm-std smoke smoke-std clean \
	web-install web-wasm web-dev web-typecheck web-test build web-preview web-clean

lint: fmt vet

# go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	gofmt="$$(cd core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd core && $(GO) vet ./...
	cd core && GOOS=js GOARCH=wasm $(GO) vet ./...

# vet は通っても、タグの無いファイルが main パッケージに混ざるとネイティブのビルドが壊れるので見張る
go-build:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd core && $(GO) build ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd core && $(GO) test $(GO_TEST_FLAGS) ./...

# wasm_exec.js $(1) を $(2) に置く。元は読み取り専用のことがある（GOTOOLCHAIN で取った Go、Nix の TinyGo など）ので
# モードを写さず書き、途中で失敗しても半端なものや古いものが $(2) に残らないよう、先に消して一時ファイルから mv する
put_js = rm -f -- "$(2)" "$(2).tmp" && cat "$(1)" > "$(2).tmp" && mv -f -- "$(2).tmp" "$(2)"

# wasm_exec.js はビルドした TinyGo の版に合わせて添える
wasm:
	$(call require,TINYGO)
	$(require_wasm_dir)
	$(IN_ROOT)
	$(call have,$(TINYGO))
	root="$$($(TINYGO) env TINYGOROOT)" && \
	{ [ -f "$$root/targets/wasm_exec.js" ] || { echo "TinyGo の wasm_exec.js が見つからない: $$root" >&2; exit 1; }; } && \
	mkdir -p -- $(WASM_DIR_SH) && \
	out="$$(CDPATH= cd -- $(WASM_DIR_SH) && pwd)" && \
	(cd core && $(TINYGO) build -target wasm -opt=2 -no-debug -o "$$out/core.wasm" ./cmd/wasm) && \
	$(call put_js,$$root/targets/wasm_exec.js,$$out/wasm_exec.js)

# 標準 Go でもビルドできることを確かめる。成果物は smoke-std にだけ使い、wasm_exec.js もビルドした版のものを添える
wasm-std:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	goroot="$$(cd core && $(GO) env GOROOT)" && \
	{ [ -n "$$goroot" ] && [ -f "$$goroot/lib/wasm/wasm_exec.js" ] || { echo "Go の wasm_exec.js が見つからない: $$goroot" >&2; exit 1; }; } && \
	mkdir -p bin && \
	(cd core && GOOS=js GOARCH=wasm $(GO) build -o ../bin/core-std.wasm ./cmd/wasm) && \
	$(call put_js,$$goroot/lib/wasm/wasm_exec.js,bin/wasm_exec-std.js)

# smoke・smoke-std はビルドしない（make wasm smoke のように並べる）
smoke:
	$(call require,NODE)
	$(require_wasm_dir)
	$(IN_ROOT)
	$(call have,$(NODE))
	dir=$(WASM_DIR_SH) && \
	{ [ -f "$$dir/core.wasm" ] && [ -f "$$dir/wasm_exec.js" ] || { echo "先に make wasm を流す: $$dir" >&2; exit 1; }; } && \
	$(call fresh,$$dir/core.wasm,wasm) && \
	$(NODE) core/cmd/wasm/smoke.mjs "$$dir/wasm_exec.js" "$$dir/core.wasm"

smoke-std:
	$(call require,NODE)
	$(IN_ROOT)
	$(call have,$(NODE))
	[ -f bin/core-std.wasm ] && [ -f bin/wasm_exec-std.js ] || { echo "先に make wasm-std を流す" >&2; exit 1; }
	$(call fresh,bin/core-std.wasm,wasm-std)
	$(NODE) core/cmd/wasm/smoke.mjs bin/wasm_exec-std.js bin/core-std.wasm

# make が作る名前のファイルだけ消し、WASM_DIR と bin が空なら rmdir する（リンクなら rmdir しない）。
# mkdir -p で作った途中のディレクトリは、前からあったものと見分けられないので残す
clean:
	$(require_wasm_dir)
	$(IN_ROOT)
	dir=$(WASM_DIR_SH) && \
	while case "$$dir" in */) true ;; *) false ;; esac; do dir="$${dir%/}"; done && \
	rm -f -- bin/core-std.wasm bin/wasm_exec-std.js bin/wasm_exec-std.js.tmp \
		"$$dir/core.wasm" "$$dir/wasm_exec.js" "$$dir/wasm_exec.js.tmp" && \
	for d in "$$dir" bin; do \
		[ ! -d "$$d" ] || [ -L "$$d" ] || [ -n "$$(ls -A -- "$$d")" ] || rmdir -- "$$d" || exit 1; \
	done

# web/public/ は Vite がそのまま配信する
WEB_WASM_DIR := web/public/wasm
WEB_INSTALLED = [ -d web/node_modules ] || { echo "web/node_modules がない。先に make web-install を実行する" >&2; exit 1; }

web-install:
	$(call require,NPM)
	$(IN_ROOT)
	$(call have,$(NPM))
	$(NPM) ci --prefix web

# コマンドラインの WASM_DIR より、ここで渡す値が勝つ
web-wasm:
	$(IN_ROOT)
	$(MAKE) wasm WASM_DIR=$(WEB_WASM_DIR)

web-dev: web-wasm
	$(call require,NPM)
	$(IN_ROOT)
	$(call have,$(NPM))
	$(WEB_INSTALLED)
	$(NPM) run dev --prefix web

web-typecheck:
	$(call require,NPM)
	$(IN_ROOT)
	$(call have,$(NPM))
	$(WEB_INSTALLED)
	$(NPM) run typecheck --prefix web

web-test:
	$(call require,NPM)
	$(IN_ROOT)
	$(call have,$(NPM))
	$(WEB_INSTALLED)
	$(NPM) run test --prefix web

# 出力は web/.cloudflare/output。型検査は web-typecheck で別に流す
build: web-wasm
	$(call require,NPM)
	$(IN_ROOT)
	$(call have,$(NPM))
	$(WEB_INSTALLED)
	$(NPM) run build --prefix web

web-preview: build
	$(call require,NPM)
	$(IN_ROOT)
	$(call have,$(NPM))
	$(NPM) run preview --prefix web

# リンク先の中を消さないよう、シンボリックリンクがあれば止める。
# web/.cloudflare/state（開発サーバーやプレビューのローカルのデータ）は作り直せないことがあるので残す
web-clean:
	$(IN_ROOT)
	for d in web/public $(WEB_WASM_DIR) web/.cloudflare; do \
		[ ! -L "$$d" ] || { echo "$$d がシンボリックリンクなので消さない" >&2; exit 1; }; \
	done && \
	rm -f -- $(WEB_WASM_DIR)/core.wasm $(WEB_WASM_DIR)/wasm_exec.js $(WEB_WASM_DIR)/wasm_exec.js.tmp && \
	rm -rf -- web/.cloudflare/output web/.cloudflare/types && \
	for d in $(WEB_WASM_DIR) web/public web/.cloudflare; do \
		[ ! -d "$$d" ] || [ -L "$$d" ] || [ -n "$$(ls -A -- "$$d")" ] || rmdir -- "$$d" || exit 1; \
	done
