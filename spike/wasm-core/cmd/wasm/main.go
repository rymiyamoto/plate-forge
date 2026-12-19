//go:build js && wasm

package main

import (
	"syscall/js"
	"time"

	"github.com/rymiyamoto/plate-forge/spike/wasm-core/core"
)

func main() {
	js.Global().Set("pfGenerate", js.FuncOf(func(this js.Value, args []js.Value) any {
		fontJS := args[1]
		font := make([]byte, fontJS.Get("length").Int())
		js.CopyBytesToGo(font, fontJS)
		t := time.Now()
		stl, n, err := core.Generate(core.Params{SVGPath: core.SampleSVG, Text: args[0].String(), Font: font, TextMM: 8,
			PlateW: 170, PlateH: 100, BaseZ: 2.6, RaiseZ: 1.6, OutlineMM: 1.5})
		if err != nil {
			return js.ValueOf(err.Error())
		}
		out := js.Global().Get("Uint8Array").New(len(stl))
		js.CopyBytesToJS(out, stl)
		res := js.Global().Get("Object").New()
		res.Set("stl", out)
		res.Set("tris", n)
		res.Set("goMs", float64(time.Since(t).Microseconds())/1000)
		return res
	}))
	select {}
}
