# Go コアのテストと検査、WASM のビルド、web（Vite）の開発とビルド。WASM は TinyGo で作り、テストは標準 Go で回す
#
# 変数は make WASM_DIR=web/public/wasm のようにコマンドラインで上書きする。
# WASM_DIR は環境変数からは受け付けない（別の用途で export された値の場所で、消したり上書きしたりしないため）。
# MAKEFLAGS や上位の make から引数として渡った値は受け付ける（origin が command line になる）。
# 上位の make から呼ぶときも export せず、$(MAKE) wasm WASM_DIR=web/public/wasm のように引数で渡す（web-wasm がその例）。
# GO・TINYGO・NODE・NPM は PATH 上のコマンド名か絶対パスで渡す。
# WASM_DIR の相対パスはリポジトリの最上位（make を動かす場所）を基準にする
GO := go
TINYGO := tinygo
NODE := node
NPM := npm
# make wasm の出力先。core.wasm と、それを動かす TinyGo の版に合った wasm_exec.js を置く
WASM_DIR ?= bin/wasm
# make はコマンドラインの変数をレシピの環境へ書き出し、そのときに値を展開する（WASM_DIR='$(shell ...)' がどのターゲットでも走る）。
# レシピは WASM_DIR を環境から読まず、下位の make にも引数で渡すので、環境には書き出さない
unexport WASM_DIR

# make はリポジトリの最上位で動かす（別の場所からは make -C <repo>）。レシピはカレントディレクトリからの相対パスで動く。
# MAKEFILE_LIST の文字列からこの Makefile の場所を割り出すことはしない。
# make の版によって先頭の空白の扱いが違い、パスの $ も make が展開してしまうので、パスの解釈を誤ると別の場所に作用しうるため。
# 代わりに、ここまでに読み込んだのがカレントディレクトリの Makefile だけであることを確かめ、違えば止める。
# -f で別の場所の Makefile を指したとき、MAKEFILES 環境変数や前に置いた -f で別の Makefile が先に読まれたときも止まる。
# この Makefile より後ろに -f で足したものは見ていない
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif

# シンボリックリンクの Makefile をほかのディレクトリに置いて呼ぶと、そのディレクトリで動いてしまうので止める
IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f core/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }

# 空の変数のまま進むと、たとえば "cd core && test ./..." がシェル組み込みの test になって黙って成功する
require = $(if $(strip $($(1))),,$(error $(1) が空))

# WASM_DIR はシェルに単引用符で渡し、` や " をシェルに解釈させない（中の ' は '\'' にする）
SQ := '
WASM_DIR_SH = '$(subst $(SQ),$(SQ)\$(SQ)$(SQ),$(WASM_DIR))'
# wasm・clean（と wasm を経由する smoke）では、次の WASM_DIR を止める:
#   - 環境変数から来たもの
#   - $ を含むもの。make が展開してしまい、別の場所に作用する
#   - 空のもの
#   - ~ で始まるもの。シェルによっては（zsh の make WASM_DIR=~/x など）展開されないまま届き、リポジトリ直下に ~ ができる
# どれも $(WASM_DIR) を展開する前に、展開しない $(value WASM_DIR) で確かめる（展開すると、値に書かれた $(shell ...) などが止まる前に走る）。
# WASM_DIR を使わないターゲット（test・lint・wasm-std・smoke-std）では確かめない（unexport WASM_DIR により、そこでも値は展開されない）
require_wasm_dir = \
	$(if $(filter environment%,$(origin WASM_DIR)),$(error WASM_DIR は make の引数で渡す（make wasm WASM_DIR=...）)) \
	$(if $(findstring $$,$(value WASM_DIR)),$(error WASM_DIR に $$ は使えない)) \
	$(if $(strip $(value WASM_DIR)),,$(error WASM_DIR が空)) \
	$(if $(filter ~%,$(firstword $(value WASM_DIR))),$(error WASM_DIR が ~ で始まっている。絶対パスで渡す))

# macOS の GNU Make 3.81 は .SHELLFLAGS を読まず -e を付けられないので、
# 複数行のレシピは && でつなぎ、途中の失敗で止める
SHELL := /bin/sh

.PHONY: test lint wasm wasm-std smoke smoke-std clean web-install web-wasm web-dev web-typecheck build web-preview web-clean

# Go コアのテスト（標準 Go）
test:
	$(call require,GO)
	$(IN_ROOT)
	cd core && $(GO) test ./...

# gofmt と go vet。コアは WASM にもするので、js/wasm 向けでも vet する。
# gofmt は go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT のものを使う
lint:
	$(call require,GO)
	$(IN_ROOT)
	gofmt="$$(cd core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; } && \
	cd core && $(GO) vet ./... && GOOS=js GOARCH=wasm $(GO) vet ./...

# TinyGo で WASM をビルドし、wasm_exec.js を添える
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

