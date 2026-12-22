package earcut_test

import (
	"fmt"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh/internal/earcut"
)

func TestTouches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// p1、q1、p2、q2
		ends []grid
		want bool
	}{
		{name: "cross", ends: ring(0, 0, 4, 4, 0, 4, 4, 0), want: true},
		{name: "side passes an end", ends: ring(0, 0, 4, 0, 1, 0, 2, 3), want: true},
		{name: "share an end", ends: ring(0, 0, 4, 0, 4, 0, 5, 3), want: true},
		{name: "share an end on one line", ends: ring(0, 0, 2, 1, 2, 1, 4, 2), want: true},
		{name: "overlap on one line", ends: ring(0, 0, 4, 2, 2, 1, 6, 3), want: true},
		{name: "one inside the other", ends: ring(0, 0, 6, 3, 2, 1, 4, 2), want: true},
		{name: "same", ends: ring(0, 0, 2, 1, 0, 0, 2, 1), want: true},
		{name: "apart on one line", ends: ring(0, 0, 1, 1, 2, 2, 4, 4)},
		{name: "apart on a horizontal line", ends: ring(0, 0, 1, 0, 2, 0, 3, 0)},
		{name: "parallel", ends: ring(0, 0, 4, 0, 0, 1, 4, 1)},
		{name: "parallel and one step apart", ends: ring(0, 0, 2, 1, 1, 1, 3, 2)},
		{name: "one short of a crossing", ends: ring(0, 0, 4, 0, 1, 1, 2, 3)},
		// 外接矩形は重なり、線分の片方だけがもう片方の直線をまたぐ
		{name: "line crosses only one of them", ends: ring(0, 0, 9, 9, 5, 4, 8, 0)},
		{name: "line touches only one of them", ends: ring(0, 0, 9, 9, 5, 0, 8, 7)},
	}
	for _, tt := range tests {
		// 90 度ずつ回したものと裏返したもので、軸と大小を入れ替えて試す
		for way := range 8 {
			t.Run(fmt.Sprintf("%s, way %d", tt.name, way), func(t *testing.T) {
				t.Parallel()
				p := turned(tt.ends, way)
				if got := earcut.SegmentsTouch(p[0], p[1], p[2], p[3]); got != tt.want {
					t.Errorf("touches(%v) = %t, want %t", p, got, tt.want)
				}
				if got := earcut.SegmentsTouch(p[2], p[3], p[0], p[1]); got != tt.want {
					t.Errorf("touches(%v) with the segments swapped = %t, want %t", p, got, tt.want)
				}
			})
		}
	}
}

func TestInTriangle(t *testing.T) {
	t.Parallel()
	corners := ring(0, 0, 4, 0, 0, 4)
	tests := []struct {
		name string
		at   grid
		want bool
	}{
		{name: "inside", at: grid{X: 1, Y: 1}, want: true},
		{name: "corner", at: grid{X: 4, Y: 0}, want: true},
		{name: "on the first side", at: grid{X: 1, Y: 0}, want: true},
		{name: "on the second side", at: grid{X: 3, Y: 1}, want: true},
		{name: "on the third side", at: grid{X: 0, Y: 1}, want: true},
		{name: "outside the first side", at: grid{X: 1, Y: -1}},
		{name: "outside the second side", at: grid{X: 3, Y: 2}},
		{name: "outside the third side", at: grid{X: -1, Y: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.TriangleContains(corners[0], corners[1], corners[2], tt.at); got != tt.want {
				t.Errorf("inTriangle(%v) = %t, want %t", tt.at, got, tt.want)
			}
		})
	}
}

func TestCornerNear(t *testing.T) {
	t.Parallel()
	corners := ring(1, 5, 3, 2, 7, 4)
	tests := []struct {
		name string
		at   grid
		want bool
	}{
		{name: "inside", at: grid{X: 3, Y: 4}, want: true},
		{name: "in the box but not in the triangle", at: grid{X: 6, Y: 5}, want: true},
		{name: "left end", at: grid{X: 1, Y: 3}, want: true},
		{name: "right end", at: grid{X: 7, Y: 3}, want: true},
		{name: "lower end", at: grid{X: 4, Y: 2}, want: true},
		{name: "upper end", at: grid{X: 4, Y: 5}, want: true},
		{name: "left", at: grid{X: 0, Y: 3}},
		{name: "right", at: grid{X: 8, Y: 3}},
		{name: "below", at: grid{X: 4, Y: 1}},
		{name: "above", at: grid{X: 4, Y: 6}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.CornerNear(corners[0], corners[1], corners[2], tt.at); got != tt.want {
				t.Errorf("near(%v) = %t, want %t", tt.at, got, tt.want)
			}
		})
	}
}

func TestLocallyInside(t *testing.T) {
	t.Parallel()
	// どちらの角も (0, 0) にあり、輪は左を内側に見て進む
	left, down := grid{X: -1}, grid{Y: -1}
	right, up := grid{X: 1}, grid{Y: 1}
	tests := []struct {
		name           string
		prev, next, to grid
		want           bool
	}{
		{name: "through a convex corner", prev: up, next: right, to: grid{X: 1, Y: 1}, want: true},
		{name: "beyond the next side", prev: up, next: right, to: grid{X: 1, Y: -1}},
		{name: "beyond the previous side", prev: up, next: right, to: grid{X: -1, Y: 1}},
		{name: "along the next side", prev: up, next: right, to: grid{X: 2}},
		{name: "along the previous side", prev: up, next: right, to: grid{Y: 2}},
		{name: "just inside the previous side", prev: right, next: up, to: grid{X: 1, Y: -1}, want: true},
		{name: "just inside the next side", prev: right, next: up, to: grid{X: -1, Y: 1}, want: true},
		{name: "outside a reflex corner", prev: right, next: up, to: grid{X: 1, Y: 1}},
		{name: "along the next side of a reflex corner", prev: right, next: up, to: grid{Y: 2}},
		{name: "along the previous side of a reflex corner", prev: right, next: up, to: grid{X: 2}},
		{name: "left of a straight side", prev: left, next: right, to: up, want: true},
		{name: "right of a straight side", prev: left, next: right, to: down},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.LooksInside(tt.prev, grid{}, tt.next, tt.to); got != tt.want {
				t.Errorf("locallyInside = %t, want %t", got, tt.want)
			}
		})
	}
}
