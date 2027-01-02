package generate_test

import (
	"math"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
)

func TestPlateTab(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		width, height float64
		want          box
		// 土台の外周の面積（mm²）と三角形の数
		area   float64
		facets int
	}{
		{name: "small", width: 100, height: 100, want: box{-50, -60, 0, 50, 50, 2.6}, area: 10800, facets: 28},
		{name: "medium", width: 130, height: 130, want: box{-65, -75, 0, 65, 65, 2.6}, area: 17700, facets: 28},
		{name: "default", width: 160, height: 160, want: box{-80, -90, 0, 80, 80, 2.6}, area: 26400, facets: 28},
		{name: "wide", width: 170, height: 100, want: box{-85, -60, 0, 85, 50, 2.6}, area: 17800, facets: 28},
		{name: "narrowest", width: 0.1, height: 100, want: box{-40, -60, 0, 40, 50, 2.6}, area: 810, facets: 28},
		{name: "narrower than the tab", width: 79.9, height: 50, want: box{-40, -35, 0, 40, 25, 2.6}, area: 4795, facets: 28},
		{
			name: "narrower by one grid step on each side", width: 79.998, height: 50,
			want: box{-40, -35, 0, 40, 25, 2.6}, area: 4799.9, facets: 28,
		},
		{
			name: "rounds up to the tab", width: 79.9991, height: 50,
			want: box{-40, -35, 0, 40, 25, 2.6}, area: 4800, facets: 12,
		},
		{name: "same as the tab", width: 80, height: 50, want: box{-40, -35, 0, 40, 25, 2.6}, area: 4800, facets: 12},
		{
			name: "rounds down to the tab", width: 80.0009, height: 50,
			want: box{-40, -35, 0, 40, 25, 2.6}, area: 4800, facets: 12,
		},
		{
			name: "wider by one grid step on each side", width: 80.002, height: 50,
			want: box{-40.001, -35, 0, 40.001, 25, 2.6}, area: 4800.1, facets: 28,
		},
		{
			name: "wider than the tab", width: 80.1, height: 50,
			want: box{-40.05, -35, 0, 40.05, 25, 2.6}, area: 4805, facets: 28,
		},
		{
			name: "tallest that fits the bed", width: 100, height: 170,
			want: box{-50, -95, 0, 50, 85, 2.6}, area: 17800, facets: 28,
		},
		{name: "lowest", width: 100, height: 0.1, want: box{-50, -10.05, 0, 50, 0.05, 2.6}, area: 810, facets: 28},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.Tab, p.WidthMM, p.HeightMM = true, tt.width, tt.height
			res, err := generate.Plate(p, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := partsOf(res), []named{{plate.PartBase, 1}}; !slices.Equal(got, want) {
				t.Fatalf("parts = %v, want %v", got, want)
			}
			if res.ColorChange != nil {
				t.Errorf("ColorChange = %+v, want nil", *res.ColorChange)
			}
			base := res.Parts[0].Positions
			if got := bounds(base); got != tt.want {
				t.Errorf("base bounds = %+v, want %+v", got, tt.want)
			}
			if len(base) != tt.facets*9 {
				t.Errorf("base triangles = %d, want %d", len(base)/9, tt.facets)
			}
			// 頂点は float32 に丸めてある
			checkShell(t, base, tt.area*2.6, 1e-5)
		})
	}
}

type named struct {
	name     string
	filament int
}

func partsOf(res generate.Result) []named {
	out := make([]named, len(res.Parts))
	for i, p := range res.Parts {
		out[i] = named{p.Name, p.Filament}
	}
	return out
}

