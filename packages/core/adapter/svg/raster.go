package svg

import (
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 要素の属性から決まる、画像の置き方
type raster struct {
	image *image
	// 画素の座標から、要素を置いた先の座標へ
	place matrix
	// 画素の座標で、見える範囲。はみ出していなければ nil
	visible *outline.Rect
	faint   bool
	clipped bool
}

func clipRings(rings []outline.Ring, box outline.Rect) []outline.Ring {
	var out []outline.Ring
	for _, r := range rings {
		if r = box.Clip(r); len(r) > 0 {
			out = append(out, r)
		}
	}
	return out
}

func (m matrix) applyAll(rings []outline.Ring) []outline.Ring {
	out := make([]outline.Ring, len(rings))
	for i, r := range rings {
		out[i] = make(outline.Ring, len(r))
		for k, p := range r {
			out[i][k] = m.apply(p)
		}
	}
	return out
}

// 画像から取った、盛り上げる所と不透明な所
type imageRings struct{ dark, opaque []outline.Ring }

// 見える範囲の輪郭を、画素の座標で返す
func (r raster) rings() imageRings {
	if r.visible == nil {
		return r.image.rings
	}
	return r.image.rings.clip(*r.visible)
}

func (r imageRings) clip(box outline.Rect) imageRings {
	return imageRings{dark: clipRings(r.dark, box), opaque: clipRings(r.opaque, box)}
}

func (r imageRings) move(m matrix) imageRings {
	return imageRings{dark: m.applyAll(r.dark), opaque: m.applyAll(r.opaque)}
}

func (r imageRings) points() int {
	n := 0
	for _, rings := range [...][]outline.Ring{r.dark, r.opaque} {
		for _, ring := range rings {
			n += len(ring)
		}
	}
	return n
}

// rings を at のそれぞれで変換して置く。at が 2 つ以上なら、点の数は places が確かめてある。
// mask に subpaths があれば、その形で切り取る
func (d *document) addRaster(r raster, rings imageRings, at []matrix, mask shape) error {
	if rings.points() > int(d.images.points) {
		d.warn(WarnImageTooLarge)
		return nil
	}
	common := shape{image: true, stroke: paintNone, clipped: r.clipped || mask.clipped}
	// 明るい所は白い塗りと同じく、下を切り抜く。その上に暗い所を描く
	light, dark := common, common
	light.color, light.cutout, light.faint = colorWhite, true, r.faint || mask.faint
	// 図形を塗った pattern なら、白だけでも図形の形が残る
	light.specks = r.image.specks && len(mask.subpaths) == 0
	dark.color = colorBlack
	if err := d.addImageShape(light, rings.opaque, at, mask); err != nil {
		return err
	}
	return d.addImageShape(dark, rings.dark, at, mask)
}

func (d *document) addImageShape(s shape, rings []outline.Ring, at []matrix, mask shape) error {
	b := builder{points: &d.images.points}
	for _, b.ctm = range at {
		for _, ring := range rings {
			b.moveTo(ring[0])
			for _, p := range ring[1:] {
				b.lineTo(p)
			}
		}
	}
	if b.err != nil || len(b.subpaths) == 0 {
		return b.err
	}
	s.subpaths = b.subpaths
	if !mask.contains(b.subpaths) {
		s.mask, s.maskRule = mask.subpaths, mask.rule
	}
	d.shapes = append(d.shapes, s)
	return nil
}

// 軸に沿った四角で、中にすべて入っているか
func (s shape) contains(subpaths []subpath) bool {
	if len(s.subpaths) != 1 {
		return false
	}
	box, ok := s.subpaths[0].box()
	// 変換を重ねた丸めの分
	const rounding = 1e-9
	slack := longSide(box) * rounding
	return ok && !slices.ContainsFunc(subpaths, func(sub subpath) bool {
		var b bounds
		b.addSubpath(sub)
		return b.MinX < box.MinX-slack || b.MinY < box.MinY-slack ||
			b.MaxX > box.MaxX+slack || b.MaxY > box.MaxY+slack
	})
}
