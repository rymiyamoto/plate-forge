package generate_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

func TestPlateBase(t *testing.T) {
	t.Parallel()
	// 盛り上げず、土台は層の境目にそろわない
	sized := func(width, height, base float64) params.Params {
		return params.Params{WidthMM: width, HeightMM: height, BaseMM: base, LayerMM: 0.7, FirstLayerMM: 0.3}
	}
	tests := []struct {
		name string
		p    params.Params
		// 層の高さは、色を替えないので警告しない
		warnings int
	}{
		{name: "default", p: params.Default()},
		{name: "narrow and thin", p: sized(1, 179.5, 0.2), warnings: 1},
		{name: "wide and thick", p: sized(300, 0.5, 10), warnings: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := tt.p
			res, err := generate.Plate(p, nil, nil)
			if err != nil {
				t.Fatalf("Plate(%+v) error = %v, want nil", p, err)
			}
			if len(res.Parts) != 1 || res.LogoEmpty || res.ColorChange != nil || len(res.Warnings) != tt.warnings {
				t.Fatalf("Plate(%+v) = %+v, want 1 part, %d warnings, no empty logo and no color change", p, res, tt.warnings)
			}
			base := res.Parts[0]
			if base.Name != plate.PartBase || base.Filament != 1 {
				t.Errorf("base = %q on filament %d, want %q on filament 1", base.Name, base.Filament, plate.PartBase)
			}
			want := mesh.Box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM)
			if !slices.Equal(base.Positions, want) {
				t.Error("base is not the box centred on the origin with its bottom at z=0")
			}
		})
	}
}

func TestPlateWarnings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		width float64
		want  []string
	}{
		{name: "no warnings", width: 170, want: []string{}},
		{name: "exceeds bed", width: 200, want: []string{params.WarnExceedsBed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.WidthMM = tt.width
			res, err := generate.Plate(p, nil, nil)
			if err != nil {
				t.Fatalf("Plate(%+v) error = %v, want nil", p, err)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.want) {
				t.Errorf("Plate(%+v) warnings = %#v, want %#v", p, res.Warnings, tt.want)
			}
		})
	}
}

func TestPlateInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		mod  func(*params.Params)
		want string
	}{
		{
			name: "negative height",
			mod:  func(p *params.Params) { p.HeightMM = -1 },
			want: "heightMm must be between 0.1 and 1000 mm: -1",
		},
		{
			name: "width below min",
			mod:  func(p *params.Params) { p.WidthMM = 0.09 },
			want: "widthMm must be between 0.1 and 1000 mm: 0.09",
		},
		{
			name: "raise above max",
			mod:  func(p *params.Params) { p.RaiseMM = 1001 },
			want: "raiseMm must be 0 or between 0.1 and 1000 mm: 1001",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			tt.mod(&p)
			res, err := generate.Plate(p, nil, nil)
			if want := "invalid params: " + tt.want; err == nil || err.Error() != want {
				t.Fatalf("Plate(%+v) error = %v, want %q", p, err, want)
			}
			if inner := errors.Unwrap(err); inner == nil || inner.Error() != tt.want {
				t.Errorf("errors.Unwrap(%v) = %v, want %q", err, inner, tt.want)
			}
			if res.Parts != nil || res.Warnings != nil {
				t.Errorf("Plate(%+v) = %+v with error, want zero Result", p, res)
			}
		})
	}
}

func rect(x0, y0, x1, y1 float64) outline.Fill {
	return outline.Fill{Rings: []outline.Ring{{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}}}
}

func cutout(f outline.Fill) outline.Fill {
	f.Cutout = true
	return f
}

type box struct{ minX, minY, minZ, maxX, maxY, maxZ float32 }

