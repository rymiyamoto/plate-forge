package mesh_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestCovers(t *testing.T) {
	t.Parallel()
	a, b, c, d := grid{X: 0, Y: 0}, grid{X: 2, Y: 0}, grid{X: 2, Y: 2}, grid{X: 0, Y: 2}
	middle := grid{X: 1, Y: 1}
	square := outline.Polygon{Outer: []grid{a, b, c, d}}
	framed := outline.Polygon{Outer: []grid{a, b, c, d}, Holes: [][]grid{{a, c, b}}}
	tests := []struct {
		name    string
		tris    [][3]grid
		polygon outline.Polygon
		want    bool
	}{
		{name: "two triangles", tris: [][3]grid{{a, b, c}, {a, c, d}}, polygon: square, want: true},
		{name: "hole takes one triangle", tris: [][3]grid{{a, c, d}}, polygon: framed, want: true},
		{
			name: "same point twice in a row", tris: [][3]grid{{a, b, c}, {a, c, d}},
			polygon: outline.Polygon{Outer: []grid{a, b, b, c, d}}, want: true,
		},
		{name: "gap", tris: [][3]grid{{a, b, c}}, polygon: square},
		{name: "nothing covers a clockwise diamond", polygon: outline.Polygon{Outer: ring(0, 2, 2, 4, 4, 2, 2, 0)}},
		{name: "overlap", tris: [][3]grid{{a, b, c}, {a, c, d}, {a, b, c}}, polygon: square},
		// 左の端が同じ辺どうしで、向きが打ち消し合って見える
		{name: "nothing covers a zigzag", polygon: outline.Polygon{Outer: ring(0, 0, 4, 0, 2, 1, 4, 4)}},
		// 抜けと重なりが同じ大きさで、面積だけは合う
		{name: "same area but overlapping", tris: [][3]grid{{a, b, c}, {a, b, c}}, polygon: square},
		// 対角線の途中の点が片側にだけある（T 字接合）
		{name: "vertex in the middle of a side", tris: [][3]grid{{a, b, c}, {a, middle, d}, {middle, c, d}}, polygon: square},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mesh.IsCovered(tt.tris, tt.polygon); got != tt.want {
				t.Errorf("covers = %t, want %t", got, tt.want)
			}
		})
	}
}
