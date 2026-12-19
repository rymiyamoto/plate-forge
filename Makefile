# Go コアのテストと検査
#
# 変数は make GO=/usr/local/go/bin/go のようにコマンドラインで上書きする。
# GO は PATH 上のコマンド名か絶対パスで渡す
GO := go

# make -f で別のディレクトリから呼ばれても、この Makefile の場所で動くようにする。
# パスの空白で単語に分かれないよう、include より前の MAKEFILE_LIST を丸ごと使う。
# $(strip) が続いた空白を 1 つに潰すので、空白が 2 つ続くパスでは Makefile が見つからずに止まる。
# シンボリックリンクの Makefile だと別のディレクトリに cd してしまうので、core/go.mod があるかで確かめて止める
MAKEFILE_PATH := $(strip $(MAKEFILE_LIST))
IN_ROOT = { [ -f "$(MAKEFILE_PATH)" ] || { echo "Makefile の場所がわからない: $(MAKEFILE_PATH)" >&2; exit 1; }; } && \
	CDPATH= cd -P -- "$$(dirname -- "$(MAKEFILE_PATH)")" && \
	{ [ -f core/go.mod ] || { echo "リポジトリの最上位でない: $$(pwd)" >&2; exit 1; }; }

# 空の変数のまま進むと、たとえば "cd core && test ./..." がシェル組み込みの test になって黙って成功する
require = $(if $(strip $($(1))),,$(error $(1) が空))

# macOS の GNU Make 3.81 は .SHELLFLAGS を読まず -e を付けられないので、
# 複数行のレシピは && でつなぎ、途中の失敗で止める
SHELL := /bin/sh

.PHONY: test lint

test: ## Go コアのテスト（標準 Go）
	$(call require,GO)
	$(IN_ROOT) && cd core && $(GO) test ./...

# gofmt は go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT のものを使う
lint: ## gofmt と go vet。コアは WASM にもするので、js/wasm 向けでも vet する
	$(call require,GO)
	$(IN_ROOT) && \
	gofmt="$$(cd core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; } && \
	cd core && $(GO) vet ./... && GOOS=js GOARCH=wasm $(GO) vet ./...
