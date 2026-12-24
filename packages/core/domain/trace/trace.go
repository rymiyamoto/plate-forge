// 画像の暗い所と、不透明な所の輪郭を取る
package trace

import (
	"errors"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 点が多すぎて、後段の時間とメモリが見込めない
var ErrTooComplex = errors.New("image is too complex to trace")

// 行ごとに上から並べた画素。どちらも長さは Width×Height
type Image struct {
	Width, Height int
	// 0 が黒、255 が白
	Luma []uint8
	// すべて不透明なら nil
	Alpha []uint8
}

// 1 画素を 1 とし、左上を原点に、下を正とする。どの輪の組も NonZero で塗る
type Shapes struct {
	// 盛り上げる所
	Dark []outline.Ring
	// 不透明な所。Dark に重なる所も含む。明るい所がなければ nil
	Opaque []outline.Ring
	// 白でも黒でもない所が多く、2 つに分けると見た目と違う形になりうる
	Toned bool
	// 透明な所のない絵で、暗い所はあるが、どれも細かすぎて Dark に残らなかった
	Specks bool
}

// 不透明度と明るさの中間（127.5）。値は整数なので、ちょうど境目の画素はない
const threshold = 128

// 輪の点の合計が maxPoints を超えるか、画像が細かすぎれば ErrTooComplex
func Trace(img Image, maxPoints int) (Shapes, error) {
	dark := img.dark()
	t := tracer{width: img.Width, height: img.Height, points: maxPoints, level: dark}
	if err := t.trace(); err != nil {
		return Shapes{}, err
	}
	out := Shapes{Dark: t.rings, Toned: img.toned(), Specks: t.rings == nil && img.speckled(dark)}
	if !img.hasLight(dark) {
		return out, nil
	}
	if img.Alpha == nil {
		w, h := float64(img.Width), float64(img.Height)
		out.Opaque = []outline.Ring{{{}, {X: w}, {X: w, Y: h}, {Y: h}}}
		return out, nil
	}
	t.level, t.rings = img.Alpha, nil
	if err := t.trace(); err != nil {
		return Shapes{}, err
	}
	out.Opaque = t.rings
	return out, nil
}

// 濃さ。透明な画素の色は見えないので、不透明度を超えないようにする。明るさに不透明度を掛けると、
// 透明な縁で Opaque との間に細い隙間が残る
func (img Image) dark() []uint8 {
	out := make([]uint8, len(img.Luma))
	for i, v := range img.Luma {
		out[i] = ^v
		if img.Alpha != nil {
			out[i] = min(out[i], img.Alpha[i])
		}
	}
	return out
}

func (img Image) visible(i int) bool { return img.Alpha == nil || img.Alpha[i] >= threshold }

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

func (img Image) toned() bool {
	// 縁のぼかしではなく面で塗ったものだけを数え、白でない画素の 1 割を超えたら多いとみなす
	const share = 10
	colored, flat := 0, 0
	for y := range img.Height {
		for x := range img.Width {
			i := y*img.Width + x
			if !img.visible(i) || img.Luma[i] >= white {
				continue
			}
			colored++
			if img.Luma[i] >= black && img.flat(x, y) {
				flat++
			}
		}
	}
	// 画素数は 2^31 に遠いが、TinyGo の int は 32 ビットなので、掛けずに割る
	return flat > colored/share
}

const (
	// これより暗ければ黒とみなす
	black = 64
	// これ以上明るければ、白い塗り（adapter/svg の white）と同じく白とみなす
	white = 240
)

// まわりの 8 画素とほとんど同じ明るさか。縁のぼかしは、8 倍に引き伸ばした絵でも、隣の画素と 32 ほど違う
func (img Image) flat(x, y int) bool {
	const step = 32
	center := int(img.Luma[y*img.Width+x])
	for v := max(y-1, 0); v <= min(y+1, img.Height-1); v++ {
		for u := max(x-1, 0); u <= min(x+1, img.Width-1); u++ {
			i := v*img.Width + u
			if d := int(img.Luma[i]) - center; !img.visible(i) || max(d, -d) >= step {
				return false
			}
		}
	}
	return true
}
