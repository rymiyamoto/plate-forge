package trace

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 単位は画素
const (
	// 階調から求めた点は、まっすぐな縁でも前後に 0.09 ずつ揺れる
	softTolerance = 0.25
	// 1 画素の幅の線は、両側がこれだけずれても重ならない
	hardTolerance = 0.35
	// 1 画素の点とみなす面積の上限。階調のない絵の輪郭は、1 画素だけなら 0.5、2 画素なら 1.5。ドット絵では 1 と 2
	dot = 1
)

func (v vertex) tolerance() float64 {
	if v.hard {
		return hardTolerance
	}
	return softTolerance
}

// 点を減らす。1 画素のごみは nil
func simplify(raw []vertex) outline.Ring {
	size := math.Abs(area(pointsOf(raw)))
	if size <= dot {
		return nil
	}
	leveled := level(sharpen(raw))
	ring := reduce(smooth(leveled))
	// 数画素の点や 1 画素の幅の線は、ならすとやせてしまう
	const thin = 0.8
	if math.Abs(area(ring)) < size*thin {
		ring = reduce(leveled)
	}
	const corners = 3
	if len(ring) < corners {
		return nil
	}
	return ring
}

func pointsOf(ring []vertex) outline.Ring {
	out := make(outline.Ring, len(ring))
	for i, p := range ring {
		out[i] = p.Point
	}
	return out
}

func area(ring outline.Ring) float64 {
	const half = 0.5
	sum := 0.0
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		sum += p.X*q.Y - p.Y*q.X
	}
	return sum * half
}

// 前後のまっすぐな所を延ばして戻した角
type corner struct {
	outline.Point

	// 後ろのまっすぐな所の、最初の点の番号
	to int
	// 前後の所が、まっすぐな線からどれだけずれているか
	off float64
}

// 角は、階調から求めた点では 1 画素ほど丸まるので、前後のまっすぐな所を延ばして戻す
func sharpen(raw []vertex) []vertex {
	n := len(raw)
	first := 0
	for ; ; first++ {
		if first == n {
			return raw
		}
		if c, ok := cornerAfter(raw, first, n+gaps); ok {
			// 角が輪の終わりと始まりにまたがらないよう、角のすぐ後ろから始める
			raw = slices.Concat(raw[c.to%n:], raw[:c.to%n])
			break
		}
	}
	out := make([]vertex, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, raw[i])
		if c, ok := cornerAfter(raw, i, n); ok {
			out = append(out, vertex{Point: c.Point, fixed: true})
			i = c.to - 1
		}
	}
	return out
}

const (
	// 角の片側で、まっすぐかを見る点の間の数
	side = 3
	// 角の前後の点の番号の差。角の画素の濃さしだいで、間に 2 点まで入る
	gaps = 3
)

// i 番の点のすぐ後ろにある角。後ろの点は last 番まで。すぐ先の点から始めたほうがまっすぐなら、そちらに譲る
func cornerAfter(raw []vertex, i, last int) (corner, bool) {
	best, ok := straightest(raw, i, last)
	for next := i + 1; ok && next < i+gaps; next++ {
		if c, found := straightest(raw, next, last); found && c.off < best.off {
			return corner{}, false
		}
	}
	return best, ok
}

func straightest(raw []vertex, i, last int) (corner, bool) {
	n := len(raw)
	best := corner{off: softTolerance}
	if n < side+side+gaps {
		return best, false
	}
	before := deviation(raw, i+n-side)
	found := false
	for to := i + 1; to <= min(i+gaps, last); to++ {
		off := max(before, deviation(raw, to))
		if off >= best.off {
			continue
		}
		p, ok := meet(raw[(i+n-side)%n].Point, raw[i%n].Point, raw[to%n].Point, raw[(to+side)%n].Point)
		if ok {
			best, found = corner{Point: p, to: to, off: off}, true
		}
	}
	return best, found
}

