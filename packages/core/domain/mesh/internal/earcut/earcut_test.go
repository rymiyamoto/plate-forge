package earcut_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh/internal/earcut"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 幅のある渦巻き。外側の線を外から中へ、内側の線を中から外へたどる
func spiral(n int) []grid {
	const turns, pitch = 20, 4000
	half := n / 2
	out := make([]grid, n)
	at := func(t, width float64) grid {
		sin, cos := math.Sincos(2 * math.Pi * turns * t)
		r := pitch*(1+turns*t) + width
		return grid{X: int64(math.Round(r * cos)), Y: int64(math.Round(r * sin))}
	}
	for i := range half {
		t := float64(i) / float64(half-1)
		out[i] = at(t, pitch/2)
		out[n-1-i] = at(t, 0)
	}
	return out
}

func circle(n int) []grid {
	const radius = 4_000_000
	out := make([]grid, n)
	for i := range out {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		out[i] = grid{X: int64(math.Round(radius * cos)), Y: int64(math.Round(radius * sin))}
	}
	return out
}

type grid = outline.GridPoint

func ring(xy ...int64) []grid {
	out := make([]grid, 0, len(xy)/2)
	for p := range slices.Chunk(xy, 2) {
		out = append(out, grid{X: p[0], Y: p[1]})
	}
	return out
}

// 三角形がどれも反時計回りで、面積の和が多角形と一致する
func checkArea(t *testing.T, points []grid, triangles [][3]int, want int64) {
	t.Helper()
	var got int64
	for _, c := range triangles {
		a := outline.Polygon{Outer: []grid{points[c[0]], points[c[1]], points[c[2]]}}.DoubleArea()
		if a <= 0 {
			t.Errorf("triangle %v is not counterclockwise", c)
		}
		got += a
	}
	if got != want {
		t.Errorf("double area = %d, want %d", got, want)
	}
}

// 縦横に n 個ずつ並べた穴。左端の x が n 個ずつ同じになる
func columns(n int64) [][]grid {
	const pitch, size = 10, 5
	holes := make([][]grid, n*n)
	for i := range holes {
		x, y := int64(i)%n*pitch, int64(i)/n*pitch
		holes[i] = ring(x, y, x, y+size, x+size, y)
	}
	return holes
}

