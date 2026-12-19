# Go コアのテストと検査
#
# 変数は make GO=/usr/local/go/bin/go のようにコマンドラインで上書きする。
# GO は PATH 上のコマンド名か絶対パスで渡す
GO := go

# make -f で別のディレクトリから呼ばれても、この Makefile の場所で動くようにする。
# MAKEFILE_LIST は単語に分けず、空白もそのままに単引用符で囲んでシェルに渡す（先頭に付く空白 1 つはシェルで外す）。
# パスに含まれる ` や " はシェルに解釈させない。$ は make 自身が読み込むときに展開してしまい、ここでは防げない。
# 展開後の場所に Makefile が無ければ止まる。
# シンボリックリンクの Makefile だと別のディレクトリに cd してしまうので、core/go.mod があるかで確かめて止める
SQ := '
MAKEFILE_LIST_SH = '$(subst $(SQ),$(SQ)\$(SQ)$(SQ),$(value MAKEFILE_LIST))'
IN_ROOT = mk=$(MAKEFILE_LIST_SH) && mk="$${mk\# }" && \
	{ [ -f "$$mk" ] || { echo "Makefile の場所がわからない: $$mk" >&2; exit 1; }; } && \
	CDPATH= cd -P -- "$$(dirname -- "$$mk")" && \
	{ [ -f core/go.mod ] || { echo "リポジトリの最上位でない: $$(pwd)" >&2; exit 1; }; }

# 空の変数のまま進むと、たとえば "cd core && test ./..." がシェル組み込みの test になって黙って成功する
require = $(if $(strip $($(1))),,$(error $(1) が空))

# macOS の GNU Make 3.81 は .SHELLFLAGS を読まず -e を付けられないので、
# 複数行のレシピは && でつなぎ、途中の失敗で止める
SHELL := /bin/sh

.PHONY: test lint

# Go コアのテスト（標準 Go）
test:
	$(call require,GO)
	$(IN_ROOT) && cd core && $(GO) test ./...

# gofmt と go vet。コアは WASM にもするので、js/wasm 向けでも vet する。
# gofmt は go.mod による toolchain の切り替えに揃えるため、core の中で調べた GOROOT のものを使う
lint:
	$(call require,GO)
	$(IN_ROOT) && \
	gofmt="$$(cd core && $(GO) env GOROOT)/bin/gofmt" && \
	out="$$(cd core && "$$gofmt" -l .)" && \
	{ [ -z "$$out" ] || { echo "gofmt にかけていないファイルがある:" >&2; echo "$$out" >&2; exit 1; }; } && \
	cd core && $(GO) vet ./... && GOOS=js GOARCH=wasm $(GO) vet ./...
