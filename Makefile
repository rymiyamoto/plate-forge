# PATH 上のコマンド名か絶対パスで渡す（レシピは core で動くので相対パスは不可）
GO ?= go
GO_TEST_FLAGS ?=
TINYGO ?= tinygo
NODE ?= node
NPM ?= npm
# 消す場所を決めるので、WASM_DIR_BIN か WASM_DIR_WEB を引数でだけ受ける
override WASM_DIR_BIN := bin/wasm
override WASM_DIR_WEB := web/public/wasm
WASM_DIR ?= bin/wasm
# 引数の値はレシピの環境へ書き出すときに展開されるので書き出さない
unexport WASM_DIR
# 値は展開せずに文字列で比べ、レシピは許可した定数の WASM_OUT だけを使う
override WASM_OUT :=
ifeq ($(value WASM_DIR),$(WASM_DIR_BIN))
override WASM_OUT := $(WASM_DIR_BIN)
else ifeq ($(value WASM_DIR),$(WASM_DIR_WEB))
override WASM_OUT := $(WASM_DIR_WEB)
endif
# $ を含む値は展開すると別のコマンドが走りうるので、展開する前に止める
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value TINYGO)$(value NODE)$(value NPM)$(value MUTATION_BASE)),)
$(error GO・GO_TEST_FLAGS・TINYGO・NODE・NPM・MUTATION_BASE に $$ は使えない)
endif

# 取得は Go の module proxy 経由で、sum.golang.org の記録と照らされる
override GOMU := github.com/sivchari/gomu/cmd/gomu@v0.3.0
override MUTATION_THRESHOLD := 85
# --ci-mode を付けないと --threshold を見ずに 0 で終わる。console の出力は数だけなので、
# 生き残った変異の場所が載る text のレポート（mutation-report.txt）も書かせる
GOMU_RUN = $(GO) run $(GOMU) run . --ci-mode --threshold $(MUTATION_THRESHOLD) --workers 4 --output text
# 引数は (1) 流すディレクトリ、(2) gomu に足すフラグ、(3) gomu の前に置く環境変数。
# 門で落ちても生き残った変異が見えるよう、レポートを出してから gomu の終了コードで返す。
# .gomu_history.json が残っていると前回から変わっていないファイルを飛ばし、
# 前のレポートが残っていると今回のものと取り違えるので、流す前に消す
override gomu_in = (cd "$(1)" && rm -f .gomu_history.json mutation-report.txt mutation-report.json && \
	{ r=0; $(3) $(GOMU_RUN) $(2) || r=$$?; [ ! -f mutation-report.txt ] || cat mutation-report.txt; exit $$r; })
# ASCII 以外のファイル名を git が引用符で囲むと、gomu が Go のファイルと見なさずに黙って飛ばす
override GIT_NO_QUOTE := GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.quotePath GIT_CONFIG_VALUE_0=false
# 差分版で比べるコミット。値をレシピに展開せず、環境変数としてシェルに渡す
export MUTATION_BASE

# 守りの補助は引数や make -e で差し替えられないよう override にする
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif
override IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f core/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }
# 空のままだと "cd core && test ./..." がシェル組み込みの test になり、黙って成功する
override require = $(if $(strip $($(1))),,$(error $(1) が空))
override have = command -v $(1) >/dev/null || { echo "$(1) が見つからない" >&2; exit 1; }
override need_out = [ -n "$(WASM_OUT)" ] || { echo "WASM_OUT が空" >&2; exit 1; }
override require_wasm_dir = \
	$(if $(filter environment%,$(origin WASM_DIR)),$(error WASM_DIR は make の引数で渡す（make wasm WASM_DIR=...）)) \
	$(if $(WASM_OUT),,$(error WASM_DIR は $(WASM_DIR_BIN) か $(WASM_DIR_WEB)))
override no_link = p= && for c in $(subst /, ,$(1)); do p="$${p:+$$p/}$$c"; \
	[ ! -L "$$p" ] || { echo "$$p がシンボリックリンク" >&2; exit 1; }; done

# make 3.81 は -e を付けられないので、書き込む処理は守りの検査と && でつなぐ
override SHELL := /bin/sh
override .SHELLFLAGS := -c
unexport CDPATH
# smoke は成果物を読むので、-j でも書いた順に動かす
.NOTPARALLEL:

# mtime だけを見るので、core の下でファイルを足したり消したりしても古いとみなす
override fresh = newer="$$(find core \( -type d -o \( -name '*.go' ! -name '*_test.go' \) -o -name go.mod -o -name go.sum \) \
	-newer "$(1)" -print)" && \
	{ [ -z "$$newer" ] || { echo "$(1) が core のソースより古い。先に make $(2) を流す" >&2; exit 1; }; }

.PHONY: lint fmt vet go-build test wasm wasm-std smoke smoke-std clean \
	web-install web-wasm web-dev web-typecheck web-test build web-preview web-clean mutation mutation-diff

lint: fmt vet

# go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	gofmt="$$(cd ./core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd ./core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd ./core && $(GO) vet ./...
	cd ./core && GOOS=js GOARCH=wasm $(GO) vet ./...

# タグの無いファイルが main パッケージに混ざると、vet は通ってもネイティブのビルドが壊れる
go-build:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd ./core && $(GO) build ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd ./core && $(GO) test $(GO_TEST_FLAGS) ./...

mutation:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	$(call gomu_in,./core,--incremental=false)

# MUTATION_BASE からの差分にある Go のファイル（_test.go を除く）を流す。
# gomu は渡した場所の直下に .git が無いと黙ってすべてを流し、git diff のパスを
# その場所からの相対で読むので、core でなくリポジトリの最上位で動かす。
# gomu は _test.go と testdata の変更を見ず、テストを弱めただけの差分が通ってしまうので、
# それらを変えたパッケージはディレクトリごと流す。対象が無いと gomu は何も出さずに 0 で終わる
mutation-diff:
	$(call require,GO)
	$(call require,MUTATION_BASE)
	$(IN_ROOT)
	$(call have,$(GO))
	{ [ -e .git ] || { echo ".git が無いと gomu が差分でなくすべてを流す" >&2; exit 1; }; } && \
	{ base="$$(git rev-parse --verify --quiet --end-of-options "$${MUTATION_BASE}^{commit}")" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	changed="$$(git -c core.quotePath=false diff --no-renames --name-only "$$base" HEAD)" && \
	pkgs="$$(printf '%s\n' "$$changed" | awk '/^core\// { i = index($$0, "/testdata/"); \
		if (i) print substr($$0, 1, i - 1); else if ($$0 ~ /_test\.go$$/) { sub(/\/[^\/]*$$/, ""); print } }' | sort -u)" && \
	{ rc=0; ran=; \
		$(call gomu_in,.,--base-sha "$$base",$(GIT_NO_QUOTE)) || rc=$$?; \
		[ ! -f mutation-report.txt ] || ran=1; \
		nl="$$(printf '\nx')"; nl="$${nl%x}"; oldifs="$$IFS"; IFS="$$nl"; set -f; \
		for d in $$pkgs; do \
			[ -d "$$d" ] || continue; \
			echo "テストか testdata を変えたので、$$d をディレクトリごと流す"; \
			$(call gomu_in,$$d,--incremental=false) || rc=$$?; \
			[ ! -f "$$d/mutation-report.txt" ] || ran=1; \
		done; \
		IFS="$$oldifs"; set +f; \
		[ -n "$$ran" ] || [ "$$rc" -ne 0 ] || echo "差分に変異の対象の Go ファイルがないので流さない"; \
		exit $$rc; }

# 元が読み取り専用でも上書きできるようモードを写さず、失敗しても半端なものを $(2) に残さない
override put_js = rm -f -- "$(2)" "$(2).tmp" && cat "$(1)" > "$(2).tmp" && mv -f -- "$(2).tmp" "$(2)"

# TinyGo には GO でなく PATH の go が使われる。GOTOOLCHAIN=local で go.mod による toolchain の取得をさせない
wasm:
	$(call require,TINYGO)
	$(require_wasm_dir)
	$(need_out) && \
	$(IN_ROOT) && \
	$(call have,$(TINYGO)) && \
	$(call no_link,$(WASM_OUT)) && \
	root="$$($(TINYGO) env TINYGOROOT)" && \
	{ [ -f "$$root/targets/wasm_exec.js" ] || { echo "TinyGo の wasm_exec.js が見つからない: $$root" >&2; exit 1; }; } && \
	mkdir -p "$(WASM_OUT)" && \
	out="$$(cd "./$(WASM_OUT)" && pwd)" && \
	(cd ./core && GOTOOLCHAIN=local $(TINYGO) build -target wasm -opt=2 -no-debug -o "$$out/core.wasm" ./cmd/wasm) && \
	$(call put_js,$$root/targets/wasm_exec.js,$$out/wasm_exec.js)

wasm-std:
	$(call require,GO)
	$(IN_ROOT) && \
	$(call have,$(GO)) && \
	$(call no_link,bin) && \
	goroot="$$(cd ./core && $(GO) env GOROOT)" && \
	{ [ -n "$$goroot" ] && [ -f "$$goroot/lib/wasm/wasm_exec.js" ] || { echo "Go の wasm_exec.js が見つからない: $$goroot" >&2; exit 1; }; } && \
	mkdir -p bin && \
	(cd ./core && GOOS=js GOARCH=wasm $(GO) build -o ../bin/core-std.wasm ./cmd/wasm) && \
	$(call put_js,$$goroot/lib/wasm/wasm_exec.js,bin/wasm_exec-std.js)

# smoke・smoke-std はビルドしない（make wasm smoke のように並べる）
smoke:
	$(call require,NODE)
	$(require_wasm_dir)
	$(need_out) && \
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	{ [ -f "$(WASM_OUT)/core.wasm" ] && [ -f "$(WASM_OUT)/wasm_exec.js" ] || { echo "先に make wasm を流す: $(WASM_OUT)" >&2; exit 1; }; } && \
	$(call fresh,$(WASM_OUT)/core.wasm,wasm) && \
	$(NODE) core/cmd/wasm/smoke.mjs "$(WASM_OUT)/wasm_exec.js" "$(WASM_OUT)/core.wasm"

smoke-std:
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NODE)) && \
	{ [ -f bin/core-std.wasm ] && [ -f bin/wasm_exec-std.js ] || { echo "先に make wasm-std を流す" >&2; exit 1; }; } && \
	$(call fresh,bin/core-std.wasm,wasm-std) && \
	$(NODE) core/cmd/wasm/smoke.mjs bin/wasm_exec-std.js bin/core-std.wasm

