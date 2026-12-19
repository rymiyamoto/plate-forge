package plate

import (
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/core/params"
)

func TestGenerateBase(t *testing.T) {
	for _, p := range []params.Params{
		params.DefaultParams(),
		{WidthMM: 1, HeightMM: 179.5, BaseMM: 0.2},
		{WidthMM: 300, HeightMM: 0.5, BaseMM: 10, RaiseMM: 0},
	} {
		res, err := Generate(p, nil)
		if err != nil {
			t.Fatalf("%+v: %v", p, err)
		}
		if len(res.Parts) != 1 || res.Parts[0].Name != PartBase || res.Parts[0].Filament != 1 {
			t.Fatalf("%+v: parts = %+v", p, res.Parts)
		}
		checkBox(t, res.Parts[0].Positions, p.WidthMM, p.HeightMM, p.BaseMM)
	}
}

func TestGenerateWarnings(t *testing.T) {
	tests := []struct {
		name string
		mod  func(*params.Params)
		svg  []byte
		want []string
	}{
		{name: "nil svg", svg: nil, want: []string{}},
		{name: "empty svg", svg: []byte{}, want: []string{}},
		{name: "svg is not supported yet", svg: []byte("<svg/>"), want: []string{WarnSVGNotSupported}},
		{
			name: "params warnings come first",
			mod:  func(p *params.Params) { p.WidthMM = 200 },
			svg:  []byte("<svg/>"),
			want: []string{params.WarnExceedsBed, WarnSVGNotSupported},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := params.DefaultParams()
			if tt.mod != nil {
				tt.mod(&p)
			}
			res, err := Generate(p, tt.svg)
			if err != nil {
				t.Fatal(err)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.want) {
				t.Fatalf("warnings = %#v, want %#v", res.Warnings, tt.want)
			}
		})
	}
}

// checkBox は、pos が底面を z=0 に置き xy の中心を原点にした w×h×d の箱で、
// 閉じていて三角形がすべて外向きであることを確かめる
func checkBox(t *testing.T, pos []float32, w, h, d float64) {
	t.Helper()
	if len(pos) != 12*9 {
		t.Fatalf("len(positions) = %d, want %d", len(pos), 12*9)
	}

	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := 0; i < len(pos); i += 3 {
		for k := range 3 {
			lo[k] = math.Min(lo[k], float64(pos[i+k]))
			hi[k] = math.Max(hi[k], float64(pos[i+k]))
		}
	}
	// float32 に丸めるので、寸法に比例した許容誤差にする
	tol := func(v float64) float64 { return 1e-6 * math.Max(1, math.Abs(v)) }
	wantLo := [3]float64{-w / 2, -h / 2, 0}
	wantHi := [3]float64{w / 2, h / 2, d}
	for k := range 3 {
		if math.Abs(lo[k]-wantLo[k]) > tol(wantLo[k]) || math.Abs(hi[k]-wantHi[k]) > tol(wantHi[k]) {
			t.Errorf("axis %d: range = [%g, %g], want [%g, %g]", k, lo[k], hi[k], wantLo[k], wantHi[k])
		}
	}

	// 閉じた多様体なら、向き付きの辺はちょうど 1 回ずつ現れ、その逆向きの辺も 1 回ずつ現れる
	type vtx [3]float32
	type edge [2]vtx
	edges := map[edge]int{}
	center := [3]float64{0, 0, d / 2}
	for i := 0; i < len(pos); i += 9 {
		tri := [3]vtx{
			{pos[i], pos[i+1], pos[i+2]},
			{pos[i+3], pos[i+4], pos[i+5]},
			{pos[i+6], pos[i+7], pos[i+8]},
		}
		for j := range 3 {
			edges[edge{tri[j], tri[(j+1)%3]}]++
		}

		// 法線（反時計回りで右手系）が箱の中心から三角形の重心へ向かう向きと同じなら外向き
		var a, b, c [3]float64
		for k := range 3 {
			a[k], b[k], c[k] = float64(tri[0][k]), float64(tri[1][k]), float64(tri[2][k])
		}
		u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		v := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		n := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		var dot float64
		for k := range 3 {
			dot += n[k] * ((a[k]+b[k]+c[k])/3 - center[k])
		}
		if dot <= 0 {
			t.Errorf("triangle %d %v is degenerate or faces inward", i/9, tri)
		}
	}
	for e, n := range edges {
		if n != 1 || edges[edge{e[1], e[0]}] != 1 {
			t.Errorf("edge %v appears %d times, reverse %d times", e, n, edges[edge{e[1], e[0]}])
		}
	}
}

func TestGenerateInvalid(t *testing.T) {
	p := params.DefaultParams()
	p.HeightMM = -1
	if _, err := Generate(p, nil); err == nil {
		t.Fatal("want error")
	}
}
