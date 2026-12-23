package gcprobe_test

import (
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/cmd/wasm/internal/gcprobe"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func TestBroken(t *testing.T) {
	t.Parallel()
	if got := gcprobe.Broken(120); got != 0 {
		t.Errorf("Broken(120) = %d, want 0", got)
	}
}

func TestCountBroken(t *testing.T) {
	t.Parallel()
	upTo := func(last int) []int {
		var ns []int
		for n := 1; n <= last; n++ {
			ns = append(ns, n)
		}
		return ns
	}
	tests := []struct {
		name   string
		rounds int32
		// この大きさのときだけ壊れた輪を返す
		brokenAt []int
		want     int32
		wantNs   []int
	}{
		{name: "no rounds", rounds: 0, brokenAt: []int{1}, want: 0},
		{name: "one broken round", rounds: 1, brokenAt: []int{1}, want: 1, wantNs: upTo(1)},
		{name: "nothing broken", rounds: 5, want: 0, wantNs: upTo(5)},
		{name: "some broken", rounds: 5, brokenAt: []int{2, 5, 6}, want: 2, wantNs: upTo(5)},
		{name: "up to the largest size", rounds: 60, brokenAt: []int{60}, want: 1, wantNs: upTo(60)},
		{name: "wraps to 1 after the largest size", rounds: 61, brokenAt: []int{1}, want: 2, wantNs: append(upTo(60), 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ns []int
			got := gcprobe.CountBroken(tt.rounds, func(n int) outline.Ring {
				ns = append(ns, n)
				if slices.Contains(tt.brokenAt, n) {
					return outline.Ring{{X: 1, Y: 1}}
				}
				return outline.Ring{{}}
			})
			if got != tt.want {
				t.Errorf("CountBroken(%d) = %d, want %d", tt.rounds, got, tt.want)
			}
			if !slices.Equal(ns, tt.wantNs) {
				t.Errorf("sizes = %v, want %v", ns, tt.wantNs)
			}
		})
	}
}

func TestGrowRing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		pairs int
		want  outline.Ring
	}{
		{name: "start only", pairs: 0, want: outline.Ring{{}}},
		{name: "one pair", pairs: 1, want: outline.Ring{{}, {X: 1, Y: -1}, {X: 2, Y: -2}}},
		{name: "two pairs", pairs: 2, want: outline.Ring{{}, {X: 1, Y: -1}, {X: 2, Y: -2}, {X: 3, Y: -3}, {X: 4, Y: -4}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := gcprobe.GrowRing(tt.pairs); !slices.Equal(got, tt.want) {
				t.Errorf("GrowRing(%d) = %v, want %v", tt.pairs, got, tt.want)
			}
		})
	}
}

func TestIsIntact(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ring outline.Ring
		want bool
	}{
		{name: "empty", want: true},
		{name: "intact", ring: outline.Ring{{}, {X: 1, Y: -1}, {X: 2, Y: -2}}, want: true},
		{name: "wrong start", ring: outline.Ring{{X: 1}, {X: 1, Y: -1}}, want: false},
		{name: "wrong X in the middle", ring: outline.Ring{{}, {X: 2, Y: -1}, {X: 2, Y: -2}}, want: false},
		{name: "wrong Y at the end", ring: outline.Ring{{}, {X: 1, Y: -1}, {X: 2, Y: 2}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := gcprobe.IsIntact(tt.ring); got != tt.want {
				t.Errorf("IsIntact(%v) = %v, want %v", tt.ring, got, tt.want)
			}
		})
	}
}
