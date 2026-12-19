// Package wasmapi は WASM の入口のうち syscall/js に依存しない部分
package wasmapi

import (
	"fmt"
	"math"

	"github.com/rymiyamoto/plate-forge/core/params"
)

// ParseParams は値の誤りも JSON の誤りと同じ invalid params として返す
func ParseParams(paramsJSON string) (params.Params, error) {
	p, err := params.Parse([]byte(paramsJSON))
	if err == nil {
		_, err = p.Validate()
	}
	if err != nil {
		return params.Params{}, fmt.Errorf("invalid params: %w", err)
	}
	return p, nil
}

// Float32Bytes はリトルエンディアンで並べる。Float32Array は実行環境のバイト順で読むので、
// 対象はリトルエンディアンの環境（ブラウザと主な Node）に限る
func Float32Bytes(v []float32) []byte {
	b := make([]byte, len(v)*4)
	for i, f := range v {
		u := math.Float32bits(f)
		b[i*4] = byte(u)
		b[i*4+1] = byte(u >> 8)
		b[i*4+2] = byte(u >> 16)
		b[i*4+3] = byte(u >> 24)
	}
	return b
}

// Recover は f の panic を "internal error: …" として onPanic に渡す。
// 標準 Go では panic が JS へ抜けるとランタイムが止まり、以後の呼び出しがすべて失敗するので、エラーとして返すために使う
func Recover[T any](f func() T, onPanic func(msg string) T) (res T) {
	// GODEBUG=panicnil=1 では panic(nil) の recover が nil を返すので、戻り値でなく最後まで進んだかで見る。runtime.Goexit は止められない
	done := false
	defer func() {
		if !done {
			res = onPanic(fmt.Sprintf("internal error: %v", recover()))
		}
	}()
	res = f()
	done = true
	return res
}
