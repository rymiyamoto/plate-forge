package generate

import (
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
	// 文字を受け取ったが、面積が残らず部品にできなかった
	TextEmpty bool
	// ロゴと文字のどちらの部品もなければ nil
	ColorChange *params.ColorChange
}

type Logo struct {
	Fills []outline.Fill
	// この外を捨てる。nil なら切り取らない
	Clip *outline.Rect
}

const (
	filamentBase = 1
	filamentLogo = 2 // 文字も同じ
)

// 文字のないプレート
func Plate(p params.Params, logo *Logo) (Result, error) { return PlateWithText(p, logo, nil) }

// logo と text は、nil なら部品を作らない
func PlateWithText(p params.Params, logo *Logo, text *Text) (Result, error) {
	warnings, err := validate(p, text)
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
	if logo != nil || text != nil {
		if err := res.addRaised(p, logo, text); err != nil {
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

func validate(p params.Params, text *Text) ([]string, error) {
	warnings, err := p.Validate()
	if err == nil && text != nil {
		err = p.ValidateText()
	}
	return warnings, err //nolint:wrapcheck // 呼び出し側が invalid params で包む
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
