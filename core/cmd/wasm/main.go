//go:build js && wasm

// Command wasm は globalThis.plateForge にコアの API を置く。Web Worker で動かす前提。
//
//	generate(paramsJSON: string, svg?: Uint8Array) =>
//	  { parts: { name: string, filament: number, positions: Float32Array }[], warnings: string[] }
//	  | { error: string }
//	version(): string
//
// paramsJSON は省略した項目が既定値になり、null・知らないキーなどはエラーになる。
// TinyGo の panic と、JS 側で投げる入力（Object.create(Uint8Array.prototype) など）は例外になる。
// 例外のあとはメモリの状態を保証しないので、呼び出し側は Worker を作り直す
package main

import (
	"fmt"
	"syscall/js"

	"github.com/rymiyamoto/plate-forge/core/plate"
	"github.com/rymiyamoto/plate-forge/core/wasmapi"
)

const version = "0.0.0"

func main() {
	api := js.Global().Get("Object").New()
	api.Set("generate", js.FuncOf(generate))
	api.Set("version", js.FuncOf(func(js.Value, []js.Value) any { return version }))
	js.Global().Set("plateForge", api)
	select {}
}

func generate(_ js.Value, args []js.Value) (result any) {
	// 標準 Go では panic が JS へ抜けるとランタイムが止まり、以後の呼び出しがすべて失敗するので error で返す。
	// TinyGo 0.42 は wasm で recover できず、この defer は効かない
	defer func() {
		if r := recover(); r != nil {
			result = errorResult(fmt.Sprintf("generate: internal error: %v", r))
		}
	}()

	if len(args) < 1 || args[0].Type() != js.TypeString {
		return errorResult("generate: paramsJSON (string) is required")
	}
	p, err := wasmapi.ParseParams(args[0].String())
	if err != nil {
		return errorResult("generate: " + err.Error())
	}
	var svg []byte
	if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
		// CopyBytesToGo は Uint8Array 以外だと panic する
		if !args[1].InstanceOf(js.Global().Get("Uint8Array")) {
			return errorResult("generate: svg must be a Uint8Array")
		}
		svg = make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(svg, args[1])
	}

	res, err := plate.Generate(p, svg)
	if err != nil {
		return errorResult("generate: " + err.Error())
	}

	parts := js.Global().Get("Array").New(len(res.Parts))
	for i, part := range res.Parts {
		o := js.Global().Get("Object").New()
		o.Set("name", part.Name)
		o.Set("filament", part.Filament)
		o.Set("positions", float32Array(part.Positions))
		parts.SetIndex(i, o)
	}
	warnings := js.Global().Get("Array").New(len(res.Warnings))
	for i, w := range res.Warnings {
		warnings.SetIndex(i, w)
	}
	out := js.Global().Get("Object").New()
	out.Set("parts", parts)
	out.Set("warnings", warnings)
	return out
}

func errorResult(msg string) any {
	o := js.Global().Get("Object").New()
	o.Set("error", msg)
	return o
}

// float32Array は WASM のメモリのビューでなく、転送できる新しい配列を返す
func float32Array(v []float32) js.Value {
	b := wasmapi.Float32Bytes(v)
	u8 := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u8, b)
	return js.Global().Get("Float32Array").New(u8.Get("buffer"))
}
