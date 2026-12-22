package wasmapi

import (
	"math/bits"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
)

// JS から受け取る SVG の置き場所を使い回す。TinyGo の WASM の GC は、定数の表や文字列も含むグローバルの領域の
// どの 4 バイトもポインターとみなすので、数 MiB のものはたいていどれかに当たって回収されない（0.42.0 で、
// 10 MiB の SVG を渡すごとにメモリが 20 MiB ずつ増えた）
type SVGBuffer struct {
	buf []byte
}

// 長さ n の置き場所。中身は前の SVG のままなので、すべて上書きしてから読むこと。前に返したものは使えなくなる
func (b *SVGBuffer) Take(n int) ([]byte, error) {
	if err := svg.CheckSize(n); err != nil {
		return nil, invalidSVG(err)
	}
	if n > len(b.buf) {
		// 前の置き場所が回収されなくても、2 倍ずつにすれば合計は上限の 3 倍に収まる
		b.buf = make([]byte, min(1<<bits.Len(uint(n-1)), svg.MaxBytes))
	}
	return b.buf[:n:n], nil
}