func TestPlateTabParts(t *testing.T) {
	t.Parallel()
	square := &generate.Logo{Fills: []outline.Fill{rect(0, 0, 1, 1)}}
	base, logo := named{plate.PartBase, 1}, named{plate.PartLogo, 2}
	plain := params.Default()
	plain.Tab = true
	want, err := generate.Plate(plain, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		raise float64
		logo  *generate.Logo
		want  []named
		warn  []string
		empty bool
	}{
		{name: "no logo", raise: 1.6, want: []named{base}},
		{name: "logo", raise: 1.6, logo: square, want: []named{base, logo}},
		{name: "empty logo", raise: 1.6, logo: &generate.Logo{}, want: []named{base}, empty: true},
		{name: "no raise", raise: 0, want: []named{base}},
		{name: "no raise with a logo", raise: 0, logo: square, want: []named{base}},
		{name: "lowest raise", raise: 0.1, want: []named{base}},
		{
			name: "lowest raise with a logo", raise: 0.1, logo: square, want: []named{base, logo},
			warn: []string{params.WarnRaiseBelowLayer},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.Tab, p.RaiseMM = true, tt.raise
			res, err := generate.Plate(p, tt.logo, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := partsOf(res); !slices.Equal(got, tt.want) {
				t.Errorf("parts = %v, want %v", got, tt.want)
			}
			if !slices.Equal(res.Parts[0].Positions, want.Parts[0].Positions) {
				t.Error("base differs from the one with the default raise and no logo")
			}
			if !slices.Equal(res.Warnings, tt.warn) {
				t.Errorf("warnings = %v, want %v", res.Warnings, tt.warn)
			}
			if res.LogoEmpty != tt.empty {
				t.Errorf("LogoEmpty = %t, want %t", res.LogoEmpty, tt.empty)
			}
			hasLogo := slices.Contains(tt.want, logo)
			if (res.ColorChange != nil) != hasLogo {
				t.Errorf("ColorChange = %+v, want one only with a logo part", res.ColorChange)
			}
		})
	}
}

// タブを付けても、ロゴの形は変わらない
func TestPlateTabKeepsLogo(t *testing.T) {
	t.Parallel()
	logo := generate.Logo{Fills: []outline.Fill{rect(0, 0, 3, 1)}}
	p := params.Default()
	plain, err := generate.Plate(p, &logo, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.Tab = true
	tabbed, err := generate.Plate(p, &logo, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tabbed.Parts[1].Positions, plain.Parts[1].Positions) {
		t.Error("logo differs with a tab")
	}
}

type point [3]float64

func (a point) sub(b point) point { return point{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a point) dot(b point) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a point) unit() point {
	l := math.Sqrt(a.dot(a))
	return point{a[0] / l, a[1] / l, a[2] / l}
}

type facet [3]point

func facetsOf(positions []float32) []facet {
	var out []facet
	for c := range slices.Chunk(positions, 9) {
		var f facet
		for i, v := range c {
			f[i/3][i%3] = float64(v)
		}
		out = append(out, f)
	}
	return out
}

// 外を向く長さ 1 の法線
func (f facet) normal() point {
	u, w := f[1].sub(f[0]), f[2].sub(f[0])
	return point{u[1]*w[2] - u[2]*w[1], u[2]*w[0] - u[0]*w[2], u[0]*w[1] - u[1]*w[0]}.unit()
}

// スロットの角か。外側の面は、x が同じ所では口の中心からもっと離れている
func inSlot(v point) bool { return math.Abs(v[0]) == 40.5 && math.Abs(v[1]) < 4 }

func standOf(t *testing.T, height float64) []float32 {
	t.Helper()
	p := params.Default()
	p.HeightMM = height
	positions, err := generate.Stand(p)
	if err != nil {
		t.Fatal(err)
	}
	return positions
}

func near(got, want box, tol float64) bool {
	for _, d := range []float32{
		got.minX - want.minX, got.minY - want.minY, got.minZ - want.minZ,
		got.maxX - want.maxX, got.maxY - want.maxY, got.maxZ - want.maxZ,
	} {
		if math.Abs(float64(d)) > tol {
			return false
		}
	}
	return true
}

func TestStand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		height float64
		back   float32
	}{
		{name: "lowest", height: 0.1, back: 28},
		{name: "small", height: 100, back: 28},
		{name: "tallest with the shortest stand", height: 112, back: 28},
		{name: "longer by less than one grid step", height: 112.002, back: 28.0005},
		{name: "lowest that lengthens the stand", height: 112.1, back: 28.025},
		{name: "medium", height: 130, back: 32.5},
		{name: "default", height: 160, back: 40},
		{name: "just below the bed limit", height: 169, back: 42.25},
		{name: "tallest that fits the bed", height: 170, back: 42.5},
		{name: "just above the bed limit", height: 171, back: 42.5},
		{name: "tallest", height: 1000, back: 42.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			positions := standOf(t, tt.height)
			if want := (box{-47.5, -12, 0, 47.5, tt.back, 12.5}); !near(bounds(positions), want, 0.0011) {
				t.Errorf("bounds = %+v, want %+v", bounds(positions), want)
			}
			checkShell(t, positions, standVolume(float64(tt.back)), 1e-3)

			for _, want := range []box{
				{-47.5, -12, 0, 47.5, tt.back, 0},
				{-47.5, -12, 1.6, 47.5, tt.back, 1.6},
				{-46.625, -10.1, 4.325, 46.625, 20.176, 4.325},
				{-45.75, -8.2, 7.05, 45.75, 13.343, 7.05},
				{-44, -4.4, 12.5, 44, 4.4, 12.5},
			} {
				var level []float32
				for v := range slices.Chunk(positions, 3) {
					if math.Abs(float64(v[2]-want.minZ)) < 1e-3 {
						level = append(level, v...)
					}
				}
				if got := bounds(level); !near(got, want, 0.0021) {
					t.Errorf("section = %+v, want %+v", got, want)
				}
			}
		})
	}
}