func TestTriangulate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		outer []grid
		holes [][]grid
	}{
		{name: "triangle", outer: ring(0, 0, 1, 0, 0, 1)},
		{name: "reflex corner", outer: ring(0, 3, 1, 9, 3, 12, 0, 12)},
		{
			name:  "points on the sides",
			outer: ring(0, 0, 1, 0, 2, 0, 3, 0, 3, 3, 2, 3, 0, 3, 0, 1),
		},
		{
			name:  "notch closed at a point",
			outer: ring(32, 4, 40, 0, 40, 11, 36, 10, 39, 3, 37, 3, 36, 10),
		},
		{
			name:  "no ear until split",
			outer: ring(4, 0, 16, 1, 7, 8, 6, 1),
			holes: [][]grid{ring(9, 1, 8, 3, 9, 3)},
		},
		{
			name:  "split must not cross a side",
			outer: ring(0, 0, 40, 0, 40, 40, 0, 40),
			holes: [][]grid{
				ring(24, 4, 3, 39, 23, 15),
				ring(34, 9, 25, 9, 25, 25),
			},
		},
		{
			name:  "split must stay inside at both ends",
			outer: ring(12, 40, 40, 0, 40, 40),
			holes: [][]grid{
				ring(38, 9, 28, 37, 35, 27),
				ring(36, 33, 34, 33, 34, 39),
			},
		},
		{
			name:  "hole with two leftmost points",
			outer: ring(1, 8, 2, 1, 8, 6),
			holes: [][]grid{ring(4, 4, 3, 3, 3, 4, 3, 5, 4, 5, 3, 4)},
		},
		{
			// 90 度回したものが、本家でも抜けを残す
			name:  "hole passes its end point twice",
			outer: ring(0, 0, 40, 40, 0, 40),
			holes: [][]grid{ring(17, 37, 12, 29, 12, 33, 17, 37, 21, 32, 18, 29)},
		},
		{
			name:  "side left of the hole falls to the left",
			outer: ring(9, 0, 27, 0, 15, 7),
			holes: [][]grid{ring(18, 1, 13, 1, 13, 3)},
		},
		{
			name:  "corner between the hole and the side",
			outer: ring(1, 27, 12, 22, 14, 28, 5, 26),
			holes: [][]grid{ring(11, 26, 10, 25, 10, 26)},
		},
		{
			name:  "nearer in angle wins",
			outer: ring(0, 0, 40, 40, 0, 40),
			holes: [][]grid{
				ring(5, 7, 1, 5, 10, 12),
				ring(26, 35, 25, 35, 25, 37),
			},
		},
		{
			name:  "nearer at the same angle wins",
			outer: ring(0, 0, 40, 0, 40, 40, 0, 40),
			holes: [][]grid{
				ring(34, 1, 13, 13, 15, 15),
				ring(27, 8, 17, 17, 22, 24),
				ring(31, 32, 22, 32, 22, 39),
			},
		},
		{
			name:  "split must not only touch the ring from outside",
			outer: ring(0, 0, 40, 0, 40, 40, 0, 40),
			holes: [][]grid{
				ring(23, 4, 17, 2, 23, 5, 27, 5, 27, 1, 23, 5),
			},
		},
		{
			name:  "split must not join opposite corners",
			outer: ring(6, 30, 9, 0, 30, 30, 9, 30),
			holes: [][]grid{
				ring(17, 26, 13, 28, 16, 29),
				ring(22, 25, 19, 25, 22, 28),
			},
		},
		{
			name:  "split passes the line of a far side",
			outer: ring(16, 19, 21, 21, 28, 8, 26, 24, 31, 30),
			holes: [][]grid{
				ring(24, 22, 22, 21, 23, 23),
			},
		},
		{
			name:  "split must not pass through a corner",
			outer: ring(0, 0, 4, 4, 40, 0, 17, 14, 7, 5, 4, 15, 27, 28, 0, 40),
			holes: [][]grid{
				ring(16, 5, 10, 5, 10, 6, 16, 6),
				ring(20, 27, 13, 27, 13, 31),
			},
		},
		{
			name:  "points on a line after joining the holes",
			outer: ring(0, 28, 22, 32, 17, 46, 33, 51, 24, 26, 44, 47, 47, 60, 14, 52, 14, 43, 9, 43),
			holes: [][]grid{
				ring(17, 33, 12, 42, 17, 42),
				ring(37, 42, 36, 42, 36, 45),
			},
		},
		{
			name:  "point on a line blocks an ear",
			outer: ring(0, 17, 32, 0, 68, 41, 56, 42, 54, 50, 16, 57),
			holes: [][]grid{
				ring(16, 40, 12, 40, 16, 45),
				ring(29, 25, 28, 33, 29, 33),
				ring(34, 40, 28, 36, 28, 38),
				ring(39, 35, 35, 28, 35, 43),
				ring(49, 38, 43, 47, 54, 47),
			},
		},
		{
			name:  "same angle from two holes",
			outer: ring(0, 0, 20, 0, 3, 19),
			holes: [][]grid{
				ring(11, 3, 8, 3, 8, 4),
				ring(17, 1, 12, 3, 12, 5),
			},
		},
		{
			name:  "outer passes one point twice",
			outer: ring(5, 24, 19, 21, 14, 29, 13, 23, 12, 25, 14, 29, 21, 28, 22, 29, 37, 29, 25, 34, 11, 33),
			holes: [][]grid{
				ring(25, 30, 24, 30, 24, 33),
			},
		},
		{
			name:  "hole passes a point twice beside the outer",
			outer: ring(0, 5, 20, 13, 7, 20),
			holes: [][]grid{
				ring(11, 14, 8, 15, 10, 16, 11, 14, 10, 12, 9, 12),
			},
		},
		{
			name:  "split must not pass through two corners",
			outer: ring(0, 0, 14, 9, 6, 18, 4, 15, 2, 15, 2, 16, 4, 15, 0, 20),
			holes: [][]grid{
				ring(3, 13, 1, 13, 4, 14),
				ring(8, 12, 7, 14, 11, 11),
			},
		},
		{
			name:  "split must stay inside at the far end",
			outer: ring(-2, 39, 32, 18, 25, 28, 23, 34),
			holes: [][]grid{
				ring(23, 31, 19, 29, 19, 31),
			},
		},
		{
			name:  "same angle, farther first",
			outer: ring(20, 30, 36, 13, 37, 11, 34, 9, 36, 9, 40, 13, 40, 27),
			holes: [][]grid{
				ring(36, 23, 34, 23, 36, 24),
			},
		},
		{
			name:  "same angle, nearer first",
			outer: ring(20, 30, 39, 28, 40, 34, 39, 35, 35, 32, 35, 34, 26, 40),
			holes: [][]grid{
				ring(28, 34, 26, 30, 26, 34),
			},
		},
		{
			name:  "split near the line of a side",
			outer: ring(0, 30, 13, 0, 13, 15, 11, 15),
			holes: [][]grid{
				ring(12, 13, 11, 13, 12, 14),
			},
		},
		{name: "columns of holes", outer: ring(-1, -1, 40, -1, 40, 40, -1, 40), holes: columns(4)},
		// 1 点だけが遠いので、残りの点は z 順の曲線の上で同じ位置に固まる
		{
			name:  "blocked by a point before it at the same z",
			outer: ring(279, 391, 134, 56, 336, 234, 236, 0, 8_000_000, 101),
		},
		{
			name:  "blocked by a point after it at the same z",
			outer: ring(386, 259, 141, 371, 316, 288, 26, 268, 244, 19, 8_000_000, 80),
		},
	}
	for _, tt := range tests {
		// 穴を左端でつなぐので、向きと穴の順を変えると別の道を通る
		for way := range 8 {
			t.Run(fmt.Sprintf("%s, way %d", tt.name, way), func(t *testing.T) {
				t.Parallel()
				points := turned(tt.outer, way)
				var starts []int
				for _, h := range slices.Backward(tt.holes) {
					starts = append(starts, len(points))
					points = append(points, turned(h, way)...)
				}
				want := outline.Polygon{Outer: tt.outer, Holes: tt.holes}.DoubleArea()
				checkArea(t, points, earcut.Triangulate(points, starts), want)
			})
		}
	}
}

