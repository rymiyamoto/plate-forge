package mesh

// インデックスなしの x, y, z の並び。Z が上で、三角形は外から見て反時計回り（3MF・three.js と同じ）
func Box(x0, y0, z0, x1, y1, z1 float64) []float32 {
	v := [8][3]float64{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
		{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1},
	}
	quads := [6][4]int{
		{0, 3, 2, 1}, // -z
		{4, 5, 6, 7}, // +z
		{0, 1, 5, 4}, // -y
		{2, 3, 7, 6}, // +y
		{1, 2, 6, 5}, // +x
		{3, 0, 4, 7}, // -x
	}
	// 四角形 q を q[0], q[1], q[2] と q[0], q[2], q[3] の 2 枚の三角形に分ける
	split := [6]int{0, 1, 2, 0, 2, 3}
	out := make([]float32, 0, len(quads)*len(split)*len(v[0]))
	for _, q := range quads {
		for _, k := range split {
			p := v[q[k]]
			out = append(out, float32(p[0]), float32(p[1]), float32(p[2]))
		}
	}
	return out
}
