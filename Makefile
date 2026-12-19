# plate-forge のビルド。Go コアは TinyGo で WASM にし、テストは標準 Go で回す。
TINYGO ?= tinygo
WASM_OUT := web/public/wasm/core.wasm
WASM_EXEC := web/public/wasm/wasm_exec.js

.PHONY: wasm wasm-std test web-install dev build deploy clean

wasm: ## Go コアを TinyGo で WASM にビルドする
	mkdir -p $(dir $(WASM_OUT))
	cd core && $(TINYGO) build -target wasm -opt=2 -no-debug -o ../$(WASM_OUT) ./cmd/wasm
	cp "$$($(TINYGO) env TINYGOROOT)/targets/wasm_exec.js" $(WASM_EXEC)

wasm-std: ## 標準 Go でも WASM がビルドできることを確かめる（成果物は使わない）
	mkdir -p bin
	cd core && GOOS=js GOARCH=wasm go build -o ../bin/core-std.wasm ./cmd/wasm

test: ## Go コアのテスト（標準 Go）
	cd core && go vet ./... && go test ./...

web-install:
	cd web && npm ci

dev: wasm ## 開発サーバー
	cd web && npm run dev

build: wasm ## 配信用ビルド（web/.cloudflare/output）
	cd web && npm run build

deploy: wasm ## Cloudflare Workers にデプロイ
	cd web && npm run deploy

clean:
	rm -rf bin web/.cloudflare $(WASM_OUT) $(WASM_EXEC)
