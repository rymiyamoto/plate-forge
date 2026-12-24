package font

import (
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 刷り上がりでの、折れ線と曲線のずれの上限。ノズル 0.4 mm の 1/10 より小さく、画数の多い漢字を 200 文字
// 170 mm 角に置いても curve.MaxPoints に収まる（0.02 mm では超えるフォントがある）
const flatnessMM = 0.03

// 折れ線と曲線のずれの上限（em）。空白は範囲に含めない。
// 範囲は曲線の端の点だけで測るので実際より狭いことがあり、そのぶんは細かくなる
func (r *reader) toleranceFor(lines []line, size Size) (float64, error) {
	box := outline.Rect{MinX: math.Inf(1), MinY: math.Inf(1), MaxX: math.Inf(-1), MaxY: math.Inf(-1)}
	for i, l := range lines {
		for _, g := range l.glyphs {
			segments, err := r.load(g.index)
			if err != nil {
				return 0, err
			}
			origin := r.origin(l, g, baseline(i))
			for _, s := range segments {
				p := r.piece(s, origin, origin).End
				box.MinX, box.MaxX = min(box.MinX, p.X), max(box.MaxX, p.X)
				box.MinY, box.MaxY = min(box.MinY, p.Y), max(box.MaxY, p.Y)
			}
		}
	}
	// 点がなければ幅も高さも -Inf なので、0 にして縮めないことにする
	emMM := min(size.EmMM, size.WidthMM/max(box.MaxX-box.MinX, 0), size.HeightMM/max(box.MaxY-box.MinY, 0))
	return flatnessMM / emMM, nil
}
