// https://github.com/mapbox/earcut v3.3.0 の src/earcut.js を Go に書き直したもの。
// ISC ライセンスで、表示は同じ場所の LICENSE にある。
//
// outline の領域だけを受けるので、次のように変えた:
//   - 点を GridPoint で受け、番号の組で返す（座標を 1 列に並べた配列と dim をやめた）
//   - 輪の向きを揃える処理と、輪が交わるとき、穴がほかの輪に触れるときの処理を省いた
//   - 1 つの輪が同じ点を 2 度通る形で抜けが残るのを直した（leftmost と locallyInside）
//   - 一直線に並ぶ点は、耳がなくなったときにまとめて外す
//   - 三角形の数に上限を置いた
//   - 線分の接触（touches）を、向きの場合分けではなく外接矩形の重なりと向きの積で判定する
//   - 1 点だけの穴（steiner point）、deviation・lastDeviation・refine・flatten を省いた
//   - 速さのための工夫のうち、穴をつなぐ相手を探す区画の索引、z 順の基数ソート、点の少ない形の総当たりを省いた
package earcut

import (
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 輪の上の点。輪は双方向の循環リストで持つ
type node struct {
	index      int
	x, y       float64
	prev, next *node
	// z 順の曲線の上の位置と、その順の前後
	z            int
	prevZ, nextZ *node
}

// 点の番号の組を反時計回りの三角形で返す。points は外周のあとに穴が続き、holes は穴の始まりの番号。
// outline.Region の多角形であること（外周は反時計回り、穴は時計回りで、輪どうしは交わりも触れ合いもしない。
// 1 つの輪が同じ点を 2 度通ることはある）。そうでなければ抜けや重なりが出る。
// 座標は float64 にしても誤差が出ない大きさ（差の積の和が 2^53 まで）にする
func Triangulate(points []outline.GridPoint, holes []int) [][3]int {
	return clipAll(points, holes).triangles
}

func clipAll(points []outline.GridPoint, holes []int) *clipper {
	starts := slices.Concat([]int{0}, holes, []int{len(points)})
	rings := make([]*node, len(starts)-1)
	for i := range rings {
		rings[i] = newRing(points, starts[i], starts[i+1])
	}
	outer := rings[0]
	eliminateHoles(rings[1:], outer)

	// 穴を 1 つつなぐと点が 2 つ増え、三角形は点より少ない
	const joined = 2
	c := &clipper{
		triangles: make([][3]int, 0, len(points)+joined*len(holes)),
		pending:   []*node{outer},
		curve:     newCurve(points[:starts[1]]),
	}
	for len(c.pending) > 0 {
		last := len(c.pending) - 1
		ring := c.pending[last]
		c.pending = c.pending[:last]
		c.clip(ring)
	}
	return c
}

type clipper struct {
	// 容量は三角形の数の上限。Triangulate からは届かず、輪のつなぎ方を壊す変更をしたときに
	// メモリを使い切らないための歯止め
	triangles [][3]int
	// 分けた輪のうち、まだ三角形にしていないもの。再帰にすると TinyGo のスタックが溢れうる
	pending []*node
	curve   curve
	// 耳かを確かめるために調べた点の数。遅さの退行をテストで見る
	checked int
}

// 耳（ほかの点を含まない、出っ張った角）を 1 つずつ切り取る
func (c *clipper) clip(ear *node) {
	c.curve.link(ear)
	// 出っ張りだけの輪では、どの角も耳になる。確かめると、扇形の長い三角形ごとに多くの点を調べることになる
	convex := isConvex(ear)
	stop := ear
	for ear.prev != ear.next && len(c.triangles) < cap(c.triangles) {
		prev, next := ear.prev, ear.next
		if area(prev, ear, next) < 0 && (convex || c.isEar(ear)) {
			c.triangles = append(c.triangles, [3]int{prev.index, ear.index, next.index})
			ear.remove()
			ear, stop = next, next
			continue
		}
		ear = next
		if ear != stop {
			continue
		}
		// 1 周しても耳がない
		filtered, removed := filterPoints(ear)
		if !removed {
			c.split(ear)
			return
		}
		ear, stop = filtered, filtered
	}
}

func (c *clipper) isEar(ear *node) bool {
	t := newCorner(ear)
	minZ, maxZ := c.curve.at(t.minX, t.minY), c.curve.at(t.maxX, t.maxY)
	for p := ear.prevZ; p != nil && p.z >= minZ; p = p.prevZ {
		c.checked++
		if t.blockedBy(p) {
			return false
		}
	}
	for p := ear.nextZ; p != nil && p.z <= maxZ; p = p.nextZ {
		c.checked++
		if t.blockedBy(p) {
			return false
		}
	}
	return true
}

// 角の三角形と、その外接矩形
type corner struct {
	a, b, c                *node
	minX, minY, maxX, maxY float64
}

func newCorner(b *node) corner {
	a, c := b.prev, b.next
	return corner{
		a: a, b: b, c: c,
		minX: min(a.x, b.x, c.x), minY: min(a.y, b.y, c.y),
		maxX: max(a.x, b.x, c.x), maxY: max(a.y, b.y, c.y),
	}
}

// 出っ張った点だけが中に入ることはないので、へこんだ点だけを数える。辺に触れるだけの点で止まらずに済む
func (t *corner) blockedBy(p *node) bool {
	return t.near(p) && p != t.a && p != t.c && inTriangle(t.a, t.b, t.c, p) && area(p.prev, p, p.next) >= 0
}

// 外接矩形に入るか。inTriangle だけでも結果は同じだが、先に外すほうが速い
func (t *corner) near(p *node) bool {
	return p.x >= t.minX && p.x <= t.maxX && p.y >= t.minY && p.y <= t.maxY
}

// 内側を通る対角線で輪を 2 つに分け、それぞれを後で三角形にする
func (c *clipper) split(start *node) {
	for a := range start.ring() {
		for b := a.next.next; b != a.prev; b = b.next {
			if isValidDiagonal(a, b) {
				c.pending = append(c.pending, connect(a, b), a)
				return
			}
		}
	}
}
