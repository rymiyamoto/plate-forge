// TTF と OTF の字形を、プレートに載せる塗りにする。横書きで、カーニングだけを効かせる
package font

import (
	"errors"
	"fmt"

	"golang.org/x/image/font/sfnt"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 字形のない文字を省いた。画面が文言に置き換える
const WarnMissingGlyphs = "text_missing_glyphs"

// フォントは読めていて、文字を減らせば直る
var ErrTooComplex = fmt.Errorf("text is too complex: more than %d points", curve.MaxPoints)

var errNoMove = errors.New("glyph does not start with a move")

type Font struct{ sfnt *sfnt.Font }

// 読めた Font は data を参照し続けるので、呼び出し側は書き換えないこと
func Parse(data []byte) (*Font, error) {
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	return &Font{sfnt: f}, nil
}

type Drawing struct {
	// 単位は em（全角 1 文字ぶんの正方形の一辺）。空白と、輪のない字形の分はない
	Fills    []outline.Fill
	Warnings []string
}

// 各行を中央でそろえる。行の幅は、空白も含めた字送りの和で測る
func (f *Font) Draw(text string) (Drawing, error) {
	r := newReader(f.sfnt)
	lines, err := r.lines(text)
	if err != nil {
		return Drawing{}, err
	}
	// 文字の塊の長辺。1 行の高さは 1 em とみなす
	size := float64(len(lines))
	for _, l := range lines {
		size = max(size, r.toEm(l.width))
	}
	r.tolerance = curve.Tolerance(size)
	var out Drawing
	for i, l := range lines {
		const pitch = 1.25 // 行送り
		fills, err := r.draw(l, -pitch*float64(i))
		if err != nil {
			return Drawing{}, err
		}
		out.Fills = append(out.Fills, fills...)
	}
	if r.missing {
		out.Warnings = append(out.Warnings, WarnMissingGlyphs)
	}
	return out, nil
}

func (r *reader) draw(l line, y float64) ([]outline.Fill, error) {
	const half = 0.5
	start := -r.toEm(l.width) * half
	var fills []outline.Fill
	for _, g := range l.glyphs {
		fill, err := r.fill(g.index, outline.Point{X: start + r.toEm(g.x), Y: y})
		if err != nil {
			return nil, err
		}
		if len(fill.Rings) > 0 {
			fills = append(fills, fill)
		}
	}
	return fills, nil
}
