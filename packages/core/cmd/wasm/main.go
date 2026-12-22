//go:build js && wasm

// Web Worker で動かす前提。
//
//	generate(paramsJSON: string, svg?: Uint8Array) =>
//	  { parts: { name: string, filament: number, positions: Float32Array }[], warnings: string[] }
//	  | { error: string }
//	version(): string
//
// paramsJSON で省略した項目は既定値になり、null・知らないキーなどはエラーになる。
// TinyGo の panic と、JS 側で投げる入力（Object.create(Uint8Array.prototype) など）は例外になる。
// 例外のあとはメモリの状態を保証しないので、呼び出し側は Worker を作り直す
package main

import (
	// 消すと WASM が約 0.12 MB 増える（TinyGo 0.42.0）。初期化は import をたどる順で決まり、fmt より先に unicode に
	// 着かないと、unicode の表がビルド時に片付かずに残る
	_ "bytes"
	"errors"
	"syscall/js"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

const version = "0.0.0"

func main() {
	api := newObject()
	api.Set("generate", js.FuncOf(generateFunc))
	api.Set("version", js.FuncOf(func(js.Value, []js.Value) any { return version }))
	js.Global().Set("plateForge", api)
	select {}
}

func generateFunc(_ js.Value, args []js.Value) any {
	// TinyGo 0.42 は wasm で recover できず、panic はそのまま例外になる
	return wasmapi.Recover(func() any { return generateJS(args) }, generateError)
}

func generateJS(args []js.Value) any {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return generateError("paramsJSON (string) is required")
	}
	p, err := wasmapi.ParseParams(args[0].String())
	if err != nil {
		return generateError(err.Error())
	}
	svg, err := svgArg(args[1:])
	if err != nil {
		return generateError(err.Error())
	}

	res, err := generate.Plate(p)
	if err != nil {
		return generateError(err.Error())
	}
	res.Warnings = wasmapi.AppendSVGWarning(res.Warnings, svg)
	return resultJS(res)
}

// 省略・undefined・null は SVG なし
func svgArg(rest []js.Value) ([]byte, error) {
	if len(rest) == 0 || rest[0].IsUndefined() || rest[0].IsNull() {
		return nil, nil
	}
	v := rest[0]
	// Uint8Array 以外を CopyBytesToGo に渡すと panic する
	if !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, errors.New("svg must be a Uint8Array")
	}
	// 送り出し済み（detached）の配列は長さ 0 で、CopyBytesToGo に渡すと例外になる
	n := v.Get("length").Int()
	if n <= 0 {
		return nil, nil
	}
	svg := make([]byte, n)
	js.CopyBytesToGo(svg, v)
	return svg, nil
}

func resultJS(res generate.Result) js.Value {
	parts := js.Global().Get("Array").New(len(res.Parts))
	for i, part := range res.Parts {
		o := newObject()
		o.Set("name", part.Name)
		o.Set("filament", part.Filament)
		o.Set("positions", float32Array(part.Positions))
		parts.SetIndex(i, o)
	}
	warnings := js.Global().Get("Array").New(len(res.Warnings))
	for i, w := range res.Warnings {
		warnings.SetIndex(i, w)
	}
	out := newObject()
	out.Set("parts", parts)
	out.Set("warnings", warnings)
	return out
}

// Worker と smoke は "generate: " で始まる文言でエラーの種類を見分ける
func generateError(msg string) any {
	o := newObject()
	o.Set("error", "generate: "+msg)
	return o
}

func newObject() js.Value {
	return js.Global().Get("Object").New()
}

// WASM のメモリのビューでなく、転送できる新しい配列を返す
func float32Array(v []float32) js.Value {
	b := wasmapi.Float32Bytes(v)
	u8 := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u8, b)
	return js.Global().Get("Float32Array").New(u8.Get("buffer"))
}
