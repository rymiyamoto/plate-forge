//go:build js && wasm && gccheck

package main

// 手元の go でビルドできず gomu が変異をすべて失敗と数えるので、ここには import だけを書く
import _ "github.com/rymiyamoto/plate-forge/packages/core/cmd/wasm/internal/gcprobe"