// 角を丸めた長方形の面積を高さで積分し、28 mm より奥の平らな足を足して、スロットを引く
func standVolume(back float64) float64 {
	area := func(s float64) float64 {
		curve := math.Pow(1-s, 1.4)
		depth := 12 - 7.6*s + 4.4 + 23.6*curve
		radius := 4.4 + 3.8*(1-s) + 4.8*curve
		return (95-7*s)*depth - (4-math.Pi)*radius*radius
	}
	const steps = 2000
	volume := 1.6 * (area(0) + 95*(back-28))
	for i := range steps {
		volume += area((float64(i)+0.5)/steps) * 10.9 / steps
	}
	return volume - 81*3.4/math.Cos(12*math.Pi/180)*10.2
}

// 縦が 112 mm を超えた分は、縁と同じ高さの平らな足になる
func TestStandFoot(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 斜面の端から奥へ伸びる長さ
		height, length float64
	}{
		{name: "lowest", height: 0.1, length: 0},
		{name: "tallest without a foot", height: 112, length: 0},
		{name: "longer by one grid step", height: 112.004, length: 0.001},
		{name: "just above the tallest without a foot", height: 112.1, length: 0.025},
		{name: "medium", height: 130, length: 4.5},
		{name: "default", height: 160, length: 12},
		{name: "tallest that fits the bed", height: 170, length: 14.5},
		{name: "over the bed limit", height: 200, length: 14.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			area := 0.0
			for _, f := range facetsOf(standOf(t, tt.height)) {
				if f[0][2] != f[1][2] || f[0][2] != f[2][2] || f.normal()[2] < 0 {
					continue
				}
				if math.Abs(f[0][2]-params.StandRimMM) < 1e-6 {
					u, w := f[1].sub(f[0]), f[2].sub(f[0])
					area += (u[0]*w[1] - u[1]*w[0]) / 2
				}
			}
			// 足の奥の縁は斜面の端の縁をそのまま奥へずらした形なので、面積は幅と長さの積になる
			if want := params.StandWidthMM * tt.length; math.Abs(area-want) > 1e-3*want {
				t.Errorf("foot area = %g, want %g", area, want)
			}
		})
	}
}

func TestStandInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		height float64
	}{
		{name: "not a number", height: math.NaN()},
		{name: "infinite", height: math.Inf(1)},
		{name: "negative", height: -1},
		{name: "zero", height: 0},
		{name: "just below the lowest", height: 0.09},
		{name: "just above the tallest", height: 1000.1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := params.Default()
			p.HeightMM = tt.height
			if positions, err := generate.Stand(p); err == nil || positions != nil {
				t.Errorf("Stand() = %d values, %v, want nil and an error", len(positions), err)
			}
		})
	}
}

func TestStandSlot(t *testing.T) {
	t.Parallel()
	var floor, mouth []float32
	for v := range slices.Chunk(standOf(t, 100), 3) {
		switch {
		case !inSlot(point{float64(v[0]), float64(v[1]), float64(v[2])}):
		case v[2] == 12.5:
			mouth = append(mouth, v...)
		default:
			floor = append(floor, v...)
		}
	}
	if got, want := bounds(mouth), (box{-40.5, -1.738, 12.5, 40.5, 1.738, 12.5}); !near(got, want, 0.0011) {
		t.Errorf("mouth = %+v, want %+v", got, want)
	}
	if got, want := bounds(floor), (box{-40.5, -3.906, 2.3, 40.5, -0.43, 2.3}); !near(got, want, 0.0011) {
		t.Errorf("floor = %+v, want %+v", got, want)
	}
	tilt := math.Atan(float64(bounds(mouth).maxY-bounds(floor).maxY) / 10.2)
	if got := tilt * 180 / math.Pi; math.Abs(got-12) > 0.02 {
		t.Errorf("tilt = %g degrees, want 12", got)
	}
	if got := float64(bounds(mouth).maxY-bounds(mouth).minY) * math.Cos(tilt); math.Abs(got-3.4) > 0.002 {
		t.Errorf("width across the walls = %g, want 3.4", got)
	}
}

