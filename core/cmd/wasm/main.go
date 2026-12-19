//go:build js && wasm

// Command wasm exposes the core to JavaScript. It is built with TinyGo and
// runs inside a Web Worker (see web/src/worker/core.worker.ts).
//
// JS API (set on globalThis.plateForge):
//
//	generate(paramsJSON: string, svg?: Uint8Array) =>
//	  { parts: { name: string, filament: number, positions: Float32Array }[], warnings: string[] }
//	  | { error: string }
//	version(): string
package main

import (
	"encoding/json"
	"math"
	"syscall/js"

	"github.com/rymiyamoto/plate-forge/core/plate"
)

const version = "0.0.0"

func main() {
	api := js.Global().Get("Object").New()
	api.Set("generate", js.FuncOf(generate))
	api.Set("version", js.FuncOf(func(js.Value, []js.Value) any { return version }))
	js.Global().Set("plateForge", api)
	select {}
}

func generate(_ js.Value, args []js.Value) any {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return errorResult("generate: paramsJSON (string) is required")
	}
	p := plate.DefaultParams()
	if err := json.Unmarshal([]byte(args[0].String()), &p); err != nil {
		return errorResult("generate: invalid params: " + err.Error())
	}
	var svg []byte
	if len(args) > 1 && args[1].Truthy() {
		svg = make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(svg, args[1])
	}

	res, err := plate.Generate(p, svg)
	if err != nil {
		return errorResult(err.Error())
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

// float32Array copies v into a new JS Float32Array (little-endian, as WASM is).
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
