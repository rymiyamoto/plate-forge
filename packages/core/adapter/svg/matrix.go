package svg

import (
	"math"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// SVG の matrix(a b c d e f) と同じ並び
type matrix struct{ a, b, c, d, e, f float64 }

func scaling(x, y float64) matrix { return matrix{a: x, d: y} }

func translation(x, y float64) matrix { return matrix{a: 1, d: 1, e: x, f: y} }

func rotation(rad float64) matrix {
	sin, cos := math.Sincos(rad)
	return matrix{a: cos, b: sin, c: -sin, d: cos}
}

// n を掛けてから m を掛ける
func (m matrix) mul(n matrix) matrix {
	return matrix{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m matrix) apply(p outline.Point) outline.Point {
	return outline.Point{X: m.a*p.X + m.c*p.Y + m.e, Y: m.b*p.X + m.d*p.Y + m.f}
}

func (m matrix) inverse() (matrix, bool) {
	det := m.a*m.d - m.b*m.c
	if v := 1 / det; math.IsNaN(v) || math.IsInf(v, 0) {
		return matrix{}, false
	}
	n := matrix{a: m.d / det, b: -m.b / det, c: -m.c / det, d: m.a / det}
	origin := n.apply(outline.Point{X: m.e, Y: m.f})
	n.e, n.f = -origin.X, -origin.Y
	return n, true
}

func radians(deg float64) float64 {
	const half = 180
	return deg * math.Pi / half
}

func parseTransform(s string) (matrix, error) {
	m := scaling(1, 1)
	if strings.Trim(s, spaces) == "none" {
		return m, nil
	}
	c := scanner{s: s}
	c.skipSpace()
	for !c.atEnd() {
		start := c.pos
		for !c.atEnd() && isLetter(c.s[c.pos]) {
			c.pos++
		}
		name := c.s[start:c.pos]
		args, err := c.arguments()
		if err != nil {
			return m, err
		}
		next, ok := transformFunction(name, args)
		if !ok {
			c.pos = start
			return m, c.errorf("malformed transform")
		}
		m = m.mul(next)
		c.skipSeparator()
	}
	return m, nil
}

func (c *scanner) arguments() ([]float64, error) {
	const most = 6 // matrix
	c.skipSpace()
	if !c.skipByte('(') {
		return nil, c.errorf("expected (")
	}
	args, err := c.numbers(most)
	if err != nil {
		return nil, err
	}
	if !c.skipByte(')') {
		return nil, c.errorf("expected )")
	}
	return args, nil
}

func transformFunction(name string, a []float64) (matrix, bool) {
	const (
		pair   = 2
		center = 3 // rotate(角度 x y)
		all    = 6
	)
	switch {
	case len(a) == 1:
		return transform1(name, a[0])
	case len(a) == pair:
		return transform2(name, a[0], a[1])
	case len(a) == center && name == "rotate":
		return translation(a[1], a[2]).mul(rotation(radians(a[0]))).mul(translation(-a[1], -a[2])), true
	case len(a) == all && name == "matrix":
		return matrix{a: a[0], b: a[1], c: a[2], d: a[3], e: a[4], f: a[5]}, true
	default:
		return matrix{}, false
	}
}

func transform1(name string, v float64) (matrix, bool) {
	switch name {
	case "translate":
		return translation(v, 0), true
	case "scale":
		return scaling(v, v), true
	case "rotate":
		return rotation(radians(v)), true
	case "skewX":
		return matrix{a: 1, c: math.Tan(radians(v)), d: 1}, true
	case "skewY":
		return matrix{a: 1, b: math.Tan(radians(v)), d: 1}, true
	default:
		return matrix{}, false
	}
}

func transform2(name string, x, y float64) (matrix, bool) {
	switch name {
	case "translate":
		return translation(x, y), true
	case "scale":
		return scaling(x, y), true
	default:
		return matrix{}, false
	}
}
