//go:build js && wasm

// Command wasm はコアを JavaScript から呼べるようにする。
// TinyGo でビルドし、生成で UI を止めないよう Web Worker の中で動かす前提。
//
// globalThis.plateForge に次を置く:
//
//	generate(paramsJSON: string, svg?: Uint8Array) =>
//	  { parts: { name: string, filament: number, positions: Float32Array }[], warnings: string[] }
//	  | { error: string }
//	version(): string
//
// paramsJSON の読み方は params.Parse のとおり（省略した項目は既定値、それ以外の崩れた入力はエラー）。
// 次の場合は戻り値でなく例外になるので、呼び出し側は例外も受ける（generate の中の説明を参照）:
//   - TinyGo のビルドで、内部で panic したとき
//   - JS 側で TypeError などを投げる入力（Object.create(Uint8Array.prototype) は Uint8Array の検査を通るが、length を読むと投げる）
package main

import (
	"fmt"
	"math"
	"syscall/js"

	"github.com/rymiyamoto/plate-forge/core/params"
	"github.com/rymiyamoto/plate-forge/core/plate"
)

const version = "0.0.0"

func main() {
	api := js.Global().Get("Object").New()
	api.Set("generate", js.FuncOf(generate))
	api.Set("version", js.FuncOf(func(js.Value, []js.Value) any { return version }))
	js.Global().Set("plateForge", api)
	// コールバックを受け続けるために main を終わらせない
	select {}
}

func generate(_ js.Value, args []js.Value) (result any) {
	// 標準 Go では、panic が JS へ抜けるとランタイムが止まり以後の呼び出しがすべて失敗するので、error として返す。
	// TinyGo 0.42 は wasm で recover に対応しておらず、この defer は効かない。
	// panic は generate から RuntimeError として投げられ、その後のメモリの状態は保証されないので、
	// 呼び出し側は例外を受けたら Worker ごと作り直す
	defer func() {
		if r := recover(); r != nil {
			result = errorResult(fmt.Sprintf("generate: internal error: %v", r))
		}
	}()

	if len(args) < 1 || args[0].Type() != js.TypeString {
		return errorResult("generate: paramsJSON (string) is required")
	}
	p, err := params.Parse([]byte(args[0].String()))
	if err == nil {
		// Generate の中でも検査するが、値の誤りもここで invalid params として返し、エラー文の形をそろえる
		_, err = p.Validate()
	}
	if err != nil {
		return errorResult("generate: invalid params: " + err.Error())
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

// WASM はリトルエンディアンで、Float32Array は実行環境のバイト順で読む。
// 対象はリトルエンディアンの環境（ブラウザと主な Node）なので、バイト列のまま渡す
func float32Array(v []float32) js.Value {
	b := make([]byte, len(v)*4)
	for i, f := range v {
		u := math.Float32bits(f)
		b[i*4] = byte(u)
		b[i*4+1] = byte(u >> 8)
		b[i*4+2] = byte(u >> 16)
		b[i*4+3] = byte(u >> 24)
	}
	u8 := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u8, b)
	return js.Global().Get("Float32Array").New(u8.Get("buffer"))
}
