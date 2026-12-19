# Go コアのテストと検査、WASM のビルド。WASM は TinyGo で作り、テストは標準 Go で回す
#
# 変数は make WASM_DIR=web/public/wasm のようにコマンドラインで上書きする。
# GO・TINYGO・NODE は PATH 上のコマンド名か絶対パスで渡す。
# WASM_DIR の相対パスはリポジトリの最上位（この Makefile の場所）を基準にする
GO := go
TINYGO := tinygo
NODE := node
# make wasm の出力先。core.wasm と、それを動かす TinyGo の版に合った wasm_exec.js を置く
WASM_DIR := bin/wasm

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

.PHONY: test lint wasm wasm-std smoke smoke-std clean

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

wasm: ## TinyGo で WASM をビルドし、wasm_exec.js を添える
	$(call require,TINYGO)
	$(call require,WASM_DIR)
	command -v $(TINYGO) >/dev/null || { echo "$(TINYGO) が見つからない" >&2; exit 1; }
	$(IN_ROOT) && \
	root="$$($(TINYGO) env TINYGOROOT)" && \
	{ [ -f "$$root/targets/wasm_exec.js" ] || { echo "TinyGo の wasm_exec.js が見つからない: $$root" >&2; exit 1; }; } && \
	mkdir -p "$(WASM_DIR)" && \
	out="$$(CDPATH= cd "$(WASM_DIR)" && pwd)" && \
	(cd core && $(TINYGO) build -target wasm -opt=2 -no-debug -o "$$out/core.wasm" ./cmd/wasm) && \
	cp "$$root/targets/wasm_exec.js" "$$out/wasm_exec.js"

wasm-std: ## 標準 Go でも WASM にできることを確かめる（成果物は smoke-std にだけ使う）
	$(call require,GO)
	$(IN_ROOT) && mkdir -p bin && \
	(cd core && GOOS=js GOARCH=wasm $(GO) build -o ../bin/core-std.wasm ./cmd/wasm)

smoke: wasm ## TinyGo 版の WASM の入口を Node で確かめる
	$(call require,NODE)
	$(IN_ROOT) && $(NODE) core/cmd/wasm/smoke.mjs "$(WASM_DIR)/wasm_exec.js" "$(WASM_DIR)/core.wasm"

smoke-std: wasm-std ## 標準 Go 版の WASM の入口を Node で確かめる
	$(call require,GO)
	$(call require,NODE)
	$(IN_ROOT) && $(NODE) core/cmd/wasm/smoke.mjs "$$(cd core && $(GO) env GOROOT)/lib/wasm/wasm_exec.js" bin/core-std.wasm

# WASM_DIR は外の場所（web 側など）を指しうるので、ディレクトリごとではなく make wasm が作ったファイルだけ消す
clean:
	$(IN_ROOT) && rm -rf bin
	[ -z "$(WASM_DIR)" ] || { $(IN_ROOT) && rm -f "$(WASM_DIR)/core.wasm" "$(WASM_DIR)/wasm_exec.js"; }
