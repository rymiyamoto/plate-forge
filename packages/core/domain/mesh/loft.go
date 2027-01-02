package mesh

import (
	"errors"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

var (
	errLevels = errors.New("loft needs two or more levels of rings with the same number of points")
	errShelf  = errors.New("loft needs the upper ring inside the lower one at the same height")
)

// ある高さでの断面の輪。同じ点が続いてもよい（幅が 0 になる辺も、ほかの段と点の数をそろえるために残す）
type Level struct {
	Ring []outline.GridPoint
	Z    float64
}

// 断面を下から順につないだ 1 つの殻。pocket は outer の上の面に開いた穴で、底まで抜かずに pocket[0] を床にする。
// outer は、いちばん下を除いて同じ高さの段を続けてもよく、上の輪を下の輪の内側に置くと、間が上を向いた棚になる。
// 同じ輪なら何も足さない。outer の輪は反時計回り、pocket の輪は時計回り。穴の壁が外側と交わらないことは、呼ぶ側が確かめる
func Loft(outer, pocket []Level) ([]float32, error) {
	for _, levels := range [][]Level{outer, pocket} {
		if err := checkLevels(levels); err != nil {
			return nil, err
		}
	}
	if !stacked(heightsOf(outer), heightsOf(pocket)) {
		return nil, errHeight
	}
	var out []float32
	for _, levels := range [][]Level{outer, pocket} {
		var err error
		if out, err = appendLoft(out, levels); err != nil {
			return nil, err
		}
	}
	bottom, top := outer[0], outer[len(outer)-1]
	floor, mouth := pocket[0], pocket[len(pocket)-1]
	// 床の輪は時計回りなので、外周にするには向きを逆にする
	floorRing := distinct(floor.Ring)
	slices.Reverse(floorRing)
	for _, face := range []struct {
		outline.Polygon

		z    float64
		down bool
	}{
		{Polygon: outline.Polygon{Outer: distinct(bottom.Ring)}, z: bottom.Z, down: true},
		{Polygon: outline.Polygon{Outer: floorRing}, z: floor.Z},
		{
			Polygon: outline.Polygon{Outer: distinct(top.Ring), Holes: [][]outline.GridPoint{distinct(mouth.Ring)}},
			z:       top.Z,
		},
	} {
		tris, err := triangulate(face.Polygon)
		if err != nil {
			return nil, err
		}
		z := float32(face.z)
		for _, t := range tris {
			if face.down {
				t[1], t[2] = t[2], t[1]
			}
			out = appendTriangle(out, t, z, z, z)
		}
	}
	return out, nil
}

func checkLevels(levels []Level) error {
	if len(levels) <= 1 {
		return errLevels
	}
	for _, l := range levels {
		if len(l.Ring) != len(levels[0].Ring) {
			return errLevels
		}
		if !ringInRange(distinct(l.Ring)) {
			return errRange
		}
	}
	return nil
}

// 外側が下がらず、穴が底より上から外側の上の面まで続くか
func stacked(outer, pocket []float32) bool {
	// 底と同じ高さの棚は、底の面と重なって厚さが 0 になる
	if outer[0] == outer[1] || !ascending(slices.Compact(slices.Clone(outer))...) {
		return false
	}
	return outer[0] < pocket[0] && ascending(pocket...) && pocket[len(pocket)-1] == outer[len(outer)-1]
}

func heightsOf(levels []Level) []float32 {
	heights := make([]float32, len(levels))
	for i, l := range levels {
		heights[i] = float32(l.Z)
	}
	return heights
}

// 同じ番目の点どうしを結ぶ
func appendLoft(out []float32, levels []Level) ([]float32, error) {
	for i, upper := range levels[1:] {
		lower := levels[i]
		lo, hi := float32(lower.Z), float32(upper.Z)
		if lo < hi {
			out = appendSides(out, lower.Ring, upper.Ring, lo, hi)
			continue
		}
		var err error
		if out, err = appendShelf(out, lower.Ring, upper.Ring, lo); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// 点が重なって幅が 0 になる側の三角形は、つぶれるので置かない
func appendSides(out []float32, lower, upper []outline.GridPoint, lo, hi float32) []float32 {
	for j, a := range lower {
		next := (j + 1) % len(lower)
		b, c, d := lower[next], upper[next], upper[j]
		if a != b {
			out = appendTriangle(out, triangle{a, b, c}, lo, lo, hi)
		}
		if c != d {
			out = appendTriangle(out, triangle{a, c, d}, lo, hi, hi)
		}
	}
	return out
}

// 点が重なる三角形は置かない。裏返る所と、点が重ならずに一直線に並ぶ所（T 字接合になる）は誤りにする
func appendShelf(out []float32, lower, upper []outline.GridPoint, z float32) ([]float32, error) {
	for j, a := range lower {
		next := (j + 1) % len(lower)
		b, c, d := lower[next], upper[next], upper[j]
		for _, t := range []triangle{{a, b, c}, {a, c, d}} {
			if t[0] == t[1] || t[1] == t[2] || t[2] == t[0] {
				continue
			}
			if t.doubleArea() <= 0 {
				return nil, errShelf
			}
			out = appendTriangle(out, t, z, z, z)
		}
	}
	return out, nil
}

// 続けて並ぶ同じ点を 1 つにまとめたコピー。終わりと始めも続いているとみなす
func distinct(ring []outline.GridPoint) []outline.GridPoint {
	var out []outline.GridPoint
	for i, p := range ring {
		if p != ring[(i+1)%len(ring)] {
			out = append(out, p)
		}
	}
	return out
}
