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
	errPlateSize = errors.New("size to fit must be positive and at most twice the grid limit")
)

// fills を塗りごとの fill-rule で描く順に重ねて 1 つにまとめ（切り抜く塗りしかなければ、それを残す）、
// clip の外を捨て（nil なら切り取らない）、縦横比を保って widthMM×heightMM に収まる最大の大きさで、外接矩形の中心を原点に置く。
// 置いたあとの大きさで格子（0.001 mm）より細かい部分は、つぶれて落ちる
func Place(fills []Fill, clip *Rect, widthMM, heightMM float64) (Region, error) {
	halfW, okW := halfGrid(widthMM)
	halfH, okH := halfGrid(heightMM)
	if !okW || !okH {
		return nil, errPlateSize
	}
	if !finite(fills, clip) {
		return nil, errNotFinite
	}
	on := plate{halfW: halfW, halfH: halfH}
	merged, err := merge(dropFlat(clipFills(fills, clip)), on)
	if err != nil {
		return nil, err
	}
	if len(merged) == 0 {
		return nil, ErrNoArea
	}
	region, err := overlay(merged.fit(on), NonZero.label)
	if err != nil {
		return nil, err
	}
	if len(region) == 0 {
		return nil, ErrNoArea
	}
	return region, nil
}

// 置く範囲の半分の大きさ
type plate struct{ halfW, halfH int64 }

// size が収まる最大の倍率の半分
func (p plate) halfScale(size GridPoint) float64 {
	return min(float64(p.halfW)/float64(size.X), float64(p.halfH)/float64(size.Y))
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
	for _, f := range fills {
		for _, r := range f.Rings {
			if slices.ContainsFunc(r, func(p Point) bool { return !allFinite(p.X, p.Y) }) {
				return false
			}
		}
	}
	return true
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
		out[i] = Fill{Rule: f.Rule, Tolerance: f.Tolerance, Cutout: f.Cutout}
		for _, r := range f.Rings {
			out[i].Rings = append(out[i].Rings, clip.clip(r))
		}
	}
	return out
}

// 面積のない輪を外す。残すと、離れたところにある線や点まで格子に収めることになり、ほかの形が粗くなる
func dropFlat(fills []Fill) []Fill {
	out := make([]Fill, len(fills))
	for i, f := range fills {
		out[i] = Fill{Rule: f.Rule, Tolerance: f.Tolerance, Cutout: f.Cutout}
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

// 元の座標の大きさによらず同じ細かさになるよう、全体がちょうど収まる整数の格子にのせてから重ねる
func merge(fills []Fill, on plate) (Region, error) {
	toFine, radius, ok := fineGrid(fills)
	if !ok {
		return nil, nil
	}
	var layers []layer
	tolerance := 0.0
	for _, f := range fills {
		var segs []segment
		for _, r := range f.Rings {
			ring := make([]GridPoint, len(r))
			for i, p := range r {
				ring[i] = toFine(p)
			}
			segs = appendRing(segs, ring)
		}
		segs, err := relabel(segs, f.Rule.label)
		if err != nil {
			return nil, err
		}
		// 面積のない塗りは、切り抜く相手にも数えない
		if len(segs) == 0 {
			continue
		}
		layers = appendLayer(layers, layer{parts: []part{{segs: segs, box: boxOf(segs)}}, cutout: f.Cutout})
		tolerance = max(tolerance, f.Tolerance)
	}
	return stack(layers, on, tolerance/radius*extent*slack)
}

func boxOf(segs []segment) box {
	b := box{lo: segs[0].from, hi: segs[0].from}
	for _, s := range segs {
		b = b.add(s.from).add(s.to)
	}
	return b
}

// 元の座標で extent 目盛りになる長さも返す
func fineGrid(fills []Fill) (func(Point) GridPoint, float64, bool) {
	box := Rect{MinX: math.Inf(1), MinY: math.Inf(1), MaxX: math.Inf(-1), MaxY: math.Inf(-1)}
	for _, f := range fills {
		for _, r := range f.Rings {
			for _, p := range r {
				box.MinX, box.MaxX = min(box.MinX, p.X), max(box.MaxX, p.X)
				box.MinY, box.MaxY = min(box.MinY, p.Y), max(box.MaxY, p.Y)
			}
		}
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

func (r Region) box() box {
	b := box{lo: r[0].Outer[0], hi: r[0].Outer[0]}
	for _, p := range r {
		for _, q := range p.Outer {
			b = b.add(q)
		}
	}
	return b
}

// 外接矩形の中心を原点に移し、on に収まる最大の大きさにした輪を返す。
// 格子に丸めると輪どうしが交わったりつぶれたりするので、もう一度 overlay に通すこと
func (r Region) fit(on plate) []segment {
	b := r.box()
	scale := on.halfScale(b.size())
	// 中心は格子の半分のところにもなるので、2 倍して引く。halfScale が全体と半分の比なので、ちょうど打ち消し合う
	place := func(v, lo, hi int64) int64 { return int64(math.Round(float64(2*v-lo-hi) * scale)) }
	var segs []segment
	for ring := range r.rings() {
		placed := make([]GridPoint, len(ring))
		for i, p := range ring {
			placed[i] = GridPoint{X: place(p.X, b.lo.X, b.hi.X), Y: place(p.Y, b.lo.Y, b.hi.Y)}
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
