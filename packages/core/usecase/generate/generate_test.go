package generate_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

func TestPlateBase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		p    params.Params
	}{
		{name: "default", p: params.Default()},
		{name: "narrow and thin", p: params.Params{WidthMM: 1, HeightMM: 179.5, BaseMM: 0.2}},
		{name: "wide and thick", p: params.Params{WidthMM: 300, HeightMM: 0.5, BaseMM: 10, RaiseMM: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := tt.p
			res, err := generate.Plate(p)
			if err != nil {
				t.Fatalf("Plate(%+v) error = %v, want nil", p, err)
			}
			if len(res.Parts) != 1 {
				t.Fatalf("Plate(%+v) parts = %+v, want 1 part", p, res.Parts)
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
			res, err := generate.Plate(p)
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
			res, err := generate.Plate(p)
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
