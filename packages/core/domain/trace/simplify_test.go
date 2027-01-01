package trace_test

import (
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type shape struct {
	name          string
	width, height int
	inside        func(x, y float64) bool
	// 元の形の縁までの距離
	distance func(p outline.Point) float64
	area     float64
	// 点の数の上限。段や揺れが残ると超える
	points int
}

func polygon(name string, width, height, points int, corners ...outline.Point) shape {
	side := func(i int, x, y float64) float64 {
		a, b := corners[i], corners[(i+1)%len(corners)]
		return ((b.X-a.X)*(y-a.Y) - (b.Y-a.Y)*(x-a.X)) / math.Hypot(b.X-a.X, b.Y-a.Y)
	}
	nearest := func(x, y float64) float64 {
		d := math.Inf(1)
		for i := range corners {
			d = min(d, side(i, x, y))
		}
		return d
	}
	return shape{
		name: name, width: width, height: height, points: points,
		inside:   func(x, y float64) bool { return nearest(x, y) > 0 },
		distance: func(p outline.Point) float64 { return math.Abs(nearest(p.X, p.Y)) },
		area:     area([]outline.Ring{corners}),
	}
}

func circle(name string, size int, r float64, points int) shape {
	c := float64(size) / 2
	return shape{
		name: name, width: size, height: size, points: points,
		inside:   func(x, y float64) bool { return math.Hypot(x-c, y-c) < r },
		distance: func(p outline.Point) float64 { return math.Abs(math.Hypot(p.X-c, p.Y-c) - r) },
		area:     math.Pi * r * r,
	}
}

func tilted(cx, cy, w, h, degrees float64) []outline.Point {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	out := rect(-w/2, -h/2, w/2, h/2)
	for i, p := range out {
		out[i] = outline.Point{X: cx + p.X*cos - p.Y*sin, Y: cy + p.X*sin + p.Y*cos}
	}
	return out
}

func shapes() []shape {
	return []shape{
		polygon("offset square", 20, 20, 4, rect(3.3, 4.6, 15.25, 14.9)...),
		polygon("tilted square", 60, 60, 4, tilted(30, 30, 38, 34, 17)...),
		polygon("diamond", 60, 60, 4, tilted(30, 30, 34, 34, 45)...),
		polygon("gentle slope", 200, 40, 4, tilted(100, 20, 180, 8, 4)...),
		polygon("steep slope", 40, 200, 4, tilted(20, 100, 180, 8, 86)...),
		polygon("thin slope", 120, 120, 6, tilted(60, 60, 120, 6, 31)...),
		circle("circle", 60, 23.4, 32),
		circle("dot", 12, 3.7, 14),
	}
}

func TestTraceEdges(t *testing.T) {
	t.Parallel()
	for _, s := range shapes() {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			img := shade(s.width, s.height, s.inside)
			// ぼかした縁は、画素より細かい位置に置き、角も鈍らせない
			checkShape(t, s, mustTrace(t, img).Dark, .25, .035)
			// 階調のない縁でも、段を残さない
			s.points *= 3
			checkShape(t, s, mustTrace(t, harden(img)).Dark, 1, .12)
		})
	}
}

func checkShape(t *testing.T, s shape, got []outline.Ring, off, share float64) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("rings = %v, want one", got)
	}
	for _, p := range got[0] {
		if d := s.distance(p); d > off {
			t.Errorf("%v is %.2f pixels off", p, d)
		}
	}
	if len(got[0]) > s.points {
		t.Errorf("%d points, want at most %d: %v", len(got[0]), s.points, got[0])
	}
	if a := area(got); math.Abs(a-s.area) > s.area*share {
		t.Errorf("area = %g, want %g", a, s.area)
	}
}

// 画像の縁に沿う 1 画素の線は、段とみなして縁から離さない
func TestTraceBorderLines(t *testing.T) {
	t.Parallel()
	const width, height = 60, 50
	tests := []struct {
		name    string
		line    outline.Rect
		corners [2]outline.Point
	}{
		{"top", outline.Rect{MinX: 20, MaxX: 40, MaxY: 1}, [...]outline.Point{{X: 20}, {X: 40}}},
		{
			"bottom", outline.Rect{MinX: 20, MinY: height - 1, MaxX: 40, MaxY: height},
			[...]outline.Point{{X: 20, Y: height}, {X: 40, Y: height}},
		},
		{"left", outline.Rect{MinY: 20, MaxX: 1, MaxY: 40}, [...]outline.Point{{Y: 20}, {Y: 40}}},
		{
			"right", outline.Rect{MinX: width - 1, MinY: 20, MaxX: width, MaxY: 40},
			[...]outline.Point{{X: width, Y: 20}, {X: width, Y: 40}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mustTrace(t, harden(shade(width, height, func(x, y float64) bool {
				return tt.line.MinX < x && x < tt.line.MaxX && tt.line.MinY < y && y < tt.line.MaxY
			}))).Dark
			if len(got) != 1 || !slices.Contains(got[0], tt.corners[0]) || !slices.Contains(got[0], tt.corners[1]) {
				t.Errorf("rings = %v, want one with %v", got, tt.corners)
			}
		})
	}
}

// 階調のない角の丸い四角の長い辺は、丸い所につられて傾かない
func TestTraceRoundedSquare(t *testing.T) {
	t.Parallel()
	inside := func(x, y float64) bool {
		dx, dy := max(20-x, x-100, 0), max(20-y, y-60, 0)
		return math.Hypot(dx, dy) < 15
	}
	got := mustTrace(t, harden(shade(120, 80, inside))).Dark
	if len(got) != 1 {
		t.Fatalf("rings = %v", got)
	}
	flat := 0.0
	for i, p := range got[0] {
		if q := got[0][(i+1)%len(got[0])]; p.Y == q.Y && (p.Y == 5 || p.Y == 75) {
			flat += math.Abs(p.X - q.X)
		}
	}
	if flat < 160 {
		t.Errorf("flat sides are %g long in total, want at least 160: %v", flat, got[0])
	}
}

// 角が 1 つだけの形。輪のどこから始まっても、その角を残す
func TestTraceOneCorner(t *testing.T) {
	t.Parallel()
	const center, r = 30, 20
	for _, to := range []outline.Point{{X: 1, Y: 1}, {X: -1, Y: 1}, {X: -1, Y: -1}, {X: 1, Y: -1}} {
		// 円に、中心から 1 辺が半径の四角を足す
		img := shade(center*2, center*2, func(x, y float64) bool {
			dx, dy := (x-center)*to.X, (y-center)*to.Y
			return math.Hypot(dx, dy) < r || (dx > 0 && dy > 0 && dx < r && dy < r)
		})
		got := mustTrace(t, img).Dark
		if len(got) != 1 {
			t.Fatalf("%v: rings = %v", to, got)
		}
		corner := outline.Point{X: center + r*to.X, Y: center + r*to.Y}
		near := func(p outline.Point) bool { return math.Hypot(p.X-corner.X, p.Y-corner.Y) < .1 }
		if !slices.ContainsFunc(got[0], near) {
			t.Errorf("%v: no point at %v: %v", to, corner, got[0])
		}
		// 円の 4 分の 3 と四角の 1 つ
		if a, want := area(got), r*r*(math.Pi*.75+1); math.Abs(a-want) > want*.01 || len(got[0]) > 24 {
			t.Errorf("%v: area = %g with %d points, want %g", to, a, len(got[0]), want)
		}
	}
}
