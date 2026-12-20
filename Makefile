# PATH 上のコマンド名か絶対パスで渡す（レシピは core で動くので相対パスは不可）
GO ?= go
GO_TEST_FLAGS ?=
GOLANGCI_LINT ?= golangci-lint
# 版ごとに検査の結果が変わるので、手元の版をここで止める。CI（.github/workflows/go.yml）の
# GOLANGCI_LINT_VERSION はこの系列に入れる（CI も make golangci を通るので、ずれると CI が落ちる）
GOLANGCI_LINT_MINOR := 2.16
# $ を含む値は make が展開して別のコマンドが走りうるので、展開する前に止める
ifneq ($(findstring $$,$(value GO)$(value GO_TEST_FLAGS)$(value GOLANGCI_LINT)),)
$(error GO・GO_TEST_FLAGS・GOLANGCI_LINT に $$ は使えない)
endif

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

.PHONY: lint fmt vet golangci test

lint: fmt vet golangci

# go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT の gofmt を使う
fmt:
	$(call require,GO)
	$(IN_ROOT)
	gofmt="$$(cd ./core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd ./core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; }

# 環境変数の GOOS・GOARCH を引き継ぐと最初の回も js/wasm 向けになるので、手元の OS・CPU を明示する
NATIVE_ENV = goos="$$(cd ./core && $(GO) env GOHOSTOS)" && goarch="$$(cd ./core && $(GO) env GOHOSTARCH)"

# コアは WASM にもするので、js/wasm 向けでも vet する
vet:
	$(call require,GO)
	$(IN_ROOT)
	$(NATIVE_ENV) && cd ./core && GOOS="$$goos" GOARCH="$$goarch" $(GO) vet ./...
	cd ./core && GOOS=js GOARCH=wasm $(GO) vet ./...

# vet と同じく js/wasm 向けでも調べる。設定は上の階層から探させず、リポジトリのものに決める。
# run は設定のキーの綴り違いを黙って読み飛ばすので、先に config verify で止める
golangci:
	$(call require,GO)
	$(call require,GOLANGCI_LINT)
	$(IN_ROOT)
	v="$$(cd ./core && $(GOLANGCI_LINT) version --short)" || \
	{ echo "golangci-lint を動かせない: $(GOLANGCI_LINT)" >&2; exit 1; }; \
	case "$$v" in $(GOLANGCI_LINT_MINOR).*) ;; \
	*) echo "golangci-lint は $(GOLANGCI_LINT_MINOR).x を使う（いまは $$v）: $(GOLANGCI_LINT)" >&2; exit 1;; esac
	cd ./core && $(GOLANGCI_LINT) config verify --config ../.golangci.yml
	$(NATIVE_ENV) && cd ./core && GOOS="$$goos" GOARCH="$$goarch" $(GOLANGCI_LINT) run --config ../.golangci.yml ./...
	cd ./core && GOOS=js GOARCH=wasm $(GOLANGCI_LINT) run --config ../.golangci.yml ./...

test:
	$(call require,GO)
	$(IN_ROOT)
	cd ./core && $(GO) test $(GO_TEST_FLAGS) ./...
