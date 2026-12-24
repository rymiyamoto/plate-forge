package font_test

import (
	"encoding/binary"
	"maps"
	"slices"
)

// 1 em は 1000
const unitsPerEm = 1000

const versionTTF = 0x10000

type vertex struct {
	x, y int16
	off  bool // 曲線の制御点
}

type testGlyph struct {
	char     rune
	advance  uint16
	contours [][]vertex // TTF
	program  []byte     // OTF の Type 2 charstring
}

type kerning struct {
	left, right uint16 // glyphs の並びでの番号（1 から）
	value       int16
}

func box(x0, y0, x1, y1 int16) []vertex {
	return []vertex{{x: x0, y: y0}, {x: x0, y: y1}, {x: x1, y: y1}, {x: x1, y: y0}}
}

func be16(values ...int) []byte {
	var out []byte
	for _, v := range values {
		out = binary.BigEndian.AppendUint16(out, uint16(v&0xffff))
	}
	return out
}

func be32(values ...int) []byte {
	var out []byte
	for _, v := range values {
		out = binary.BigEndian.AppendUint32(out, uint32(v&0xffffffff))
	}
	return out
}

func glyf(contours [][]vertex) []byte {
	if len(contours) == 0 {
		return nil
	}
	out := be16(len(contours), 0, 0, 0, 0)
	var flags, xs, ys []byte
	end := -1
	var last vertex
	for _, c := range contours {
		end += len(c)
		out = append(out, be16(end)...)
		for _, v := range c {
			on := byte(1)
			if v.off {
				on = 0
			}
			flags = append(flags, on)
			xs, ys = append(xs, be16(int(v.x-last.x))...), append(ys, be16(int(v.y-last.y))...)
			last = v
		}
	}
	out = append(out, be16(0)...) // 命令なし
	out = slices.Concat(out, flags, xs, ys)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

func buildTTF(kern []kerning, glyphs ...testGlyph) []byte {
	return pack(versionTTF, ttfTables(kern, glyphs...))
}

// 番号 0 には、.notdef として大きな箱を入れる
func ttfTables(kern []kerning, glyphs ...testGlyph) map[string][]byte {
	all := append([]testGlyph{{advance: 500, contours: [][]vertex{box(0, 0, 400, 2000)}}}, glyphs...)
	shapes, offsets := make([][]byte, len(all)), make([]int, len(all)+1)
	for i, g := range all {
		shapes[i] = glyf(g.contours)
		offsets[i+1] = offsets[i] + len(shapes[i])
	}
	tables := common(all)
	tables["glyf"], tables["loca"] = slices.Concat(shapes...), be32(offsets...)
	tables["maxp"] = append(slices.Concat(be32(0x10000), be16(len(all))), make([]byte, 26)...)
	if len(kern) > 0 {
		table := be16(0, 1, 0, 14+6*len(kern), 1, len(kern), 0, 0, 0)
		for _, k := range kern {
			table = append(table, be16(int(k.left), int(k.right), int(k.value))...)
		}
		tables["kern"] = table
	}
	return tables
}

func buildOTF(glyphs ...testGlyph) []byte {
	const endchar = 14
	all := append([]testGlyph{{advance: 500, program: []byte{endchar}}}, glyphs...)
	programs := make([][]byte, len(all))
	for i, g := range all {
		programs[i] = g.program
	}
	// Top DICT は、CharStrings の場所（5 バイトの整数と演算子 17）だけ
	head := slices.Concat([]byte{1, 0, 4, 1}, cffIndex([]byte("T")))
	const dictLength = 6
	topStart := len(head) + 7 + dictLength + 2 + 2 // 見出し・中身・空の String と Global Subr の INDEX
	top := slices.Concat([]byte{29}, be32(topStart), []byte{17})
	tables := common(all)
	tables["CFF "] = slices.Concat(head, cffIndex(top), be16(0, 0), cffIndex(programs...))
	tables["maxp"] = slices.Concat(be32(0x5000), be16(len(all)))
	return pack(0x4f54544f, tables)
}

func cffIndex(items ...[]byte) []byte {
	at := 1
	out := slices.Concat(be16(len(items)), []byte{2}, be16(at))
	for _, item := range items {
		at += len(item)
		out = append(out, be16(at)...)
	}
	return slices.Concat(out, slices.Concat(items...))
}

func common(glyphs []testGlyph) map[string][]byte {
	metrics := make([]int, 0, 2*len(glyphs))
	numbers := map[rune]int{}
	for i, g := range glyphs {
		metrics = append(metrics, int(g.advance), 0)
		if i > 0 {
			numbers[g.char] = i
		}
	}
	head := make([]byte, 54)
	copy(head[18:], be16(unitsPerEm))
	head[51] = 1 // loca は 32 ビット
	hhea := make([]byte, 36)
	copy(hhea[34:], be16(len(glyphs)))
	post := make([]byte, 32)
	copy(post, be32(0x30000))
	return map[string][]byte{
		"cmap": cmap12(numbers),
		"head": head, "hhea": hhea, "hmtx": be16(metrics...), "post": post,
	}
}

// 文字ごとの字形の番号を、形式 12 で書く
func cmap12(numbers map[rune]int) []byte {
	groups := make([]byte, 0, 12*len(numbers))
	// 文字の順に並べる
	for _, c := range slices.Sorted(maps.Keys(numbers)) {
		groups = append(groups, be32(int(c), int(c), numbers[c])...)
	}
	return slices.Concat(cmapHeader(), be16(12, 0), be32(16+len(groups), 0, len(numbers)), groups)
}

// c の番号を表の外に読みに行く、形式 4 の cmap
func brokenCmap(c rune) []byte {
	const segments, last, outside = 2, 0xffff, 0x7ffe
	return slices.Concat(cmapHeader(), be16(
		4, 32, 0, 2*segments, 0, 0, 0,
		int(c), last, 0, // 範囲の終わりと、詰め物
		int(c), last, // 範囲の始まり
		0, 1, // 番号に足す数
		outside, 0, // 番号の表までの距離
	))
}

func cmapHeader() []byte { return slices.Concat(be16(0, 1, 3, 10), be32(12)) }

// left と right の間を、組の表にない分類で引く GPOS のカーニング
func brokenGPOS(left, right int) []byte {
	scripts := slices.Concat(be16(1), []byte("DFLT"), be16(8), be16(4, 0), be16(0, 0xffff, 1, 0))
	features := slices.Concat(be16(1), []byte("kern"), be16(8), be16(0, 1, 0))
	lookups := be16(1, 4, 2, 0, 1, 8)
	pairs := be16(
		2, 18, 4, 0, 24, 28, 1, 1, 0, // 分類は左右とも 1 つ（0 番）だけ
		1, 1, left, // カーニングのある左の字形
		2, 0, // 左の字形の分類は、すべて 0 番
		2, 1, right, right, 1, // right は、ない 1 番
	)
	const start = 10
	return slices.Concat(
		be16(1, 0, start, start+len(scripts), start+len(scripts)+len(features)), scripts, features, lookups, pairs,
	)
}

func pack(version int, tables map[string][]byte) []byte {
	names := slices.Sorted(maps.Keys(tables))
	out := append(be32(version), be16(len(names), 0, 0, 0)...)
	var body []byte
	start := len(out) + 16*len(names)
	for _, name := range names {
		out = slices.Concat(out, []byte(name), be32(0, start+len(body), len(tables[name])))
		body = append(body, tables[name]...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	return append(out, body...)
}
