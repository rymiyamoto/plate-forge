package trace

import (
	"math"
	"math/bits"
)

// 行ごとに上から並べた、背景との差
type field struct {
	width, height int
	diff          []uint8
}

// 盛り上げる差の下限。違いの小さい色しかない絵では、いちばん違う色の半分まで下げる。grain は、ふちの画素の 9 割が収まる差
func (f field) raisedFrom(grain int) int {
	const (
		half = 2
		// 正規分布の雑音では、2048×2048 画素でいちばん外れるものが 3.2 倍ほど。色を丸めた分だけ広げる
		spread = 4
	)
	var counts [math.MaxUint8 + 1]int
	total := 0
	for _, v := range f.diff {
		if v >= faintest {
			counts[v]++
			total++
		}
	}
	return max(min((strongest(&counts, total)+1)/half, noisy), faintest, grain*spread)
}

// 差を、盛り上げる境目が threshold になるように引き伸ばす
func (f field) contrast(limit int) []uint8 {
	out := make([]uint8, len(f.diff))
	for i, v := range f.diff {
		if v > 0 {
			out[i] = uint8(min(int(v)*threshold/f.edge(i, limit), math.MaxUint8) & math.MaxUint8)
		}
	}
	return out
}

// 隣との差が、自分の 1/8 までなら同じ色の面とみなす。16 画素に広がった縁でも、真ん中より外ではこれを超える
const even = 8

// 画素 i を盛り上げる差の下限。図形と背景の間のぼけた縁では、縁を上りきった所の色の半分にする。
// 全体で 1 つの値にすると、背景から遠い色の図形ほど太る
func (f field) edge(i, limit int) int {
	const half = 2
	if f.flat(i) {
		return limit
	}
	peak := f.climb(i)
	// 背景まで下りなければ、縁ではなく、色の違う図形どうしの境目
	if peak < limit || (int(f.diff[i])*half < peak && f.descend(i) >= limit) {
		return limit
	}
	return (peak + 1) / half
}

func (f field) flat(i int) bool {
	own := int(f.diff[i])
	x, y := i%f.width, i/f.width
	for v := max(y-1, 0); v <= min(y+1, f.height-1); v++ {
		for u := max(x-1, 0); u <= min(x+1, f.width-1); u++ {
			if d := int(f.diff[v*f.width+u]); max(d-own, own-d)*even > own {
				return false
			}
		}
	}
	return true
}

// たどる回数。1 回に 2 画素進むので、片側 8 画素まで。真ん中から測るので、16 画素に広がった縁まで足りる
const hops = 4

// 画素 i から上り続けて着く所の差
func (f field) climb(i int) int {
	const half = 2
	for range hops {
		own := int(f.diff[i])
		// 自分の半分に満たない所の向こうは、別の図形
		next := f.around(i, (own+1)/half, math.MaxUint8).highest
		if (int(f.diff[next])-own)*even <= own {
			break
		}
		i = next
	}
	return int(f.diff[i])
}

// 画素 i から下り続けて着く所の差
func (f field) descend(i int) int {
	for range hops {
		own := int(f.diff[i])
		next := f.around(i, 0, own+own).lowest
		if (own-int(f.diff[next]))*even <= own {
			break
		}
		i = next
	}
	return int(f.diff[i])
}

// 差が最小の画素と、最大の画素
type extremes struct{ lowest, highest int }

// 5×5 画素の中で、差が low〜high の画素だけを縦横に伝って、画素 i から行ける所の両端
func (f field) around(i, low, high int) extremes {
	const (
		reach = 2
		// 1 列を余分に空け、行の端から次の行へ伝わらないようにする
		stride = 2*reach + 2
	)
	x, y := i%f.width, i/f.width
	corner := i - reach*f.width - reach
	var open uint32
	for v := max(-reach, -y); v <= min(reach, f.height-1-y); v++ {
		for u := max(-reach, -x); u <= min(reach, f.width-1-x); u++ {
			if d := int(f.diff[i+v*f.width+u]); low <= d && d <= high {
				open |= 1 << ((v+reach)*stride + u + reach)
			}
		}
	}
	got := uint32(1) << (reach*stride + reach)
	for next := uint32(0); next != got; {
		next = got
		got |= (got<<1 | got>>1 | got<<stride | got>>stride) & open
	}
	out := extremes{lowest: i, highest: i}
	for ; got != 0; got &= got - 1 {
		k := bits.TrailingZeros32(got)
		j := corner + k/stride*f.width + k%stride
		if f.diff[j] < f.diff[out.lowest] {
			out.lowest = j
		}
		if f.diff[j] > f.diff[out.highest] {
			out.highest = j
		}
	}
	return out
}

// 差が least 以上 limit 未満の、盛り上がらない面があるか。まわりの 2 画素も同じ範囲のものだけを数え、ぼけた縁を除く
func (f field) loses(least, limit int) bool {
	const (
		share = 200
		reach = 2
	)
	total, lost := 0, 0
	for i, v := range f.diff {
		if int(v) < least {
			continue
		}
		total++
		if f.within(i, reach, least, limit) {
			lost++
		}
	}
	return lost > total/share
}

// 画素 i から reach までの差が、すべて least 以上 limit 未満か
func (f field) within(i, reach, least, limit int) bool {
	x, y := i%f.width, i/f.width
	for v := max(y-reach, 0); v <= min(y+reach, f.height-1); v++ {
		for u := max(x-reach, 0); u <= min(x+reach, f.width-1); u++ {
			if d := int(f.diff[v*f.width+u]); d < least || d >= limit {
				return false
			}
		}
	}
	return true
}
