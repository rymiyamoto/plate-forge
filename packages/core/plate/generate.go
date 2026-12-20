// TinyGo で WASM にするので syscall/js に依存させない
package plate

import (
	"github.com/rymiyamoto/plate-forge/packages/core/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/params"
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
		return Result{}, invalidParamsError{err: err}
	}
	if len(svg) > 0 {
		warnings = append(warnings, WarnSVGNotSupported)
	}
	// xy の中心を原点に置くので、幅と高さを原点の両側に半分ずつ振り分ける
	const half = 0.5
	halfW, halfH := p.WidthMM*half, p.HeightMM*half
	base := Part{
		Name:      PartBase,
		Filament:  1,
		Positions: mesh.Box(-halfW, -halfH, 0, halfW, halfH, p.BaseMM),
	}
	return Result{Parts: []Part{base}, Warnings: warnings}, nil
}

// [fmt.Errorf] の %w で包むと TinyGo の WASM が約 0.12 MB 増える（0.42.0）ので、小さな型で包む
type invalidParamsError struct {
	err error
}

func (e invalidParamsError) Error() string { return "invalid params: " + e.err.Error() }

func (e invalidParamsError) Unwrap() error { return e.err }
