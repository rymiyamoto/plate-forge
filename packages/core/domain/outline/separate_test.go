package outline_test

import (
	"cmp"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func gridRing(xy ...int64) []grid {
	out := make([]grid, 0, len(xy)/2)
	for p := range slices.Chunk(xy, 2) {
		out = append(out, grid{X: p[0], Y: p[1]})
	}
	return out
}

// 2 度以上通る点
func sharedPoints(region outline.Region) []grid {
	passes := map[grid]int{}
	var shared []grid
	for _, r := range ringsOf(region) {
		for _, p := range r {
			passes[p]++
			if passes[p] == 2 {
				shared = append(shared, p)
			}
		}
	}
	return shared
}

func checkSeparate(t *testing.T, region outline.Region) {
	t.Helper()
	checkClean(t, region)
	if shared := sharedPoints(region); len(shared) > 0 {
		t.Errorf("points %v are passed more than once", shared)
	}
}

func merged(t *testing.T, rings [][]grid) outline.Region {
	t.Helper()
	region, err := outline.OverlayRings(rings, outline.EvenOdd)
	if err != nil {
		t.Fatal(err)
	}
	return region
}

func separated(t *testing.T, region outline.Region) outline.Region {
	t.Helper()
	out, err := outline.Separate(region)
	if err != nil {
		t.Fatal(err)
	}
	checkSeparate(t, out)
	return out
}

func sorted(rings [][]grid) [][]grid {
	out := make([][]grid, 0, len(rings))
	for _, r := range rings {
		out = append(out, fromLowest(r))
	}
	slices.SortFunc(out, func(a, b []grid) int {
		return slices.CompareFunc(a, b, func(p, q grid) int { return cmp.Or(cmp.Compare(p.X, q.X), cmp.Compare(p.Y, q.Y)) })
	})
	return out
}

func TestSeparate(t *testing.T) {
	t.Parallel()
	square := func(x, y, size int64) []grid { return gridRing(x, y, x+size, y, x+size, y+size, x, y+size) }
	// 原点の左下にある四角と、原点で接する輪
	corner := func(others ...[]grid) [][]grid { return append([][]grid{square(-1000, -1000, 1000)}, others...) }
	pulled := gridRing(-1000, -1000, 0, -1000, -4, -4, -1000, 0)
	tests := []struct {
		name  string
		rings [][]grid
		want  [][]grid
	}{
		{name: "nothing"},
		{name: "one square", rings: corner(), want: corner()},
		{name: "one unit apart", rings: corner(square(1, 0, 1000)), want: corner(square(1, 0, 1000))},
		{
			name: "squares", rings: corner(square(0, 0, 1000)),
			want: [][]grid{pulled, gridRing(4, 4, 1000, 0, 1000, 1000, 0, 1000)},
		},
		// 辺の半分までしか寄せないので、短い辺の形ほど動かない
		{name: "sides of 1", rings: corner(square(0, 0, 1)), want: [][]grid{pulled}},
		{name: "sides of 2", rings: corner(square(0, 0, 2)), want: [][]grid{pulled, gridRing(1, 1, 2, 0, 2, 2, 0, 2)}},
		{name: "sides of 9", rings: corner(square(0, 0, 9)), want: [][]grid{pulled, gridRing(3, 3, 9, 0, 9, 9, 0, 9)}},
		{name: "sides of 10", rings: corner(square(0, 0, 10)), want: [][]grid{
			pulled, gridRing(4, 4, 10, 0, 10, 10, 0, 10)}},
		{
			name: "short horizontal side", rings: corner(gridRing(0, 0, 2, 0, 2, 1000, 0, 1000)),
			want: [][]grid{pulled, gridRing(1, 1, 2, 0, 2, 1000, 0, 1000)},
		},
		{
			name: "short vertical side", rings: corner(gridRing(0, 0, 1000, 0, 1000, 2, 0, 2)),
			want: [][]grid{pulled, gridRing(1, 1, 1000, 0, 1000, 2, 0, 2)},
		},
		{name: "smallest triangle", rings: corner(gridRing(0, 0, 1, 0, 0, 1)), want: [][]grid{pulled}},
		// 平たいほうは、寄せると裏返るので消える
		{
			name: "flat triangle", rings: [][]grid{
				gridRing(0, 0, 1000, 1000, -1000, 1000), gridRing(0, 0, -100, -1, 100, -1)},
			want: [][]grid{gridRing(-1000, 1000, 0, 5, 1000, 1000)},
		},
		{name: "small triangle", rings: corner(gridRing(0, 0, 2, 0, 0, 2)), want: [][]grid{pulled}},
		{
			name: "corner on a straight side", rings: [][]grid{
				gridRing(-1000, 0, -1000, -1000, 1000, -1000, 1000, 0), gridRing(0, 0, 1000, 1000, -1000, 1000)},
			want: [][]grid{
				gridRing(-1000, -1000, 1000, -1000, 1000, 0, 0, 0, -1000, 0), gridRing(-1000, 1000, 0, 5, 1000, 1000)},
		},
		{
			name: "corner in a notch", rings: [][]grid{
				gridRing(-1000, -1000, 1000, -1000, 1000, 0, 0, 0, 0, 1000, -1000, 1000), gridRing(0, 0, 1000, 500, 500, 1000)},
			want: [][]grid{
				gridRing(-1000, -1000, 1000, -1000, 1000, 0, 0, 0, 0, 1000, -1000, 1000), gridRing(4, 4, 1000, 500, 500, 1000)},
		},
		{
			name: "holes", rings: [][]grid{square(-5000, -5000, 10000), square(-1000, -1000, 1000), square(0, 0, 1000)},
			want: [][]grid{
				square(-5000, -5000, 10000),
				gridRing(-1000, -1000, -1000, 0, -4, 4, 0, 1000, 1000, 1000, 1000, 0, 4, -4, 0, -1000),
			},
		},
		{
			name: "hole and outer", rings: [][]grid{square(0, -5000, 10000), gridRing(0, 0, 1000, 500, 1000, -500)},
			want: [][]grid{gridRing(
				0, -5000, 10000, -5000, 10000, 5000, 0, 5000, 3, 4, 1000, 500, 1000, -500, 3, -4)},
		},
		// 幅が 2 目盛りになる所まで寄せる
		{
			name: "thin tips", rings: [][]grid{gridRing(0, 0, 1000, 0, 1000, 10), gridRing(0, 0, 1000, 20, 1000, 30)},
			want: [][]grid{gridRing(200, 1, 1000, 0, 1000, 10), gridRing(200, 5, 1000, 20, 1000, 30)},
		},
		{
			name: "four at a point", rings: [][]grid{
				gridRing(0, 0, 1000, -500, 1000, 500), gridRing(0, 0, 500, 1000, -500, 1000),
				gridRing(0, 0, -1000, 500, -1000, -500), gridRing(0, 0, -500, -1000, 500, -1000),
			},
			want: [][]grid{
				gridRing(-1000, -500, -5, 0, -1000, 500), gridRing(-500, -1000, 500, -1000, 0, -5),
				gridRing(-500, 1000, 0, 5, 500, 1000), gridRing(5, 0, 1000, -500, 1000, 500),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := separated(t, merged(t, tt.rings))
			if rings, want := sorted(ringsOf(got)), sorted(tt.want); !reflect.DeepEqual(rings, want) {
				t.Errorf("rings = %v, want %v", rings, want)
			}
		})
	}
}

// 目盛りほどの細かさで重なり合い、離した角がまた別の点に接する
func crowdedTriangles() [][]grid {
	//nolint:gosec // 同じ種から同じ形を作り直すためで、秘密の値には使わない
	rng := rand.New(rand.NewPCG(0, 20))
	rings := make([][]grid, 60)
	for i := range rings {
		for range 3 {
			rings[i] = append(rings[i], grid{X: rng.Int64N(41) - 20, Y: rng.Int64N(41) - 20})
		}
	}
	return rings
}

// 1 周ごとに全体を重ね直すので、点の多い絵では周回数がそのまま時間とメモリになる
func TestSeparateRounds(t *testing.T) {
	t.Parallel()
	const reach = 91_896
	// 高さ 1〜2 目盛りで、1 点を共有する細長い形
	needles := [][]grid{
		gridRing(67842, 1, 73135, 0, -74482, -1, -74482, -1, -reach, 0, -74430, 1),
		gridRing(73135, 0, -reach, 0, -74482, -1, -512, -1, -512, -1, 73135, 0),
		gridRing(-74430, 1, -reach, 0, -74482, -1, -reach, 0, 67842, 1),
	}
	var checkers [][]grid
	const side, size = 30, 2000
	for i := range int64(side * side) {
		if x, y := i%side, i/side; (x+y)%2 == 0 {
			x, y = x*size, (y+1)*size
			checkers = append(checkers, gridRing(x, y, x+size, y, x+size, y+size, x, y+size))
		}
	}
	thin := func(length int64) [][]grid {
		return [][]grid{
			gridRing(0, 0, length, 0, length, 1), gridRing(0, 0, length, 2, length, 3), gridRing(0, 0, -length, 1, -length, 0),
		}
	}
	tests := []struct {
		name   string
		rings  [][]grid
		rounds int
	}{
		{name: "nothing shared", rings: checkers[:1]},
		{name: "checkers", rings: checkers, rounds: 1},
		{name: "needles", rings: needles, rounds: 1},
		{name: "checkers and needles", rings: slices.Concat(checkers, needles), rounds: 1},
		{
			name: "pulled onto another point", rounds: 2,
			rings: [][]grid{gridRing(-4, 1, 12, -5, 19, -1), gridRing(12, -3, 19, 0, 6, -3)},
		},
		// 角を外すと、残りの辺が丸めで同じ点に戻る
		{
			name: "sides of 1 against a slope", rounds: 1,
			rings: [][]grid{gridRing(-1, -1, 1, -1, 1, 0, 0, 0), gridRing(0, 1, 1, 0, 2, -1, 3, 0)},
		},
		{name: "short needles", rings: thin(100), rounds: 1},
		{name: "longest needles", rings: thin(outline.MaxGrid), rounds: 1},
		{name: "crowded triangles", rings: crowdedTriangles(), rounds: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			region := merged(t, tt.rings)
			for rounds := range tt.rounds {
				if got, err := outline.SeparateWithin(region, rounds); err == nil || got != nil {
					t.Errorf("%d polygons, err = %v within %d rounds, want an error", len(got), err, rounds)
				}
			}
			got, err := outline.SeparateWithin(region, tt.rounds)
			if err != nil {
				t.Fatalf("%v within %d rounds", err, tt.rounds)
			}
			if capped := separated(t, region); !reflect.DeepEqual(capped, got) {
				t.Errorf("Separate = %v, want %v", capped, got)
			}
			if shared := sharedPoints(got); len(shared) > 0 {
				t.Errorf("points %v are passed more than once", shared)
			}
		})
	}
}

