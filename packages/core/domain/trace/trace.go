// 画像の濃い所か、背景と違う色の所と、不透明な所の輪郭を取る
package trace

import (
	"errors"
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 点が多すぎて、後段の時間とメモリが見込めない
var ErrTooComplex = errors.New("image is too complex to trace")

// 行ごとに上から並べた画素。どれも長さは Width×Height
type Image struct {
	Width, Height int
	// RGB の最小の成分。白だけが 255 に近く、黄色や水色のような明るい色も濃い側に入る
	Light []uint8
	// 灰色だけなら nil
	Colors []Color
	// すべて不透明なら nil
	Alpha []uint8
}

// 1 画素を 1 とし、左上を原点に、下を正とする。どの輪の組も NonZero で塗る
type Shapes struct {
	// 盛り上げる所
	Dark []outline.Ring
	// 不透明な所。Dark に重なる所も含む。明るい所がないか、背景と違う色で分けたときは nil
	Opaque []outline.Ring
	// 白のほかに 2 色以上か濃淡があり、2 つに分けると見た目と違う形になりうる
	Toned bool
	// 透明な所のない絵で、暗い所はあるが、どれも細かすぎて Dark に残らなかった。
	// 背景と違う色で分けたときは、違う所がないか、粒しかない
	Specks bool
}

// 不透明度と濃さの中間（127.5）。値は整数なので、ちょうど境目の画素はない
const threshold = 128

// 濃い所を盛り上げる。輪の点の合計が maxPoints を超えるか、画像が細かすぎれば ErrTooComplex
func Trace(img Image, maxPoints int) (Shapes, error) {
	deepest := img.deepest()
	dark := img.dark(peak(deepest))
	t := tracer{
		width: img.Width, height: img.Height, points: maxPoints,
		level: dark, pixelArt: img.pixelArt(func(i int) bool { return dark[i] >= threshold }, nil),
	}
	if err := t.trace(); err != nil {
		return Shapes{}, err
	}
	out := Shapes{Dark: t.rings, Toned: img.toned(deepest)}
	switch {
	case !img.hasLight(dark):
	case img.Alpha == nil:
		w, h := float64(img.Width), float64(img.Height)
		out.Opaque = []outline.Ring{{{}, {X: w}, {X: w, Y: h}, {Y: h}}}
	default:
		t.level, t.rings = img.Alpha, nil
		if err := t.trace(); err != nil {
			return Shapes{}, err
		}
		out.Opaque = t.rings
	}
	if t.pixelArt {
		out.Opaque = withoutDots(out.Opaque)
		// 透明な地の絵では、不透明な所に形があれば、目のような 1 画素の点も絵の一部
		if out.Opaque == nil || !img.hasHidden() {
			out.Dark = withoutDots(out.Dark)
		}
	}
	out.Specks = out.Dark == nil && img.speckled(dark)
	return out, nil
}

// いちばん濃い所の濃さ（255 から Light を引いた値）。白でない画素がなければ 0
func (img Image) deepest() int {
	var counts [math.MaxUint8 + 1]int
	total := 0
	for i, v := range img.Light {
		if v < white && img.visible(i) {
			counts[^v]++
			total++
		}
	}
	return strongest(&counts, total)
}

// 値ごとの画素の数 counts から、汚れを除いていちばん大きい値。total は counts の合計で、0 なら 0
func strongest(counts *[math.MaxUint8 + 1]int, total int) int {
	left := dirt(total)
	for depth := math.MaxUint8; depth > 0; depth-- {
		if left -= counts[depth]; left < 0 {
			return depth
		}
	}
	return 0
}

// 白でない画素が total 個ある絵で、汚れとみなす濃い画素の数の上限。1 つの汚れに合わせると、淡い絵が丸ごと消える
func dirt(total int) int {
	const (
		speck = 9 // 3×3 画素
		// 大きな絵では汚れも大きい。小さな絵では、数画素でも絵の一部
		large, small = 5000, 50
	)
	return min(max(speck, total/large), total/small)
}

// 引き伸ばして最大（255）にする濃さ。その半分からを盛り上げる。淡い絵では、いちばん濃い所にする
func peak(deepest int) int {
	const (
		// 中間の濃さの絵が、JPEG の雑音で中間を少し超えた画素だけを残して消えないよう、中間より濃くする
		strong = threshold + threshold/4
		// 白とみなす画素は、どんなに淡い絵でも盛り上げない。JPEG の雑音で白い背景がざらつくため
		faintest = 2*(math.MaxUint8-white) + 1
	)
	if deepest >= strong {
		return math.MaxUint8
	}
	return max(deepest, faintest)
}

// 引き伸ばした濃さ。透明な画素の色は見えないので、不透明度を超えないようにする。
// 濃さに不透明度を掛けると、透明な縁で Opaque との間に細い隙間が残る
func (img Image) dark(peak int) []uint8 {
	const half = 2
	out := make([]uint8, len(img.Light))
	for i, v := range img.Light {
		out[i] = uint8(min((int(^v)*math.MaxUint8+peak/half)/peak, math.MaxUint8) & math.MaxUint8)
		if img.Alpha != nil {
			out[i] = min(out[i], img.Alpha[i])
		}
	}
	return out
}

func (img Image) visible(i int) bool { return img.Alpha == nil || img.Alpha[i] >= threshold }

func (img Image) hasHidden() bool {
	return slices.ContainsFunc(img.Alpha, func(v uint8) bool { return v < threshold })
}

// 不透明で明るい所があるか
func (img Image) hasLight(dark []uint8) bool {
	for i, v := range dark {
		if v < threshold && img.visible(i) {
			return true
		}
	}
	return false
}

// 透明な所がなく、暗い画素があるか
func (img Image) speckled(dark []uint8) bool {
	found := false
	for i, v := range dark {
		if !img.visible(i) {
			return false
		}
		found = found || v >= threshold
	}
	return found
}
