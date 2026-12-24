package font

import (
	"fmt"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 返した segments は、次に r.buf を使うまで有効
func (r *reader) load(index sfnt.GlyphIndex) (sfnt.Segments, error) {
	segments, err := r.font.LoadGlyph(&r.buf, index, r.em, nil)
	if err != nil {
		return nil, fmt.Errorf("read glyph %d: %w", index, err)
	}
	return segments, nil
}

// 字形の原点を origin（em）に置く
func (r *reader) fill(index sfnt.GlyphIndex, origin outline.Point) (outline.Fill, error) {
	segments, err := r.load(index)
	if err != nil {
		return outline.Fill{}, err
	}
	// 輪が重なる字形もあるので、nonzero で塗る
	out := outline.Fill{Rule: outline.NonZero, Tolerance: r.tolerance}
	for _, s := range segments {
		if s.Op == sfnt.SegmentOpMoveTo {
			if err := r.take(1); err != nil {
				return outline.Fill{}, err
			}
			out.Rings = append(out.Rings, outline.Ring{r.place(s.Args[0], origin)})
			continue
		}
		last := len(out.Rings) - 1
		if last < 0 {
			return outline.Fill{}, fmt.Errorf("read glyph %d: %w", index, errNoMove)
		}
		ring := out.Rings[last]
		from := ring[len(ring)-1]
		piece := r.piece(s, from, origin)
		n := piece.Divisions(from, r.tolerance)
		if err := r.take(n); err != nil {
			return outline.Fill{}, err
		}
		out.Rings[last] = piece.AppendTo(ring, n)
	}
	return out, nil
}

func (r *reader) take(n int) error {
	r.points -= n
	if r.points < 0 {
		return ErrTooComplex
	}
	return nil
}

func (r *reader) piece(s sfnt.Segment, from, origin outline.Point) curve.Segment {
	a, b, c := r.place(s.Args[0], origin), r.place(s.Args[1], origin), r.place(s.Args[2], origin)
	if s.Op == sfnt.SegmentOpQuadTo {
		return curve.Quad(from, a, b)
	}
	if s.Op == sfnt.SegmentOpCubeTo {
		return curve.Segment{C1: a, C2: b, End: c, Curve: true}
	}
	return curve.Segment{End: a}
}

// sfnt の Y は下向き
func (r *reader) place(p fixed.Point26_6, origin outline.Point) outline.Point {
	return outline.Point{X: origin.X + r.toEm(p.X), Y: origin.Y - r.toEm(p.Y)}
}
