package svg_test

import (
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

// 薄い白は、何も切り抜かないよう最初に描いたことにする
func TestParseFaintWhite(t *testing.T) {
	t.Parallel()
	const black, d = `<path d="M0 0H9V9Z"/>`, ` d="M0 0H1V1Z"/>`
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"opaque", `<path fill="#fff"` + d, false},
		{"fill-opacity at the limit", `<path fill="#fff" fill-opacity=".5"` + d, false},
		{"fill-opacity below the limit", `<path fill="#fff" fill-opacity=".499"` + d, true},
		{"fill-opacity in percent", `<path fill="#fff" fill-opacity="50%"` + d, false},
		{"lower fill-opacity in percent", `<path fill="#fff" fill-opacity="49%"` + d, true},
		{"opacity at the limit", `<path fill="#fff" opacity=".5"` + d, false},
		{"opacity below the limit", `<path fill="#fff" opacity=".499"` + d, true},
		{"product above the limit", `<path fill="#fff" opacity=".71" fill-opacity=".71"` + d, false},
		{"product below the limit", `<path fill="#fff" opacity=".7" fill-opacity=".7"` + d, true},
		{"product with the alpha", `<path fill="rgba(255,255,255,.7)" fill-opacity=".7"` + d, true},
		{"product with the group", `<g opacity=".7"><g><path fill="#fff" opacity=".7"` + d + `</g></g>`, true},
		{"group does not stay", `<g opacity=".1"/><path fill="#fff"` + d, false},
		{"above one", `<path fill="#fff" opacity="3" fill-opacity=".4"` + d, true},
		{"alpha above one", `<path fill="rgba(255,255,255,3)" fill-opacity=".4"` + d, true},
		{"display-p3", `<path fill="color(display-p3 1 1 1 / .4)"` + d, true},
		{"currentColor", `<path color="#ffffff66" fill="currentColor"` + d, true},
		{"not white", `<path fill="#000" opacity=".1"` + d, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := svg.Parse([]byte(wrap(black + tt.in)))
			if err != nil {
				t.Fatal(err)
			}
			// 黒は x が 9 まで、もう一方は 1 まである
			if len(got.Fills) != 2 || (got.Fills[0].Rings[0][1].X == 1) != tt.want || got.Fills[0].Cutout != tt.want {
				t.Errorf("fills = %v, want the small one first: %t", got.Fills, tt.want)
			}
		})
	}
}
