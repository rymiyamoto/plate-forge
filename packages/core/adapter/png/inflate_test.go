package png_test

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"io"
	"math/rand/v2"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
)

const most = 1 << 18

// 正しいかどうかと中身の両方を、標準ライブラリと比べる
func checkInflate(t *testing.T, data []byte) {
	t.Helper()
	want, wantErr := standard(data)
	got, err := png.Inflate(data, most)
	if (err == nil) != (wantErr == nil) {
		t.Fatalf("%x: err = %v, want %v", head(data), err, wantErr)
	}
	if err == nil && !bytes.Equal(got, want) {
		t.Fatalf("%x: got %d bytes, want %d", head(data), len(got), len(want))
	}
}

func head(data []byte) []byte { return data[:min(len(data), 64)] }

func standard(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}
	return out, nil
}

func compress(tb testing.TB, data []byte, level int) []byte {
	tb.Helper()
	var b bytes.Buffer
	w, err := zlib.NewWriterLevel(&b, level)
	if err != nil {
		tb.Fatal(err)
	}
	writeAll(tb, w, data)
	return b.Bytes()
}

func writeAll(tb testing.TB, w io.WriteCloser, data []byte) {
	tb.Helper()
	if _, err := w.Write(data); err != nil {
		tb.Fatal(err)
	}
	if err := w.Close(); err != nil {
		tb.Fatal(err)
	}
}

// 前に出たものの繰り返しと乱数を混ぜる
func sample(random *rand.Rand, size, values, reach int) []byte {
	out := make([]byte, size)
	for i := range out {
		out[i] = byte(random.IntN(values) & 0xff)
		if i > reach && random.IntN(9) > 0 {
			out[i] = out[i-reach]
		}
	}
	return out
}

func TestInflate(t *testing.T) {
	t.Parallel()
	//nolint:gosec // 同じシードから同じ形を作り直すためで、秘密の値には使わない
	random := rand.New(rand.NewPCG(3, 4))
	tests := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"one byte", []byte{7}},
		{"one value", bytes.Repeat([]byte{7}, 70_000)},
		{"noise", sample(random, 70_000, 256, 70_000)},
		{"near copies", sample(random, 70_000, 9, 1)},
		{"copies", sample(random, 70_000, 200, 300)},
		{"farthest copies", sample(random, 100_000, 256, 1<<15)},
		{"beyond the window", sample(random, 100_000, 256, 1<<15+1)},
	}
	levels := []int{
		flate.NoCompression, flate.BestSpeed, flate.DefaultCompression, flate.BestCompression, flate.HuffmanOnly,
	}
	for _, tt := range tests {
		for _, level := range levels {
			t.Run(fmt.Sprintf("%s at %d", tt.name, level), func(t *testing.T) {
				t.Parallel()
				got, err := png.Inflate(compress(t, tt.data, level), most)
				if err != nil || !bytes.Equal(got, tt.data) {
					t.Errorf("got %d bytes, err = %v, want %d bytes", len(got), err, len(tt.data))
				}
			})
		}
	}
}

// 下の桁から詰めるビットの並び
type bitWriter struct {
	out  []byte
	used int
}

func (w *bitWriter) bits(v, n int) {
	for i := range n {
		if w.used%8 == 0 {
			w.out = append(w.out, 0)
		}
		w.out[w.used/8] |= byte(v>>i&1) << (w.used % 8)
		w.used++
	}
}

// 符号は上の桁から並ぶ
func (w *bitWriter) code(v, n int) {
	for i := n - 1; i >= 0; i-- {
		w.bits(v>>i, 1)
	}
}

func stream(out string, write func(*bitWriter)) []byte {
	var w bitWriter
	write(&w)
	return binary.BigEndian.AppendUint32(append([]byte{0x78, 0x9c}, w.out...), adler32.Checksum([]byte(out)))
}

