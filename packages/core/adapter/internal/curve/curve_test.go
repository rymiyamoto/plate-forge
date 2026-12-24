package curve_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func near(p, q outline.Point) bool { return math.Hypot(p.X-q.X, p.Y-q.Y) < 1e-12 }

func TestTolerance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		size, want float64
	}{
		{name: "the plate", size: 170, want: 0.01},
		{name: "twice the plate", size: 340, want: 0.02},
		{name: "nothing", size: 0, want: math.SmallestNonzeroFloat64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := curve.Tolerance(tt.size)
			if math.Abs(got-tt.want) > 1e-15 || got == 0 {
				t.Errorf("Tolerance(%g) = %g, want %g", tt.size, got, tt.want)
			}
		})
	}
}

func TestQuad(t *testing.T) {
	t.Parallel()
	from, q, end := outline.Point{X: 1, Y: 2}, outline.Point{X: 5, Y: 10}, outline.Point{X: 9, Y: -4}
	s := curve.Quad(from, q, end)
	if !s.Curve || s.End != end {
		t.Fatalf("Quad() = %+v, want a curve to %v", s, end)
	}
	for _, at := range []float64{0, 0.25, 0.5, 1} {
		a, b, c := (1-at)*(1-at), 2*at*(1-at), at*at
		want := outline.Point{X: a*from.X + b*q.X + c*end.X, Y: a*from.Y + b*q.Y + c*end.Y}
		if got := s.At(from, at); !near(got, want) {
			t.Errorf("At(%g) = %v, want %v", at, got, want)
		}
	}
}

func TestDivisions(t *testing.T) {
	t.Parallel()
	line := func(c1, c2, end outline.Point) curve.Segment {
		return curve.Segment{C1: c1, C2: c2, End: end, Curve: true}
	}
	// 2 階差分は (0,-4) と (-4,0) で、6/8 倍した 3 が n² × tolerance になる
	bent := line(outline.Point{Y: 4}, outline.Point{X: 0, Y: 4}, outline.Point{X: -4, Y: 4})
	tests := []struct {
		name      string
		from      outline.Point
		s         curve.Segment
		tolerance float64
		want      int
	}{
		{name: "line", s: curve.Segment{C1: outline.Point{X: 9}, End: outline.Point{Y: 1}}, tolerance: 0.1, want: 1},
		{name: "exactly 2", s: bent, tolerance: 0.75, want: 2},
		{name: "just over 2", s: bent, tolerance: 0.74, want: 3},
		{name: "exactly 10", s: bent, tolerance: 0.03, want: 10},
		{
			name: "control points on the chord", tolerance: 1e-6, want: 1,
			s: line(outline.Point{X: 9, Y: 9}, outline.Point{X: 1, Y: 1}, outline.Point{X: 10, Y: 10}),
		},
		{
			name: "control points as far as the tolerance", tolerance: 1, want: 1,
			s: line(outline.Point{X: 1, Y: 1}, outline.Point{X: 9, Y: -1}, outline.Point{X: 10}),
		},
		{
			name: "only one control point is far", from: outline.Point{X: 1, Y: 1}, tolerance: 0.75, want: 4,
			s: line(outline.Point{X: 3, Y: 7}, outline.Point{X: 6, Y: 1}, outline.Point{X: 9, Y: 1}),
		},
		// 弦の延長の上にあっても、弦からは離れている
		{
			name: "control points beyond the end", tolerance: 1.5, want: 2,
			s: line(outline.Point{X: 8}, outline.Point{X: 8}, outline.Point{X: 4}),
		},
		{
			name: "control points before the start", tolerance: 1.5, want: 2,
			s: line(outline.Point{X: -4}, outline.Point{X: -4}, outline.Point{X: 4}),
		},
		{
			name: "back to the start", tolerance: 0.03, want: 10,
			s: line(outline.Point{Y: 4}, outline.Point{Y: 4}, outline.Point{}),
		},
		{
			name: "loop as small as the tolerance", tolerance: 1, want: 1,
			s: line(outline.Point{X: 1}, outline.Point{X: -1}, outline.Point{}),
		},
		{
			name: "chord shorter than the tolerance", tolerance: 1, want: 1,
			s: line(outline.Point{X: 0.5, Y: 1}, outline.Point{Y: -1}, outline.Point{X: 0.5}),
		},
		{name: "too fine", s: bent, tolerance: math.SmallestNonzeroFloat64, want: 60_001},
		{
			name: "bent away from the origin", from: outline.Point{X: 5, Y: 3}, tolerance: 0.03, want: 10,
			s: line(outline.Point{X: 5, Y: 7}, outline.Point{X: 5, Y: 7}, outline.Point{X: 1, Y: 7}),
		},
		// 制御点は弦の途中から、ちょうど許容の 1 だけ離れている
		{
			name: "chord away from the origin", from: outline.Point{X: 20, Y: 30}, tolerance: 1, want: 1,
			s: line(outline.Point{X: 21, Y: 31}, outline.Point{X: 29, Y: 29}, outline.Point{X: 30, Y: 30}),
		},
		{
			name: "upright chord away from the origin", from: outline.Point{X: 20, Y: 30}, tolerance: 1, want: 1,
			s: line(outline.Point{X: 21, Y: 31}, outline.Point{X: 19, Y: 39}, outline.Point{X: 20, Y: 40}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.s.Divisions(tt.from, tt.tolerance); got != tt.want {
				t.Errorf("Divisions() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestAppendTo(t *testing.T) {
	t.Parallel()
	arch := curve.Quad(outline.Point{}, outline.Point{X: 2, Y: 4}, outline.Point{X: 4})
	tests := []struct {
		name string
		s    curve.Segment
		n    int
		want outline.Ring
	}{
		{name: "line", s: curve.Segment{End: outline.Point{X: 1}}, n: 1, want: outline.Ring{{}, {X: 1}}},
		{name: "to the same point", s: curve.Segment{}, n: 1, want: outline.Ring{{}}},
		{name: "curve as one line", s: arch, n: 1, want: outline.Ring{{}, {X: 4}}},
		{name: "curve in 2", s: arch, n: 2, want: outline.Ring{{}, {X: 2, Y: 2}, {X: 4}}},
		{
			name: "curve in 4", s: arch, n: 4,
			want: outline.Ring{{}, {X: 1, Y: 1.5}, {X: 2, Y: 2}, {X: 3, Y: 1.5}, {X: 4}},
		},
		{name: "curve that stays", s: curve.Segment{Curve: true}, n: 3, want: outline.Ring{{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.s.AppendTo(outline.Ring{{}}, tt.n)
			if len(got) != len(tt.want) {
				t.Fatalf("AppendTo() = %v, want %v", got, tt.want)
			}
			for i := range got {
				if !near(got[i], tt.want[i]) {
					t.Errorf("point %d = %v, want %v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
