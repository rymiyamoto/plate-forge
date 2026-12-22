package svg

import (
	"errors"
	"fmt"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

const fullTurn = 2 * math.Pi

// 直線か 3 次ベジェ
type segment struct {
	c1, c2, end outline.Point
	curve       bool
}

type subpath struct {
	start outline.Point
	segs  []segment
}

type budget int

func (b *budget) take(n int) error {
	if int(*b) < n {
		return fmt.Errorf("svg is too complex: more than %d points", maxPoints)
	}
	*b -= budget(n)
	return nil
}

// 受け取る座標はユーザー座標で、ctm を掛けて貯める
type builder struct {
	ctm      matrix
	points   *budget
	subpaths []subpath
	start    outline.Point
	cur      outline.Point
	open     bool
	// 最初のエラー。以後の呼び出しは何もしない
	err error
}

// 描かない移動が外接矩形を広げないよう、部分パスは最初の線で作る
func (b *builder) moveTo(p outline.Point) {
	b.start, b.cur, b.open = p, p, false
}

func (b *builder) lineTo(p outline.Point) {
	b.add(segment{end: p}, p)
}

func (b *builder) cubicTo(c1, c2, p outline.Point) {
	b.add(segment{c1: b.place(c1), c2: b.place(c2), curve: true}, p)
}

func (b *builder) quadTo(q, p outline.Point) {
	const third = 2.0 / 3
	b.cubicTo(lerp(b.cur, q, third), lerp(p, q, third), p)
}

func (b *builder) closePath() {
	b.cur, b.open = b.start, false
}

func lerp(p, q outline.Point, t float64) outline.Point {
	return outline.Point{X: p.X + (q.X-p.X)*t, Y: p.Y + (q.Y-p.Y)*t}
}

func (b *builder) add(s segment, end outline.Point) {
	if !b.open {
		b.takePoint()
		b.subpaths = append(b.subpaths, subpath{start: b.place(b.cur)})
		b.open = true
	}
	b.takePoint()
	s.end = b.place(end)
	b.cur = end
	if b.err != nil {
		return
	}
	last := &b.subpaths[len(b.subpaths)-1]
	last.segs = append(last.segs, s)
}

func (b *builder) takePoint() {
	if b.err == nil {
		b.err = b.points.take(1)
	}
}

func (b *builder) place(p outline.Point) outline.Point {
	q := b.ctm.apply(p)
	// NaN も弾くため、範囲の中にあることを肯定形で確かめる
	if inRange := math.Abs(q.X) <= maxCoord && math.Abs(q.Y) <= maxCoord; !inRange && b.err == nil {
		b.err = errors.New("coordinate out of range")
	}
	return q
}

// circle は単位円をユーザー座標に移す。end は丸めの誤差を残さないための終点
func (b *builder) arc(circle matrix, from, sweep float64, end outline.Point) {
	// 3 次ベジェ 1 本で円を近似する誤差は、90 度ずつだと半径の 2.7e-4 倍（半径 85 mm で 0.023 mm）になり
	// flatness を超える。45 度なら 4.2e-6 倍
	const maxStep = math.Pi / 4
	// 角 t の円弧を 3 次ベジェで近似するときの、制御点までの長さ 4/3 tan(t/4)
	const (
		scale   = 4.0 / 3
		quarter = 0.25
	)
	n := math.Ceil(math.Abs(sweep) / maxStep)
	if !(n > 0) {
		b.lineTo(end)
		return
	}
	step := sweep / n
	k := scale * math.Tan(step*quarter)
	at := func(t, tangent float64) outline.Point {
		sin, cos := math.Sincos(t)
		return circle.apply(outline.Point{X: cos - tangent*sin, Y: sin + tangent*cos})
	}
	for i := 1.0; i < n; i++ {
		b.cubicTo(at(from+step*(i-1), k), at(from+step*i, -k), at(from+step*i, 0))
	}
	b.cubicTo(at(from+sweep-step, k), at(from+sweep, -k), end)
}
