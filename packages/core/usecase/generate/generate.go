package generate

import (
	"errors"
	"fmt"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
type Result struct {
	Parts    []plate.Part
	Warnings []string
	// ロゴを受け取ったが、塗りの面積が残らず部品にできなかった
	LogoEmpty bool
	// ロゴの部品がなければ nil
	ColorChange *params.ColorChange
}

type Logo struct {
	Fills []outline.Fill
	// この外を捨てる。nil なら切り取らない
	Clip *outline.Rect
}

const (
	filamentBase = 1
	filamentLogo = 2
)

// TODO: 文字も押し出す
//
// logo が nil なら、ロゴの部品を作らない
func Plate(p params.Params, logo *Logo) (Result, error) {
	warnings, err := p.Validate()
	if err != nil {
		return Result{}, fmt.Errorf("invalid params: %w", err)
	}
	base, err := basePositions(p)
	if err != nil {
		return Result{}, err
	}
	res := Result{
		Parts:    []plate.Part{{Name: plate.PartBase, Filament: filamentBase, Positions: base}},
		Warnings: warnings,
	}
	if logo != nil {
		if err := res.addLogo(p, *logo); err != nil {
			return Result{}, err
		}
	}
	if p.Tab && p.RaiseMM != 0 {
		if err := res.addTab(p); err != nil {
			return Result{}, err
		}
	}
	return res, nil
}

func basePositions(p params.Params) ([]float32, error) {
	if p.Tab {
		positions, err := mesh.Extrude(outline.Region{{Outer: tabbedOutline(p)}}, 0, p.BaseMM)
		if err != nil {
			return nil, fmt.Errorf("extrude base: %w", err)
		}
		return positions, nil
	}
	// xy の中心を原点に置くので、幅と高さを原点の両側に半分ずつ振り分ける
	const half = 0.5
	halfW, halfH := p.WidthMM*half, p.HeightMM*half
	return mesh.Box(-halfW, -halfH, 0, halfW, halfH, p.BaseMM), nil
}

func (res *Result) addLogo(p params.Params, logo Logo) error {
	const (
		marginRatio = 0.1 // プレートの短い辺に対して
		sides       = 2
	)
	margins := min(p.WidthMM, p.HeightMM) * marginRatio * sides
	region, err := outline.Place(logo.Fills, logo.Clip, p.WidthMM-margins, p.HeightMM-margins)
	if errors.Is(err, outline.ErrNoArea) {
		res.LogoEmpty = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("place logo: %w", err)
	}
	if p.RaiseMM == 0 {
		return nil
	}
	positions, err := mesh.Extrude(region, p.BaseMM, p.BaseMM+p.RaiseMM)
	if err != nil {
		return fmt.Errorf("extrude logo: %w", err)
	}
	res.Parts = append(res.Parts, plate.Part{Name: plate.PartLogo, Filament: filamentLogo, Positions: positions})
	change, layerWarnings := p.ColorChange()
	res.ColorChange = &change
	res.Warnings = append(res.Warnings, layerWarnings...)
	return nil
}
