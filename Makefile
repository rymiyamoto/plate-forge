# Go コアのテストと検査、WASM のビルド。GO・GO_TEST_FLAGS・TINYGO・NODE は引数でも環境変数でも渡せる。
# WASM_DIR は消したり上書きしたりする場所を決めるので、引数でだけ、リポジトリの中（core の下を除く）の相対パスで受ける
# （make wasm WASM_DIR=web/public/wasm）。ただし MAKEFLAGS で渡した WASM_DIR は引数と見分けられず、止められない。
# GO・TINYGO は PATH 上のコマンド名か絶対パス（core に移って動かすので相対パスは不可）。
# TinyGo は GO でなく PATH 上の go を使い、GOTOOLCHAIN=local で go.mod による toolchain の取得をさせない
GO ?= go
GO_TEST_FLAGS ?=
TINYGO ?= tinygo
NODE ?= node
WASM_DIR ?= bin/wasm
# 検査しないターゲットでも、引数の値はレシピの環境へ書き出すときに展開されるので書き出さない
unexport WASM_DIR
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
have = command -v $(1) >/dev/null || { echo "$(1) が見つからない" >&2; exit 1; }

# WASM_DIR は展開する前に、環境変数から来たもの・$ を含むもの・空・~ で始まるもの（シェルが展開していない）・
# 絶対パス・.. を含むものを止める
require_wasm_dir = \
	$(if $(filter environment%,$(origin WASM_DIR)),$(error WASM_DIR は make の引数で渡す（make wasm WASM_DIR=...）)) \
	$(if $(findstring $$,$(value WASM_DIR)),$(error WASM_DIR に $$ は使えない)) \
	$(if $(strip $(value WASM_DIR)),,$(error WASM_DIR が空)) \
	$(if $(filter ~%,$(firstword $(value WASM_DIR))),$(error WASM_DIR が ~ で始まっている)) \
	$(if $(filter /%,$(firstword $(value WASM_DIR))),$(error WASM_DIR は絶対パスにできない（リポジトリの中の相対パスで渡す）)) \
	$(if $(findstring /../,/$(value WASM_DIR)/),$(error WASM_DIR に .. は使えない))
SQ := '
WASM_DIR_SH = '$(subst $(SQ),$(SQ)\$(SQ)$(SQ),$(WASM_DIR))'
# 出力先が core の下だと fresh が自分の書き込みで古いと判断するので止める。
# 書く前に文字列で、ある場合はシンボリックリンクをたどった先でも、リポジトリの中で core の下でないことを確かめる
wasm_dir_ok = p=$(WASM_DIR_SH) && \
	while :; do case "$$p" in ./*) p="$${p\#./}" ;; /*) p="$${p\#/}" ;; *) break ;; esac; done && \
	case "$$p" in core|core/*) echo "WASM_DIR に core の下は使えない" >&2; exit 1 ;; esac && \
	{ [ ! -d $(WASM_DIR_SH) ] || { top="$$(pwd -P)" && real="$$(CDPATH= cd -- $(WASM_DIR_SH) && pwd -P)" && \
	case "$$real/" in "$$top/core/"*) echo "WASM_DIR が core の下を指している: $$real" >&2; exit 1 ;; \
	"$$top/"*) ;; *) echo "WASM_DIR がリポジトリの外を指している: $$real" >&2; exit 1 ;; esac; }; }

# 複数行のレシピは && でつなぐ（macOS の make 3.81 は -e を付けられない）
SHELL := /bin/sh
# smoke はビルドの成果物を見るので、-j でも make wasm smoke と書いた順に動かす
.NOTPARALLEL:

# 成果物 $(1) が core のソースより古ければ、ビルドし直すよう $(2) を示して止める。toolchain やビルドのフラグの変更は見ない。
# mtime だけを見る（*_test.go を除く .go・go.mod・go.sum と、ファイルの削除を映す .go のあるディレクトリ。
# ディレクトリはテストの追加・削除でも新しくなる）
fresh = newer="$$(find core \( \( -type d -newer "$(1)" -exec sh -c 'for f in "$$1"/*.go; do [ -e "$$f" ] && exit 0; done; exit 1' _ {} \; \) \
	-o \( \( \( -name '*.go' ! -name '*_test.go' \) -o -name go.mod -o -name go.sum \) -newer "$(1)" \) \) -print)" && \
	{ [ -z "$$newer" ] || { echo "$(1) が core のソースより古い。先に make $(2) を流す" >&2; exit 1; }; }

.PHONY: lint fmt vet go-build test wasm wasm-std smoke smoke-std clean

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

# wasm_exec.js $(1) を $(2) に置く。元は読み取り専用のことがある（Nix の TinyGo など）ので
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
	$(wasm_dir_ok) && \
	mkdir -p -- $(WASM_DIR_SH) && \
	$(wasm_dir_ok) && \
	out="$$(CDPATH= cd -- $(WASM_DIR_SH) && pwd)" && \
	(cd core && GOTOOLCHAIN=local $(TINYGO) build -target wasm -opt=2 -no-debug -o "$$out/core.wasm" ./cmd/wasm) && \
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
	$(wasm_dir_ok)
	dir=$(WASM_DIR_SH) && \
	while case "$$dir" in */) true ;; *) false ;; esac; do dir="$${dir%/}"; done && \
	rm -f -- bin/core-std.wasm bin/wasm_exec-std.js bin/wasm_exec-std.js.tmp \
		"$$dir/core.wasm" "$$dir/wasm_exec.js" "$$dir/wasm_exec.js.tmp" && \
	for d in "$$dir" bin; do \
		[ ! -d "$$d" ] || [ -L "$$d" ] || [ -n "$$(ls -A -- "$$d")" ] || rmdir -- "$$d" || exit 1; \
	done