// from 番から side 個先までの点の、両端を結ぶ線からのずれ
func deviation(raw []vertex, from int) float64 {
	n := len(raw)
	a, b := raw[from%n].Point, raw[(from+side)%n].Point
	off := 0.0
	for k := from + 1; k < from+side; k++ {
		off = max(off, distance(raw[k%n].Point, a, b))
	}
	return off
}

// a から b へ進む線と、c から d へ進む線が、b の先で c の手前のすぐ近くで大きく曲がって交わるなら、その点
func meet(a, b, c, d outline.Point) (outline.Point, bool) {
	const (
		reach = 1.5
		// 75 度以上。円のように滑らかに曲がる所を角にしない
		bend = 0.26
	)
	ux, uy, vx, vy := b.X-a.X, b.Y-a.Y, d.X-c.X, d.Y-c.Y
	u, v := math.Hypot(ux, uy), math.Hypot(vx, vy)
	cross := ux*vy - uy*vx
	if ux*vx+uy*vy > bend*u*v || cross == 0 {
		return outline.Point{}, false
	}
	wx, wy := c.X-b.X, c.Y-b.Y
	// b から先へ、c から手前への長さ
	ahead, back := (wx*vy-wy*vx)/cross*u, (wy*ux-wx*uy)/cross*v
	if ahead < 0 || ahead > reach || back < 0 || back > reach {
		return outline.Point{}, false
	}
	return outline.Point{X: b.X + ux/u*ahead, Y: b.Y + uy/u*ahead}, true
}

// 同じ向きに続く、階調のない縁の点の範囲。ほかの点は 1 つずつ。
// 点のスライスで持つと、TinyGo の GC が 1 つごとに点の配列の終わりまでたどり、点が 10 万を超えると何秒もかかる
type run struct{ from, to int }

func (r run) len() int { return r.to - r.from }

type steps struct {
	points []vertex
	runs   []run
}

func stepsOf(points []vertex) steps {
	// 1 つの段が、輪の終わりと始まりに分かれないようにする
	last := points[len(points)-1]
	first := max(slices.IndexFunc(points, func(p vertex) bool { return p.out != last.out }), 0)
	out := steps{points: slices.Concat(points[first:], points[:first])}
	from := 0
	for i, p := range out.points {
		if i+1 == len(out.points) || !p.sameEdge(out.points[i+1]) {
			out.runs = append(out.runs, run{from: from, to: i + 1})
			from = i + 1
		}
	}
	return out
}

func (v vertex) sameEdge(w vertex) bool { return v.hard && w.hard && v.out == w.out }

// 階調のない斜めの縁は、画素の段になる。元の線は段の真ん中あたりを通るので、段の途中の点だけにする
func level(points []vertex) []vertex {
	const half = 0.5
	s := stepsOf(points)
	n := len(s.runs)
	var out []vertex
	for i, r := range s.runs {
		p, q := s.points[r.from], s.points[r.to-1]
		if r.len() == 1 {
			out = append(out, p)
			continue
		}
		size := float64(r.len())
		start := s.inset(r, s.runs[(i+n-1)%n], s.runs[(i+n+n-1-1)%n])
		end := size - s.inset(r, s.runs[(i+1)%n], s.runs[(i+1+1)%n])
		for _, along := range [...]float64{start, end} {
			// 点は画素の真ん中にあるので、端から半画素入ったところが最初の点になる
			t := (along - half) / (size - 1)
			v := p
			v.X, v.Y = p.X+(q.X-p.X)*t, p.Y+(q.Y-p.Y)*t
			out = append(out, v)
		}
	}
	return out
}

// 段の端から、どれだけ離れた点を残すか。1 画素の段差の先にある隣の段が短ければ、元の線はそこで曲がっている
func (s steps) inset(r, step, beyond run) float64 {
	const half = 0.5
	if step.len() == 1 && s.points[step.from].hard && s.points[r.from].sameEdge(s.points[beyond.from]) {
		return half * float64(min(r.len(), beyond.len()))
	}
	return half
}

