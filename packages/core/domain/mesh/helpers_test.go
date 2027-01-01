package mesh_test

import (
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

type grid = outline.GridPoint

func ring(xy ...int64) []grid {
	out := make([]grid, 0, len(xy)/2)
	for p := range slices.Chunk(xy, 2) {
		out = append(out, grid{X: p[0], Y: p[1]})
	}
	return out
}
