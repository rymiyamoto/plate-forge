package plate

// Part はプレートの 1 色分の立体
type Part struct {
	Name string
	// Filament は 1 始まり。Bambu Studio の 3MF でパーツに割り当てる extruder 番号に合わせている
	Filament int
	// Positions はインデックスなしの三角形の並び（頂点ごとに x, y, z、単位は mm）。
	// Z が上・底面が z=0・単位 mm・三角形は外から見て反時計回り、は 3MF と同じ。
	// xy の中心を原点にしているので、3MF に書くときは build の transform で正の象限へ動かす。
	// three.js の既定は Y が上なので、表示する側で合わせる（web はカメラの上を Z にしている。座標の y と z を入れ替えるだけだと鏡映になり、表裏が逆になる）。
	// 反時計回りが表面なのは three.js も同じ
	Positions []float32
}

const PartBase = "base"

// Result は Generate の出力。Warnings は警告がなければ空（nil ではない）
type Result struct {
	Parts    []Part
	Warnings []string
}

// Generate はプレートのメッシュを作る。
//
// TODO: 土台の上にロゴ（SVG）と文字を押し出す。
// 今は UI からプレビューまでの流れを通すため、土台だけを作る
func Generate(p Params, svg []byte) (Result, error) {
	warnings, err := p.Validate()
	if err != nil {
		return Result{}, err
	}
	if len(svg) > 0 {
		warnings = append(warnings, WarnSVGNotSupported)
	}
	base := Part{
		Name:      PartBase,
		Filament:  1,
		Positions: box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM),
	}
	return Result{Parts: []Part{base}, Warnings: warnings}, nil
}

// box は軸に沿った直方体の 12 枚の三角形を返す
func box(x0, y0, z0, x1, y1, z1 float64) []float32 {
	v := [8][3]float64{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
		{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1},
	}
	quads := [6][4]int{
		{0, 3, 2, 1}, // 底面 (-z)
		{4, 5, 6, 7}, // 上面 (+z)
		{0, 1, 5, 4}, // 手前 (-y)
		{2, 3, 7, 6}, // 奥 (+y)
		{1, 2, 6, 5}, // 右 (+x)
		{3, 0, 4, 7}, // 左 (-x)
	}
	out := make([]float32, 0, 6*2*3*3)
	for _, q := range quads {
		for _, i := range [6]int{q[0], q[1], q[2], q[0], q[2], q[3]} {
			out = append(out, float32(v[i][0]), float32(v[i][1]), float32(v[i][2]))
		}
	}
	return out
}
