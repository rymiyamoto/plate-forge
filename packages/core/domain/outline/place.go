package outline

import (
	"errors"
	"iter"
	"math"
	"slices"
)

// 塗りがない、切り取りの外にある、すべて切り抜かれる、格子に丸めるとつぶれる、のどれか
var ErrNoArea = errors.New("outline has no area")

var (
	errNotFinite = errors.New("outline has a coordinate that is not finite")
	errScale     = errors.New("scale must be positive")
	errPlateSize = errors.New("size to fit must be positive and at most twice the grid limit")
)

// fills を塗りごとの fill-rule で描く順に重ねて 1 つにまとめ（切り抜く塗りしかなければ、それを残す）、
// clip の外を捨て（nil なら切り取らない）、縦横比を保って widthMM×heightMM に収まる最大の大きさで、外接矩形の中心を原点に置く。
// 置いたあとの大きさで格子（0.001 mm）より細かい部分は、つぶれて落ちる。角だけで接する所は 0.01 mm ほど離す
func Place(fills []Fill, clip *Rect, widthMM, heightMM float64) (Region, error) {
	region, _, err := placeWithin(fills, clip, math.Inf(1), widthMM, heightMM)
	return region, err
}

// Place と同じだが、元の座標の 1 が scaleMM になる大きさまでしか広げない。使った大きさも返し、
// 縮めずに置けたときは scaleMM そのものになる
func PlaceUpTo(fills []Fill, scaleMM, widthMM, heightMM float64) (Region, float64, error) {
	if !(scaleMM > 0) {
		return nil, 0, errScale
	}
	return placeWithin(fills, nil, scaleMM, widthMM, heightMM)
}

func placeWithin(fills []Fill, clip *Rect, scaleMM, widthMM, heightMM float64) (Region, float64, error) {
	halfW, okW := halfGrid(widthMM)
	halfH, okH := halfGrid(heightMM)
	if !okW || !okH {
		return nil, 0, errPlateSize
	}
	if !finite(fills, clip) {
		return nil, 0, errNotFinite
	}
	merged, unit, err := merge(dropFlat(narrow(clipFills(fills, clip))))
	if err != nil {
		return nil, 0, err
	}
	if len(merged) == 0 {
		return nil, 0, ErrNoArea
	}
	// 1 目盛りの細かい格子が、置いたあとに何目盛りになるか
	perScale := unit * GridPerMM
	scale := merged.fitScale(halfW, halfH)
	if merged.fits(scaleMM*perScale, halfW, halfH) {
		scale = scaleMM * perScale
	} else {
		scaleMM = scale / perScale
	}
	region, err := overlay(merged.centered(scale), NonZero.label)
	if err != nil {
		return nil, 0, err
	}
	region, err = region.separate()
	if err != nil {
		return nil, 0, err
	}
	if len(region) == 0 {
		return nil, 0, ErrNoArea
	}
	return region, scaleMM, nil
}

// 中心を格子にのせたままはみ出さないよう、半端は切り捨てる
func halfGrid(mm float64) (int64, bool) {
	const maxMM = 2 * MaxGrid / GridPerMM
	if !(mm > 0 && mm <= maxMM) {
		return 0, false
	}
	const half = 0.5
	n := int64(math.Round(mm*GridPerMM) * half)
	return n, n > 0
}

func finite(fills []Fill, clip *Rect) bool {
	if clip != nil && !allFinite(clip.MinX, clip.MinY, clip.MaxX, clip.MaxY) {
		return false
	}
	return !slices.ContainsFunc(fills, func(f Fill) bool {
		return !f.area().finite() || (f.Mask != nil && !f.Mask.finite())
	})
}

func (f Fill) area() Area { return Area{Rings: f.Rings, Rule: f.Rule} }

func (a Area) finite() bool {
	return !slices.ContainsFunc(a.Rings, func(r Ring) bool {
		return slices.ContainsFunc(r, func(p Point) bool { return !allFinite(p.X, p.Y) })
	})
}

