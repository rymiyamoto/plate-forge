//go:build js && wasm

// Web Worker で動かす前提。
//
//	generate(paramsJSON: string, logo?: Uint8Array) =>
//	  { parts: { name: string, filament: number, positions: Float32Array }[], warnings: string[],
//	    colorChange?: { heightMm: number, gcode: string } }
//	  | { error: string }
//	export(format: "stl" | "3mf" | "stand", paramsJSON: string, logo?: Uint8Array) =>
//	  { data: Uint8Array } | { error: string }
//	setFont(font: Uint8Array) => {} | { error: string }
//	version(): string
//
// paramsJSON で省略した項目は既定値になり、null・知らないキーなどはエラーになる。
// colorChange は単色機で 2 色目に替える層で、部品 logo と text のどちらもなければ付かない。
// paramsJSON の tab（true か false）を true にすると、部品 base の下辺に台座へ差すタブが付く。
// 形式 stand はその台座の STL で、形を変えるのは paramsJSON の heightMm だけ（ほかの項目も誤りはエラーになり、
// logo は読まない）。
// logo は SVG か PNG のファイルの中身で、先頭のバイトで見分ける。塗りの図形か画像の盛り上げる所が、
// 土台の上の部品 logo になる。なければ警告を付けて土台だけを返し、読めなければエラーになる。
// PNG のどこを盛り上げるかは、paramsJSON の logoArea で選ぶ。"dark"（濃い所）・"different"（背景と違う色）と、
// 絵から決める "auto" がある。SVG に埋め込んだ画像は、いつも濃い所。
// paramsJSON の text（改行は \n）は、部品 text になってロゴの下に並ぶ。ロゴと同じ層に載るので、色替えは両方で 1 回。
// 字形は setFont で渡した TTF か OTF から取る。フォントは次に渡すまで残り、読めなければ前のものを残す。
// TinyGo の panic と、JS 側で例外を投げる入力（Object.create(Uint8Array.prototype) など）は例外になる。
// 例外のあとはメモリの状態を保証しないので、呼び出し側は Worker を作り直す
package main

import (
	// 消すと WASM が約 0.12 MB 増える（TinyGo 0.42.0）。初期化は import をたどる順で決まり、fmt より先に unicode が
	// 読み込まれないと、unicode の表の初期化がビルド時に済まず、表が WASM に残る
	_ "bytes"
	"errors"
	"syscall/js"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/gcode"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/wasmapi"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

const version = "0.0.0"

func main() {
	core := new(wasmapi.Core)
	api := newObject()
	api.Set("generate", handler(core, generateJS))
	api.Set("export", handler(core, exportJS))
	api.Set("setFont", handler(core, setFontJS))
	api.Set("version", js.FuncOf(func(js.Value, []js.Value) any { return version }))
	js.Global().Set("plateForge", api)
	select {}
}

// TinyGo 0.42 は wasm で recover できず、panic はそのまま例外になる
func handler(core *wasmapi.Core, f func(*wasmapi.Core, []js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		return wasmapi.Recover(func() any { return f(core, args) }, generateError)
	})
}

func generateJS(core *wasmapi.Core, args []js.Value) any {
	paramsJSON, logo, err := inputArgs(args)
	if err != nil {
		return generateError(err.Error())
	}
	res, err := core.Generate(paramsJSON, logo)
	if err != nil {
		return generateError(err.Error())
	}
	return resultJS(res)
}

func exportJS(core *wasmapi.Core, args []js.Value) any {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return generateError("format (string) is required")
	}
	paramsJSON, logo, err := inputArgs(args[1:])
	if err != nil {
		return generateError(err.Error())
	}
	data, err := core.Export(args[0].String(), paramsJSON, logo)
	if err != nil {
		return generateError(err.Error())
	}
	out := newObject()
	out.Set("data", uint8Array(data))
	return out
}

func setFontJS(core *wasmapi.Core, args []js.Value) any {
	if len(args) < 1 {
		return generateError("font (Uint8Array) is required")
	}
	data, err := bytesArg("font", args[0])
	if err == nil {
		err = core.SetFont(data)
	}
	if err != nil {
		return generateError(err.Error())
	}
	return newObject()
}

func inputArgs(args []js.Value) (string, []byte, error) {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return "", nil, errors.New("paramsJSON (string) is required")
	}
	logo, err := logoArg(args[1:])
	if err != nil {
		return "", nil, err
	}
	return args[0].String(), logo, nil
}

// 省略・undefined・null はロゴなし
func logoArg(rest []js.Value) ([]byte, error) {
	if len(rest) == 0 || rest[0].IsUndefined() || rest[0].IsNull() {
		return nil, nil
	}
	return bytesArg("logo", rest[0])
}

func bytesArg(name string, v js.Value) ([]byte, error) {
	// Uint8Array 以外を CopyBytesToGo に渡すと panic する
	if !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, errors.New(name + " must be a Uint8Array")
	}
	// 転送済み（detached）の配列は長さ 0 で、CopyBytesToGo に渡すと例外になる
	n := v.Get("length").Int()
	if n <= 0 {
		return nil, nil
	}
	data := make([]byte, n)
	js.CopyBytesToGo(data, v)
	return data, nil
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
	if c := res.ColorChange; c != nil {
		change := newObject()
		change.Set("heightMm", c.TopMM())
		change.Set("gcode", gcode.PauseLine(*c))
		out.Set("colorChange", change)
	}
	return out
}

// Worker と画面と smoke は "generate: " で始まる文言でエラーの種類を見分けるので、書き出しでも同じにする
func generateError(msg string) any {
	o := newObject()
	o.Set("error", "generate: "+msg)
	return o
}

func newObject() js.Value {
	return js.Global().Get("Object").New()
}

func float32Array(v []float32) js.Value {
	return js.Global().Get("Float32Array").New(uint8Array(wasmapi.Float32Bytes(v)).Get("buffer"))
}

// WASM のメモリのビューでなく、転送できる新しい配列を返す
func uint8Array(b []byte) js.Value {
	u8 := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u8, b)
	return u8
}
