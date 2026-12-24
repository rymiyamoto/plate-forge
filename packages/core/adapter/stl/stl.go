// バイナリ STL の書き出し
package stl

import (
	"encoding/binary"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
)

const (
	headerSize = 80
	countSize  = 4
	// 法線と 3 頂点の float32 が 12 個と、使わない 2 バイト
	facetSize = 50

	axes     = 3
	perFacet = 3 * axes
)

// STL は部品も色も分けられないので、すべての部品を 1 つに並べる。単位は mm とみなされる
func Write(parts []plate.Part) []byte {
	facets := 0
	for _, p := range parts {
		facets += len(p.Positions) / perFacet
	}
	// 先頭が "solid" だと、テキストの STL と取り違えるソフトがある
	out := make([]byte, headerSize, headerSize+countSize+facets*facetSize)
	copy(out, "plate-forge")
	out = binary.LittleEndian.AppendUint32(out, uint32(facets))
	for _, p := range parts {
		for i := 0; i < len(p.Positions); i += perFacet {
			facet := p.Positions[i : i+perFacet]
			n := normal(facet)
			out = appendFloats(out, n[:])
			out = appendFloats(out, facet)
			out = append(out, 0, 0)
		}
	}
	return out
}

func appendFloats(out []byte, values []float32) []byte {
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
	}
	return out
}

// 外から見て反時計回りの三角形の、外向きの単位ベクトル。つぶれた三角形なら 0
func normal(facet []float32) [axes]float32 {
	var u, v [axes]float64
	for k := range axes {
		u[k] = float64(facet[axes+k]) - float64(facet[k])
		v[k] = float64(facet[axes+axes+k]) - float64(facet[k])
	}
	x, y, z := u[1]*v[2]-u[2]*v[1], u[2]*v[0]-u[0]*v[2], u[0]*v[1]-u[1]*v[0]
	length := math.Sqrt(x*x + y*y + z*z)
	if length == 0 {
		return [axes]float32{}
	}
	return [axes]float32{float32(x / length), float32(y / length), float32(z / length)}
}
