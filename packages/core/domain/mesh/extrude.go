package mesh

import (
	"errors"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

var (
	errRange       = errors.New("outline is outside the grid limit")
	errHeight      = errors.New("extrusion needs finite heights in ascending order")
	errTriangulate = errors.New("outline could not be split into triangles")
)

// region を z0 から z1 まで押し出す。並びは Box と同じ。z の単位は mm。
// 輪が 2 度通る点では、縦の辺を 4 枚以上の面が共有する
func Extrude(region outline.Region, z0, z1 float64) ([]float32, error) {
	lo, hi := float32(z0), float32(z1)
	if !ascending(lo, hi) {
		return nil, errHeight
	}
	var out []float32
	for _, p := range region {
		if !inRange(p) {
			return nil, errRange
		}
		tris, err := triangulate(p)
		if err != nil {
			return nil, err
		}
		for _, t := range tris {
			out = appendTriangle(out, t, hi, hi, hi)
			out = appendTriangle(out, triangle{t[0], t[2], t[1]}, lo, lo, lo)
		}
		out = appendWalls(out, p.Outer, lo, hi)
		for _, h := range p.Holes {
			out = appendWalls(out, h, lo, hi)
		}
	}
	return out, nil
}

// どれも有限で、前から順に高くなるか。NaN との比較は偽になる
func ascending(heights ...float32) bool {
	below := math.Inf(-1)
	for _, z := range heights {
		height := float64(z)
		if !(below < height) || math.IsInf(height, 1) {
			return false
		}
		below = height
	}
	return true
}

func inRange(p outline.Polygon) bool {
	if !ringInRange(p.Outer) {
		return false
	}
	for _, h := range p.Holes {
		if !ringInRange(h) {
			return false
		}
	}
	return true
}

func ringInRange(ring []outline.GridPoint) bool {
	for _, p := range ring {
		if min(p.X, p.Y) < -outline.MaxGrid || max(p.X, p.Y) > outline.MaxGrid {
			return false
		}
	}
	return len(ring) >= len(triangle{})
}

// 輪は内側を左に見て進むので、外から見た壁は輪の向きのまま右へ進む
func appendWalls(out []float32, ring []outline.GridPoint, lo, hi float32) []float32 {
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		out = appendTriangle(out, triangle{a, b, b}, lo, lo, hi)
		out = appendTriangle(out, triangle{a, b, a}, lo, hi, hi)
	}
	return out
}

func appendTriangle(out []float32, t triangle, z0, z1, z2 float32) []float32 {
	for i, z := range [...]float32{z0, z1, z2} {
		out = append(out, toMM(t[i].X), toMM(t[i].Y), z)
	}
	return out
}

func toMM(v int64) float32 { return float32(float64(v) / outline.GridPerMM) }