// 固定ハフマン符号のブロックで、a を 1 つ書いた後に続ける
func fixed(out string, write func(*bitWriter)) []byte {
	return stream(out, func(w *bitWriter) {
		w.bits(0b011, 3)
		w.code(0x30+'a', 8)
		write(w)
		w.code(0, 7)
	})
}

// 動的ハフマン符号のブロック。lengths は「符号の長さを表すための符号」の長さで、仕様の順に並べる
func dynamic(literals, pairs int, lengths []int, write func(*bitWriter)) []byte {
	return stream("", func(w *bitWriter) {
		w.bits(0b101, 3)
		w.bits(literals-257, 5)
		w.bits(pairs-1, 5)
		w.bits(len(lengths)-4, 4)
		for _, n := range lengths {
			w.bits(n, 3)
		}
		write(w)
	})
}

func TestInflateMalformed(t *testing.T) {
	t.Parallel()
	const repeat = 5 // a の後ろに 3 つコピーする符号（257）などの長さは 7、距離の符号の長さは 5
	good := compress(t, []byte("abcabcabc"), flate.BestCompression)
	with := func(at int, v byte) []byte {
		out := bytes.Clone(good)
		out[at] = v
		return out
	}
	// 0・1・18 の符号の長さが 2・2・1（18 は 0 を 11〜138 個）
	order := []int{0, 0, 1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}
	zeros := func(w *bitWriter, n int) { w.code(0, 1); w.bits(n-11, 7) }
	one := func(w *bitWriter) { w.code(0b11, 2) }
	zero := func(w *bitWriter) { w.code(0b10, 2) }
	tests := []struct {
		name string
		in   []byte
		// 標準ライブラリも受け付けるか
		valid bool
	}{
		{"good", good, true},
		{"one byte", good[:1], false},
		{"header only", good[:2], false},
		{"other method", with(0, 0x77), false},
		{"broken header check", with(1, good[1]^1), false},
		{"preset dictionary", []byte{0x78, 0xbb, 3, 0, 0, 0, 0, 1}, false},
		{"window over the limit", []byte{0x88, 0x1c, 3, 0, 0, 0, 0, 1}, false},
		{"broken checksum", with(len(good)-1, good[len(good)-1]^1), false},
		{"broken upper checksum", with(len(good)-4, good[len(good)-4]^1), false},
		{"trailing bytes", append(bytes.Clone(good), 1, 2, 3), true},
		{"reserved block", stream("", func(w *bitWriter) { w.bits(0b111, 3) }), false},
		{
			"stored",
			stream("ab", func(w *bitWriter) { w.bits(1, 8); w.bits(2, 16); w.bits(0xfffd, 16); w.bits('a'|'b'<<8, 16) }), true,
		},
		{"stored without data", stream("", func(w *bitWriter) { w.bits(1, 8); w.bits(0xffff0000, 32) }), true},
		{
			"stored with a wrong size",
			stream("ab", func(w *bitWriter) { w.bits(1, 8); w.bits(2, 16); w.bits(0xfffc, 16); w.bits('a'|'b'<<8, 16) }), false,
		},
		{"two blocks", stream("a", func(w *bitWriter) {
			w.bits(0b010, 3)
			w.code(0x30+'a', 8)
			w.code(0, 7)
			w.bits(0b011, 3)
			w.code(0, 7)
		}), true},
		{"copy", fixed("aaaa", func(w *bitWriter) { w.code(1, 7); w.code(0, repeat) }), true},
		{"copy too far", fixed("a\x00\x00\x00", func(w *bitWriter) { w.code(1, 7); w.code(1, repeat) }), false},
		{
			"longest copy",
			fixed(string(bytes.Repeat([]byte("a"), 259)), func(w *bitWriter) { w.code(0xc5, 8); w.code(0, repeat) }), true,
		},
		{"length over the limit", fixed("a", func(w *bitWriter) { w.code(0xc6, 8); w.code(0, repeat) }), false},
		{"distance over the limit", fixed("a", func(w *bitWriter) { w.code(1, 7); w.code(30, repeat) }), false},
		{
			"only the end",
			dynamic(257, 1, order, func(w *bitWriter) { zeros(w, 138); zeros(w, 118); one(w); zero(w); w.bits(0, 1) }), true,
		},
		{
			"unused code",
			dynamic(257, 1, order, func(w *bitWriter) { zeros(w, 138); zeros(w, 118); one(w); zero(w); w.bits(1, 1) }), false,
		},
		{
			"no end",
			dynamic(257, 1, order, func(w *bitWriter) { one(w); zeros(w, 138); zeros(w, 118); zero(w); w.bits(0, 1) }), false,
		},
		{
			"most codes",
			dynamic(286, 30, order, func(w *bitWriter) {
				zeros(w, 138)
				zeros(w, 118)
				one(w)
				zeros(w, 59)
				w.bits(0, 1)
			}), true,
		},
		{
			"too many literals",
			dynamic(287, 1, order, func(w *bitWriter) {
				zeros(w, 138)
				zeros(w, 118)
				one(w)
				zeros(w, 31)
				w.bits(0, 1)
			}), false,
		},
		{
			"too many distances",
			dynamic(257, 31, order, func(w *bitWriter) {
				zeros(w, 138)
				zeros(w, 118)
				one(w)
				zeros(w, 31)
				w.bits(0, 1)
			}), false,
		},
		{
			"too many lengths",
			dynamic(257, 1, order, func(w *bitWriter) { zeros(w, 138); zeros(w, 118); one(w); zeros(w, 11) }), false,
		},
		{
			"three codes of one bit",
			dynamic(258, 1, order, func(w *bitWriter) {
				one(w)
				zeros(w, 138)
				zeros(w, 117)
				one(w)
				one(w)
				zero(w)
			}), false,
		},
		{"no codes for the lengths", dynamic(257, 1, make([]int, 4), func(*bitWriter) {}), false},
		{"too many codes for the lengths", dynamic(257, 1, []int{1, 1, 1, 0}, func(*bitWriter) {}), false},
		{"missing codes for the lengths", dynamic(257, 1, []int{2, 2, 2, 0}, func(*bitWriter) {}), false},
		{"repeat without a length", dynamic(257, 1, []int{1, 0, 1, 0}, func(w *bitWriter) {
			w.code(0, 1)
			w.bits(0, 2)
		}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := standard(tt.in); (err == nil) != tt.valid {
				t.Errorf("standard library: err = %v, want valid %t", err, tt.valid)
			}
			checkInflate(t, tt.in)
		})
	}
}

