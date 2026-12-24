package threemf

import "slices"

type vertex [3]float32

// 同じ位置の頂点を 1 つにまとめ、頂点と、三角形の角ごとの頂点の番号を返す。頂点を共有しないと、スライサーが
// 三角形どうしをつながっていないとみなしうる。map で数えると、点が数万のとき TinyGo では GC に何秒もかかる
func index(positions []float32) ([]vertex, []int) {
	const axes = len(vertex{})
	at := func(corner int) []float32 { return positions[corner*axes:][:axes] }
	order := make([]int, len(positions)/axes)
	for i := range order {
		order[i] = i
	}
	// 頂点でなく番号を並べ替える。ほかの型の SortFunc を足すと WASM が約 6 KB 増える（TinyGo 0.42.0）
	slices.SortFunc(order, func(i, j int) int { return slices.Compare(at(i), at(j)) })
	var vertices []vertex
	numbers := make([]int, len(order))
	for _, corner := range order {
		v := vertex(at(corner))
		if len(vertices) == 0 || v != vertices[len(vertices)-1] {
			vertices = append(vertices, v)
		}
		numbers[corner] = len(vertices) - 1
	}
	return vertices, numbers
}
