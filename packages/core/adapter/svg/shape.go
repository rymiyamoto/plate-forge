package svg

import (
	"errors"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

const (
	widthName  = "width"
	heightName = "height"
)

// % の元になる大きさ
type viewport struct{ width, height float64 }

// 縦でも横でもない長さ（円の半径）の % の元
func (v viewport) diagonal() float64 {
	return math.Hypot(v.width, v.height) / math.Sqrt2
}

func unitScale(unit string) (float64, bool) {
	// CSS の決まりで 96 px が 1 インチ
	const inch = 96.0
	for _, u := range [...]struct {
		name  string
		scale float64
	}{
		{"", 1},
		{"px", 1},
		{"in", inch},
		{"cm", inch / 2.54},
		{"mm", inch / 25.4},
		{"pt", inch / 72},
		{"pc", inch / 6},
	} {
		if u.name == unit {
			return u.scale, true
		}
	}
	return 0, false
}

// whole は 100% の長さ。0 は分からないとき
func parseLength(s string, whole float64) (float64, error) {
	const hundred = 100
	c := scanner{s: s}
	c.skipSpace()
	n, err := c.number()
	if err != nil {
		return 0, err
	}
	start := c.pos
	for !c.atEnd() && !isSpace(c.s[c.pos]) {
		c.pos++
	}
	unit := c.s[start:c.pos]
	c.skipSpace()
	if unit == "%" && c.atEnd() {
		if whole == 0 {
			return 0, errors.New("% needs a viewBox")
		}
		return n * whole / hundred, nil
	}
	scale, ok := unitScale(lower(unit))
	if !ok || !c.atEnd() {
		c.pos = start
		return 0, c.errorf("unsupported unit")
	}
	return n * scale, nil
}

type shapeReader struct {
	b     *builder
	view  viewport
	attrs []attribute
}

func (r *shapeReader) draw(name string) error {
	switch name {
	case "path":
		d, _ := findAttribute(r.attrs, "d")
		return attributeError("d", drawPath(r.b, d))
	case "polygon", "polyline":
		points, _ := findAttribute(r.attrs, "points")
		return attributeError("points", drawPoints(r.b, points))
	case "rect":
		return r.rect()
	case "circle":
		return r.circle()
	case "ellipse":
		return r.ellipse()
	default:
		return r.line()
	}
}

func attributeError(name string, err error) error {
	if err == nil {
		return nil
	}
	return errors.New(name + ": " + err.Error())
}

func drawPoints(b *builder, s string) error {
	c := scanner{s: s}
	c.skipSpace()
	first := true
	for more := !c.atEnd(); more; first = false {
		x, err := c.number()
		if err != nil {
			return err
		}
		c.skipSeparator()
		y, err := c.number()
		if err != nil {
			return err
		}
		if p := (outline.Point{X: x, Y: y}); first {
			b.moveTo(p)
		} else {
			b.lineTo(p)
		}
		if b.err != nil {
			return b.err
		}
		if more, err = c.more(); err != nil {
			return err
		}
	}
	if !c.atEnd() {
		return c.errorf(expectedNumber)
	}
	return nil
}

type lengthAttribute struct {
	name  string
	whole float64
	dst   *float64
}

// 書かれていないものは元の値のまま残す
func (r *shapeReader) lengths(list ...lengthAttribute) error {
	for _, l := range list {
		s, ok := findAttribute(r.attrs, l.name)
		if !ok || s == "auto" {
			continue
		}
		v, err := parseLength(s, l.whole)
		if err != nil {
			return attributeError(l.name, err)
		}
		*l.dst = v
	}
	return nil
}

func (r *shapeReader) line() error {
	var from, to outline.Point
	err := r.lengths(
		lengthAttribute{"x1", r.view.width, &from.X}, lengthAttribute{"y1", r.view.height, &from.Y},
		lengthAttribute{"x2", r.view.width, &to.X}, lengthAttribute{"y2", r.view.height, &to.Y},
	)
	if err != nil {
		return err
	}
	r.b.moveTo(from)
	r.b.lineTo(to)
	return r.b.err
}

func (r *shapeReader) circle() error {
	var c outline.Point
	var radius float64
	err := r.lengths(
		lengthAttribute{"cx", r.view.width, &c.X}, lengthAttribute{"cy", r.view.height, &c.Y},
		lengthAttribute{"r", r.view.diagonal(), &radius},
	)
	if err != nil {
		return err
	}
	return r.wholeEllipse(c, radius, radius)
}

func (r *shapeReader) ellipse() error {
	var c outline.Point
	rx, ry := unset, unset
	err := r.lengths(
		lengthAttribute{"cx", r.view.width, &c.X}, lengthAttribute{"cy", r.view.height, &c.Y},
		lengthAttribute{"rx", r.view.width, &rx}, lengthAttribute{"ry", r.view.height, &ry},
	)
	if err != nil {
		return err
	}
	pairRadii(&rx, &ry)
	return r.wholeEllipse(c, rx, ry)
}

func (r *shapeReader) wholeEllipse(c outline.Point, rx, ry float64) error {
	if rx <= 0 || ry <= 0 {
		return nil
	}
	start := outline.Point{X: c.X + rx, Y: c.Y}
	r.b.moveTo(start)
	r.b.arc(translation(c.X, c.Y).mul(scaling(rx, ry)), 0, fullTurn, start)
	return r.b.err
}

// 負の半径は書かれていないのと同じ
const unset = -1.0

// 片方だけ書かれていれば、もう片方も同じにする
func pairRadii(rx, ry *float64) {
	if *rx < 0 {
		*rx = *ry
	}
	if *ry < 0 {
		*ry = *rx
	}
}

func (r *shapeReader) rect() error {
	var x, y, w, h float64
	rx, ry := unset, unset
	err := r.lengths(
		lengthAttribute{"x", r.view.width, &x}, lengthAttribute{"y", r.view.height, &y},
		lengthAttribute{widthName, r.view.width, &w}, lengthAttribute{heightName, r.view.height, &h},
		lengthAttribute{"rx", r.view.width, &rx}, lengthAttribute{"ry", r.view.height, &ry},
	)
	if err != nil {
		return err
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	pairRadii(&rx, &ry)
	// 片方が 0 なら角は丸くならない
	if rx <= 0 || ry <= 0 {
		rx, ry = 0, 0
	}
	const half = 0.5
	r.roundedRect(outline.Rect{MinX: x, MinY: y, MaxX: x + w, MaxY: y + h}, min(rx, w*half), min(ry, h*half))
	return r.b.err
}

func (r *shapeReader) roundedRect(q outline.Rect, rx, ry float64) {
	const quarter = math.Pi / 2
	left, right, top, bottom := q.MinX+rx, q.MaxX-rx, q.MinY+ry, q.MaxY-ry
	r.b.moveTo(outline.Point{X: left, Y: q.MinY})
	for i, c := range [...]struct{ from, center, to outline.Point }{
		{outline.Point{X: right, Y: q.MinY}, outline.Point{X: right, Y: top}, outline.Point{X: q.MaxX, Y: top}},
		{outline.Point{X: q.MaxX, Y: bottom}, outline.Point{X: right, Y: bottom}, outline.Point{X: right, Y: q.MaxY}},
		{outline.Point{X: left, Y: q.MaxY}, outline.Point{X: left, Y: bottom}, outline.Point{X: q.MinX, Y: bottom}},
		{outline.Point{X: q.MinX, Y: top}, outline.Point{X: left, Y: top}, outline.Point{X: left, Y: q.MinY}},
	} {
		r.b.lineTo(c.from)
		if rx > 0 {
			circle := translation(c.center.X, c.center.Y).mul(scaling(rx, ry))
			r.b.arc(circle, quarter*float64(i-1), quarter, c.to)
		}
	}
}
