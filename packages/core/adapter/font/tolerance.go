package font

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

// 刷り上がりでの、折れ線と曲線のずれの上限。ノズル 0.4 mm の 1/10 より小さく、画数の多い漢字を混ぜた
// 200 文字を 170 mm 角に置いても curve.MaxPoints に収まる（「鬱」のような字ばかりだと超える）
const flatnessMM = 0.03

// 線と曲線の端の点（em）。空白の分は含めない
func (r *reader) ends(lines []line) (outline.Ring, error) {
	var out outline.Ring
	for i, l := range lines {
		for _, g := range l.glyphs {
			segments, err := r.load(g.index)
			if err != nil {
				return nil, err
			}
			origin := r.origin(l, g, baseline(i))
			for _, s := range segments {
				out = append(out, r.piece(s, origin, origin).End)
			}
		}
	}
	return out, nil
}

// 折れ線と曲線のずれの上限（em）。
// 範囲は曲線の端の点だけで測るので実際より狭いことがあり、そのぶんは細かくなる
func tolerance(ends outline.Ring, size Size) float64 {
	box := outline.BoundsOf([]outline.Ring{ends})
	// 点がなければ幅も高さも -Inf なので、0 にして縮めないことにする
	emMM := min(size.EmMM, size.WidthMM/max(box.MaxX-box.MinX, 0), size.HeightMM/max(box.MaxY-box.MinY, 0))
	return flatnessMM / emMM
}