func bounds(positions []float32) box {
	const inf = math.MaxFloat32
	b := box{minX: inf, minY: inf, minZ: inf, maxX: -inf, maxY: -inf, maxZ: -inf}
	for v := range slices.Chunk(positions, 3) {
		b.minX, b.maxX = min(b.minX, v[0]), max(b.maxX, v[0])
		b.minY, b.maxY = min(b.minY, v[1]), max(b.maxY, v[1])
		b.minZ, b.maxZ = min(b.minZ, v[2]), max(b.maxZ, v[2])
	}
	return b
}

func TestPlateLogo(t *testing.T) {
	t.Parallel()
	square := []outline.Fill{rect(3, 4, 13, 14)}
	plateOf := func(width, height, base, raise float64) params.Params {
		return params.Params{
			WidthMM: width, HeightMM: height, BaseMM: base, RaiseMM: raise, LayerMM: 0.1, FirstLayerMM: 0.1,
		}
	}
	tests := []struct {
		name string
		p    params.Params
		logo generate.Logo
		want box
	}{
		{
			name: "square on a wide plate", p: plateOf(170, 100, 2.5, 1.5), logo: generate.Logo{Fills: square},
			want: box{-40, -40, 2.5, 40, 40, 4},
		},
		{
			name: "square on a tall plate", p: plateOf(50, 100, 2.5, 1.5), logo: generate.Logo{Fills: square},
			want: box{-20, -20, 2.5, 20, 20, 4},
		},
		// 余白は長い辺の側でも短い辺の 10%
		{
			name: "wide logo", p: plateOf(170, 100, 2.5, 1.5), logo: generate.Logo{Fills: []outline.Fill{rect(0, 0, 60, 1)}},
			want: box{-75, -1.25, 2.5, 75, 1.25, 4},
		},
		{
			name: "same shape as the space", p: plateOf(170, 100, 2.5, 1.5),
			logo: generate.Logo{Fills: []outline.Fill{rect(0, 0, 15, 8)}}, want: box{-75, -40, 2.5, 75, 40, 4},
		},
		{
			name: "clipped", p: plateOf(170, 100, 2.5, 1.5),
			logo: generate.Logo{Fills: square, Clip: &outline.Rect{MinX: 0, MinY: 4, MaxX: 13, MaxY: 9}},
			want: box{-75, -37.5, 2.5, 75, 37.5, 4},
		},
		{
			name: "two fills", p: plateOf(100, 100, 2.5, 1.5),
			logo: generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, 1), rect(3, 1, 4, 2)}},
			want: box{-40, -20, 2.5, 40, 20, 4},
		},
		{
			name: "around a cutout", p: plateOf(100, 100, 2.5, 1.5),
			logo: generate.Logo{Fills: []outline.Fill{
				cutout(rect(0, 0, 90, 90)), rect(10, 10, 30, 20), cutout(rect(20, 0, 90, 90)),
			}},
			want: box{-40, -40, 2.5, 40, 40, 4},
		},
		{
			name: "smallest plate", p: plateOf(0.1, 0.1, 0.1, 0.1), logo: generate.Logo{Fills: square},
			want: box{-0.04, -0.04, 0.1, 0.04, 0.04, 0.2},
		},
		{
			name: "largest plate", p: plateOf(1000, 1000, 1000, 1000), logo: generate.Logo{Fills: square},
			want: box{-400, -400, 1000, 400, 400, 2000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, err := generate.Plate(tt.p, &tt.logo, nil)
			if err != nil {
				t.Fatalf("Plate() error = %v, want nil", err)
			}
			if len(res.Parts) != 2 || res.LogoEmpty {
				t.Fatalf("Plate() = %d parts, LogoEmpty %t, want 2 parts and no empty logo", len(res.Parts), res.LogoEmpty)
			}
			if base := res.Parts[0]; base.Name != plate.PartBase || base.Filament != 1 {
				t.Errorf("part 0 = %q on filament %d, want %q on filament 1", base.Name, base.Filament, plate.PartBase)
			}
			logo := res.Parts[1]
			if logo.Name != plate.PartLogo || logo.Filament != 2 {
				t.Errorf("part 1 = %q on filament %d, want %q on filament 2", logo.Name, logo.Filament, plate.PartLogo)
			}
			if got := bounds(logo.Positions); got != tt.want {
				t.Errorf("logo bounds = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPlateWithoutLogoPart(t *testing.T) {
	t.Parallel()
	outside := generate.Logo{
		Fills: []outline.Fill{rect(0, 0, 1, 1)}, Clip: &outline.Rect{MinX: 2, MinY: 2, MaxX: 3, MaxY: 3},
	}
	tests := []struct {
		name  string
		raise float64
		logo  generate.Logo
		empty bool
	}{
		{name: "no raise", raise: 0, logo: generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, 1)}}},
		{name: "no fills", raise: 0.1, empty: true},
		{
			name: "covered by a cutout", raise: 0.1, empty: true,
			logo: generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, 1), cutout(rect(0, 0, 2, 2))}},
		},
		{name: "outside the clip", raise: 0.1, logo: outside, empty: true},
		{name: "no raise and outside the clip", raise: 0, logo: outside, empty: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			// 寸法の警告は、ロゴを部品にできないときも残す。色を替えないので、層の高さの警告は出さない
			p.WidthMM, p.RaiseMM, p.LayerMM = 200, tt.raise, 0.7
			res, err := generate.Plate(p, &tt.logo, nil)
			if err != nil {
				t.Fatalf("Plate() error = %v, want nil", err)
			}
			if len(res.Parts) != 1 || res.Parts[0].Name != plate.PartBase {
				t.Errorf("Plate() parts = %+v, want only %q", res.Parts, plate.PartBase)
			}
			if res.LogoEmpty != tt.empty {
				t.Errorf("Plate() LogoEmpty = %t, want %t", res.LogoEmpty, tt.empty)
			}
			if res.ColorChange != nil {
				t.Errorf("Plate() ColorChange = %+v, want nil", *res.ColorChange)
			}
			if want := []string{params.WarnExceedsBed}; !slices.Equal(res.Warnings, want) {
				t.Errorf("Plate() warnings = %v, want %v", res.Warnings, want)
			}
		})
	}
}

