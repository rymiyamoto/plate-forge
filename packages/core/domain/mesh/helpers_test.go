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

type vec [3]float64

func (a vec) sub(b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a vec) dot(b vec) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// 辺の一致を丸めずに比べるため、float32 のまま持つ
type vtx [3]float32

func (v vtx) vec() vec { return vec{float64(v[0]), float64(v[1]), float64(v[2])} }
