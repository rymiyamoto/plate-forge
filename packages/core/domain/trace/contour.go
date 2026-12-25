package trace

import (
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 点を減らす前の輪郭の長さ（画素の境を渡る回数）の上限。超えるのは、全面が砂目のような画像
const (
	// 時間を抑える。4096×4096 に円の線を 300 本描いたもので 90 万ほど
	maxSteps = 1 << 21
	// 輪 1 つの分をまとめて持つので、メモリを抑える
	maxLength = 1 << 20
)

type tracer struct {
	width, height int
	level         []uint8
	// 残りの点の数
	points int
	rings  []outline.Ring
	// 右隣が外にある画素を、輪に入れたか
	seen bitset
	// 輪ごとに使い回す
	raw []vertex
	// 輪の幅か高さの、いちばん大きいもの
	longest float64
}

type pixel struct{ x, y int }

func (p pixel) add(q pixel) pixel { return pixel{x: p.x + q.x, y: p.y + q.y} }

func (p pixel) negate() pixel { return pixel{x: -p.x, y: -p.y} }

func (p pixel) turn() pixel { return pixel{x: -p.y, y: p.x} }

// 階調から求めた輪郭の上の点
type vertex struct {
	outline.Point

	// 内側の画素から外側の画素への向き
	out pixel
	// 黒と白が直に接していて、階調から位置が決まらない
	hard bool
	// 点を減らすときに残す
	fixed bool
}

type bitset []uint64

const wordBits = 64

func newBitset(n int) bitset { return make(bitset, n/wordBits+1) }

func (b bitset) has(i int) bool { return b[i/wordBits]>>(i%wordBits)&1 != 0 }

func (b bitset) set(i int) { b[i/wordBits] |= 1 << (i % wordBits) }

// 画像の縁の画素を 1 画素だけ外へ延ばし、その先は何もないとする。縁で画像を切り取ったときの角が、
// 延ばした分の外で丸まり、画像の中では丸まらない
func (t *tracer) at(p pixel) uint8 {
	if p.x < -1 || p.y < -1 || p.x > t.width || p.y > t.height {
		return 0
	}
	x, y := min(max(p.x, 0), t.width-1), min(max(p.y, 0), t.height-1)
	return t.level[y*t.width+x]
}

func (t *tracer) inside(p pixel) bool { return t.at(p) >= threshold }

const margins = 2 // 延ばした分の左右か上下

func (t *tracer) index(p pixel) int { return (p.y+1)*(t.width+margins) + p.x + 1 }

func (t *tracer) trace() error {
	t.seen = newBitset((t.width + margins) * (t.height + margins))
	steps := maxSteps
	right := pixel{x: 1}
	for y := -1; y <= t.height; y++ {
		for x := -1; x <= t.width; x++ {
			// どの輪も、右隣が外にある画素を通る
			p := pixel{x: x, y: y}
			if !t.inside(p) || t.inside(p.add(right)) || t.seen.has(t.index(p)) {
				continue
			}
			t.follow(border{in: p, out: right})
			t.longest = max(t.longest, longSide(t.raw))
			if steps -= len(t.raw); steps < 0 || len(t.raw) == maxLength {
				return ErrTooComplex
			}
			ring := simplify(t.raw)
			if t.points -= len(ring); t.points < 0 {
				return ErrTooComplex
			}
			if ring != nil {
				t.rings = append(t.rings, ring)
			}
		}
	}
	return nil
}

// 囲む四角の、長いほうの辺
func longSide(ring []vertex) float64 {
	low, high := ring[0].Point, ring[0].Point
	for _, p := range ring {
		low = outline.Point{X: min(low.X, p.X), Y: min(low.Y, p.Y)}
		high = outline.Point{X: max(high.X, p.X), Y: max(high.Y, p.Y)}
	}
	return max(high.X-low.X, high.Y-low.Y)
}

// 内側の画素 in と、そこから out の向きに隣り合う外側の画素の境
type border struct{ in, out pixel }

// start から、内側を同じ側に見て 1 周たどる（マーチングスクエア）。点が maxLength に届いたら途中でやめる
func (t *tracer) follow(start border) {
	t.raw = t.raw[:0]
	b := start
	for len(t.raw) < maxLength {
		if b.out == start.out {
			t.seen.set(t.index(b.in))
		}
		t.add(b.in, b.out)
		if b = t.step(b); b == start {
			return
		}
	}
}

func (t *tracer) step(b border) border {
	ahead := b.out.turn()
	in, out := b.in.add(ahead), b.in.add(b.out).add(ahead)
	switch p, q := t.inside(in), t.inside(out); {
	case p && !q:
		return border{in: in, out: b.out}
	case q && (p || t.joined(b.in, out)):
		return border{in: out, out: ahead.negate()}
	default:
		return border{in: b.in, out: ahead}
	}
}

// 斜めにだけ隣り合う内側の 2 画素が、間でつながっているか。4 画素の平均で決める。
// 階調のない細い斜めの線が切れないよう、ちょうど中間ならつなぐ
func (t *tracer) joined(p, q pixel) bool {
	const pair = 2 // 4 画素の合計は、中間の濃さ（最大の半分）の 4 倍と比べる
	sum := int(t.at(p)) + int(t.at(q)) + int(t.at(pixel{x: p.x, y: q.y})) + int(t.at(pixel{x: q.x, y: p.y}))
	return sum >= pair*math.MaxUint8
}

func (t *tracer) add(in, out pixel) {
	const (
		half  = 0.5
		level = threshold - half
		full  = math.MaxUint8
	)
	a, b := float64(t.at(in)), float64(t.at(in.add(out)))
	way := (a - level) / (a - b)
	x, y := float64(in.x)+half+float64(out.x)*way, float64(in.y)+half+float64(out.y)*way
	v := vertex{
		Point: outline.Point{X: min(max(x, 0), float64(t.width)), Y: min(max(y, 0), float64(t.height))},
		out:   out,
	}
	// 画像の縁で切れた所は、段ではなく本当の縁
	v.hard = a-b == full && 0 < x && x < float64(t.width) && 0 < y && y < float64(t.height)
	if n := len(t.raw); n == 0 || t.raw[n-1].Point != v.Point {
		t.raw = append(t.raw, v)
	}
}