func TestPull(t *testing.T) {
	t.Parallel()
	const far = 2 * outline.MaxGrid
	tests := []struct {
		name       string
		prev, next grid
		want       grid
		dropped    bool
	}{
		// 寄せる距離がちょうど 5.5 目盛りで、計算の順によって丸めが割れる
		{name: "halfway between units", prev: grid{X: -11, Y: -2}, next: grid{X: -11, Y: 2}, want: grid{X: -6}},
		{name: "halfway to the other side", prev: grid{X: 11, Y: 2}, next: grid{X: 11, Y: -2}, want: grid{X: 6}},
		// 途中の幅が 2 目盛りに届くか届かないか
		{name: "too thin", prev: grid{X: 10, Y: 2}, next: grid{X: 10, Y: -1}, dropped: true},
		{name: "just thick enough", prev: grid{X: 10, Y: 2}, next: grid{X: 10, Y: -2}, want: grid{X: 5}},
		{name: "farthest", prev: grid{X: -far, Y: -far}, next: grid{X: -far, Y: far}, want: grid{X: -5}},
		{name: "farthest and thin", prev: grid{X: far, Y: far}, next: grid{X: far, Y: far - 1}, dropped: true},
		{name: "straight", prev: grid{X: far, Y: far}, next: grid{X: -far, Y: -far}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, kept := outline.PullCorner(tt.prev, grid{}, tt.next)
			if kept == tt.dropped || (kept && got != tt.want) {
				t.Errorf("pull = %v, kept %t, want %v, kept %t", got, kept, tt.want, !tt.dropped)
			}
		})
	}
}

