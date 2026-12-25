package mesh_test

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type grid = outline.GridPoint

func ring(xy ...int64) []grid {
	out := make([]grid, 0, len(xy)/2)
	for p := range slices.Chunk(xy, 2) {
		out = append(out, grid{X: p[0], Y: p[1]})
	}
	return out
}

func outerOnly(outer []grid) outline.Region { return outline.Region{{Outer: outer}} }

func TestExtrude(t *testing.T) {
	t.Parallel()
	const far = outline.MaxGrid
	tests := []struct {
		name   string
		region outline.Region
		z0, z1 float64
	}{
		{name: "empty", z1: 1},
		{name: "triangle", region: outerOnly(ring(0, 0, 1000, 0, 0, 1000)), z0: 2.6, z1: 3.4},
		{name: "square below zero", region: outerOnly(ring(-500, -500, 500, -500, 500, 500, -500, 500)), z0: -2, z1: -1},
		{name: "smallest", region: outerOnly(ring(0, 0, 1, 0, 0, 1)), z1: 0.001},
		{name: "grid limit", region: outerOnly(ring(-far, -far, far, -far, far, far, -far, far)), z1: 100},
		{name: "neighbors at the grid limit", region: outerOnly(ring(far-1, far-1, far, far-1, far, far)), z1: 1},
		{name: "points along every side", region: outerOnly(ring(
			0, 0, 1000, 0, 2000, 0, 3000, 0, 3000, 1000, 3000, 2000, 3000, 3000,
			2000, 3000, 1000, 3000, 0, 3000, 0, 2000, 0, 1000)), z1: 1},
		{name: "triangle with points on every side", region: outerOnly(ring(
			0, 0, 10, 0, 20, 0, 30, 0, 20, 10, 10, 20, 0, 30, 0, 20, 0, 10)), z1: 1},
		{name: "hole", region: outline.Region{{
			Outer: ring(0, 0, 9000, 0, 9000, 9000, 0, 9000),
			Holes: [][]grid{ring(3000, 3000, 3000, 6000, 6000, 6000, 6000, 3000)},
		}}, z1: 1},
		{name: "island in a hole", region: outline.Region{
			{
				Outer: ring(0, 0, 9000, 0, 9000, 9000, 0, 9000),
				Holes: [][]grid{ring(1000, 1000, 1000, 8000, 8000, 8000, 8000, 1000)},
			},
			{
				Outer: ring(2000, 2000, 7000, 2000, 7000, 7000, 2000, 7000),
				Holes: [][]grid{ring(3000, 3000, 3000, 6000, 6000, 6000, 6000, 3000)},
			},
			{Outer: ring(4000, 4000, 5000, 4000, 5000, 5000, 4000, 5000)},
		}, z1: 1},
		// 2 つの穴の下の辺が同じ直線にのる。earcut はその頂点をまたぐ長い辺を作る（T 字接合）
		{name: "holes with sides on one line", region: outline.Region{{
			Outer: ring(0, 0, 9000, 0, 9000, 5000, 0, 5000),
			Holes: [][]grid{
				ring(2000, 2000, 2000, 3000, 3000, 3000, 3000, 2000),
				ring(6000, 2000, 6000, 3000, 7000, 3000, 7000, 2000),
			},
		}}, z1: 1},
		{name: "outers touch at a point", region: outline.Region{
			{Outer: ring(0, 0, 1000, 0, 1000, 1000, 0, 1000)},
			{Outer: ring(1000, 1000, 2000, 1000, 2000, 2000, 1000, 2000)},
		}, z1: 1},
		{name: "outer passes one point twice", region: outerOnly(ring(
			0, 0, 10, 0, 10, 10, 0, 10, 0, 5, 4, 7, 4, 3, 0, 5)), z1: 1},
		{name: "touching holes, first case", region: outline.Region{{
			Outer: ring(0, 0, 5, 0, 5, 5, 2, 5, 1, 3, 0, 4),
			Holes: [][]grid{ring(4, 3, 3, 2, 3, 3, 3, 4, 4, 4, 3, 3)},
		}}, z1: 1},
		{name: "touching holes, second case", region: outline.Region{{
			Outer: ring(0, 0, 8, 0, 8, 8, 4, 8, 3, 7, 2, 6, 1, 6, 0, 8),
			Holes: [][]grid{ring(5, 1, 2, 1, 2, 3, 4, 5, 3, 5, 3, 6, 4, 6, 4, 5, 5, 6, 5, 3, 2, 3)},
		}}, z1: 1},
		{name: "outer passes one point twice near a hole", region: outline.Region{{
			Outer: ring(1, 17, 19, 21, 14, 29, 13, 23, 12, 25, 14, 29, 21, 28, 22, 29, 23, 29, 26, 27, 25, 34, 20, 38),
			Holes: [][]grid{ring(25, 30, 24, 30, 24, 33)},
		}}, z1: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pos, err := mesh.Extrude(tt.region, tt.z0, tt.z1)
			if err != nil {
				t.Fatal(err)
			}
			checkExtruded(t, tt.region, tt.z0, tt.z1, pos)
		})
	}
}

