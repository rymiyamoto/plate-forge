package mesh

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

func IsCovered(tris [][3]outline.GridPoint, p outline.Polygon) bool {
	converted := make([]triangle, len(tris))
	for i, t := range tris {
		converted[i] = t
	}
	return covers(converted, p)
}

// points は X、Y の順に並んでいること
func SplitTriangle(t [3]outline.GridPoint, points []outline.GridPoint) [][3]outline.GridPoint {
	tris := appendSplit(nil, t, points)
	out := make([][3]outline.GridPoint, len(tris))
	for i, s := range tris {
		out[i] = s
	}
	return out
}
