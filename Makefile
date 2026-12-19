# Go コアのテストと検査、WASM のビルド。GO・GO_TEST_FLAGS・TINYGO・NODE は引数でも環境変数でも渡せる。
# WASM_DIR は消したり上書きしたりする場所を決めるので、引数でだけ受ける（make wasm WASM_DIR=web/public/wasm）。
# GO・TINYGO・NODE は PATH 上のコマンド名か絶対パス（レシピは core で動くので相対パスは不可）
GO ?= go
GO_TEST_FLAGS ?=
TINYGO ?= tinygo
NODE ?= node
WASM_DIR ?= bin/wasm
# $ を含む値は make が展開して別のコマンドが走りうるので、展開する前に止める
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value TINYGO)$(value NODE)),)
$(error GO・GO_TEST_FLAGS・TINYGO・NODE に $$ は使えない)
endif

# レシピはカレントディレクトリからの相対パスで動くので、リポジトリの最上位以外では止める
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif
IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f core/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }

# 空のままだと "cd core && test ./..." がシェル組み込みの test になり、黙って成功する
require = $(if $(strip $($(1))),,$(error $(1) が空))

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

.PHONY: lint fmt vet build test wasm wasm-std smoke smoke-std clean

lint: fmt vet

# go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	gofmt="$$(cd core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	cd core && $(GO) vet ./...
	cd core && GOOS=js GOARCH=wasm $(GO) vet ./...

# vet は通っても、タグの無いファイルが main パッケージに混ざるとネイティブのビルドが壊れるので見張る
build:
	$(call require,GO)
	$(IN_ROOT)
	cd core && $(GO) build ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	cd core && $(GO) test $(GO_TEST_FLAGS) ./...

# wasm_exec.js はビルドした TinyGo の版に合わせて添える
wasm:
	$(call require,TINYGO)
	$(require_wasm_dir)
	$(IN_ROOT)
	command -v $(TINYGO) >/dev/null || { echo "$(TINYGO) が見つからない" >&2; exit 1; }
	root="$$($(TINYGO) env TINYGOROOT)" && \
	{ [ -f "$$root/targets/wasm_exec.js" ] || { echo "TinyGo の wasm_exec.js が見つからない: $$root" >&2; exit 1; }; } && \
	mkdir -p -- $(WASM_DIR_SH) && \
	out="$$(CDPATH= cd -- $(WASM_DIR_SH) && pwd)" && \
	(cd core && $(TINYGO) build -target wasm -opt=2 -no-debug -o "$$out/core.wasm" ./cmd/wasm) && \
	cp "$$root/targets/wasm_exec.js" "$$out/wasm_exec.js"

# 標準 Go でもビルドできることを確かめる。成果物は smoke-std にだけ使う
wasm-std:
	$(call require,GO)
	$(IN_ROOT)
	mkdir -p bin
	cd core && GOOS=js GOARCH=wasm $(GO) build -o ../bin/core-std.wasm ./cmd/wasm

smoke: wasm
	$(call require,NODE)
	$(IN_ROOT)
	dir=$(WASM_DIR_SH) && $(NODE) core/cmd/wasm/smoke.mjs "$$dir/wasm_exec.js" "$$dir/core.wasm"

smoke-std: wasm-std
	$(call require,GO)
	$(call require,NODE)
	$(IN_ROOT)
	$(NODE) core/cmd/wasm/smoke.mjs "$$(cd core && $(GO) env GOROOT)/lib/wasm/wasm_exec.js" bin/core-std.wasm

# make が作る名前のファイルだけ消し、空のディレクトリを rmdir する。シンボリックリンクはたどらない
clean:
	$(require_wasm_dir)
	$(IN_ROOT)
	dir=$(WASM_DIR_SH) && \
	while case "$$dir" in */) true ;; *) false ;; esac; do dir="$${dir%/}"; done && \
	rm -f -- bin/core-std.wasm "$$dir/core.wasm" "$$dir/wasm_exec.js" && \
	for d in "$$dir" bin; do \
		[ ! -d "$$d" ] || [ -L "$$d" ] || [ -n "$$(ls -A -- "$$d")" ] || rmdir -- "$$d" || exit 1; \
	done
