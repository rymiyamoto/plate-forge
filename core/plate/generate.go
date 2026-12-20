// TinyGo で WASM にするので syscall/js に依存させない
package plate

import (
	"github.com/rymiyamoto/plate-forge/core/mesh"
	"github.com/rymiyamoto/plate-forge/core/params"
)

type Part struct {
	Name string
	// Bambu Studio の extruder 番号に合わせて 1 始まり
	Filament int
	// mesh.Box と同じ並び。底面が z=0、xy の中心が原点で、3MF に書くときは正の象限へ動かす
	Positions []float32
}

const PartBase = "base"

// SVG を実装したら消す
const WarnSVGNotSupported = "svg_not_supported"

// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
type Result struct {
	Parts    []Part
	Warnings []string
}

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
