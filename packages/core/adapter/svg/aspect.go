package svg

import (
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type aspectMode int

const (
	aspectMeet aspectMode = iota
	aspectSlice
	aspectNone
)

// preserveAspectRatio。x と y は、余り（はみ出すなら負）のうち手前に置く割合
type aspect struct {
	x, y float64
	mode aspectMode
}

func parseAspect(s string) aspect {
	a := aspect{x: portion(s, "xMin", "xMax"), y: portion(s, "YMin", "YMax")}
	if strings.Contains(s, "slice") {
		a.mode = aspectSlice
	}
	if strings.Contains(s, paintNone) {
		a.mode = aspectNone
	}
	return a
}

const center = 0.5

func portion(align, low, high string) float64 {
	switch {
	case strings.Contains(align, low):
		return 0
	case strings.Contains(align, high):
		return 1
	default:
		return center
	}
}

// 左上が原点の from を to に収める行列と、to からはみ出すときに from の座標で見える範囲
func (a aspect) fit(from, to viewport) (matrix, *outline.Rect) {
	sx, sy := to.width/from.width, to.height/from.height
	if a.mode == aspectNone {
		return scaling(sx, sy), nil
	}
	scale := min(sx, sy)
	if a.mode == aspectSlice {
		scale = max(sx, sy)
	}
	x, y := (to.width-from.width*scale)*a.x, (to.height-from.height*scale)*a.y
	place := translation(x, y).mul(scaling(scale, scale))
	if a.mode != aspectSlice || scale <= 0 {
		return place, nil
	}
	return place, &outline.Rect{
		MinX: -x / scale, MinY: -y / scale, MaxX: (to.width - x) / scale, MaxY: (to.height - y) / scale,
	}
}