# mkdir -p で作った途中のディレクトリは、前からあったものと区別できないので残す
clean:
	$(require_wasm_dir)
	$(need_out) && \
	$(IN_ROOT) && \
	$(call no_link,$(WASM_OUT)) && \
	$(call no_link,bin) && \
	rm -f bin/core-std.wasm bin/wasm_exec-std.js bin/wasm_exec-std.js.tmp \
		"$(WASM_OUT)/core.wasm" "$(WASM_OUT)/wasm_exec.js" "$(WASM_OUT)/wasm_exec.js.tmp" && \
	for d in "$(WASM_OUT)" bin; do \
		[ ! -d "$$d" ] || [ -n "$$(ls -A "$$d")" ] || rmdir "$$d" || exit 1; \
	done

# npm ci はリンク先を消し、vue-tsc・Vite は中にキャッシュを書くので、リンクなら止める
override need_installed = $(call no_link,web/node_modules) && \
	{ [ -d web/node_modules ] || { echo "web/node_modules がない。先に make web-install を実行する" >&2; exit 1; }; }

web-install:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call no_link,web/node_modules) && \
	$(NPM) ci --prefix ./web

# 引数の WASM_DIR より、ここで渡す値が勝つ
web-wasm:
	$(IN_ROOT) && \
	$(MAKE) wasm WASM_DIR=$(WASM_DIR_WEB)

web-dev: web-wasm
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run dev --prefix ./web

web-typecheck:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run typecheck --prefix ./web

web-test:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run test --prefix ./web

# 型検査は web-typecheck で別に流す
build: web-wasm
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run build --prefix ./web

web-preview: build
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run preview --prefix ./web

# 開発サーバーのローカルのデータ（web/.cloudflare/state）は作り直せないことがあるので残す
web-clean:
	$(IN_ROOT) && \
	$(call no_link,$(WASM_DIR_WEB)) && \
	$(call no_link,web/.cloudflare) && \
	rm -f "$(WASM_DIR_WEB)/core.wasm" "$(WASM_DIR_WEB)/wasm_exec.js" "$(WASM_DIR_WEB)/wasm_exec.js.tmp" && \
	rm -rf web/.cloudflare/output web/.cloudflare/types && \
	for d in "$(WASM_DIR_WEB)" web/public web/.cloudflare; do \
		[ ! -d "$$d" ] || [ -n "$$(ls -A "$$d")" ] || rmdir "$$d" || exit 1; \
	done
