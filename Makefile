# Go コアのテストと検査
#
# 変数は make GO=/usr/local/go/bin/go のようにコマンドラインで上書きする。
# GO は PATH 上のコマンド名か絶対パスで渡す
GO := go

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

# macOS の GNU Make 3.81 は .SHELLFLAGS を読まず -e を付けられないので、
# 複数行のレシピは && でつなぎ、途中の失敗で止める
SHELL := /bin/sh

.PHONY: test lint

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
