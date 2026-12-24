package mesh_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestPocket(t *testing.T) {
	t.Parallel()
	outer := ring(0, 0, 9000, 0, 9000, 5000, 0, 5000)
	tests := []struct {
		name          string
		polygon       outline.Polygon
		z0, floor, z1 float64
		// 体積（mm³）と三角形の数
		volume float64
		facets int
	}{
		{name: "no pocket", polygon: outline.Polygon{Outer: outer}, floor: 1, z1: 3, volume: 9 * 5 * 3, facets: 12},
		{
			name:    "one pocket",
			polygon: outline.Polygon{Outer: outer, Holes: [][]grid{ring(2000, 2000, 2000, 3000, 3000, 3000, 3000, 2000)}},
			floor:   1, z1: 3, volume: 9*5*3 - 1*1*2, facets: 28,
		},
		{
			name:    "below zero",
			polygon: outline.Polygon{Outer: outer, Holes: [][]grid{ring(2000, 2000, 2000, 3000, 3000, 3000, 3000, 2000)}},
			z0:      -3, floor: -1, z1: -0.5, volume: 9*5*2.5 - 1*1*0.5, facets: 28,
		},
		// 2 つの穴の下の辺が同じ直線にのる
		{
			name: "two pockets on one line",
			polygon: outline.Polygon{Outer: outer, Holes: [][]grid{
				ring(2000, 2000, 2000, 3000, 3000, 3000, 3000, 2000),
				ring(6000, 2000, 6000, 3000, 7000, 3000, 7000, 2000),
			}},
			floor: 1, z1: 3, volume: 9*5*3 - 2*1*1*2, facets: 44,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pos, err := mesh.Pocket(tt.polygon, tt.z0, tt.floor, tt.z1)
			if err != nil {
				t.Fatal(err)
			}
			if len(pos) != tt.facets*9 {
				t.Errorf("triangles = %d, want %d", len(pos)/9, tt.facets)
			}
			checkShell(t, pos, tt.volume)
		})
	}
}

func TestPocketError(t *testing.T) {
	t.Parallel()
	const far = outline.MaxGrid
	inf := math.Inf(1)
	outer := ring(0, 0, 9000, 0, 9000, 5000, 0, 5000)
	good := outline.Polygon{Outer: outer, Holes: [][]grid{ring(2000, 2000, 2000, 3000, 3000, 3000, 3000, 2000)}}
	tests := []struct {
		name          string
		polygon       outline.Polygon
		z0, floor, z1 float64
	}{
		{name: "floor at the bottom", polygon: good, z0: 1, floor: 1, z1: 2},
		{name: "floor below the bottom", polygon: good, z0: 1, floor: 0, z1: 2},
		{name: "floor at the top", polygon: good, floor: 2, z1: 2},
		{name: "floor above the top", polygon: good, floor: 3, z1: 2},
		{name: "NaN bottom", polygon: good, z0: math.NaN(), floor: 1, z1: 2},
		{name: "NaN floor", polygon: good, floor: math.NaN(), z1: 2},
		{name: "NaN top", polygon: good, floor: 1, z1: math.NaN()},
		{name: "infinite bottom", polygon: good, z0: -inf, floor: 1, z1: 2},
		{name: "infinite top", polygon: good, floor: 1, z1: inf},
		{name: "over the limit", polygon: outline.Polygon{Outer: ring(0, 0, far+1, 0, 0, 1)}, floor: 1, z1: 2},
		{name: "clockwise outer", polygon: outline.Polygon{Outer: good.Holes[0]}, floor: 1, z1: 2},
		{name: "counterclockwise hole", polygon: outline.Polygon{Outer: outer, Holes: [][]grid{outer}}, floor: 1, z1: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if pos, err := mesh.Pocket(tt.polygon, tt.z0, tt.floor, tt.z1); err == nil || pos != nil {
				t.Errorf("err = %v, %d values, want an error and nil", err, len(pos))
			}
		})
	}
}

// どの辺も逆向きの辺と 1 対 1 で、つぶれた三角形がなく、外向きなら正になる符号付きの体積が合う
func checkShell(t *testing.T, pos []float32, volume float64) {
	t.Helper()
	var got float64
	edges := map[[2]vtx]int{}
	for i := 0; i < len(pos); i += 9 {
		tri := [3]vtx{vtx(pos[i : i+3]), vtx(pos[i+3 : i+6]), vtx(pos[i+6 : i+9])}
		a, b, c := tri[0].vec(), tri[1].vec(), tri[2].vec()
		normal := b.sub(a).cross(c.sub(a))
		if normal.dot(normal) == 0 {
			t.Errorf("triangle %d %v is degenerate", i/9, tri)
		}
		got += a.dot(b.cross(c)) / 6
		for j := range tri {
			edges[[2]vtx{tri[j], tri[(j+1)%3]}]++
		}
	}
	for e, n := range edges {
		if rev := edges[[2]vtx{e[1], e[0]}]; n != 1 || rev != 1 {
			t.Errorf("edge %v appears %d times, reverse %d times", e, n, rev)
		}
	}
	if math.Abs(got-volume) > 1e-6*volume {
		t.Errorf("volume = %g, want %g", got, volume)
	}
}
