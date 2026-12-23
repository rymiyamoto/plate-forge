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

// 軸に沿った四角
type box struct{ lo, hi GridPoint }

func (b box) add(p GridPoint) box {
	return box{
		lo: GridPoint{X: min(b.lo.X, p.X), Y: min(b.lo.Y, p.Y)},
		hi: GridPoint{X: max(b.hi.X, p.X), Y: max(b.hi.Y, p.Y)},
	}
}

func (b box) size() GridPoint { return b.hi.sub(b.lo) }

func (b box) apart(c box) bool {
	return b.hi.X < c.lo.X || c.hi.X < b.lo.X || b.hi.Y < c.lo.Y || c.hi.Y < b.lo.Y
}

// 内側がひと続きの領域。外周は反時計回り、穴は時計回りで、どちらも内側を左に見て進む。
// 辺は頂点でだけ触れ合う。外周に点で触れる穴は外周の輪に、点で触れ合う穴どうしは 1 つの輪にまとまるので、
// 1 つの輪が同じ点を 2 度通ることがある
type Polygon struct {
	Outer []GridPoint
	Holes [][]GridPoint
}

// 重ならない多角形の集まり。穴の中の島は別の多角形になる
type Region []Polygon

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
