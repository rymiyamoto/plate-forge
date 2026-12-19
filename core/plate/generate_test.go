package plate

import (
	"math"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name     string
		mod      func(*Params)
		wantErr  bool
		wantWarn []string
	}{
		{name: "default", mod: func(*Params) {}},
		{name: "zero width", mod: func(p *Params) { p.WidthMM = 0 }, wantErr: true},
		{name: "zero base", mod: func(p *Params) { p.BaseMM = 0 }, wantErr: true},
		{name: "negative raise", mod: func(p *Params) { p.RaiseMM = -1 }, wantErr: true},
		{name: "exceeds bed", mod: func(p *Params) { p.WidthMM = 200 }, wantWarn: []string{WarnExceedsBed}},
		{name: "thin base", mod: func(p *Params) { p.BaseMM = 2.0 }, wantWarn: []string{WarnBaseTooThin}},
		{name: "thick base", mod: func(p *Params) { p.BaseMM = 3.5 }, wantWarn: []string{WarnBaseTooThick}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultParams()
			tt.mod(&p)
			warns, err := p.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if len(warns) != len(tt.wantWarn) {
				t.Fatalf("warnings = %v, want %v", warns, tt.wantWarn)
			}
			for i := range warns {
				if warns[i] != tt.wantWarn[i] {
					t.Fatalf("warnings = %v, want %v", warns, tt.wantWarn)
				}
			}
		})
	}
}

func TestGenerateBase(t *testing.T) {
	p := DefaultParams()
	res, err := Generate(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Parts) != 1 || res.Parts[0].Name != PartBase {
		t.Fatalf("parts = %+v", res.Parts)
	}
	pos := res.Parts[0].Positions
	if len(pos) != 12*9 {
		t.Fatalf("len(positions) = %d, want %d", len(pos), 12*9)
	}

	// Bounding box matches the params.
	min := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	max := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for i := 0; i < len(pos); i += 3 {
		for k := 0; k < 3; k++ {
			min[k] = float32(math.Min(float64(min[k]), float64(pos[i+k])))
			max[k] = float32(math.Max(float64(max[k]), float64(pos[i+k])))
		}
	}
	want := [3]float64{p.WidthMM, p.HeightMM, p.BaseMM}
	for k := 0; k < 3; k++ {
		if got := float64(max[k] - min[k]); math.Abs(got-want[k]) > 1e-4 {
			t.Errorf("extent[%d] = %g, want %g", k, got, want[k])
		}
	}

	// Closed and outward-facing: the signed volume equals the box volume.
	var vol float64
	for i := 0; i < len(pos); i += 9 {
		ax, ay, az := float64(pos[i]), float64(pos[i+1]), float64(pos[i+2])
		bx, by, bz := float64(pos[i+3]), float64(pos[i+4]), float64(pos[i+5])
		cx, cy, cz := float64(pos[i+6]), float64(pos[i+7]), float64(pos[i+8])
		vol += (ax*(by*cz-bz*cy) - ay*(bx*cz-bz*cx) + az*(bx*cy-by*cx)) / 6
	}
	if wantVol := p.WidthMM * p.HeightMM * p.BaseMM; math.Abs(vol-wantVol) > 1e-2 {
		t.Errorf("volume = %g, want %g", vol, wantVol)
	}
}

func TestGenerateInvalid(t *testing.T) {
	p := DefaultParams()
	p.HeightMM = -1
	if _, err := Generate(p, nil); err == nil {
		t.Fatal("want error")
	}
}
