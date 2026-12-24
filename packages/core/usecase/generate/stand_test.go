package generate_test

import (
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

func TestPlateTab(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		width, height float64
		want          box
		// 土台の外周の面積（mm²）と三角形の数
		area   float64
		facets int
	}{
		{name: "default", width: 100, height: 100, want: box{-50, -60, 0, 50, 50, 2.6}, area: 10800, facets: 28},
		{name: "wide", width: 170, height: 100, want: box{-85, -60, 0, 85, 50, 2.6}, area: 17800, facets: 28},
		{name: "narrowest", width: 0.1, height: 100, want: box{-40, -60, 0, 40, 50, 2.6}, area: 810, facets: 28},
		{name: "narrower than the tab", width: 79.9, height: 50, want: box{-40, -35, 0, 40, 25, 2.6}, area: 4795, facets: 28},
		{
			name: "narrower by one grid step on each side", width: 79.998, height: 50,
			want: box{-40, -35, 0, 40, 25, 2.6}, area: 4799.9, facets: 28,
		},
		{
			name: "rounds up to the tab", width: 79.9991, height: 50,
			want: box{-40, -35, 0, 40, 25, 2.6}, area: 4800, facets: 12,
		},
		{name: "same as the tab", width: 80, height: 50, want: box{-40, -35, 0, 40, 25, 2.6}, area: 4800, facets: 12},
		{
			name: "rounds down to the tab", width: 80.0009, height: 50,
			want: box{-40, -35, 0, 40, 25, 2.6}, area: 4800, facets: 12,
		},
		{
			name: "wider by one grid step on each side", width: 80.002, height: 50,
			want: box{-40.001, -35, 0, 40.001, 25, 2.6}, area: 4800.1, facets: 28,
		},
		{
			name: "wider than the tab", width: 80.1, height: 50,
			want: box{-40.05, -35, 0, 40.05, 25, 2.6}, area: 4805, facets: 28,
		},
		{
			name: "tallest that fits the bed", width: 100, height: 170,
			want: box{-50, -95, 0, 50, 85, 2.6}, area: 17800, facets: 28,
		},
		{name: "lowest", width: 100, height: 0.1, want: box{-50, -10.05, 0, 50, 0.05, 2.6}, area: 810, facets: 28},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.Tab, p.WidthMM, p.HeightMM = true, tt.width, tt.height
			res, err := generate.Plate(p, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := partsOf(res), []named{{plate.PartBase, 1}, {plate.PartTab, 1}}; !slices.Equal(got, want) {
				t.Fatalf("parts = %v, want %v", got, want)
			}
			if res.ColorChange != nil {
				t.Errorf("ColorChange = %+v, want nil", *res.ColorChange)
			}
			base, tab := res.Parts[0].Positions, res.Parts[1].Positions
			if got := bounds(base); got != tt.want {
				t.Errorf("base bounds = %+v, want %+v", got, tt.want)
			}
			if len(base) != tt.facets*9 {
				t.Errorf("base triangles = %d, want %d", len(base)/9, tt.facets)
			}
			checkShell(t, base, tt.area*2.6)
			// float32 のまま土台のタブと同じ値になる
			if got, want := bounds(tab), (box{-40, tt.want.minY, 2.6, 40, float32(-tt.height / 2), 4.2}); got != want {
				t.Errorf("tab bounds = %+v, want %+v", got, want)
			}
			checkShell(t, tab, 80*10*1.6)
		})
	}
}

type named struct {
	name     string
	filament int
}

func partsOf(res generate.Result) []named {
	out := make([]named, len(res.Parts))
	for i, p := range res.Parts {
		out[i] = named{p.Name, p.Filament}
	}
	return out
}