func TestPlateColorChange(t *testing.T) {
	t.Parallel()
	off := params.WarnBaseOffLayers
	tests := []struct {
		name  string
		width float64
		layer float64
		want  params.ColorChange
		warn  []string
	}{
		{name: "on a layer", width: 170, layer: 0.2, want: params.ColorChange{TopUM: 2800, PitchUM: 200}, warn: []string{}},
		{
			name: "off layers", width: 170, layer: 0.7,
			want: params.ColorChange{TopUM: 3000, PitchUM: 700}, warn: []string{off},
		},
		{
			name: "after the warning about the size", width: 200, layer: 0.7,
			want: params.ColorChange{TopUM: 3000, PitchUM: 700}, warn: []string{params.WarnExceedsBed, off},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.WidthMM, p.LayerMM = tt.width, tt.layer
			res, err := generate.Plate(p, &generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, 1)}}, nil)
			if err != nil {
				t.Fatalf("Plate() error = %v, want nil", err)
			}
			if res.ColorChange == nil || *res.ColorChange != tt.want {
				t.Errorf("Plate() ColorChange = %+v, want %+v", res.ColorChange, tt.want)
			}
			if res.Warnings == nil || !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("Plate() warnings = %#v, want %#v", res.Warnings, tt.warn)
			}
		})
	}
}

func TestPlateInvalidLogo(t *testing.T) {
	t.Parallel()
	logo := generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, math.Inf(1))}}
	res, err := generate.Plate(params.Default(), &logo, nil)
	if want := "place logo: outline has a coordinate that is not finite"; err == nil || err.Error() != want {
		t.Errorf("Plate() error = %v, want %q", err, want)
	}
	if res.Parts != nil || res.Warnings != nil {
		t.Errorf("Plate() = %+v with error, want zero Result", res)
	}
}
