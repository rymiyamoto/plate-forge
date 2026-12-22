package generate

import (
	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
type Result struct {
	Parts    []plate.Part
	Warnings []string
}

// TODO: 土台の上にロゴ（SVG）と文字を押し出す。今は土台だけ
func Plate(p params.Params) (Result, error) {
	warnings, err := p.Validate()
	if err != nil {
		return Result{}, invalidParamsError{err: err}
	}
	// xy の中心を原点に置くので、幅と高さを原点の両側に半分ずつ振り分ける
	const half = 0.5
	halfW, halfH := p.WidthMM*half, p.HeightMM*half
	base := plate.Part{
		Name:      plate.PartBase,
		Filament:  1,
		Positions: mesh.Box(-halfW, -halfH, 0, halfW, halfH, p.BaseMM),
	}
	return Result{Parts: []plate.Part{base}, Warnings: warnings}, nil
}

// [fmt.Errorf] の %w で包むと TinyGo の WASM が約 0.12 MB 増える（0.42.0）ので、小さな型で包む
type invalidParamsError struct {
	err error
}

func (e invalidParamsError) Error() string { return "invalid params: " + e.err.Error() }

func (e invalidParamsError) Unwrap() error { return e.err }