// サポートなしで刷れて、四隅も上へ細くなり、スロットのまわりに薄い所がなく、段が細かい
func TestStandPrintable(t *testing.T) {
	t.Parallel()
	const (
		// 垂直からの張り出し（度）。外側は張り出さず、計算の誤差だけ許す
		maxOuterOverhang = 0.001
		// スロットの傾きと、格子への丸めの分
		maxSlotOverhang = 12.01
		minWall         = 2.0
		maxStep         = 0.31
		maxFacets       = 6000
		// 0.2 mm の層で 1 層に下がる幅。これ以上だと、見える所の壁が 1 本になって隙間が出る
		maxSetback = 0.66
	)
	tests := []struct {
		name   string
		height float64
	}{
		{name: "lowest", height: 0.1},
		{name: "small", height: 100},
		{name: "tallest with the shortest stand", height: 112},
		{name: "longer stand", height: 113},
		{name: "medium", height: 130},
		{name: "default", height: 160},
		{name: "tallest that fits the bed", height: 170},
		{name: "over the bed limit", height: 200},
		{name: "tallest", height: 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			facets := facetsOf(standOf(t, tt.height))
			if len(facets) > maxFacets {
				t.Errorf("%d triangles, want at most %d", len(facets), maxFacets)
			}
			m := measureStand(facets)
			t.Logf("%d triangles, %+v", len(facets), m)
			if m.outerOverhang > maxOuterOverhang {
				t.Errorf("outer overhang = %g degrees, want at most %g", m.outerOverhang, maxOuterOverhang)
			}
			if m.slotOverhang > maxSlotOverhang {
				t.Errorf("slot overhang = %g degrees, want at most %g", m.slotOverhang, maxSlotOverhang)
			}
			if m.flipped > 0 {
				t.Errorf("%d outer triangles face inward, want none", m.flipped)
			}
			if m.step > maxStep {
				t.Errorf("step = %g mm, want at most %g", m.step, maxStep)
			}
			if m.setback >= maxSetback {
				t.Errorf("setback = %g mm per layer, want less than %g", m.setback, maxSetback)
			}
			if m.wall < minWall {
				t.Errorf("wall = %g mm, want at least %g", m.wall, minWall)
			}
		})
	}
}

type standMeasure struct {
	// 垂直からの張り出しの最大（度）、斜面の 1 段の高さの最大、スロットから外側までの最小
	outerOverhang, slotOverhang, step, wall float64
	// 0.2 mm の層で、斜面が 1 層ごとに内へ下がる幅の最大。平らな面は含めない
	setback float64
	// 左右が内を向く外側の面の数。角の半径が奥行きの半分を超えると、左右の端で面が裏返る
	flipped int
}

func measureStand(facets []facet) standMeasure {
	m := standMeasure{outerOverhang: math.Inf(-1), slotOverhang: math.Inf(-1), wall: math.Inf(1)}
	for _, f := range facets {
		low, high := min(f[0][2], f[1][2], f[2][2]), max(f[0][2], f[1][2], f[2][2])
		if low == high {
			continue
		}
		overhang := -math.Asin(f.normal()[2]) * 180 / math.Pi
		if inSlot(f[0]) && inSlot(f[1]) && inSlot(f[2]) {
			m.slotOverhang = max(m.slotOverhang, overhang)
			continue
		}
		m.outerOverhang = max(m.outerOverhang, overhang)
		if f.normal()[0]*(f[0][0]+f[1][0]+f[2][0]) < -1e-6 {
			m.flipped++
		}
		// 縁は 1 段で立てる
		if low > 0 {
			m.step = max(m.step, high-low)
			n := f.normal()
			m.setback = max(m.setback, 0.2*n[2]/math.Hypot(n[0], n[1]))
		}
		m.wall = min(m.wall, slotDistance(f))
	}
	return m
}

// スロットの縦の辺と、口と床の長い辺の中ほどから、面 f までの距離
func slotDistance(f facet) float64 {
	const steps = 50
	distance := math.Inf(1)
	for i := range steps + 1 {
		depth := 10.2 * float64(i) / steps
		center := -depth * math.Tan(12*math.Pi/180)
		for _, x := range []float64{-40.5, 0, 40.5} {
			for _, y := range []float64{center - 1.738, center + 1.738} {
				distance = min(distance, f.distance(point{x, y, 12.5 - depth}))
			}
		}
	}
	return distance
}

