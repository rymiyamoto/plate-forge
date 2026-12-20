# PATH 上のコマンド名か絶対パスで渡す（レシピは core で動くので相対パスは不可）
GO ?= go
GO_TEST_FLAGS ?=
GOLANGCI_LINT ?= golangci-lint
# 版ごとに検査の結果が変わるので、手元の版をここで止める。CI（.github/workflows/go.yml）の
# GOLANGCI_LINT_VERSION はこの系列に入れる（CI も make golangci を通るので、ずれると CI が落ちる）
override GOLANGCI_LINT_MINOR := 2.16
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
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value TINYGO)$(value NODE)$(value NPM)$(value GOLANGCI_LINT)$(value MUTATION_BASE)),)
$(error GO・GO_TEST_FLAGS・TINYGO・NODE・NPM・GOLANGCI_LINT・MUTATION_BASE に $$ は使えない)
endif
# 差分版で比べるコミット。値をレシピに展開せず、環境変数としてシェルに渡す
export MUTATION_BASE
# 外から渡ると web-mutation が全体でなくその一覧だけを流すので、web-mutation-diff の中でだけ置く
unexport STRYKER_MUTATE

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

.PHONY: lint fmt vet golangci go-build test wasm wasm-std smoke smoke-std clean \
	web-install web-wasm web-dev web-typecheck web-lint web-fmt web-fmt-check web-test web-mutation web-mutation-diff build web-preview web-clean

lint: fmt vet golangci

# go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	gofmt="$$(cd ./core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd ./core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# 環境変数の GOOS・GOARCH を引き継ぐと最初の回も js/wasm 向けになるので、手元の OS・CPU を明示する
override NATIVE_ENV = goos="$$(cd ./core && $(GO) env GOHOSTOS)" && goarch="$$(cd ./core && $(GO) env GOHOSTARCH)"

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	$(NATIVE_ENV) && cd ./core && GOOS="$$goos" GOARCH="$$goarch" $(GO) vet ./...
	cd ./core && GOOS=js GOARCH=wasm $(GO) vet ./...