// 少ない点を使い回し、1 点に集まる角、細い角、短い辺を多く作る
func reusing(rng *rand.Rand, size, height int64) [][]grid {
	points := make([]grid, 4+rng.IntN(8))
	for i := range points {
		points[i] = grid{X: rng.Int64N(2*size+1) - size, Y: rng.Int64N(2*height+1) - height}
	}
	rings := make([][]grid, 2+rng.IntN(5))
	for i := range rings {
		for range 3 + rng.IntN(4) {
			rings[i] = append(rings[i], points[rng.IntN(len(points))])
		}
	}
	return rings
}

func TestSeparateRandom(t *testing.T) {
	t.Parallel()
	const rounds, maxRounds = 1000, 3
	for _, size := range []int64{3, 30, 1000, 100_000, outline.MaxGrid} {
		t.Run(strconv.FormatInt(size, 10), func(t *testing.T) {
			t.Parallel()
			for seed := range uint64(rounds) {
				//nolint:gosec // 同じ種から同じ形を作り直すためで、秘密の値には使わない
				rng := rand.New(rand.NewPCG(seed, uint64(size)))
				height := size
				// 平たくつぶして、細い角を増やす
				if seed%3 == 0 {
					height = 3
				}
				rings := reusing(rng, size, height)
				before := merged(t, rings)
				after := separated(t, before)
				if _, err := outline.SeparateWithin(before, maxRounds); err != nil {
					t.Errorf("%v within %d rounds", err, maxRounds)
				}
				if len(sharedPoints(before)) == 0 && !reflect.DeepEqual(before, after) {
					t.Errorf("region without shared points changed from %v to %v", before, after)
				}
				if t.Failed() {
					t.Fatalf("seed %d: %v", seed, rings)
				}
			}
		})
	}
}
