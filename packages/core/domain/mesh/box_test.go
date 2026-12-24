package mesh_test

import (
	"math"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
)

func TestBox(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		box  [6]float64
	}{
		{name: "default plate", box: [6]float64{-50, -50, 0, 50, 50, 2.6}},
		{name: "unit cube", box: [6]float64{0, 0, 0, 1, 1, 1}},
		{name: "thin and offset", box: [6]float64{10, -20, 5, 10.1, 300, 5.2}},
		{name: "large", box: [6]float64{-1000, -1000, -1000, 1000, 1000, 1000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := tt.box
			checkBox(t, b, mesh.Box(b[0], b[1], b[2], b[3], b[4], b[5]))
		})
	}
	t.Run("every combination of axes", func(t *testing.T) {
		t.Parallel()
		// 下端は負・0 の近く・正、長さは最小・中ほど・最大。軸ごとに違う組み合わせも試す
		axes := []struct{ lo, size float64 }{
			{-100, 0.1}, {-0.05, 33.3}, {0, 100}, {99.9, 0.1}, {-50, 100},
		}
		for _, x := range axes {
			for _, y := range axes {
				for _, z := range axes {
					b := [6]float64{x.lo, y.lo, z.lo, x.lo + x.size, y.lo + y.size, z.lo + z.size}
					checkBox(t, b, mesh.Box(b[0], b[1], b[2], b[3], b[4], b[5]))
				}
			}
		}
	})
}

type vec [3]float64

func (a vec) sub(b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) dot(b vec) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}
func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// 辺の一致を丸めずに比べるため、float32 のまま持つ
type vtx [3]float32

func (v vtx) vec() vec { return vec{float64(v[0]), float64(v[1]), float64(v[2])} }

func checkBox(t *testing.T, b [6]float64, pos []float32) {
	t.Helper()
	if len(pos) != 12*9 {
		t.Fatalf("%v: len = %d, want %d", b, len(pos), 12*9)
	}
	// 頂点の数は決まっているので、確保は 1 回で余りなく済ませる（足りないと append が確保し直す）
	if cap(pos) != len(pos) {
		t.Errorf("%v: cap = %d, want %d", b, cap(pos), len(pos))
	}
	tris := make([][3]vtx, 0, len(pos)/9)
	for i := 0; i < len(pos); i += 9 {
		tris = append(tris, [3]vtx{
			{pos[i], pos[i+1], pos[i+2]},
			{pos[i+3], pos[i+4], pos[i+5]},
			{pos[i+6], pos[i+7], pos[i+8]},
		})
	}
	checkBounds(t, b, tris)
	checkOutward(t, b, tris)
	checkClosed(t, b, tris)
}

func checkBounds(t *testing.T, b [6]float64, tris [][3]vtx) {
	t.Helper()
	gotLo := vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	gotHi := vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, tri := range tris {
		for _, v := range tri {
			for k := range 3 {
				gotLo[k] = math.Min(gotLo[k], float64(v[k]))
				gotHi[k] = math.Max(gotHi[k], float64(v[k]))
			}
		}
	}
	// 頂点は float32 に丸めてある
	tol := func(v float64) float64 { return 1e-6 * math.Max(1, math.Abs(v)) }
	for k := range 3 {
		if math.Abs(gotLo[k]-b[k]) > tol(b[k]) || math.Abs(gotHi[k]-b[k+3]) > tol(b[k+3]) {
			t.Errorf("%v: axis %d range = [%g, %g]", b, k, gotLo[k], gotHi[k])
		}
	}
}

func checkOutward(t *testing.T, b [6]float64, tris [][3]vtx) {
	t.Helper()
	center := vec{(b[0] + b[3]) / 2, (b[1] + b[4]) / 2, (b[2] + b[5]) / 2}
	var volume float64
	for i, tri := range tris {
		p := [3]vec{tri[0].vec(), tri[1].vec(), tri[2].vec()}
		n := p[1].sub(p[0]).cross(p[2].sub(p[0]))
		var centroid vec
		for k := range 3 {
			centroid[k] = (p[0][k] + p[1][k] + p[2][k]) / 3
		}
		if n.dot(centroid.sub(center)) <= 0 {
			t.Errorf("%v: triangle %d %v is degenerate or faces inward", b, i, tri)
		}
		// 中心からの符号付き体積。外向きで閉じていれば合計が箱の体積になる
		volume += p[0].sub(center).dot(p[1].sub(center).cross(p[2].sub(center))) / 6
	}
	if want := (b[3] - b[0]) * (b[4] - b[1]) * (b[5] - b[2]); math.Abs(volume-want) > 1e-4*want {
		t.Errorf("%v: volume = %g, want %g", b, volume, want)
	}
}

// 閉じていて向きがそろっていれば、どの辺もちょうど 2 枚の三角形に逆向きで共有される
func checkClosed(t *testing.T, b [6]float64, tris [][3]vtx) {
	t.Helper()
	edges := map[[2]vtx]int{}
	for _, tri := range tris {
		for j := range 3 {
			edges[[2]vtx{tri[j], tri[(j+1)%3]}]++
		}
	}
	for e, n := range edges {
		if rev := edges[[2]vtx{e[1], e[0]}]; n != 1 || rev != 1 {
			t.Errorf("%v: edge %v appears %d times, reverse %d times", b, e, n, rev)
		}
	}
}