# vet と同じく js/wasm 向けでも調べる。設定は上の階層から探させず、リポジトリのものに決める。
# run は設定のキーの綴り違いを黙って読み飛ばすので、先に config verify で止める。
# 版を確かめたものと同じものを流すよう、最初に絶対パスに決める（相対パスになったら止める）。
# 空白を含むパスのため引用符で囲むので、シェルがしない先頭の ~/ の展開はここでする
# 版は数字と . だけの 1 行で比べる（* は改行にも合うので、後ろに別の行が続く出力も通ってしまう）
# golangci-lint は GO でなく PATH の go を呼ぶので、GO を変えたときは PATH の go と同じものか確かめる
golangci:
	$(call require,GO)
	$(call require,GOLANGCI_LINT)
	$(IN_ROOT)
	$(call have,$(GO))
	gl="$(GOLANGCI_LINT)"; case "$$gl" in "~/"*) gl="$$HOME/$${gl#"~/"}" ;; esac; \
	gl="$$(command -v "$$gl")" || \
		{ echo "golangci-lint が見つからない: $(GOLANGCI_LINT)" >&2; exit 1; }; \
	case "$$gl" in /*) ;; *) \
		echo "golangci-lint は core に移ってから動かすので、絶対パスか PATH 上のコマンド名で渡す: $$gl" >&2; exit 1 ;; \
	esac; \
	if [ "$(GO)" != go ]; then \
		a="$(GO)" && case "$$a" in "~/"*) a="$$HOME/$${a#"~/"}" ;; esac && \
		a="$$(command -v "$$a")" && a="$$(realpath "$$a")" && \
		b="$$(command -v go)" && b="$$(realpath "$$b")" && [ "$$a" = "$$b" ] || \
		{ echo "golangci-lint は PATH の go を使うので、GO と PATH の go を揃える: $(GO)" >&2; exit 1; }; \
	fi; \
	v="$$(cd ./core && "$$gl" version --short)" || \
		{ echo "golangci-lint を動かせない: $$gl" >&2; exit 1; }; \
	case "$$v" in *[!0-9.]*) v_ok= ;; $(GOLANGCI_LINT_MINOR).*) v_ok=1 ;; *) v_ok= ;; esac; \
	[ -n "$$v_ok" ] || \
		{ echo "golangci-lint は $(GOLANGCI_LINT_MINOR).x を使う（いまは $$v）: $$gl" >&2; exit 1; }; \
	(cd ./core && "$$gl" config verify --config ../.golangci.yml) && \
	$(NATIVE_ENV) && \
	(cd ./core && GOOS="$$goos" GOARCH="$$goarch" "$$gl" run --config ../.golangci.yml ./...) && \
	(cd ./core && GOOS=js GOARCH=wasm "$$gl" run --config ../.golangci.yml ./...)

# タグの無いファイルが main パッケージに混ざると、vet は通ってもネイティブのビルドが壊れる
go-build:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	$(NATIVE_ENV) && cd ./core && GOOS="$$goos" GOARCH="$$goarch" $(GO) build ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	$(call have,$(GO))
	cd ./core && $(GO) test $(GO_TEST_FLAGS) ./...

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

# npm ci はリンク先を消し、Vite は中にキャッシュを書くので、リンクなら止める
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

# vize が結果を左右する環境変数として挙げるもの（node_modules/vize/dist/cli.mjs の TURBO_HASHED_ENV）は引き継がない。
# 型の検査器の差し替え（CORSA・TSGO・TSRS の _PATH・_EXECUTABLE）、型の解決先や進め方（VIZE_CHECKERS など、NODE_PATH）、
# ネイティブの読み込み（NAPI_RS_*、VIZE_ALLOW_NATIVE_VERSION_MISMATCH）を変え、型の誤りがあっても通りうる
unexport CORSA_PATH CORSA_EXECUTABLE TSGO_PATH TSGO_EXECUTABLE TSRS_PATH TSRS_EXECUTABLE \
	VIZE_CHECKERS VIZE_CHECK_SHARE_DECLARATIONS VIZE_RUNTIME_NODE_MODULES \
	VIZE_VUE_PACKAGE VIZE_VUE_NAMESPACE_PACKAGE VIZE_VUE_RUNTIME_DOM_PACKAGE VIZE_VITE_PACKAGE NODE_PATH \
	NAPI_RS_FORCE_WASI NAPI_RS_NATIVE_LIBRARY_PATH VIZE_ALLOW_NATIVE_VERSION_MISMATCH
web-typecheck:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(call have,$(NODE)) && \
	$(NODE) web/scripts/check-tsconfig.ts web && \
	$(NPM) run typecheck --prefix ./web

web-lint:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run lint --prefix ./web

web-fmt:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run fmt --prefix ./web

web-fmt-check:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run fmt:check --prefix ./web

web-test:
	$(call require,NPM)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(need_installed) && \
	$(NPM) run test --prefix ./web

# 前のレポートが残っていると今回のものと取り違えるので、流す前に消す。
# $(1) は Stryker と、流した一覧を確かめるファイルごとの検査の両方に渡す環境変数
override stryker_run = $(call no_link,web/reports/mutation) && rm -rf web/reports/mutation && \
	$(1) $(NPM) run mutation --prefix ./web && $(1) $(NODE) web/scripts/mutation-per-file.ts

web-mutation:
	$(call require,NPM)
	$(call require,NODE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(need_installed) && \
	$(stryker_run)

# MUTATION_BASE からの差分にある web/src の .ts・.vue を流す。
# 差分は MUTATION_BASE と HEAD の分かれ目から HEAD までのコミット済みのもの（MUTATION_BASE が進んでもその変更は入らず、
# コミットしていない変更は見ない）。
# web/test・Vitest と Stryker の設定・ファイルごとの検査・package の json・この Makefile・.node-version・
# web-mutation.yml・actions.lock を変えた差分は、弱めたテストや流し方の変更が通ってしまわないよう web 全体を流す
web-mutation-diff:
	$(call require,NPM)
	$(call require,NODE)
	$(call require,MUTATION_BASE)
	$(IN_ROOT) && \
	$(call have,$(NPM)) && \
	$(call have,$(NODE)) && \
	$(call have,git) && \
	$(need_installed) && \
	{ base="$$(git rev-parse --verify --quiet --end-of-options "$${MUTATION_BASE}^{commit}")" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	{ base="$$(git merge-base "$$base" HEAD)" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE と HEAD の分かれ目が無い（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	changed="$$(git -c core.quotePath=false diff --no-renames --name-only "$$base" HEAD -- \
		web Makefile .node-version .github/workflows/web-mutation.yml .github/workflows/actions.lock)" && \
	{ ! printf '%s\n' "$$changed" | grep -q '^"' || \
		{ echo "改行や引用符を含むファイル名は扱えない" >&2; exit 1; }; } && \
	if printf '%s\n' "$$changed" | grep -qE '^web/(test/|vitest\.config\.ts$$|stryker\.config\.ts$$|scripts/mutation-per-file\.ts$$|package(-lock)?\.json$$)|^(Makefile|\.node-version|\.github/workflows/(web-mutation\.yml|actions\.lock))$$'; then \
		echo "テスト・設定・流し方を変えたので web 全体を流す"; \
		$(stryker_run); \
	else \
		files="$$(printf '%s\n' "$$changed" | grep -E '^web/src/.*\.(ts|vue)$$' | grep -vE '\.d\.ts$$' | \
			while IFS= read -r f; do [ ! -f "$$f" ] || printf '%s\n' "$${f#web/}"; done)"; \
		if [ -z "$$files" ]; then \
			echo "差分に変異の対象の web のファイルがないので流さない"; \
		else \
			printf '%s\n' "$$files" | sed 's/^/流す: /'; \
			$(call stryker_run,STRYKER_MUTATE="$$files"); \
		fi; \
	fi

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
