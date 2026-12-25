package mesh_test

import (
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 左下の角が (x, y) で、一辺 1 mm の右回りの穴
func squareHole(x, y int64) []grid {
	return ring(x, y, x, y+1000, x+1000, y+1000, x+1000, y)
}

func TestLoft(t *testing.T) {
	t.Parallel()
	square := ring(0, 0, 9000, 0, 9000, 6000, 0, 6000)
	// 4 つ目の点が 3 つ目と重なる三角形
	corner := ring(0, 0, 9000, 0, 9000, 6000, 9000, 6000)
	// 最後の点が最初の点と重なる三角形
	closing := ring(0, 0, 9000, 0, 9000, 6000, 0, 0)
	wide := ring(-1000, -1000, 10000, -1000, 10000, 7000, -1000, 7000)
	wider := ring(-2000, -2000, 11000, -2000, 11000, 8000, -2000, 8000)
	step := ring(-1, -1, 9001, -1, 9001, 6001, -1, 6001)
	// 奥へだけ長い四角と、その縁に載る四角。左右の縁の途中にある点を、どちらの輪にも置く
	long := ring(0, 0, 9000, 0, 9000, 6000, 9000, 8000, 0, 8000, 0, 6000)
	split := ring(0, 0, 9000, 0, 9000, 6000, 9000, 6000, 0, 6000, 0, 6000)
	// 右の奥の角の点を重ねた四角と、その角を切り落とした形
	doubled := ring(-1000, -1000, 10000, -1000, 10000, 7000, 10000, 7000, -1000, 7000)
	cut := ring(0, 0, 9000, 0, 9000, 5000, 8000, 6000, 0, 6000)
	hole := squareHole(6000, 1000)
	pocket := []mesh.Level{{Ring: hole, Z: 1}, {Ring: hole, Z: 3}}
	tests := []struct {
		name          string
		outer, pocket []mesh.Level
		// 体積（mm³）と三角形の数
		volume float64
		facets int
	}{
		{
			name:   "straight",
			outer:  []mesh.Level{{Ring: square}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 9*6*3 - 2, facets: 28,
		},
		{
			name:   "straight below zero",
			outer:  []mesh.Level{{Ring: square, Z: -3}, {Ring: square, Z: -0.5}},
			pocket: []mesh.Level{{Ring: hole, Z: -1}, {Ring: hole, Z: -0.5}},
			volume: 9*6*2.5 - 0.5, facets: 28,
		},
		{
			name:   "three levels",
			outer:  []mesh.Level{{Ring: square}, {Ring: square, Z: 1}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 9*6*3 - 2, facets: 36,
		},
		{
			name: "narrowing with a leaning pocket",
			outer: []mesh.Level{
				{Ring: ring(-2000, -2000, 2000, -2000, 2000, 2000, -2000, 2000)},
				{Ring: ring(-1000, -1000, 1000, -1000, 1000, 1000, -1000, 1000), Z: 3},
			},
			pocket: []mesh.Level{
				{Ring: squareHole(-500, -900), Z: 1}, {Ring: squareHole(-500, -500), Z: 3},
			},
			volume: 16 + 4 + 8 - 2, facets: 28,
		},
		{
			name:   "side closing at the top",
			outer:  []mesh.Level{{Ring: square}, {Ring: corner, Z: 3}},
			pocket: pocket, volume: 45*3 - 2, facets: 26,
		},
		{
			name:   "side opening from the bottom",
			outer:  []mesh.Level{{Ring: corner}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 36*3 - 2, facets: 26,
		},
		{
			name:   "same point at both levels",
			outer:  []mesh.Level{{Ring: corner}, {Ring: corner, Z: 3}},
			pocket: pocket, volume: 27*3 - 2, facets: 24,
		},
		{
			name:   "last point on the first",
			outer:  []mesh.Level{{Ring: closing}, {Ring: closing, Z: 3}},
			pocket: pocket, volume: 27*3 - 2, facets: 24,
		},
		{
			name:   "shelf all around",
			outer:  []mesh.Level{{Ring: wide}, {Ring: wide, Z: 1}, {Ring: square, Z: 1}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 11*8 + 9*6*2 - 2, facets: 44,
		},
		{
			name:   "shelf narrower by one grid step",
			outer:  []mesh.Level{{Ring: step}, {Ring: step, Z: 1}, {Ring: square, Z: 1}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 9.002*6.002 + 9*6*2 - 2, facets: 44,
		},
		{
			name:   "shelf on one side",
			outer:  []mesh.Level{{Ring: long}, {Ring: long, Z: 1}, {Ring: split, Z: 1}, {Ring: split, Z: 3}},
			pocket: pocket, volume: 9*8 + 9*6*2 - 2, facets: 44,
		},
		{
			name:   "shelf around a cut corner",
			outer:  []mesh.Level{{Ring: doubled}, {Ring: doubled, Z: 1}, {Ring: cut, Z: 1}, {Ring: cut, Z: 3}},
			pocket: pocket, volume: 11*8 + 53.5*2 - 2, facets: 48,
		},
		{
			name: "two shelves at the same height",
			outer: []mesh.Level{
				{Ring: wider}, {Ring: wider, Z: 1}, {Ring: wide, Z: 1}, {Ring: square, Z: 1}, {Ring: square, Z: 3},
			},
			pocket: pocket, volume: 13*10 + 9*6*2 - 2, facets: 52,
		},
		{
			name:   "shelf at the top",
			outer:  []mesh.Level{{Ring: wide}, {Ring: wide, Z: 3}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 11*8*3 - 2, facets: 36,
		},
		{
			name:   "same ring at the same height",
			outer:  []mesh.Level{{Ring: square}, {Ring: square, Z: 1}, {Ring: square, Z: 1}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 9*6*3 - 2, facets: 36,
		},
		{
			name:   "same ring at the top",
			outer:  []mesh.Level{{Ring: square}, {Ring: square, Z: 3}, {Ring: square, Z: 3}},
			pocket: pocket, volume: 9*6*3 - 2, facets: 28,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pos, err := mesh.Loft(tt.outer, tt.pocket)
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

func TestLoftError(t *testing.T) {
	t.Parallel()
	const far = outline.MaxGrid
	inf := math.Inf(1)
	below := float64(math.Nextafter32(1, 0))
	square := ring(0, 0, 9000, 0, 9000, 6000, 0, 6000)
	wide := ring(-1000, -1000, 10000, -1000, 10000, 7000, -1000, 7000)
	hole := squareHole(6000, 1000)
	at := func(r []grid, heights ...float64) []mesh.Level {
		levels := make([]mesh.Level, len(heights))
		for i, z := range heights {
			levels[i] = mesh.Level{Ring: r, Z: z}
		}
		return levels
	}
	outer, pocket := at(square, 0, 3), at(hole, 1, 3)
	tests := []struct {
		name          string
		outer, pocket []mesh.Level
	}{
		{name: "nothing"},
		{name: "one outer level", outer: at(square, 3), pocket: pocket},
		{name: "no pocket", outer: outer},
		{name: "one pocket level", outer: outer, pocket: at(hole, 3)},
		{
			name:   "different number of points",
			outer:  slices.Concat(at(square, 0), at(ring(0, 0, 9000, 0, 9000, 6000), 3)),
			pocket: pocket,
		},
		{name: "two points", outer: at(ring(0, 0, 1, 1), 0, 3), pocket: pocket},
		{name: "over the grid limit", outer: at(ring(0, 0, far+1, 0, far+1, 6000, 0, 6000), 0, 3), pocket: pocket},
		{name: "no height", outer: at(square, 3, 3), pocket: pocket},
		{name: "shelf at the bottom", outer: slices.Concat(at(wide, 0), at(square, 0, 3)), pocket: pocket},
		{name: "upper ring outside", outer: slices.Concat(at(square, 0, 1), at(wide, 1, 3)), pocket: pocket},
		{
			name:  "upper ring outside by one grid step",
			outer: slices.Concat(at(square, 0, 1), at(ring(0, 0, 9000, 0, 9000, 6001, 0, 6001), 1, 3)), pocket: pocket,
		},
		{
			// 右の縁が一直線に重なり、下の輪に点が足りない
			name:  "shelf without a point on the shared side",
			outer: slices.Concat(at(ring(0, 0, 9000, 0, 9000, 8000, 0, 8000), 0, 1), at(square, 1, 3)), pocket: pocket,
		},
		{name: "descending by the smallest step", outer: at(square, 0, 1, below, 3), pocket: pocket},
		{name: "NaN after the bottom", outer: at(square, 0, math.NaN(), math.NaN(), 3), pocket: pocket},
		{name: "infinite top twice", outer: at(square, 0, inf, inf), pocket: at(hole, 1, inf)},
		{name: "pocket with the same heights", outer: outer, pocket: at(hole, 1, 3, 3)},
		{name: "pocket floor twice", outer: outer, pocket: at(hole, 1, 1, 3)},
		{name: "descending heights", outer: at(square, 0, 4, 3), pocket: pocket},
		{name: "NaN height", outer: at(square, math.NaN(), 3), pocket: pocket},
		{name: "infinite bottom", outer: at(square, -inf, 3), pocket: pocket},
		{name: "infinite top", outer: at(square, 0, inf), pocket: at(hole, 1, inf)},
		{name: "pocket descending", outer: outer, pocket: at(hole, 1, 4, 3)},
		{name: "pocket ending below the top", outer: outer, pocket: at(hole, 1, 2.9)},
		{name: "pocket ending above the top", outer: outer, pocket: at(hole, 1, 3.1)},
		{name: "pocket floor at the bottom", outer: outer, pocket: at(hole, 0, 3)},
		{name: "pocket floor below the bottom", outer: outer, pocket: at(hole, -1, 3)},
		{name: "clockwise outer", outer: at(hole, 0, 3), pocket: pocket},
		{name: "counterclockwise pocket", outer: outer, pocket: at(ring(6000, 1000, 7000, 1000, 7000, 2000), 1, 3)},
		{name: "outer of a single point", outer: at(ring(1, 1, 1, 1, 1, 1), 0, 3), pocket: pocket},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if pos, err := mesh.Loft(tt.outer, tt.pocket); err == nil || pos != nil {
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
