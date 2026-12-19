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
