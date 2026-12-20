package mesh

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestBox(t *testing.T) {
	tests := []struct {
		name string
		box  [6]float64
	}{
		{name: "default plate", box: [6]float64{-85, -50, 0, 85, 50, 2.6}},
		{name: "unit cube", box: [6]float64{0, 0, 0, 1, 1, 1}},
		{name: "thin and offset", box: [6]float64{10, -20, 5, 10.1, 300, 5.2}},
		{name: "large", box: [6]float64{-1000, -1000, -1000, 1000, 1000, 1000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.box
			checkBox(t, b, Box(b[0], b[1], b[2], b[3], b[4], b[5]))
		})
	}
	t.Run("random", func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 2))
		for range 100 {
			var b [6]float64
			for k := range 3 {
				lo := r.Float64()*200 - 100
				b[k], b[k+3] = lo, lo+0.1+r.Float64()*100
			}
			checkBox(t, b, Box(b[0], b[1], b[2], b[3], b[4], b[5]))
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

func checkBox(t *testing.T, b [6]float64, pos []float32) {
	t.Helper()
	if len(pos) != 12*9 {
		t.Fatalf("%v: len = %d, want %d", b, len(pos), 12*9)
	}
	// 頂点の数は決まっているので、確保は 1 回で余りなく済ませる（足りないと append が確保し直す）
	if cap(pos) != len(pos) {
		t.Errorf("%v: cap = %d, want %d", b, cap(pos), len(pos))
	}
	lo, hi := vec{b[0], b[1], b[2]}, vec{b[3], b[4], b[5]}
	size := hi.sub(lo)
	center := vec{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}
	// 頂点は float32 に丸めてある
	tol := func(v float64) float64 { return 1e-6 * math.Max(1, math.Abs(v)) }

	gotLo := vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	gotHi := vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	type vtx [3]float32
	edges := map[[2]vtx]int{}
	var volume float64
	for i := 0; i < len(pos); i += 9 {
		var tri [3]vtx
		var p [3]vec
		for j := range 3 {
			tri[j] = vtx{pos[i+3*j], pos[i+3*j+1], pos[i+3*j+2]}
			for k := range 3 {
				p[j][k] = float64(tri[j][k])
				gotLo[k] = math.Min(gotLo[k], p[j][k])
				gotHi[k] = math.Max(gotHi[k], p[j][k])
			}
		}
		for j := range 3 {
			edges[[2]vtx{tri[j], tri[(j+1)%3]}]++
		}
		n := p[1].sub(p[0]).cross(p[2].sub(p[0]))
		centroid := vec{(p[0][0] + p[1][0] + p[2][0]) / 3, (p[0][1] + p[1][1] + p[2][1]) / 3, (p[0][2] + p[1][2] + p[2][2]) / 3}
		if n.dot(centroid.sub(center)) <= 0 {
			t.Errorf("%v: triangle %d %v is degenerate or faces inward", b, i/9, tri)
		}
		// 中心からの符号付き体積。外向きで閉じていれば合計が箱の体積になる
		volume += p[0].sub(center).dot(p[1].sub(center).cross(p[2].sub(center))) / 6
	}

	for k := range 3 {
		if math.Abs(gotLo[k]-lo[k]) > tol(lo[k]) || math.Abs(gotHi[k]-hi[k]) > tol(hi[k]) {
			t.Errorf("%v: axis %d range = [%g, %g]", b, k, gotLo[k], gotHi[k])
		}
	}
	// 閉じていて向きがそろっていれば、どの辺もちょうど 2 枚の三角形に逆向きで共有される
	for e, n := range edges {
		if rev := edges[[2]vtx{e[1], e[0]}]; n != 1 || rev != 1 {
			t.Errorf("%v: edge %v appears %d times, reverse %d times", b, e, n, rev)
		}
	}
	if want := size[0] * size[1] * size[2]; math.Abs(volume-want) > 1e-4*want {
		t.Errorf("%v: volume = %g, want %g", b, volume, want)
	}
}
