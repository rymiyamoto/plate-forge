package trace

// 面とみなした画素の数
func CountFlat(img Image, deepest int) int {
	flat := 0
	for _, n := range img.census(deepest).flat {
		flat += n
	}
	return flat
}

// 画素 (x, y) から reach までに、色の違う画素がないか
func IsFlat(img Image, x, y, reach int) bool { return img.flat(x, y, window{reach: reach}) }

func LosesPale(img Image, deepest, total int) bool { return img.losesPale(deepest, total) }

func countsOf(colors []Color) []int {
	out := make([]int, colorCount)
	for _, c := range colors {
		out[c]++
	}
	return out
}

func MostRaised(colors []Color, peak int) (Color, bool) { return mainColor(countsOf(colors), peak) }

type Tally struct{ Total, Lighter, Darker, Others int }

// 画素の色 colors を、いちばん多い色 most と比べて分ける
func CountTones(most Color, deepest int, colors []Color) Tally {
	got := palette{main: newTint(most), deepest: deepest}.count(countsOf(colors))
	return Tally{Total: got.total, Lighter: got.lighter, Darker: got.darker, Others: got.others}
}

// 背景の見方によらず、濃さで分けたときに 2 色以上か濃淡があるか
func Toned(img Image) bool { return img.toned(img.deepest()) }

// 背景とみなした色の、赤の成分
func Background(img Image) (int, bool) {
	back, ok := img.background()
	return back.color.r, ok
}

// 幅 width の画像の、背景との差 diff の画素 i を盛り上げる下限
func Edge(diff []uint8, width, i, limit int) int {
	return field{width: width, height: len(diff) / width, diff: diff}.edge(i, limit)
}
