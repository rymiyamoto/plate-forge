// TTF と OTF の字形を、プレートに載せる塗りにする。横書きで、カーニングだけを効かせる
package font

import (
	"errors"
	"fmt"

	"golang.org/x/image/font/sfnt"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 画面が文言に置き換える
const (
	// 字形のない文字を省いた
	WarnMissingGlyphs = "text_missing_glyphs"
	// 異体字の指定を読み飛ばし、普通の字形にした
	WarnVariationIgnored = "text_variation_ignored"
)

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

// 文字を置くときの、1 em の大きさの上限と、収める範囲。入らなければ、縦横比を保って縮めて置く前提で見積もる
type Size struct{ EmMM, WidthMM, HeightMM float64 }

// 各行を中央でそろえる。行の幅は、空白も含めた字送りの和で測る
func (f *Font) Draw(text string, size Size) (Drawing, error) {
	r := newReader(f.sfnt)
	lines, err := r.lines(text)
	if err != nil {
		return Drawing{}, err
	}
	ends, err := r.ends(lines)
	if err != nil {
		return Drawing{}, err
	}
	r.tolerance = tolerance(ends, size)
	var out Drawing
	for i, l := range lines {
		fills, err := r.draw(l, baseline(i))
		if err != nil {
			return Drawing{}, err
		}
		out.Fills = append(out.Fills, fills...)
	}
	if r.missing {
		out.Warnings = append(out.Warnings, WarnMissingGlyphs)
	}
	if r.varied {
		out.Warnings = append(out.Warnings, WarnVariationIgnored)
	}
	return out, nil
}

func (r *reader) draw(l line, y float64) ([]outline.Fill, error) {
	var fills []outline.Fill
	for _, g := range l.glyphs {
		fill, err := r.fill(g.index, r.origin(l, g, y))
		if err != nil {
			return nil, err
		}
		if len(fill.Rings) > 0 {
			fills = append(fills, fill)
			r.varied = r.varied || g.varied
		}
	}
	return fills, nil
}
