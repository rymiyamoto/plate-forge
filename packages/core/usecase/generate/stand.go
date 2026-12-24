package generate

import (
	"fmt"
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

// プレートの下辺の中央から -Y へ伸びるタブ
func tabOutline(p params.Params) []outline.GridPoint {
	x, top := halfGrid(params.TabWidthMM), -halfGrid(p.HeightMM)
	bottom := top - toGrid(params.TabLengthMM)
	return []outline.GridPoint{{X: -x, Y: bottom}, {X: x, Y: bottom}, {X: x, Y: top}, {X: -x, Y: top}}
}

// プレートとタブをひと続きにした外周
func tabbedOutline(p params.Params) []outline.GridPoint {
	tab, body := tabOutline(p), centered(p.WidthMM, p.HeightMM)
	if tab[1].X == body[1].X {
		// 幅がタブと重なるので肩がなく、縦に伸びた 1 つの四角になる
		return slices.Concat(tab[:2], body[2:])
	}
	return slices.Concat(tab[:3], body[1:], body[:1], tab[3:])
}

// タブを差す台座。底面が z=0 で、スロットは上に開く
func Stand() ([]float32, error) {
	slot := centered(params.SlotLengthMM, params.SlotWidthMM)
	slices.Reverse(slot)
	shape := outline.Polygon{
		Outer: centered(params.StandWidthMM, params.StandDepthMM), Holes: [][]outline.GridPoint{slot},
	}
	positions, err := mesh.Pocket(shape, 0, params.StandFloorMM, params.StandHeightMM)
	if err != nil {
		return nil, fmt.Errorf("extrude stand: %w", err)
	}
	return positions, nil
}

// 原点を中心にした四角。左下から反時計回り
func centered(width, height float64) []outline.GridPoint {
	x, y := halfGrid(width), halfGrid(height)
	return []outline.GridPoint{{X: -x, Y: -y}, {X: x, Y: -y}, {X: x, Y: y}, {X: -x, Y: y}}
}

func halfGrid(mm float64) int64 {
	const half = 0.5
	return toGrid(mm * half)
}

func toGrid(mm float64) int64 { return int64(math.Round(mm * outline.GridPerMM)) }