func TestInflateCorrupted(t *testing.T) {
	t.Parallel()
	//nolint:gosec // 同じシードから同じ形を作り直すためで、秘密の値には使わない
	random := rand.New(rand.NewPCG(5, 6))
	// 書き手は 1 つで 1 MB ほど使うので、使い回す
	levels := []int{flate.NoCompression, flate.BestSpeed, flate.BestCompression, flate.HuffmanOnly}
	writers := make([]*zlib.Writer, len(levels))
	for i, level := range levels {
		var err error
		if writers[i], err = zlib.NewWriterLevel(nil, level); err != nil {
			t.Fatal(err)
		}
	}
	for range 3000 {
		size := random.IntN(600)
		original := sample(random, size, 1+random.IntN(256), 1+random.IntN(50))
		var b bytes.Buffer
		w := writers[random.IntN(len(writers))]
		w.Reset(&b)
		writeAll(t, w, original)
		data := b.Bytes()
		for range random.IntN(4) {
			data[random.IntN(len(data))] ^= 1 << random.IntN(8)
		}
		checkInflate(t, data)
	}
}

func FuzzInflate(f *testing.F) {
	f.Add(compress(f, []byte("abcabcabc"), flate.BestCompression))
	f.Fuzz(func(t *testing.T, data []byte) {
		if out, err := standard(data); err != nil || len(out) < most {
			checkInflate(t, data)
		}
	})
}
