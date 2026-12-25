package svg

import (
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 描く順に足していく、後段に残る範囲
type extent struct {
	visible bounds
	// 盛り上げる塗りのうち、後に描いた白に隠れていないもの
	raised []outline.Rect
}

func (e *extent) hide(cover outline.Rect) {
	e.raised = slices.DeleteFunc(e.raised, func(box outline.Rect) bool { return intersect(box, cover) == box })
}

// 何も残らなければ whole
func (e *extent) shown(whole outline.Rect) outline.Rect {
	var raised bounds
	for _, box := range e.raised {
		raised.addRect(box)
	}
	for _, b := range [...]bounds{raised, e.visible} {
		if longSide(b.Rect) > 0 {
			return b.Rect
		}
	}
	return whole
}

func (d *document) whole() outline.Rect {
	var whole bounds
	for _, s := range d.shapes {
		for _, sub := range s.subpaths {
			whole.addSubpath(sub)
		}
	}
	return whole.Rect
}

// 折れ線の細かさを返し、白を盛り上げるかを決める
func (d *document) measure() precision {
	whole := d.whole()
	coarse := newPrecision(whole, whole)
	whites := slices.ContainsFunc(d.shapes, func(s shape) bool { return s.cutout })
	var e extent
	for _, s := range d.shapes {
		for _, sub := range s.subpaths {
			box, ok := d.visibleBox(s, sub)
			// 白があるときは残る塗りだけで細かさを決めるので、面積がなく残らないものを外す
			if !ok || (whites && (flat(box) || coarse.straight(sub.points()))) {
				continue
			}
			e.visible.addRect(box)
			if !s.cutout {
				e.raised = append(e.raised, box)
				d.baseWhite = true
			}
		}
		if cover, ok := s.cover(); ok {
			e.hide(cover)
		}
	}
	return newPrecision(whole, e.shown(whole))
}

// 離れた図形をまとめた矩形で viewBox との重なりを取ると、間の何もない所まで残る範囲に入るので、部分パスごとに取る
func (d *document) visibleBox(s shape, sub subpath) (outline.Rect, bool) {
	var box bounds
	box.addSubpath(sub)
	seen, ok := box.Rect, true
	if len(s.mask) > 0 {
		var mask bounds
		for _, m := range s.mask {
			mask.addSubpath(m)
		}
		seen, ok = intersect(seen, mask.Rect), !apart(seen, mask.Rect)
	}
	if ok && d.viewBox != nil {
		seen, ok = intersect(seen, *d.viewBox), !apart(seen, *d.viewBox)
	}
	return seen, ok
}
