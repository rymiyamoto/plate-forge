package main

import (
	"fmt"
	"os"
	"time"

	"github.com/rymiyamoto/plate-forge/spike/wasm-core/core"
)

var after func()

func main() {
	font, _ := os.ReadFile(os.Args[1])
	t := time.Now()
	stl, n, err := core.Generate(core.Params{SVGPath: core.SampleSVG, Text: os.Args[2], Font: font, TextMM: 8,
		PlateW: 170, PlateH: 100, BaseZ: 2.6, RaiseZ: 1.6, OutlineMM: 1.5})
	if err != nil {
		panic(err)
	}
	fmt.Printf("tris=%d bytes=%d time=%v\n", n, len(stl), time.Since(t))
	os.WriteFile("out.stl", stl, 0o644)
	after()
}

func init() { after = write3mf }

func write3mf() {
	b, r := core.Index(core.LastBase), core.Index(core.LastRaised)
	os.WriteFile("plate_A_parts.3mf", core.Write3MFBambu(b, r, 5, 40, false), 0o644)
	os.WriteFile("plate_B_parts_bambumeta.3mf", core.Write3MFBambu(b, r, 5, 40, true), 0o644)
	os.WriteFile("plate_C_standard_colors.3mf", core.Write3MFStandard(b, r, 5, 40), 0o644)
}
