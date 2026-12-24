package gcode_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/gcode"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

func TestPauseLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   params.ColorChange
		want string
	}{
		{
			name: "default", in: params.ColorChange{TopUM: 2800, PitchUM: 200},
			want: "{if layer_z > 2.7 and layer_z < 2.9}M400 U1{endif}",
		},
		{
			name: "whole millimetres", in: params.ColorChange{TopUM: 2500, PitchUM: 1000},
			want: "{if layer_z > 2 and layer_z < 3}M400 U1{endif}",
		},
		{
			name: "half a micrometre", in: params.ColorChange{TopUM: 475, PitchUM: 125},
			want: "{if layer_z > 0.4125 and layer_z < 0.5375}M400 U1{endif}",
		},
		{
			name: "smallest", in: params.ColorChange{TopUM: 100, PitchUM: 50},
			want: "{if layer_z > 0.075 and layer_z < 0.125}M400 U1{endif}",
		},
		{
			name: "largest", in: params.ColorChange{TopUM: 1_001_000, PitchUM: 1000},
			want: "{if layer_z > 1000.5 and layer_z < 1001.5}M400 U1{endif}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := gcode.PauseLine(tt.in); got != tt.want {
				t.Errorf("PauseLine(%+v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
