package font_test

import (
	"encoding/binary"
	"maps"
	"slices"
)

// 1 em は 1000
const unitsPerEm = 1000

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

// 番号 0 には、.notdef として大きな箱を入れる
func buildTTF(kern []kerning, glyphs ...testGlyph) []byte {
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
	return pack(0x10000, tables)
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
	topStart := len(head) + 5 + dictLength + 2 + 2 // 見出し・中身・空の String と Global Subr の INDEX
	top := slices.Concat([]byte{29}, be32(topStart), []byte{17})
	tables := common(all)
	tables["CFF "] = slices.Concat(head, cffIndex(top), be16(0, 0), cffIndex(programs...))
	tables["maxp"] = slices.Concat(be32(0x5000), be16(len(all)))
	return pack(0x4f54544f, tables)
}

func cffIndex(items ...[]byte) []byte {
	out := append(be16(len(items)), 1)
	at := 1
	out = append(out, 1)
	for _, item := range items {
		at += len(item)
		out = append(out, byte(at&0xff))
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
	// cmap は文字の順に並べる
	ranges := make([]int, 0, 3*len(numbers))
	for _, c := range slices.Sorted(maps.Keys(numbers)) {
		ranges = append(ranges, int(c), int(c), numbers[c])
	}
	groups := be32(ranges...)
	head := make([]byte, 54)
	copy(head[18:], be16(unitsPerEm))
	head[51] = 1 // loca は 32 ビット
	hhea := make([]byte, 36)
	copy(hhea[34:], be16(len(glyphs)))
	post := make([]byte, 32)
	copy(post, be32(0x30000))
	return map[string][]byte{
		"cmap": slices.Concat(
			be16(0, 1, 3, 10), be32(12), be16(12, 0), be32(16+len(groups), 0, len(groups)/12), groups,
		),
		"head": head, "hhea": hhea, "hmtx": be16(metrics...), "post": post,
	}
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
