// PNG と zip で使う CRC-32。hash/crc32 は WASM を約 4 KB 増やす
package checksum

import "math"

const byteBits = 8

// 1 バイトごとの表
type Table [1 << byteBits]uint32

func NewTable() *Table {
	const polynomial = 0xedb88320
	var t Table
	for i := range t {
		v := uint32(i)
		for range byteBits {
			v = v>>1 ^ -(v&1)&polynomial
		}
		t[i] = v
	}
	return &t
}

func (t *Table) Sum(data []byte) uint32 {
	sum := ^uint32(0)
	for _, b := range data {
		sum = t[byte(sum&math.MaxUint8)^b] ^ sum>>byteBits
	}
	return ^sum
}
