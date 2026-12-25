package svg

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

// 折れ線の細かさは図形の全体と viewBox で決まるので、読み終えてから折れ線にする
func (d *document) fills() ([]outline.Fill, error) {
	limits := d.measure()
	points := budget(maxPoints)
	drawn, err := d.flatten(limits, &points)
	if err != nil {
		return nil, err
	}
	var fills, faint []outline.Fill
	color := ""
	for i, s := range d.shapes {
		fill := drawn[i]
		if len(fill.Rings) == 0 {
			// 塗りの色があっても、直線には線しか見えるものがない
			if s.stroke != paintNone {
				d.warn(WarnStrokeOnly)
			}
			continue
		}
		if s.cutout && s.faint {
			faint = append(faint, fill)
		} else {
			fills = append(fills, fill)
		}
		d.warnFill(s, color)
		if !s.cutout {
			color = s.color
		}
	}
	// いちばん下に敷けば何も切り抜かず、白しかなければほかの白と一緒に残る
	return append(faint, fills...), nil
}

// d.shapes と同じ順に返す。画像から取った形は、ほかの図形の残りの点で収まらなければすべて省く
func (d *document) flatten(limits precision, points *budget) ([]outline.Fill, error) {
	out := make([]outline.Fill, len(d.shapes))
	for i, s := range d.shapes {
		if s.image {
			continue
		}
		var err error
		if out[i], err = s.fill(limits, points); err != nil {
			return nil, err
		}
	}
	if !d.flattenImages(out, limits, points) {
		d.warn(WarnImageTooLarge)
		for i, s := range d.shapes {
			if s.image {
				out[i] = outline.Fill{}
			}
		}
	}
	return out, nil
}

func (d *document) flattenImages(out []outline.Fill, limits precision, points *budget) bool {
	for i, s := range d.shapes {
		if !s.image || (s.specks && !d.baseWhite) {
			continue
		}
		var err error
		if out[i], err = s.fill(limits, points); err != nil {
			return false
		}
	}
	return true
}

// previous は、切り抜かない塗りのうち、前に描いたものの色。なければ空
func (d *document) warnFill(s shape, previous string) {
	if !s.cutout && previous != "" && previous != s.color {
		d.warn(WarnMultipleColors)
	}
	if s.color == paintURL {
		d.warn(WarnPaintServer)
	}
	if s.clipped {
		d.warn(WarnClip)
	}
	// 塗りを盛り上げないと、縁の線は形に残らない。白い線は見えないので数えない
	if s.cutout && d.baseWhite && s.stroke != paintNone && !white(s.stroke) {
		d.warn(WarnStrokeOnly)
	}
}