# 標準 Go でも WASM にできることを確かめる（成果物は smoke-std にだけ使う）
wasm-std:
	$(call require,GO)
	$(IN_ROOT)
	mkdir -p bin
	cd core && GOOS=js GOARCH=wasm $(GO) build -o ../bin/core-std.wasm ./cmd/wasm

# TinyGo 版の WASM の入口を Node で確かめる
smoke: wasm
	$(call require,NODE)
	$(IN_ROOT)
	dir=$(WASM_DIR_SH) && $(NODE) core/cmd/wasm/smoke.mjs "$$dir/wasm_exec.js" "$$dir/core.wasm"

# 標準 Go 版の WASM の入口を Node で確かめる
smoke-std: wasm-std
	$(call require,GO)
	$(call require,NODE)
	$(IN_ROOT)
	$(NODE) core/cmd/wasm/smoke.mjs "$$(cd core && $(GO) env GOROOT)/lib/wasm/wasm_exec.js" bin/core-std.wasm

# WASM_DIR は外の場所（web 側など）を指しうるので、ディレクトリごとは消さない。
# make が作る名前のファイルだけ消し、空のディレクトリは（make が作ったかどうかによらず）rmdir する。シンボリックリンクは消さない
clean:
	$(require_wasm_dir)
	$(IN_ROOT)
	dir=$(WASM_DIR_SH) && \
	while case "$$dir" in */) true ;; *) false ;; esac; do dir="$${dir%/}"; done && \
	rm -f -- bin/core-std.wasm "$$dir/core.wasm" "$$dir/wasm_exec.js" && \
	for d in "$$dir" bin; do \
		[ ! -d "$$d" ] || [ -L "$$d" ] || [ -n "$$(ls -A -- "$$d")" ] || rmdir -- "$$d" || exit 1; \
	done

# web 側が WASM を読む場所（web/public/ は Vite がそのまま配信する）
WEB_WASM_DIR := web/public/wasm

# npm は --prefix web で web/ を対象にする（スクリプトは web/ をカレントディレクトリにして動く）
WEB_DEPS = command -v $(NPM) >/dev/null || { echo "$(NPM) が見つからない" >&2; exit 1; }
WEB_INSTALLED = [ -d web/node_modules ] || { echo "web/node_modules がない。先に make web-install を実行する" >&2; exit 1; }

# web の依存を package-lock.json のとおりに入れる
web-install:
	$(call require,NPM)
	$(IN_ROOT)
	$(WEB_DEPS)
	$(NPM) ci --prefix web

# TinyGo の WASM を web/public/wasm に作る。
# WASM_DIR はここで引数として渡す。コマンドラインで別の WASM_DIR を渡しても、下位の make ではこちらの値が勝ち、
# 上位で渡した値は（unexport WASM_DIR により）レシピの環境へ書き出すときに展開されない
web-wasm:
	$(IN_ROOT)
	$(MAKE) wasm WASM_DIR=$(WEB_WASM_DIR)

# Vite の開発サーバー
web-dev: web-wasm
	$(call require,NPM)
	$(IN_ROOT)
	$(WEB_DEPS)
	$(WEB_INSTALLED)
	$(NPM) run dev --prefix web

# web の型検査（vue-tsc）。WASM は要らない
web-typecheck:
	$(call require,NPM)
	$(IN_ROOT)
	$(WEB_DEPS)
	$(WEB_INSTALLED)
	$(NPM) run typecheck --prefix web

# 配信用のビルド（型検査のあと Vite でビルドし、web/.cloudflare/output に出す）
build: web-wasm
	$(call require,NPM)
	$(IN_ROOT)
	$(WEB_DEPS)
	$(WEB_INSTALLED)
	$(NPM) run build --prefix web

# 配信用のビルドを Cloudflare の Workers のランタイムで開く（vite preview）
web-preview: build
	$(call require,NPM)
	$(IN_ROOT)
	$(NPM) run preview --prefix web

# web の成果物を消す。make wasm が作る名前のファイルと、Vite の Cloudflare プラグインの出力（output・types）だけ消し、
# 空になったディレクトリは rmdir する。
# web/public・web/public/wasm・web/.cloudflare のどれかがシンボリックリンクなら、リンク先の中を消さないよう止める。
# 開発サーバーやプレビューが作る web/.cloudflare/state（ローカルの KV などのデータ）は、作り直せないことがあるので残す
web-clean:
	$(IN_ROOT)
	for d in web/public $(WEB_WASM_DIR) web/.cloudflare; do \
		[ ! -L "$$d" ] || { echo "$$d がシンボリックリンクなので消さない" >&2; exit 1; }; \
	done && \
	rm -f -- $(WEB_WASM_DIR)/core.wasm $(WEB_WASM_DIR)/wasm_exec.js && \
	rm -rf -- web/.cloudflare/output web/.cloudflare/types && \
	for d in $(WEB_WASM_DIR) web/public web/.cloudflare; do \
		[ ! -d "$$d" ] || [ -L "$$d" ] || [ -n "$$(ls -A -- "$$d")" ] || rmdir -- "$$d" || exit 1; \
	done
