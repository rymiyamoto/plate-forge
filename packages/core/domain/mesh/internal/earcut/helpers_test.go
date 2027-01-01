package earcut_test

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

// 90 度ずつの 4 通りと、それぞれを裏返した 4 通り。裏返したものは、輪の向きを保つよう逆順にする
func turned(ring []grid, way int) []grid {
	const turns = 4
	out := slices.Clone(ring)
	for i, p := range out {
		for range way % turns {
			p = grid{X: -p.Y, Y: p.X}
		}
		if way >= turns {
			p.X = -p.X
		}
		out[i] = p
	}
	if way >= turns {
		slices.Reverse(out)
	}
	return out
}
