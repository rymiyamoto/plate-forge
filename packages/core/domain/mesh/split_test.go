package mesh_test

import (
	"cmp"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 角 a・b・c の順に、それぞれの辺の途中にある点で分ける
func TestSplitTriangle(t *testing.T) {
	t.Parallel()
	a, b, c := grid{X: 0, Y: 0}, grid{X: 6, Y: 0}, grid{X: 0, Y: 6}
	ab, bc, ca := ring(2, 0, 4, 0), ring(4, 2, 2, 4), ring(0, 4, 0, 2)
	tests := []struct {
		name       string
		ab, bc, ca []grid
	}{
		{name: "no points"},
		{name: "ab", ab: ab},
		{name: "bc", bc: bc},
		{name: "ca", ca: ca},
		{name: "ab and bc", ab: ab, bc: bc},
		{name: "bc and ca", bc: bc, ca: ca},
		{name: "ca and ab", ab: ab, ca: ca},
		{name: "one on each", ab: ab[:1], bc: bc[:1], ca: ca[:1]},
		{name: "every side", ab: ab, bc: bc, ca: ca},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			outer := slices.Concat([]grid{a}, tt.ab, []grid{b}, tt.bc, []grid{c}, tt.ca)
			// 辺にのらない点と、延長の上の点は使わない
			points := slices.Concat(outer, ring(1, 1, 8, 0, 9, 9))
			slices.SortFunc(points, func(p, q grid) int {
				return cmp.Or(cmp.Compare(p.X, q.X), cmp.Compare(p.Y, q.Y))
			})
			got := mesh.SplitTriangle([3]grid{a, b, c}, points)
			if want := len(outer) - 2; len(got) != want {
				t.Errorf("triangles = %d, want %d: %v", len(got), want, got)
			}
			if !mesh.IsCovered(got, outline.Polygon{Outer: outer}) {
				t.Errorf("triangles do not cover %v: %v", outer, got)
			}
			for _, s := range got {
				if (outline.Polygon{Outer: s[:]}).DoubleArea() <= 0 {
					t.Errorf("triangle %v is not counterclockwise", s)
				}
			}
		})
	}
}
