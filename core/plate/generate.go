// Package plate はプレートの各色の立体を組み立てる。
// TinyGo で WASM にするため、syscall/js には依存させない
package plate

import (
	"github.com/rymiyamoto/plate-forge/core/mesh"
	"github.com/rymiyamoto/plate-forge/core/params"
)

// Part はプレートの 1 色分の立体
type Part struct {
	Name string
	// Filament は Bambu Studio の extruder 番号に合わせて 1 始まり
	Filament int
	// Positions は mesh.Box と同じ並びで、底面が z=0、xy の中心が原点。3MF に書くときは正の象限へ動かす
	Positions []float32
}

const PartBase = "base"

// WarnSVGNotSupported は、SVG をまだ押し出していないことを表す警告コード。実装したら消す
const WarnSVGNotSupported = "svg_not_supported"

// Result の Warnings は、警告がなければ nil でなく空
type Result struct {
	Parts    []Part
	Warnings []string
}

// Generate はプレートの立体を作る。
// TODO: 土台の上にロゴ（SVG）と文字を押し出す。今は土台だけ
func Generate(p params.Params, svg []byte) (Result, error) {
	warnings, err := p.Validate()
	if err != nil {
		return Result{}, err
	}
	if len(svg) > 0 {
		warnings = append(warnings, WarnSVGNotSupported)
	}
	base := Part{
		Name:      PartBase,
		Filament:  1,
		Positions: mesh.Box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM),
	}
	return Result{Parts: []Part{base}, Warnings: warnings}, nil
}
