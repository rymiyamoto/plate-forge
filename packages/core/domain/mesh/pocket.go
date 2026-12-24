package mesh

import (
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 水平な面
type face struct {
	outline.Polygon

	z    float32
	down bool
}

// p を z0 から z1 まで押し出し、穴は底まで抜かずに floor で止める。底と穴の床もつながった 1 つの殻になる
func Pocket(p outline.Polygon, z0, floor, z1 float64) ([]float32, error) {
	lo, mid, hi := float32(z0), float32(floor), float32(z1)
	if !ascending(lo, mid, hi) {
		return nil, errHeight
	}
	if !inRange(p) {
		return nil, errRange
	}
	out := appendWalls(nil, p.Outer, lo, hi)
	faces := []face{{Polygon: p, z: hi}, {Polygon: outline.Polygon{Outer: p.Outer}, z: lo, down: true}}
	for _, h := range p.Holes {
		out = appendWalls(out, h, mid, hi)
		// 穴は時計回りなので、床の外周にするには向きを返す
		ring := slices.Clone(h)
		slices.Reverse(ring)
		faces = append(faces, face{Polygon: outline.Polygon{Outer: ring}, z: mid})
	}
	for _, f := range faces {
		tris, err := triangulate(f.Polygon)
		if err != nil {
			return nil, err
		}
		for _, t := range tris {
			if f.down {
				t[1], t[2] = t[2], t[1]
			}
			out = appendTriangle(out, t, f.z, f.z, f.z)
		}
	}
	return out, nil
}
