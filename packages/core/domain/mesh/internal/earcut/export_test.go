package earcut

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

// 三角形と、調べた点の数
func TriangulateCounting(points []outline.GridPoint, holes []int) ([][3]int, int) {
	c := clipAll(points, holes)
	return c.triangles, c.checked
}
