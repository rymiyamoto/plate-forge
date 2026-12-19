package plate

import (
	"math"
	"slices"
	"testing"
)

func TestValidate(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	below := func(v float64) float64 { return math.Nextafter(v, math.Inf(-1)) }
	above := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	// 境界は定数を使わずリテラルで書き、境界ちょうどとそのすぐ隣の float64 を試す。
	// 定数を少しでも動かすと、どちらかの側が落ちる
	tests := []struct {
		name     string
		mod      func(*Params)
		wantErr  bool
		wantWarn []string
	}{
		{name: "default", mod: func(*Params) {}},
		{name: "zero width", mod: func(p *Params) { p.WidthMM = 0 }, wantErr: true},
		{name: "negative height", mod: func(p *Params) { p.HeightMM = -1 }, wantErr: true},
		{name: "NaN width", mod: func(p *Params) { p.WidthMM = nan }, wantErr: true},
		{name: "Inf height", mod: func(p *Params) { p.HeightMM = inf }, wantErr: true},
		{name: "huge width", mod: func(p *Params) { p.WidthMM = 1e39 }, wantErr: true},
		{name: "tiny width", mod: func(p *Params) { p.WidthMM = 1e-50 }, wantErr: true},
		{name: "width below min", mod: func(p *Params) { p.WidthMM = below(0.1) }, wantErr: true},
		{name: "width at min", mod: func(p *Params) { p.WidthMM = 0.1 }},
		{name: "height at max", mod: func(p *Params) { p.HeightMM = 1000 }, wantWarn: []string{WarnExceedsBed}},
		{name: "height above max", mod: func(p *Params) { p.HeightMM = above(1000) }, wantErr: true},
		{name: "zero base", mod: func(p *Params) { p.BaseMM = 0 }, wantErr: true},
		{name: "NaN base", mod: func(p *Params) { p.BaseMM = nan }, wantErr: true},
		{name: "huge base", mod: func(p *Params) { p.BaseMM = 1e39 }, wantErr: true},
		{name: "base below min dim", mod: func(p *Params) { p.BaseMM = below(0.1) }, wantErr: true},
		{name: "base above max dim", mod: func(p *Params) { p.BaseMM = above(1000) }, wantErr: true},
		{name: "negative raise", mod: func(p *Params) { p.RaiseMM = -1 }, wantErr: true},
		{name: "NaN raise", mod: func(p *Params) { p.RaiseMM = nan }, wantErr: true},
		{name: "Inf raise", mod: func(p *Params) { p.RaiseMM = inf }, wantErr: true},
		{name: "zero raise", mod: func(p *Params) { p.RaiseMM = 0 }},
		{name: "smallest positive raise", mod: func(p *Params) { p.RaiseMM = above(0) }, wantErr: true},
		{name: "tiny raise", mod: func(p *Params) { p.RaiseMM = 1e-300 }, wantErr: true},
		{name: "raise below min", mod: func(p *Params) { p.RaiseMM = below(0.1) }, wantErr: true},
		{name: "raise at min", mod: func(p *Params) { p.RaiseMM = 0.1 }},
		{name: "raise at max", mod: func(p *Params) { p.RaiseMM = 1000 }},
		{name: "raise above max", mod: func(p *Params) { p.RaiseMM = above(1000) }, wantErr: true},
		{name: "fits bed exactly", mod: func(p *Params) { p.WidthMM, p.HeightMM = 180, 180 }},
		{name: "width exceeds bed", mod: func(p *Params) { p.WidthMM = above(180) }, wantWarn: []string{WarnExceedsBed}},
		{name: "height exceeds bed", mod: func(p *Params) { p.HeightMM = above(180) }, wantWarn: []string{WarnExceedsBed}},
		{name: "base at min", mod: func(p *Params) { p.BaseMM = 2.4 }},
		{name: "base below min", mod: func(p *Params) { p.BaseMM = below(2.4) }, wantWarn: []string{WarnBaseTooThin}},
		{name: "base at max", mod: func(p *Params) { p.BaseMM = 3.0 }},
		{name: "base above max", mod: func(p *Params) { p.BaseMM = above(3.0) }, wantWarn: []string{WarnBaseTooThick}},
		{
			name:     "several warnings",
			mod:      func(p *Params) { p.WidthMM, p.BaseMM = 200, 1 },
			wantWarn: []string{WarnExceedsBed, WarnBaseTooThin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultParams()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(warns, tt.wantWarn) {
				t.Fatalf("warnings = %v, want %v", warns, tt.wantWarn)
			}
		})
	}
}

func TestParseParams(t *testing.T) {
	def := DefaultParams()
	ok := []struct {
		in   string
		want Params
	}{
		{`{}`, def},
		{` { } `, def},
		{`{"widthMm":120}`, Params{WidthMM: 120, HeightMM: def.HeightMM, BaseMM: def.BaseMM, RaiseMM: def.RaiseMM}},
		{`{"widthMm":1,"heightMm":2,"baseMm":3,"raiseMm":0}`, Params{WidthMM: 1, HeightMM: 2, BaseMM: 3, RaiseMM: 0}},
		{"{\"baseMm\": 2.5e0}\n", Params{WidthMM: def.WidthMM, HeightMM: def.HeightMM, BaseMM: 2.5, RaiseMM: def.RaiseMM}},
	}
	for _, tt := range ok {
		got, err := ParseParams([]byte(tt.in))
		if err != nil {
			t.Errorf("ParseParams(%s): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseParams(%s) = %+v, want %+v", tt.in, got, tt.want)
		}
	}

	for _, in := range []string{
		``,
		`null`,
		`[]`,
		`1`,
		`"x"`,
		`{`,
		`{"widthMm":}`,
		`{"width":10}`,
		`{"WIDTHMM":10}`,
		`{"widthmm":10}`,
		`{"widthMm":1,"widthMm":2}`,
		`{"widthMm":null}`,
		`{"widthMm":"10"}`,
		`{"widthMm":[10]}`,
		`{"widthMm":1e400}`,
		`{} {}`,
		`{}x`,
		`{}]`,
	} {
		if p, err := ParseParams([]byte(in)); err == nil {
			t.Errorf("ParseParams(%s) = %+v, want error", in, p)
		}
	}
}

func TestGenerateBase(t *testing.T) {
	for _, p := range []Params{
		DefaultParams(),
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
		mod  func(*Params)
		svg  []byte
		want []string
	}{
		{name: "nil svg", svg: nil, want: []string{}},
		{name: "empty svg", svg: []byte{}, want: []string{}},
		{name: "svg is not supported yet", svg: []byte("<svg/>"), want: []string{WarnSVGNotSupported}},
		{
			name: "params warnings come first",
			mod:  func(p *Params) { p.WidthMM = 200 },
			svg:  []byte("<svg/>"),
			want: []string{WarnExceedsBed, WarnSVGNotSupported},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultParams()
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
	p := DefaultParams()
	p.HeightMM = -1
	if _, err := Generate(p, nil); err == nil {
		t.Fatal("want error")
	}
}
