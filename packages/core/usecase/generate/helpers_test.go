package generate_test

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

func rect(x0, y0, x1, y1 float64) outline.Fill {
	return outline.Fill{Rings: []outline.Ring{{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}}}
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
