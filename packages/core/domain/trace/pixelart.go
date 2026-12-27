package trace

import (
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

// 画素の分け方。hidden は見えない画素、flat は見えるが盛り上げない画素
type part uint8

const (
	hidden part = iota
	flat
	raised
)

// 画素の、引き伸ばす前の値
type look struct{ light, diff, alpha uint8 }

// 小さいドット絵か。isRaised は見える画素を盛り上げるか、diff は背景との差で、差で分けないなら nil。
// 盛り上げる所と不透明な所の片方だけを画素どおりにすると、共有する縁がずれるので、絵ごとに決める
func (img Image) pixelArt(isRaised func(i int) bool, diff []uint8) bool {
	const (
		// 1 マスの画素の数。4 画素あれば、sharpen が角を戻せる
		coarsest = 3
		// 長い辺のマスの数。これより小さい絵の 1 画素は汚れとみなし、大きい 2 値の絵は斜めの縁を滑らかにする
		fewest, most = 8, 48
	)
	long := max(img.Width, img.Height)
	if long > most*coarsest {
		return false
	}
	parts := img.partsOf(isRaised)
	if !img.plain(parts, diff) {
		return false
	}
	cell := img.cellOf(parts)
	return cell <= coarsest && long >= fewest*cell && long <= most*cell
}

func (img Image) partsOf(isRaised func(i int) bool) []part {
	out := make([]part, len(img.Light))
	for i := range out {
		switch {
		case !img.visible(i):
		case isRaised(i):
			out[i] = raised
		default:
			out[i] = flat
		}
	}
	return out
}

// どの分け方の画素も 1 種類で、見える画素の不透明度もそろっているか。
// 引き伸ばした値や 5 ビットに丸めた色で見ると、縁の階調や JPEG の雑音が消えて、1 種類に見えることがある
func (img Image) plain(parts []part, diff []uint8) bool {
	looks := map[part]look{}
	for i, p := range parts {
		var now look
		if p != hidden {
			now.light = img.Light[i]
		}
		if diff != nil {
			now.diff = diff[i]
		}
		if img.Alpha != nil {
			now.alpha = img.Alpha[i]
		}
		if first, ok := looks[p]; ok && first != now {
			return false
		}
		looks[p] = now
	}
	low, below := looks[flat]
	high, above := looks[raised]
	return !below || !above || low.alpha == high.alpha
}

// 1 マスの画素の数。縦横の寸法と、分け方の変わる位置すべての最大公約数
func (img Image) cellOf(parts []part) int {
	cell := gcd(img.Width, img.Height)
	for i, p := range parts {
		x, y := i%img.Width, i/img.Width
		if x > 0 && p != parts[i-1] {
			cell = gcd(cell, x)
		}
		if y > 0 && p != parts[i-img.Width] {
			cell = gcd(cell, y)
		}
	}
	return cell
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// 画素の境の真ん中を通る点の列から、向きの変わる角だけを取る
func cornersOf(raw []vertex) outline.Ring {
	var ring outline.Ring
	for i, p := range raw {
		q := raw[(i+1)%len(raw)]
		switch {
		case p.out == q.out:
		case p.out.x != 0:
			ring = append(ring, outline.Point{X: p.X, Y: q.Y})
		default:
			ring = append(ring, outline.Point{X: q.X, Y: p.Y})
		}
	}
	return ring
}

// 離れた 1 画素の点しかなければ、汚れとみなして nil
func withoutDots(rings []outline.Ring) []outline.Ring {
	if slices.ContainsFunc(rings, func(r outline.Ring) bool { return math.Abs(area(r)) > dot }) {
		return rings
	}
	return nil
}
