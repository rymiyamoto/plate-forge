package png

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

var errDeflate = errors.New("png data is not a valid zlib stream")

const (
	// 遡ってコピーできる距離の上限
	windowSize = 1 << 15
	maxCodeLen = 15
	byteBits   = 8
)

// zlib（RFC 1950・1951）の展開。compress/zlib は TinyGo の WASM を約 30 KB 増やし、大きさの上限に
// 収まらなくなる（0.42.0）。1 ビットずつ読むので遅いが、手間は圧縮された側の大きさで決まる
type inflater struct {
	src []byte
	pos int
	// src から取り出して、まだ使っていないビット。下の桁から使う
	held  uint32
	count int

	window [windowSize]byte
	at     int
	// window に書いた量。windowSize で止める
	filled int
	// チェックサム（Adler-32）の下と上の半分
	low, high uint32

	block block
	// 最後のブロックに入った
	final bool
	// 非圧縮のブロックの残り
	stored int
	// コピーの残りの長さと、遡る距離
	length, distance int
	literals, pairs  huffman
}

type block int

const (
	blockNone block = iota
	blockStored
	blockCoded
)

func newInflater(data []byte) (*inflater, error) {
	const (
		head     = 2
		deflate  = 8
		methods  = 1<<4 - 1
		window   = 7 << 4 // 遡る距離の上限の指定。これより大きいものは仕様にない
		preset   = 1 << 5
		multiple = 31
	)
	if len(data) < head || data[0]&methods != deflate || data[0]&^methods > window || data[1]&preset != 0 ||
		binary.BigEndian.Uint16(data)%multiple != 0 {
		return nil, errDeflate
	}
	return &inflater{src: data[head:], low: 1}, nil
}

// out を埋めるまで読む
func (z *inflater) read(out []byte) error {
	n, err := z.fill(out)
	if err == nil && n < len(out) {
		return errTruncated
	}
	return err
}

// 残りがないことと、チェックサムを確かめる
func (z *inflater) finish() error {
	n, err := z.fill(make([]byte, 1))
	if err != nil {
		return err
	}
	const size = 4
	// 残りのビットは捨て、丸ごと残っているバイトは戻す
	rest := z.src[z.pos-z.count/byteBits:]
	if n > 0 || len(rest) < size || binary.BigEndian.Uint32(rest) != z.high<<16|z.low {
		return errDeflate
	}
	return nil
}

// 終わりに着いたら、len(out) より少ない数を返す
func (z *inflater) fill(out []byte) (int, error) {
	n := 0
	for n < len(out) && !z.ended() {
		v, err := z.next()
		if err != nil {
			return n, err
		}
		if v != noByte {
			out[n] = z.put(v)
			n++
		}
	}
	return n, nil
}

func (z *inflater) ended() bool { return z.length == 0 && z.block == blockNone && z.final }

// ブロックの始まりや終わりを読んだだけで、出力するバイトがなかった
const noByte = -1

func (z *inflater) next() (int, error) {
	switch {
	case z.length > 0:
		z.length--
		return int(z.window[(z.at-z.distance)&(windowSize-1)]), nil
	case z.block == blockNone:
		return noByte, z.startBlock()
	case z.block == blockStored && z.stored == 0:
		z.block = blockNone
		return noByte, nil
	case z.block == blockStored:
		z.stored--
		return z.bits(byteBits)
	default:
		symbol, err := z.symbol(&z.literals)
		if err != nil || symbol < endOfBlock {
			return symbol, err
		}
		return noByte, z.command(symbol)
	}
}

func (z *inflater) put(v int) byte {
	const base = 65521
	b := byte(v & math.MaxUint8)
	z.window[z.at] = b
	z.at = (z.at + 1) & (windowSize - 1)
	z.filled = min(z.filled+1, windowSize)
	if z.low += uint32(b); z.low >= base {
		z.low -= base
	}
	if z.high += z.low; z.high >= base {
		z.high -= base
	}
	return b
}

func (z *inflater) bits(n int) (int, error) {
	for z.count < n {
		if z.pos == len(z.src) {
			return 0, errTruncated
		}
		z.held |= uint32(z.src[z.pos]) << z.count
		z.pos++
		z.count += byteBits
	}
	v := z.held & (1<<n - 1)
	z.held >>= n
	z.count -= n
	return int(v), nil
}

func (z *inflater) startBlock() error {
	const (
		kindBits = 2
		stored   = 0
		fixed    = 1
		dynamic  = 2
	)
	v, err := z.bits(1 + kindBits)
	if err != nil {
		return err
	}
	z.final = v&1 == 1
	z.block = blockCoded
	switch v >> 1 {
	case stored:
		z.block = blockStored
		return z.startStored()
	case fixed:
		z.fixedCodes()
		return nil
	case dynamic:
		return z.dynamicCodes()
	default:
		return errDeflate
	}
}

func (z *inflater) startStored() error {
	const sizeBits = 16
	if _, err := z.bits(z.count % byteBits); err != nil {
		return err
	}
	size, err := z.bits(sizeBits)
	if err != nil {
		return err
	}
	inverted, err := z.bits(sizeBits)
	if err != nil {
		return err
	}
	if size+inverted != 1<<sizeBits-1 {
		return errDeflate
	}
	z.stored = size
	return nil
}

const (
	endOfBlock  = 256
	maxLiterals = 288
	maxPairs    = 30
)