func allFinite(values ...float64) bool {
	return !slices.ContainsFunc(values, func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) })
}

func clipFills(fills []Fill, clip *Rect) []Fill {
	if clip == nil {
		return fills
	}
	out := make([]Fill, len(fills))
	for i, f := range fills {
		out[i] = f
		out[i].Rings = clip.clipAll(f.Rings)
	}
	return out
}

func (r Rect) clipAll(rings []Ring) []Ring {
	out := make([]Ring, len(rings))
	for i, ring := range rings {
		out[i] = r.Clip(ring)
	}
	return out
}

// 塗りと Mask を、互いの範囲に切り詰める。残すと、見えない所まで格子に収めることになり、ほかの形が粗くなる
func narrow(fills []Fill) []Fill {
	out := slices.Clone(fills)
	for i, f := range out {
		if f.Mask == nil {
			continue
		}
		out[i].Rings = BoundsOf(f.Mask.Rings).clipAll(f.Rings)
		out[i].Mask = &Area{Rings: BoundsOf(out[i].Rings).clipAll(f.Mask.Rings), Rule: f.Mask.Rule}
	}
	return out
}

// 面積のない輪を外す。残すと、離れたところにある線や点まで格子に収めることになり、ほかの形が粗くなる
func dropFlat(fills []Fill) []Fill {
	out := make([]Fill, len(fills))
	for i, f := range fills {
		out[i] = f
		out[i].Rings = nil
		for _, r := range f.Rings {
			if !r.flat() {
				out[i].Rings = append(out[i].Rings, r)
			}
		}
	}
	return out
}

// どの点も 1 本の直線の上にあるか
func (r Ring) flat() bool {
	// 差が float64 の範囲を超えないよう、半分にしてから引く
	const half = 0.5
	offset := func(p Point) Point { return Point{X: p.X*half - r[0].X*half, Y: p.Y*half - r[0].Y*half} }
	reach := func(p Point) float64 { return max(math.Abs(p.X), math.Abs(p.Y)) }
	var far Point
	for _, p := range r {
		if d := offset(p); reach(d) > reach(far) {
			far = d
		}
	}
	size := reach(far)
	// 計算の誤差を見込む。点がすべて重なるときは 0/0 が NaN になり、比べても偽なので平らになる。
	// 長さの 1e-12 倍より薄い輪は、最大の大きさ（2^24 目盛り）に置いてもつぶれる
	const thin = 1e-12
	return !slices.ContainsFunc(r, func(p Point) bool {
		d := offset(p)
		return math.Abs(d.X/size*(far.Y/size)-d.Y/size*(far.X/size)) > thin
	})
}

const extent = 1 << 28

// 元の座標の大きさによらず同じ細かさになるよう、全体がちょうど収まる整数の格子にのせてから重ねる。
// その格子の 1 目盛りの、元の座標での長さも返す
func merge(fills []Fill) (Region, float64, error) {
	toFine, radius, ok := fineGrid(fills)
	if !ok {
		return nil, 0, nil
	}
	var layers []layer
	for _, f := range fills {
		segs, err := f.segments(toFine)
		if err != nil {
			return nil, 0, err
		}
		layers = appendLayer(layers, layer{segs: segs, tolerance: f.Tolerance / radius * extent, cutout: f.Cutout})
	}
	region, err := stack(layers)
	return region, radius / extent, err
}

func (f Fill) segments(toFine func(Point) GridPoint) ([]segment, error) {
	segs, err := f.area().segments(toFine)
	if err != nil || f.Mask == nil {
		return segs, err
	}
	mask, err := f.Mask.segments(toFine)
	if err != nil {
		return nil, err
	}
	// どちらの巻き数も 0 か 1 なので、2 倍して足せば両方の中だけが 3 になる
	const both = 3
	for _, s := range mask {
		s.weight += s.weight
		segs = append(segs, s)
	}
	return relabel(segs, func(winding int) int { return winding / both })
}

