package outline

import "cmp"

// 格子の 1 目盛りは 0.001 mm
const GridPerMM = 1000

// 格子の座標の絶対値の上限（約 8388 mm）。ここまでなら mm の float32 にしても隣の目盛りと同じ値にならない
const MaxGrid = 1 << 23

// 掛け算と足し算を int64 で正確に行えるよう、座標の絶対値は 2^28 までにする
type GridPoint struct{ X, Y int64 }

func (p GridPoint) sub(q GridPoint) GridPoint { return GridPoint{X: p.X - q.X, Y: p.Y - q.Y} }

func (p GridPoint) cross(q GridPoint) int64 { return p.X*q.Y - p.Y*q.X }

func (p GridPoint) dot(q GridPoint) int64 { return p.X*q.X + p.Y*q.Y }

func (p GridPoint) compare(q GridPoint) int {
	return cmp.Or(cmp.Compare(p.X, q.X), cmp.Compare(p.Y, q.Y))
}

// 内側がひと続きの領域。外周は反時計回り、穴は時計回りで、どちらも内側を左に見て進む。
// 辺は頂点でだけ触れ合う。外周に点で触れる穴は外周の輪に、点で触れ合う穴どうしは 1 つの輪にまとまるので、
// 1 つの輪が同じ点を 2 度通ることがある。Place と PlaceUpTo が返すものは、点でも触れ合わない
type Polygon struct {
	Outer []GridPoint
	Holes [][]GridPoint
}

// 重ならない多角形の集まり。穴の中の島は別の多角形になる
type Region []Polygon

type GridRect struct{ Min, Max GridPoint }

func (r GridRect) size() GridPoint { return r.Max.sub(r.Min) }

// 外接矩形。空なら原点
func (r Region) Bounds() GridRect {
	if len(r) == 0 {
		return GridRect{}
	}
	box := GridRect{Min: r[0].Outer[0], Max: r[0].Outer[0]}
	for _, p := range r {
		for _, q := range p.Outer {
			box.Min = GridPoint{X: min(box.Min.X, q.X), Y: min(box.Min.Y, q.Y)}
			box.Max = GridPoint{X: max(box.Max.X, q.X), Y: max(box.Max.Y, q.Y)}
		}
	}
	return box
}

// 縦に dy 目盛り動かしたもの
func (r Region) ShiftY(dy int64) Region {
	out := make(Region, len(r))
	for i, p := range r {
		out[i] = Polygon{Outer: shiftRing(p.Outer, dy)}
		for _, h := range p.Holes {
			out[i].Holes = append(out[i].Holes, shiftRing(h, dy))
		}
	}
	return out
}

func shiftRing(ring []GridPoint, dy int64) []GridPoint {
	out := make([]GridPoint, len(ring))
	for i, p := range ring {
		out[i] = GridPoint{X: p.X, Y: p.Y + dy}
	}
	return out
}

// 格子の面積の 2 倍（整数のまま比べるため）
func (p Polygon) DoubleArea() int64 {
	sum := doubleArea(p.Outer)
	for _, h := range p.Holes {
		sum += doubleArea(h)
	}
	return sum
}

// 反時計回りなら正。途中の和が int64 を一周しても、最後の値が収まれば正しい
func doubleArea(ring []GridPoint) int64 {
	var sum int64
	for i, p := range ring {
		sum += p.cross(ring[(i+1)%len(ring)])
	}
	return sum
}
