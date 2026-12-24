package font

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 1 回の Draw のあいだだけ使う
type reader struct {
	font *sfnt.Font
	buf  sfnt.Buffer
	// 1 em の、フォントの単位での長さ。ppem に渡すと、どの値もフォントの単位のまま返る
	em fixed.Int26_6
	// 折れ線と曲線のずれの上限（em）
	tolerance float64
	// 折れ線に使える残りの点の数
	points int
	// 字形のない文字があった
	missing bool
}

func newReader(f *sfnt.Font) *reader {
	return &reader{font: f, em: fixed.Int26_6(f.UnitsPerEm()), points: curve.MaxPoints}
}

func (r *reader) toEm(units fixed.Int26_6) float64 { return float64(units) / float64(r.em) }

// 位置と幅はフォントの単位
type line struct {
	glyphs []glyph
	width  fixed.Int26_6
	// カーニングの相手。なければ notdef
	previous sfnt.GlyphIndex
}

type glyph struct {
	index sfnt.GlyphIndex
	x     fixed.Int26_6
}

// 字形の番号 0 は、字形のない文字の代わりに出す箱（.notdef）
const notdef = sfnt.GlyphIndex(0)

// i 行目の文字を並べる線の高さ（em）
func baseline(i int) float64 {
	const pitch = 1.25 // 行送り
	return -pitch * float64(i)
}

// g の原点（em）。y は l の高さ
func (r *reader) origin(l line, g glyph, y float64) outline.Point {
	const half = 0.5
	return outline.Point{X: r.toEm(g.x) - r.toEm(l.width)*half, Y: y}
}

// 前後の空行は落とす
func (r *reader) lines(text string) ([]line, error) {
	rows := strings.Split(text, "\n")
	for len(rows) > 0 && strings.TrimSpace(rows[0]) == "" {
		rows = rows[1:]
	}
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	out := make([]line, len(rows))
	for i, row := range rows {
		for _, c := range row {
			if c == '\r' {
				continue
			}
			if err := r.put(&out[i], c); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// c を行の終わりに足す
func (r *reader) put(l *line, c rune) error {
	if c == '\t' {
		c = ' '
	}
	index, err := r.font.GlyphIndex(&r.buf, c)
	if err != nil {
		return fmt.Errorf("find the glyph of %U: %w", c, err)
	}
	space := unicode.IsSpace(c)
	if index == notdef {
		if space {
			l.width += r.blank(c)
			l.previous = notdef
		} else {
			r.missing = true
		}
		return nil
	}
	kern, err := r.kern(l.previous, index)
	if err != nil {
		return err
	}
	advance, err := r.font.GlyphAdvance(&r.buf, index, r.em, font.HintingNone)
	if err != nil {
		return fmt.Errorf("read the width of glyph %d: %w", index, err)
	}
	if !space {
		l.glyphs = append(l.glyphs, glyph{index: index, x: l.width + kern})
	}
	l.width += kern + advance
	l.previous = index
	return nil
}

// フォントに字形のない空白の送り
func (r *reader) blank(c rune) fixed.Int26_6 {
	const (
		ideographicSpace = 0x3000
		half             = 2
	)
	if c == ideographicSpace {
		return r.em
	}
	return r.em / half
}

func (r *reader) kern(previous, index sfnt.GlyphIndex) (fixed.Int26_6, error) {
	if previous == notdef {
		return 0, nil
	}
	kern, err := r.font.Kern(&r.buf, previous, index, r.em, font.HintingNone)
	if err != nil && !errors.Is(err, sfnt.ErrNotFound) {
		return 0, fmt.Errorf("read the kerning of glyph %d: %w", index, err)
	}
	return kern, nil
}