// 中の巻き数が 1、外が 0 になる線分
func (a Area) segments(toFine func(Point) GridPoint) ([]segment, error) {
	var segs []segment
	for _, r := range a.Rings {
		ring := make([]GridPoint, len(r))
		for i, p := range r {
			ring[i] = toFine(p)
		}
		segs = appendRing(segs, ring)
	}
	return relabel(segs, a.Rule.label)
}

// 点がなければ、どの点も入らない範囲
func BoundsOf(rings []Ring) Rect {
	box := Rect{MinX: math.Inf(1), MinY: math.Inf(1), MaxX: math.Inf(-1), MaxY: math.Inf(-1)}
	for _, r := range rings {
		for _, p := range r {
			box.MinX, box.MaxX = min(box.MinX, p.X), max(box.MaxX, p.X)
			box.MinY, box.MaxY = min(box.MinY, p.Y), max(box.MaxY, p.Y)
		}
	}
	return box
}

// 元の座標で extent 目盛りになる長さも返す
func fineGrid(fills []Fill) (func(Point) GridPoint, float64, bool) {
	box := BoundsOf(nil)
	for _, f := range fills {
		b := BoundsOf(f.Rings)
		box.MinX, box.MaxX = min(box.MinX, b.MinX), max(box.MaxX, b.MaxX)
		box.MinY, box.MaxY = min(box.MinY, b.MinY), max(box.MaxY, b.MaxY)
	}
	// 和や差が float64 の範囲を超えないよう、半分にしてから足し引きする
	const half = 0.5
	centerX, centerY := box.MinX*half+box.MaxX*half, box.MinY*half+box.MaxY*half
	radius := max(box.MaxX*half-box.MinX*half, box.MaxY*half-box.MinY*half)
	if !(radius > 0) {
		return nil, 0, false
	}
	return func(p Point) GridPoint {
		return GridPoint{
			X: int64(math.Round((p.X - centerX) / radius * extent)),
			Y: int64(math.Round((p.Y - centerY) / radius * extent)),
		}
	}, radius, true
}

// ±halfW・±halfH に収まる最大の倍率
func (r Region) fitScale(halfW, halfH int64) float64 {
	const double = 2
	size := r.Bounds().size()
	return double * min(float64(halfW)/float64(size.X), float64(halfH)/float64(size.Y))
}

// scale 倍して目盛りに丸めても、±halfW・±halfH に収まるか
func (r Region) fits(scale float64, halfW, halfH int64) bool {
	const half = 0.5
	size := r.Bounds().size()
	return math.Round(float64(size.X)*(scale*half)) <= float64(halfW) &&
		math.Round(float64(size.Y)*(scale*half)) <= float64(halfH)
}

// 外接矩形の中心を原点に移し、scale 倍した輪を返す。
// 格子に丸めると輪どうしが交わったりつぶれたりするので、もう一度 overlay に通すこと
func (r Region) centered(scale float64) []segment {
	// 中心は格子の半分のところにもなるので、2 倍して引き、倍率を半分にする
	const half = 0.5
	box := r.Bounds()
	place := func(v, lo, hi int64) int64 { return int64(math.Round(float64(2*v-lo-hi) * (scale * half))) }
	var segs []segment
	for ring := range r.rings() {
		placed := make([]GridPoint, len(ring))
		for i, p := range ring {
			placed[i] = GridPoint{X: place(p.X, box.Min.X, box.Max.X), Y: place(p.Y, box.Min.Y, box.Max.Y)}
		}
		segs = appendRing(segs, placed)
	}
	return segs
}

func (r Region) rings() iter.Seq[[]GridPoint] {
	return func(yield func([]GridPoint) bool) {
		for _, p := range r {
			if !yield(p.Outer) {
				return
			}
			for _, h := range p.Holes {
				if !yield(h) {
					return
				}
			}
		}
	}
}
