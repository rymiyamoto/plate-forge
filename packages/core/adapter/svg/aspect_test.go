package svg_test

import "testing"

func TestParseAspect(t *testing.T) {
	t.Parallel()
	const black = `<path d="M0 0H60V40H0Z"/>`
	ratio := func(size, value string) string {
		return `<image ` + size + ` preserveAspectRatio="` + value + `" href="@"/>`
	}
	const wide, tall = `width="60" height="20"`, `width="20" height="40"`
	checkImages(t, []imageCase{
		{"centered", ratio(wide, ""), "..#/..##"},
		{"xMidYMid", ratio(wide, "xMidYMid"), "..#/..##"},
		{"xMinYMid", ratio(wide, "xMinYMid meet"), "#/##"},
		{"xMaxYMid", ratio(wide, "xMaxYMid"), "....#/....##"},
		{"xMidYMin", ratio(tall, "xMidYMin"), "#/##"},
		{"centered in a tall box", ratio(tall, "xMinYMid"), "/#/##"},
		{"xMidYMax", ratio(tall, "xMidYMax"), "//#/##"},
		{"defer", ratio(tall, "defer xMidYMax"), "//#/##"},
		{"stretched", ratio(`width="60" height="20"`, "none"), "###/######"},
		{"slice at the start", ratio(`width="40" height="20"`, "xMinYMin slice"), "##/##"},
		{"slice at the end", ratio(`width="40" height="20"`, "xMinYMax slice"), "####/####"},
		{"slice a wide image", `<image width="20" height="20" preserveAspectRatio="xMaxYMid slice" href="^"/>`, "##/##"},
		{
			"slice a wide image at the start", black +
				`<image x="-20" width="20" height="20" preserveAspectRatio="xMinYMid slice" href="^"/>`,
			"######/######/######/######",
		},
		{"slice below the cut part", ratio(`y="20" width="40" height="20"`, "xMinYMax slice"), "//####/####"},
	})
}
