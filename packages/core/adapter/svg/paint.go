package svg

import (
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type shape struct {
	subpaths []subpath
	rule     outline.FillRule
	color    string
	// 白い塗り。ほかに盛り上げる塗りがあれば、盛り上げない
	cutout bool
	// 下が透けて見えるので、下を切り抜かない
	faint bool
	// 暗い所が細かすぎて落ちた画像の、明るい所。地の色なので、白しかなくても盛り上げない
	specks bool
	// 線の色。見える線がなければ none
	stroke  string
	clipped bool
	// 画像から取った形。多すぎれば省く
	image bool
	// この形で切り取る。なければ切り取らない
	mask     []subpath
	maskRule outline.FillRule
}

func (d *document) addShape(f *frame, local string) error {
	// 塗りの有無も実体しだいなので、色を見る前に警告する
	if f.entity && f.style[propVisibility] != valueHidden {
		d.warn(WarnEntity)
	}
	color, opacity := f.style.fill()
	stroke := f.style.strokeColor()
	if color == paintNone {
		if stroke != paintNone {
			d.warn(WarnStrokeOnly)
		}
		return nil
	}
	if err := d.transform(f); err != nil {
		return err
	}
	// 寸法が style にしかなく、図形が消えるときにも残す
	if f.displaced {
		d.warn(WarnCSSGeometry)
	}
	b := builder{ctm: f.ctm, points: &d.points}
	r := shapeReader{b: &b, view: d.view, attrs: d.xml.attrs}
	if err := r.draw(local); err != nil || len(b.subpaths) == 0 {
		return err
	}
	return d.paint(f, local, b.subpaths, color, opacity)
}

// color は fill が返したもの
func (d *document) paint(f *frame, local string, subpaths []subpath, color string, opacity float64) error {
	rule := outline.NonZero
	if f.style[propFillRule] == ruleEvenOdd {
		rule = outline.EvenOdd
	}
	id, reference := strings.CutPrefix(color, paintURL)
	if reference {
		color = paintURL
	}
	s := shape{
		subpaths: subpaths, rule: rule, color: color, cutout: white(color), faint: opacity*f.opacity < seeThrough,
		stroke: f.style.strokeColor(), clipped: f.clipped,
	}
	// pattern の中では、pattern で塗った図形を画像とみなさない。輪になった参照で止まらなくなるのも防ぐ
	if reference && !d.content {
		if t := d.findPattern(hashID(strings.TrimPrefix(id, "#"))); t != nil {
			return d.addTiles(f, local, s, t)
		}
	}
	d.shapes = append(d.shapes, s)
	return nil
}

// これより不透明度の低い白は、つややハイライトとみなす
const seeThrough = 0.5

// 下を切り抜く塗りが軸に沿った四角なら、その範囲。背景や下地はたいてい四角なので、ほかの形は見ない
func (s shape) cover() (outline.Rect, bool) {
	if !s.cutout || s.faint || len(s.subpaths) != 1 {
		return outline.Rect{}, false
	}
	box, ok := s.subpaths[0].box()
	if !ok || len(s.mask) == 0 {
		return box, ok
	}
	if len(s.mask) != 1 {
		return outline.Rect{}, false
	}
	mask, ok := s.mask[0].box()
	return intersect(box, mask), ok && !apart(box, mask)
}

func (s shape) fill(limits precision, points *budget) (outline.Fill, error) {
	rings, err := flattenAll(s.subpaths, limits, points)
	if err != nil {
		return outline.Fill{}, err
	}
	fill := outline.Fill{Rings: rings, Rule: s.rule, Cutout: s.cutout}
	if s.curved() {
		fill.Tolerance = limits.tolerance
	}
	if len(s.mask) == 0 {
		return fill, nil
	}
	mask, err := flattenAll(s.mask, limits, points)
	fill.Mask = &outline.Area{Rings: mask, Rule: s.maskRule}
	return fill, err
}

func (s shape) curved() bool {
	return slices.ContainsFunc(slices.Concat(s.subpaths, s.mask), func(sub subpath) bool {
		return slices.ContainsFunc(sub.segs, func(seg curve.Segment) bool { return seg.Curve })
	})
}