func TestExtrudeError(t *testing.T) {
	t.Parallel()
	const far = outline.MaxGrid
	square := outerOnly(ring(0, 0, 1000, 0, 1000, 1000, 0, 1000))
	withHole := func(hole []grid) outline.Region {
		return outline.Region{{Outer: ring(-9, -9, 9, -9, 9, 9, -9, 9), Holes: [][]grid{hole}}}
	}
	tests := []struct {
		name   string
		region outline.Region
		z0, z1 float64
	}{
		{name: "no height", region: square, z0: 1, z1: 1},
		{name: "upside down", region: square, z0: 1, z1: 0},
		{name: "heights equal in float32", region: square, z0: 1, z1: 1 + 1e-12},
		{name: "NaN bottom", region: square, z0: math.NaN(), z1: 1},
		{name: "NaN top", region: square, z1: math.NaN()},
		{name: "infinite bottom", region: square, z0: math.Inf(-1), z1: 1},
		{name: "top over float32", region: square, z1: 1e300},
		{name: "x over the limit", region: outerOnly(ring(0, 0, far+1, 0, 0, 1)), z1: 1},
		{name: "y over the limit", region: outerOnly(ring(0, 0, 1, 0, 0, far+1)), z1: 1},
		{name: "x under the limit", region: outerOnly(ring(0, 0, 0, 1, -far-1, 0)), z1: 1},
		{name: "y under the limit", region: outerOnly(ring(0, 0, 0, -far-1, 1, 0)), z1: 1},
		{name: "hole over the limit", region: withHole(ring(0, 0, 0, 1, far+1, 0)), z1: 1},
		{name: "empty outer", region: outline.Region{{}}, z1: 1},
		{name: "two points", region: outerOnly(ring(0, 0, 1, 0)), z1: 1},
		{name: "empty hole", region: withHole(nil), z1: 1},
		{name: "two point hole", region: withHole(ring(0, 0, 1, 0)), z1: 1},
		{name: "clockwise outer", region: outerOnly(ring(0, 0, 0, 1000, 1000, 1000, 1000, 0)), z1: 1},
		{name: "line", region: outerOnly(ring(0, 0, 1, 1, 2, 2)), z1: 1},
		{name: "hole outside", region: withHole(ring(20, 20, 20, 25, 25, 25)), z1: 1},
		{name: "crossing outer", region: outerOnly(ring(0, 0, 10, 0, 0, 10, 10, 20)), z1: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if pos, err := mesh.Extrude(tt.region, tt.z0, tt.z1); err == nil || pos != nil {
				t.Errorf("err = %v, %d values, want an error and nil", err, len(pos))
			}
		})
	}
}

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