func (f facet) distance(p point) float64 {
	n := f.normal()
	height := p.sub(f[0]).dot(n)
	foot := point{p[0] - height*n[0], p[1] - height*n[1], p[2] - height*n[2]}
	inside, edge := true, math.Inf(1)
	for i, a := range f {
		b := f[(i+1)%3]
		side := b.sub(a)
		along := min(max(p.sub(a).dot(side)/side.dot(side), 0), 1)
		gap := p.sub(point{a[0] + along*side[0], a[1] + along*side[1], a[2] + along*side[2]})
		edge = min(edge, math.Sqrt(gap.dot(gap)))
		inside = inside && (facet{a, b, foot}).normal().dot(n) >= 0
	}
	if inside {
		return math.Abs(height)
	}
	return edge
}

// 遊びの分だけ奥へ傾いたプレートが、さらに 10 度傾けても倒れない。台座の重さと、手前に付く盛り上げは見込まない
func TestStandStability(t *testing.T) {
	t.Parallel()
	const (
		deg       = math.Pi / 180
		thickness = 2.6
		mouth     = 1.738
	)
	// 裏面はスロットの奥の縁に、タブの先の手前の角はスロットの手前の壁に当たる
	play := 0.0
	for thickness*math.Cos(play)+params.TabLengthMM*math.Sin(play) < params.SlotWidthMM {
		play += 0.001 * deg
	}
	lean := params.SlotTiltDeg*deg + play
	if got := lean / deg; math.Abs(got-16.64) > 0.01 {
		t.Errorf("largest lean = %g degrees, want 16.64", got)
	}
	tests := []struct {
		name          string
		width, height float64
	}{
		{name: "small", width: 100, height: 100},
		{name: "medium", width: 130, height: 130},
		{name: "default", width: 160, height: 160},
		{name: "tallest with the shortest stand", width: 100, height: 112},
		{name: "longer stand", width: 100, height: 113},
		{name: "tallest that fits the bed", width: 100, height: 170},
		// 幅が広いほど、低い所にあるタブの重さが効かない
		{name: "widest at the small height", width: 180, height: 100},
		{name: "widest with the shortest stand", width: 180, height: 112},
		{name: "widest with a longer stand", width: 180, height: 113},
		{name: "widest and tallest that fits the bed", width: 180, height: 170},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			back := float64(bounds(standOf(t, tt.height)).maxY)
			tab := params.TabWidthMM * params.TabLengthMM
			// 下辺から、板に沿って測った重心
			along := (tt.width*tt.height*tt.height/2 - tab*params.TabLengthMM/2) / (tt.width*tt.height + tab)
			y := mouth + along*math.Sin(lean) - thickness/2*math.Cos(lean)
			z := params.StandHeightMM + along*math.Cos(lean) + thickness/2*math.Sin(lean)
			margin := math.Atan((back-y)/z) / deg
			t.Logf("tips over after %.2f degrees", margin)
			if margin < 10 {
				t.Errorf("tips over after %g degrees, want at least 10", margin)
			}
		})
	}
}

// どの辺も逆向きの辺と 1 対 1 で、つぶれた三角形がなく、外向きなら正になる符号付きの体積が合う
func checkShell(t *testing.T, positions []float32, volume, tolerance float64) {
	t.Helper()
	type vertex [3]float32
	edges := map[[2]vertex]int{}
	var got float64
	for c := range slices.Chunk(positions, 9) {
		tri := [3]vertex{vertex(c[:3]), vertex(c[3:6]), vertex(c[6:])}
		for i, v := range tri {
			edges[[2]vertex{v, tri[(i+1)%3]}]++
		}
		var u, w [3]float64
		for k := range 3 {
			u[k] = float64(tri[1][k]) - float64(tri[0][k])
			w[k] = float64(tri[2][k]) - float64(tri[0][k])
		}
		normal := [3]float64{u[1]*w[2] - u[2]*w[1], u[2]*w[0] - u[0]*w[2], u[0]*w[1] - u[1]*w[0]}
		if normal == [3]float64{} {
			t.Errorf("triangle %v is degenerate", tri)
		}
		for k := range 3 {
			got += float64(tri[0][k]) * normal[k] / 6
		}
	}
	for e, n := range edges {
		if rev := edges[[2]vertex{e[1], e[0]}]; n != 1 || rev != 1 {
			t.Errorf("edge %v appears %d times, reverse %d times", e, n, rev)
		}
	}
	if math.Abs(got-volume) > tolerance*volume {
		t.Errorf("volume = %g, want %g", got, volume)
	}
}