// 30 度前後の線では短い段が不ぞろいに並ぶので、真ん中の点だけにしても 0.5 近く揺れる。前後の点とならす
func smooth(points []vertex) []vertex {
	const (
		passes = 2
		// これより離れた点は、長い段の両端。ならすと、まっすぐな辺が傾く
		reach = 2
		// 前後と自分で 3 つ
		count = 3
	)
	n := len(points)
	near := func(v, w vertex) bool { return w.hard && math.Hypot(v.X-w.X, v.Y-w.Y) <= reach }
	for range passes {
		out := slices.Clone(points)
		for i, v := range points {
			before, after := points[(i+n-1)%n], points[(i+1)%n]
			if v.hard && near(v, before) && near(v, after) {
				out[i].X, out[i].Y = (before.X+v.X+after.X)/count, (before.Y+v.Y+after.Y)/count
			}
		}
		points = out
	}
	return points
}

// 折れ線からのずれが、消す点ごとの tolerance に収まるように点を選ぶ（Douglas–Peucker）
func reduce(points []vertex) outline.Ring {
	keep := make([]bool, len(points))
	for _, i := range ends(points) {
		keep[i] = true
	}
	n := len(points)
	first := slices.Index(keep, true)
	from := first
	for i := first + 1; i <= first+n; i++ {
		if keep[i%n] {
			split(points, keep, span{from: from, to: i})
			from = i
		}
	}
	var ring outline.Ring
	for i, p := range points {
		if keep[i] && (len(ring) == 0 || ring[len(ring)-1] != p.Point) {
			ring = append(ring, p.Point)
		}
	}
	if last := len(ring) - 1; ring[last] == ring[0] {
		ring = ring[:last]
	}
	return ring
}

// 必ず残す点の番号
func ends(points []vertex) []int {
	var fixed []int
	for i, p := range points {
		if p.fixed {
			fixed = append(fixed, i)
		}
	}
	const enough = 2
	if len(fixed) < enough {
		from := 0
		if len(fixed) > 0 {
			from = fixed[0]
		} else {
			// まっすぐな所の途中を残さないよう、端にある点から始める
			from = farthest(points, from)
		}
		fixed = []int{from, farthest(points, from)}
	}
	// 1 つの長い輪郭で、同じ点を何度も見る手間が膨らまないように区切る
	const chunk = 4096
	for i := chunk; i < len(points); i += chunk {
		fixed = append(fixed, i)
	}
	return fixed
}

func farthest(points []vertex, from int) int {
	best, far := from, 0.0
	for i, p := range points {
		if d := math.Hypot(p.X-points[from].X, p.Y-points[from].Y); d > far {
			best, far = i, d
		}
	}
	return best
}

// to は輪の始まりを越えて数える
type span struct{ from, to int }

// 再帰にすると TinyGo のスタックが溢れうる
func split(points []vertex, keep []bool, whole span) {
	n := len(points)
	stack := []span{whole}
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		a, b := points[s.from%n].Point, points[s.to%n].Point
		worst, at := 1.0, s.from
		for i := s.from + 1; i < s.to; i++ {
			p := points[i%n]
			if d := distance(p.Point, a, b) / p.tolerance(); d > worst {
				worst, at = d, i
			}
		}
		if at != s.from {
			keep[at%n] = true
			stack = append(stack, span{from: s.from, to: at}, span{from: at, to: s.to})
		}
	}
}

// 線分 ab までの距離
func distance(p, a, b outline.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if d2 := dx*dx + dy*dy; d2 > 0 {
		t = min(max(((p.X-a.X)*dx+(p.Y-a.Y)*dy)/d2, 0), 1)
	}
	return math.Hypot(p.X-a.X-dx*t, p.Y-a.Y-dy*t)
}