// 調べた点の数まで合うことを、数えられる大きさの形で確かめる
func TestTriangulateCounting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		outer       []grid
		want        [][3]int
		wantChecked int
	}{
		{name: "convex", outer: ring(0, 0, 4, 0, 4, 4, 0, 4), want: [][3]int{{2, 3, 0}, {2, 0, 1}}},
		{
			name: "point on a side", outer: ring(0, 0, 2, 0, 4, 0, 4, 4, 0, 4),
			want: [][3]int{{3, 4, 0}, {3, 0, 1}, {3, 1, 2}}, wantChecked: 9,
		},
		{
			name: "arrow", outer: ring(0, 0, 4, 2, 0, 4, 1, 2),
			want: [][3]int{{3, 0, 1}, {3, 1, 2}}, wantChecked: 4,
		},
		{
			name: "steps", outer: ring(0, 0, 6, 0, 6, 2, 4, 2, 4, 4, 2, 4, 2, 6, 0, 6),
			want: [][3]int{{6, 7, 0}, {0, 1, 2}, {0, 2, 3}, {0, 3, 4}, {0, 4, 5}, {0, 5, 6}}, wantChecked: 22,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, checked := earcut.TriangulateCounting(tt.outer, nil)
			if !slices.Equal(got, tt.want) || checked != tt.wantChecked {
				t.Errorf("triangles = %v, checked = %d, want %v, %d", got, checked, tt.want, tt.wantChecked)
			}
		})
	}
}

// 上限は Triangulate からは届かないので、小さくして clip を直に呼ぶ
func TestClipStopsAtLimit(t *testing.T) {
	t.Parallel()
	// 三角形 4 つになる
	hexagon := ring(1, 0, 3, 0, 4, 2, 3, 4, 1, 4, 0, 2)
	tests := []struct {
		name        string
		limit, want int
	}{
		{name: "zero", limit: 0, want: 0},
		{name: "one", limit: 1, want: 1},
		{name: "one short", limit: 3, want: 3},
		{name: "exact", limit: 4, want: 4},
		{name: "one to spare", limit: 5, want: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := earcut.ClipWithLimit(hexagon, tt.limit); len(got) != tt.want {
				t.Errorf("triangles = %v, want %d of them", got, tt.want)
			}
		})
	}
}

