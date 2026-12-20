# PATH 上のコマンド名か絶対パスで渡す（レシピは core で動くので相対パスは不可）
GO ?= go
GO_TEST_FLAGS ?=
# $ を含む値は make が展開して別のコマンドが走りうるので、展開する前に止める
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value MUTATION_BASE)),)
$(error GO・GO_TEST_FLAGS・MUTATION_BASE に $$ は使えない)
endif

# 取得は Go の module proxy 経由で、sum.golang.org の記録と照らされる
override GOMU := github.com/sivchari/gomu/cmd/gomu@v0.3.0
override MUTATION_THRESHOLD := 85
# --ci-mode を付けないと --threshold を見ずに 0 で終わる。.gomu_history.json が残っていると、
# 前回から変わっていないファイルを差分版でも飛ばすので、流す前に消す
GOMU_RUN = $(GO) run $(GOMU) run . --ci-mode --threshold $(MUTATION_THRESHOLD) --workers 4
# 差分版で比べるコミット。値をレシピに展開せず、環境変数としてシェルに渡す
export MUTATION_BASE

# レシピはカレントディレクトリからの相対パスで動くので、リポジトリの最上位以外では止める
ifneq ($(strip $(MAKEFILE_LIST)),Makefile)
$(error リポジトリの最上位で make か make -C <repo> として実行する（別の Makefile を先に読ませない）)
endif
IN_ROOT = { [ -f Makefile ] && [ ! -L Makefile ] && [ -f core/go.mod ]; } || \
	{ echo "リポジトリの最上位で実行する（make -C <repo>）: $$(pwd)" >&2; exit 1; }

# 空のままだと "cd core && test ./..." がシェル組み込みの test になり、黙って成功する
require = $(if $(strip $($(1))),,$(error $(1) が空))

# 複数行のレシピは && でつなぐ（macOS の make 3.81 は -e を付けられない）
SHELL := /bin/sh
override .SHELLFLAGS := -c
# 環境変数の CDPATH があると cd core が別の場所に入りうる
unexport CDPATH

.PHONY: lint fmt vet test mutation mutation-diff

lint: fmt vet

# go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	gofmt="$$(cd ./core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd ./core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	cd ./core && $(GO) vet ./...
	cd ./core && GOOS=js GOARCH=wasm $(GO) vet ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	cd ./core && $(GO) test $(GO_TEST_FLAGS) ./...

mutation:
	$(call require,GO)
	$(IN_ROOT)
	cd ./core && rm -f .gomu_history.json && $(GOMU_RUN) --incremental=false

# MUTATION_BASE からの差分にある Go のファイル（_test.go を除く）だけを流す。
# gomu は渡した場所の直下に .git が無いと黙ってすべてを流し、git diff のパスを
# その場所からの相対で読むので、core でなくリポジトリの最上位で動かす
mutation-diff:
	$(call require,GO)
	$(call require,MUTATION_BASE)
	$(IN_ROOT)
	{ [ -e .git ] || { echo ".git が無いと gomu が差分でなくすべてを流す" >&2; exit 1; }; } && \
	{ base="$$(git rev-parse --verify --quiet --end-of-options "$${MUTATION_BASE}^{commit}")" && [ -n "$$base" ] || \
		{ echo "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: $${MUTATION_BASE}" >&2; exit 1; }; } && \
	rm -f .gomu_history.json && $(GOMU_RUN) --base-sha "$$base"