// 輪郭をまとめるところから通す。格子が粗いと、点で触れ合う穴や一直線に並ぶ頂点が多く出る
func TestExtrudeRandom(t *testing.T) {
	t.Parallel()
	const rounds = 300
	for _, tt := range []struct {
		name string
		size float64
		draw func(*rand.Rand) []outline.Fill
	}{
		{name: "coarse", size: 0.02, draw: holed},
		{name: "small", size: 0.2, draw: holed},
		{name: "plate", size: 180, draw: holed},
		{name: "coarse pixels", size: 0.02, draw: pixels},
		{name: "small pixels", size: 0.2, draw: pixels},
		{name: "pixels", size: 180, draw: pixels},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for seed := range uint64(rounds) {
				//nolint:gosec // 同じ種から同じ形を作り直すためで、秘密の値には使わない
				rng := rand.New(rand.NewPCG(seed, uint64(rounds)))
				region, err := outline.Place(tt.draw(rng), nil, tt.size, tt.size)
				if err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				pos, err := mesh.Extrude(region, 0, 1)
				if err != nil {
					t.Fatalf("seed %d: %v: %v", seed, err, region)
				}
				checkExtruded(t, region, 0, 1, pos)
				for p, n := range passesOf(region) {
					if n != 1 {
						t.Errorf("point %v is passed %d times", p, n)
					}
				}
				if t.Failed() {
					t.Fatalf("seed %d: %v", seed, region)
				}
			}
		})
	}
}

// 20×20 の四角に、重なったり触れ合ったりする三角と四角の穴をあけ、同じような形で切り抜いたり足したりする
func holed(rng *rand.Rand) []outline.Fill {
	const size = 20
	point := func() outline.Point {
		return outline.Point{X: float64(rng.IntN(size + 1)), Y: float64(rng.IntN(size + 1))}
	}
	random := func() outline.Ring {
		a, b, c := point(), point(), point()
		if rng.IntN(2) == 0 {
			return outline.Ring{a, b, c}
		}
		return outline.Ring{a, {X: b.X, Y: a.Y}, b, {X: a.X, Y: b.Y}}
	}
	rings := make([]outline.Ring, 2+rng.IntN(10))
	rings[0] = outline.Ring{{X: 0, Y: 0}, {X: size, Y: 0}, {X: size, Y: size}, {X: 0, Y: size}}
	for i := range rings[1:] {
		rings[1+i] = random()
	}
	fills := make([]outline.Fill, 1+rng.IntN(6))
	fills[0] = outline.Fill{Rings: rings, Rule: outline.EvenOdd}
	for i := range fills[1:] {
		fills[1+i] = outline.Fill{Rings: []outline.Ring{random()}, Cutout: i%2 == 0}
	}
	return fills
}

// ドット絵のように、ますを半分ほど塗る
func pixels(rng *rand.Rand) []outline.Fill {
	side := 2 + rng.IntN(11)
	rings := []outline.Ring{{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}}
	for i := range side * side {
		if x, y := float64(i%side), float64(i/side); rng.IntN(2) == 0 {
			rings = append(rings, outline.Ring{{X: x, Y: y}, {X: x + 1, Y: y}, {X: x + 1, Y: y + 1}, {X: x, Y: y + 1}})
		}
	}
	return []outline.Fill{{Rings: rings}}
}

