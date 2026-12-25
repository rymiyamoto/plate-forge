package trace

import "math"

// 盛り上げた 1 つの面の中に、はっきり違う色があるか。色の境目は形に残らない
func (img Image) blends(level []uint8, back channels) bool {
	// 盛り上げた画素に対する割合の逆数。横と縦に 1 度ずつ数える
	const share = 1000
	total, others := 0, 0
	scan := func(start, step, count int) {
		var main channels
		found := false
		for i := start; count > 0; i, count = i+step, count-1 {
			switch {
			case level[i] < threshold:
				found = false
				continue
			case !found:
				main, found = img.channels(i), img.plain(level, i)
			case img.differs(level, i, back, main):
				others++
			default:
			}
			total++
		}
	}
	for y := range img.Height {
		scan(y*img.Width, 1, img.Width)
	}
	for x := range img.Width {
		scan(x, img.Width, img.Height)
	}
	return others > total/share
}

// 画素 i が、面の色 main と違う色で塗られているか
func (img Image) differs(level []uint8, i int, back, main channels) bool {
	c := img.channels(i)
	if c.distance(main) < noisy {
		return false
	}
	// 背景と混ざった色は、ぼけた縁にも出る。混ざっていない色でも、背景のそばの細い線は縁取りとみなす
	if c.offMix(back, main) < noisy {
		return img.plain(level, i)
	}
	const reach = 2
	return img.surrounded(level, i, reach, math.MaxInt)
}

// まわりも盛り上がり、ほぼ同じ色か
func (img Image) plain(level []uint8, i int) bool {
	const (
		// 16 画素に広がった縁でも、noisy の 2 倍の差があれば、3 画素で noise を超えて変わる
		reach = 3
		noise = 12
	)
	return img.surrounded(level, i, reach, noise)
}

// 画素 i から reach までの画素が、すべて盛り上がり、画素 i との差が limit 未満か
func (img Image) surrounded(level []uint8, i, reach, limit int) bool {
	c := img.channels(i)
	x, y := i%img.Width, i/img.Width
	for v := max(y-reach, 0); v <= min(y+reach, img.Height-1); v++ {
		for u := max(x-reach, 0); u <= min(x+reach, img.Width-1); u++ {
			if j := v*img.Width + u; level[j] < threshold || img.channels(j).distance(c) >= limit {
				return false
			}
		}
	}
	return true
}

// a と b を混ぜた色のうち、いちばん近いものとの差
func (c channels) offMix(a, b channels) int {
	r, g, l := b.r-a.r, b.g-a.g, b.b-a.b
	along := float64((c.r-a.r)*r+(c.g-a.g)*g+(c.b-a.b)*l) / float64(r*r+g*g+l*l)
	along = min(max(along, 0), 1)
	mix := func(from, by int) int { return from + int(along*float64(by)) }
	return c.distance(channels{r: mix(a.r, r), g: mix(a.g, g), b: mix(a.b, l)})
}