func (z *inflater) fixedCodes() {
	var lengths [maxLiterals]byte
	i := 0
	// RFC 1951 の 3.2.6
	for _, r := range [...]struct {
		to     int
		length byte
	}{{144, 8}, {endOfBlock, 9}, {280, 7}, {maxLiterals, 8}} {
		for ; i < r.to; i++ {
			lengths[i] = r.length
		}
	}
	z.literals.set(lengths[:])
	const pairLen = 5
	z.pairs.set(slices.Repeat([]byte{pairLen}, maxPairs))
}

func (z *inflater) dynamicCodes() error {
	const (
		countBits     = 5
		orderBits     = 4
		firstLiterals = 257
		firstOrder    = 4
	)
	v, err := z.bits(countBits + countBits + orderBits)
	if err != nil {
		return err
	}
	literals := v&(1<<countBits-1) + firstLiterals
	pairs := v>>countBits&(1<<countBits-1) + 1
	order := v>>(countBits+countBits) + firstOrder
	if literals > maxLiterals-2 || pairs > maxPairs {
		return errDeflate
	}
	codes, err := z.lengthCodes(order)
	if err != nil {
		return err
	}
	all := make([]byte, literals+pairs)
	if err := z.codeLengths(codes, all); err != nil {
		return err
	}
	if all[endOfBlock] == 0 || !z.literals.set(all[:literals]) || !z.pairs.set(all[literals:]) {
		return errDeflate
	}
	return nil
}

// 符号の長さを表すための符号
func (z *inflater) lengthCodes(count int) (*huffman, error) {
	const (
		lengthBits = 3
		places     = "\x10\x11\x12\x00\x08\x07\x09\x06\x0a\x05\x0b\x04\x0c\x03\x0d\x02\x0e\x01\x0f"
	)
	var lengths [len(places)]byte
	for i := range count {
		n, err := z.bits(lengthBits)
		if err != nil {
			return nil, err
		}
		lengths[places[i]] = byte(n & math.MaxUint8)
	}
	var codes huffman
	if !codes.set(lengths[:]) {
		return nil, errDeflate
	}
	return &codes, nil
}

func (z *inflater) codeLengths(codes *huffman, out []byte) error {
	for i := 0; i < len(out); {
		symbol, err := z.symbol(codes)
		if err != nil {
			return err
		}
		if symbol <= maxCodeLen {
			out[i] = byte(symbol & math.MaxUint8)
			i++
			continue
		}
		// 直前の長さか、0 の繰り返し
		repeat := [...]struct{ bits, least int }{{2, 3}, {3, 3}, {7, 11}}[symbol-maxCodeLen-1]
		n, err := z.bits(repeat.bits)
		if err != nil {
			return err
		}
		n += repeat.least
		if i+n > len(out) || (symbol == maxCodeLen+1 && i == 0) {
			return errDeflate
		}
		if symbol == maxCodeLen+1 {
			for k := range n {
				out[i+k] = out[i-1]
			}
		}
		i += n
	}
	return nil
}

// ブロックの終わりか、コピーする長さと距離
func (z *inflater) command(symbol int) error {
	if symbol == endOfBlock {
		z.block = blockNone
		return nil
	}
	const (
		lengthGroup = 4
		least       = 3
		longest     = 258
		lastSymbol  = 285
	)
	if symbol > lastSymbol {
		return errDeflate
	}
	length := longest
	var err error
	if symbol < lastSymbol {
		if length, err = z.extended(symbol-endOfBlock-1, lengthGroup); err != nil {
			return err
		}
		length += least
	}
	if symbol, err = z.symbol(&z.pairs); err != nil {
		return err
	}
	const pairGroup = 2
	distance, err := z.extended(symbol, pairGroup)
	if err != nil {
		return err
	}
	if distance++; distance > z.filled {
		return errDeflate
	}
	z.length, z.distance = length, distance
	return nil
}

// 長さと距離の表は、同じ幅の区間が group 個ずつ並び、組が進むごとに幅が 2 倍になる（最初の 2 組の幅は 1）
func (z *inflater) extended(symbol, group int) (int, error) {
	if symbol < group+group {
		return symbol, nil
	}
	extra := symbol/group - 1
	v, err := z.bits(extra)
	return (group+symbol%group)<<extra + v, err
}

// 長さごとの符号の数と、符号の順に並べた値
type huffman struct {
	counts  [maxCodeLen + 1]int
	symbols [maxLiterals]int
}

// 符号の割り当てに矛盾があれば偽。1 種類しか使わないときだけ、余りを許す
func (h *huffman) set(lengths []byte) bool {
	clear(h.counts[:])
	for _, n := range lengths {
		h.counts[n]++
	}
	used := len(lengths) - h.counts[0]
	h.counts[0] = 0
	left := 1
	var offsets [maxCodeLen + 1]int
	for n := 1; n <= maxCodeLen; n++ {
		offsets[n] = offsets[n-1] + h.counts[n-1]
		if left += left - h.counts[n]; left < 0 {
			return false
		}
	}
	for i, n := range lengths {
		if n > 0 {
			h.symbols[offsets[n]] = i
			offsets[n]++
		}
	}
	return left == 0 || used == 0 || (used == 1 && h.counts[1] == 1)
}

func (z *inflater) symbol(h *huffman) (int, error) {
	code, first, index := 0, 0, 0
	for n := 1; n <= maxCodeLen; n++ {
		bit, err := z.bits(1)
		if err != nil {
			return 0, err
		}
		code |= bit
		count := h.counts[n]
		if code-first < count {
			return h.symbols[index+code-first], nil
		}
		index += count
		first = (first + count) << 1
		code <<= 1
	}
	return 0, errDeflate
}