func TestExtrudeManyPoints(t *testing.T) {
	t.Parallel()
	// 辺に点がのると取り違える変異で三角形が点の数の 2 乗に増えるので、メモリに収まる数にする
	const n = 1000
	circle := func(radius float64) outline.Ring {
		out := make(outline.Ring, n)
		for i := range out {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / n)
			out[i] = outline.Point{X: radius * cos, Y: radius * sin}
		}
		return out
	}
	fills := []outline.Fill{{Rings: []outline.Ring{circle(50), circle(40)}, Rule: outline.EvenOdd}}
	region, err := outline.Place(fills, nil, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := mesh.Extrude(region, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	checkExtruded(t, region, 0, 2, pos)
}

// どの辺も逆向きの 2 枚の面だけが使い、つぶれた三角形がなく、体積が面積 × 高さに合う
func checkExtruded(t *testing.T, region outline.Region, z0, z1 float64, pos []float32) {
	t.Helper()
	if len(pos)%9 != 0 {
		t.Fatalf("len = %d, want a multiple of 9", len(pos))
	}
	var origin vec
	if len(pos) > 0 {
		// 遠くの小さな形でも桁落ちしないよう、形の上の点から測る
		origin = vtx(pos[:3]).vec()
	}
	var volume float64
	edges := map[[2]vtx]int{}
	for i := 0; i < len(pos); i += 9 {
		tri := [3]vtx{vtx(pos[i : i+3]), vtx(pos[i+3 : i+6]), vtx(pos[i+6 : i+9])}
		p := [3]vec{tri[0].vec().sub(origin), tri[1].vec().sub(origin), tri[2].vec().sub(origin)}
		normal := p[1].sub(p[0]).cross(p[2].sub(p[0]))
		if normal.dot(normal) == 0 {
			t.Errorf("triangle %d %v is degenerate", i/9, tri)
		}
		volume += p[0].dot(p[1].cross(p[2])) / 6
		for j := range tri {
			edges[[2]vtx{tri[j], tri[(j+1)%3]}]++
		}
		checkFace(t, tri, normal, float32(z0), float32(z1))
	}
	checkEdges(t, region, edges)
	height := z1 - z0
	if want := areaMM(region) * height; math.Abs(volume-want) > 1e-6*want+roundingMM(region)*height {
		t.Errorf("volume = %g, want %g", volume, want)
	}
}

// 辺を使う面は逆向きの 2 枚だけ。輪が 2 度通る点の縦の辺だけは、通る回数だけ組がある
func checkEdges(t *testing.T, region outline.Region, edges map[[2]vtx]int) {
	t.Helper()
	passes := passesOf(region)
	for e, n := range edges {
		want := 1
		if e[0][0] == e[1][0] && e[0][1] == e[1][1] {
			want = passes[[2]float32{e[0][0], e[0][1]}]
		}
		if rev := edges[[2]vtx{e[1], e[0]}]; n != want || rev != want {
			t.Errorf("edge %v appears %d times, reverse %d times, want %d", e, n, rev, want)
		}
	}
}

// 輪が点を通る回数。outline.Place を通した領域では、どれも 1 になる
func passesOf(region outline.Region) map[[2]float32]int {
	passes := map[[2]float32]int{}
	for _, p := range region {
		for _, r := range append([][]grid{p.Outer}, p.Holes...) {
			for _, q := range r {
				passes[[2]float32{float32(float64(q.X) / outline.GridPerMM), float32(float64(q.Y) / outline.GridPerMM)}]++
			}
		}
	}
	return passes
}

func areaMM(region outline.Region) float64 {
	var area float64
	for _, p := range region {
		area += float64(p.DoubleArea()) / 2 / outline.GridPerMM / outline.GridPerMM
	}
	return area
}

// 頂点を float32 に丸めたことで動きうる面積（輪の長さ × 丸めの幅）
func roundingMM(region outline.Region) float64 {
	var slack float64
	for _, p := range region {
		for _, r := range append([][]grid{p.Outer}, p.Holes...) {
			for i, a := range r {
				b := r[(i+1)%len(r)]
				reach := math.Hypot(float64(a.X), float64(a.Y)) / outline.GridPerMM
				slack += math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)) / outline.GridPerMM * reach * 0x1p-23
			}
		}
	}
	return slack
}

// 上の面は上、底の面は下、壁は横を向く
func checkFace(t *testing.T, tri [3]vtx, normal vec, z0, z1 float32) {
	t.Helper()
	top := 0
	for _, v := range tri {
		if v[2] == z1 {
			top++
		} else if v[2] != z0 {
			t.Errorf("vertex %v is at neither %g nor %g", v, z0, z1)
		}
	}
	up := normal[2] / math.Sqrt(normal.dot(normal))
	if want := [...]float64{-1, 0, 0, 1}[top]; math.Abs(up-want) > 1e-6 {
		t.Errorf("triangle %v faces the wrong way: %v", tri, normal)
	}
}
