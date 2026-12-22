package earcut_test

import (
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/mesh/internal/earcut"
)

func TestFilterPoints(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ring []grid
		// 残る点の番号。輪のどこから始まってもよい
		want    []int
		removed bool
	}{
		{name: "nothing to remove", ring: ring(0, 0, 4, 0, 4, 4, 0, 4), want: []int{0, 1, 2, 3}},
		{name: "first on a line", ring: ring(2, 0, 4, 0, 4, 4, 0, 4, 0, 0), want: []int{1, 2, 3, 4}, removed: true},
		{name: "last on a line", ring: ring(0, 0, 4, 0, 4, 4, 0, 4, 0, 2), want: []int{0, 1, 2, 3}, removed: true},
		{name: "two in a row", ring: ring(0, 0, 1, 0, 2, 0, 4, 0, 4, 4), want: []int{0, 3, 4}, removed: true},
		{name: "same point twice", ring: ring(0, 0, 4, 0, 4, 0, 4, 4), want: []int{0, 2, 3}, removed: true},
		// 突き出た線の先を外すと、根もとの点も一直線になる
		{name: "spike", ring: ring(0, 0, 4, 0, 4, 2, 9, 2, 4, 2, 4, 4), want: []int{0, 1, 5}, removed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, removed := earcut.WithoutLinePoints(tt.ring)
			slices.Sort(got)
			if !slices.Equal(got, tt.want) || removed != tt.removed {
				t.Errorf("filterPoints = %v, %t, want %v, %t", got, removed, tt.want, tt.removed)
			}
		})
	}
}