// Triangulate の前提を外れた輪のうち、ここに並べた形では戻ってきて、三角形は点の数を超えない
func TestTriangulateInvalidRings(t *testing.T) {
	t.Parallel()
	square := ring(0, 0, 9, 0, 9, 9, 0, 9)
	tests := []struct {
		name  string
		outer []grid
		hole  []grid
	}{
		{name: "two points", outer: ring(0, 0, 1, 0)},
		{name: "same points", outer: ring(1, 1, 1, 1, 1, 1)},
		{name: "line", outer: ring(0, 0, 1, 1, 3, 3, 2, 2)},
		{name: "clockwise", outer: ring(0, 0, 0, 9, 9, 9, 9, 0)},
		{name: "crossing", outer: ring(0, 0, 10, 0, 0, 10, 10, 20)},
		{name: "hole to the left", outer: square, hole: ring(-9, 1, -9, 3, -7, 3)},
		{name: "hole to the right", outer: square, hole: ring(19, 1, 19, 3, 21, 3)},
		{name: "hole over a side", outer: square, hole: ring(5, 1, 5, 3, 21, 3)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			points, starts := tt.outer, []int(nil)
			if tt.hole != nil {
				points, starts = slices.Concat(tt.outer, tt.hole), []int{len(tt.outer)}
			}
			if got := earcut.Triangulate(points, starts); len(got) > len(points) {
				t.Errorf("triangles = %d for %d points", len(got), len(points))
			}
		})
	}
}

// 90 度ずつの 4 通りと、それぞれを裏返した 4 通り。裏返したものは、輪の向きを保つよう逆順にする
func turned(ring []grid, way int) []grid {
	const turns = 4
	out := slices.Clone(ring)
	for i, p := range out {
		for range way % turns {
			p = grid{X: -p.Y, Y: p.X}
		}
		if way >= turns {
			p.X = -p.X
		}
		out[i] = p
	}
	if way >= turns {
		slices.Reverse(out)
	}
	return out
}

// 点が多くても、1 つの三角形あたりに調べる点は近くのものだけ。時間は CI の負荷で揺れるので、数で見る
func TestTriangulateChecksOnlyNearPoints(t *testing.T) {
	t.Parallel()
	plate, starts := perforated(32)
	tests := []struct {
		name   string
		points []grid
		holes  []int
		// 1 点あたり
		most int
	}{
		{name: "spiral", points: spiral(20_000), most: 1000},
		{name: "many holes", points: plate, holes: starts, most: 1000},
		// 出っ張りだけの輪では、どの点も調べない
		{name: "circle", points: circle(2000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			triangles, checked := earcut.TriangulateCounting(tt.points, tt.holes)
			polygon := outline.Polygon{Outer: tt.points}
			if len(tt.holes) > 0 {
				polygon.Outer = tt.points[:tt.holes[0]]
				polygon.Holes = slices.Collect(slices.Chunk(tt.points[tt.holes[0]:], tt.holes[1]-tt.holes[0]))
			}
			checkArea(t, tt.points, triangles, polygon.DoubleArea())
			if checked > tt.most*len(tt.points) {
				t.Errorf("checked = %d points, want at most %d per point", checked, tt.most)
			}
		})
	}
}

// 正方形に八角形の穴を縦横 side 個ずつあける
func perforated(side int64) ([]grid, []int) {
	const pitch = 5000
	points := ring(0, 0, side*pitch, 0, side*pitch, side*pitch, 0, side*pitch)
	starts := make([]int, 0, side*side)
	for x := range side {
		for y := range side {
			starts = append(starts, len(points))
			for _, p := range ring(2, 1, 1, 2, 1, 3, 2, 4, 3, 4, 4, 3, 4, 2, 3, 1) {
				points = append(points, grid{X: x*pitch + p.X*1000, Y: y*pitch + p.Y*1000})
			}
		}
	}
	return points, starts
}