func TestPlateTabParts(t *testing.T) {
	t.Parallel()
	square := &generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, 1)}}
	base := named{plate.PartBase, 1}
	tests := []struct {
		name  string
		raise float64
		logo  *generate.Logo
		want  []named
		warn  []string
		empty bool
	}{
		{name: "no logo", raise: 1.6, want: []named{base, {plate.PartTab, 1}}},
		{name: "logo", raise: 1.6, logo: square, want: []named{base, {plate.PartLogo, 2}, {plate.PartTab, 2}}},
		{
			name: "empty logo", raise: 1.6, logo: &generate.Logo{}, want: []named{base, {plate.PartTab, 1}}, empty: true,
		},
		{name: "no raise", raise: 0, want: []named{base}, warn: []string{params.WarnTabTooLoose}},
		{name: "no raise with a logo", raise: 0, logo: square, want: []named{base}, warn: []string{params.WarnTabTooLoose}},
		{
			name: "lowest raise", raise: 0.1, want: []named{base, {plate.PartTab, 1}},
			warn: []string{params.WarnTabTooLoose},
		},
		{
			name: "warnings about layers come after the tab", raise: 0.1, logo: square,
			want: []named{base, {plate.PartLogo, 2}, {plate.PartTab, 2}},
			warn: []string{params.WarnTabTooLoose, params.WarnRaiseBelowLayer},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.Tab, p.RaiseMM = true, tt.raise
			res, err := generate.Plate(p, tt.logo)
			if err != nil {
				t.Fatal(err)
			}
			if got := partsOf(res); !slices.Equal(got, tt.want) {
				t.Errorf("parts = %v, want %v", got, tt.want)
			}
			if !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", res.Warnings, tt.warn)
			}
			if res.LogoEmpty != tt.empty {
				t.Errorf("LogoEmpty = %t, want %t", res.LogoEmpty, tt.empty)
			}
			hasLogo := slices.Contains(tt.want, named{plate.PartLogo, 2})
			if (res.ColorChange != nil) != hasLogo {
				t.Errorf("ColorChange = %+v, want one only with a logo part", res.ColorChange)
			}
		})
	}
}

// タブを付けても、ロゴの形は変わらない
func TestPlateTabKeepsLogo(t *testing.T) {
	t.Parallel()
	logo := generate.Logo{Fills: []outline.Fill{rect(0, 0, 3, 1)}}
	p := params.Default()
	plain, err := generate.Plate(p, &logo)
	if err != nil {
		t.Fatal(err)
	}
	p.Tab = true
	tabbed, err := generate.Plate(p, &logo)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tabbed.Parts[1].Positions, plain.Parts[1].Positions) {
		t.Error("logo differs with a tab")
	}
}

func TestStand(t *testing.T) {
	t.Parallel()
	positions, err := generate.Stand()
	if err != nil {
		t.Fatal(err)
	}
	if want := (box{-50, -20, 0, 50, 20, 13.5}); bounds(positions) != want {
		t.Errorf("bounds = %+v, want %+v", bounds(positions), want)
	}
	const facets = 28
	if len(positions) != facets*9 {
		t.Errorf("triangles = %d, want %d", len(positions)/9, facets)
	}
	checkShell(t, positions, 100*40*13.5-81*5*10.5)
	// 外の角のほかは、スロットの角だけ
	var slot []float32
	for v := range slices.Chunk(positions, 3) {
		if v[0] != -50 && v[0] != 50 {
			slot = append(slot, v...)
		}
	}
	if want := (box{-40.5, -2.5, 3, 40.5, 2.5, 13.5}); bounds(slot) != want {
		t.Errorf("slot bounds = %+v, want %+v", bounds(slot), want)
	}
}

// どの辺も逆向きの辺と 1 対 1 で、つぶれた三角形がなく、外向きなら正になる符号付きの体積が合う
func checkShell(t *testing.T, positions []float32, volume float64) {
	t.Helper()
	type vertex [3]float32
	edges := map[[2]vertex]int{}
	var got float64
	for facet := range slices.Chunk(positions, 9) {
		tri := [3]vertex{vertex(facet[:3]), vertex(facet[3:6]), vertex(facet[6:])}
		for i, v := range tri {
			edges[[2]vertex{v, tri[(i+1)%3]}]++
		}
		var u, w [3]float64
		for k := range 3 {
			u[k] = float64(tri[1][k]) - float64(tri[0][k])
			w[k] = float64(tri[2][k]) - float64(tri[0][k])
		}
		normal := [3]float64{u[1]*w[2] - u[2]*w[1], u[2]*w[0] - u[0]*w[2], u[0]*w[1] - u[1]*w[0]}
		if normal == [3]float64{} {
			t.Errorf("triangle %v is degenerate", tri)
		}
		for k := range 3 {
			got += float64(tri[0][k]) * normal[k] / 6
		}
	}
	for e, n := range edges {
		if rev := edges[[2]vertex{e[1], e[0]}]; n != 1 || rev != 1 {
			t.Errorf("edge %v appears %d times, reverse %d times", e, n, rev)
		}
	}
	// 頂点は float32 に丸めてある
	if math.Abs(got-volume) > 1e-5*volume {
		t.Errorf("volume = %g, want %g", got, volume)
	}
}
