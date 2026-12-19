#!/usr/bin/env bash
# Spike: build the same core with standard Go and TinyGo, then benchmark in Node.
# Needs Go 1.25.x (TinyGo 0.40 supports Go 1.19–1.25) and TinyGo 0.40+.
set -euo pipefail
cd "$(dirname "$0")"
FONT=${1:?usage: ./build.sh path/to/font.ttf}
mkdir -p out
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o out/std.wasm ./cmd/wasm
tinygo build -target wasm -opt=2 -no-debug -o out/tiny.wasm ./cmd/wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" out/std_exec.js
cp "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" out/tiny_exec.js
for f in out/*.wasm; do printf '%s raw=%s gzip=%s\n' "$f" "$(wc -c <"$f")" "$(gzip -9 -c "$f" | wc -c)"; done
node bench.cjs "$PWD/out/std_exec.js" "$PWD/out/std.wasm" "$FONT"
node bench.cjs "$PWD/out/tiny_exec.js" "$PWD/out/tiny.wasm" "$FONT"
