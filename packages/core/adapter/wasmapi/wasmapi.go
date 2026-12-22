// WASM の入口のうち syscall/js に依存しない部分（ネイティブでテストできる）
package wasmapi

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/paramsjson"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

// Worker が入力エラーとして扱うよう、値の誤りも JSON の誤りと同じ invalid params にする
func ParseParams(paramsJSON string) (params.Params, error) {
	p, err := paramsjson.Parse([]byte(paramsJSON))
	if err == nil {
		_, err = p.Validate()
	}
	if err != nil {
		return params.Params{}, fmt.Errorf("invalid params: %w", err)
	}
	return p, nil
}

// adapter/svg を実装したら消す
const WarnSVGNotSupported = "svg_not_supported"

func AppendSVGWarning(warnings []string, svg []byte) []string {
	if len(svg) == 0 {
		return warnings
	}
	return append(warnings, WarnSVGNotSupported)
}

// Float32Array は実行環境のバイト順で読むので、対象はリトルエンディアンの環境（ブラウザと主な Node）に限る
func Float32Bytes(v []float32) []byte {
	const size = 4 // float32 のバイト数
	b := make([]byte, len(v)*size)
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[i*size:], math.Float32bits(f))
	}
	return b
}

// 標準 Go では panic が JS へ抜けるとランタイムが止まり、以後の呼び出しがすべて失敗する
func Recover[T any](f func() T, onPanic func(msg string) T) T {
	var res T
	// GODEBUG=panicnil=1 では panic(nil) の recover が nil を返すので、戻り値でなく最後まで進んだかで見る。runtime.Goexit は止められない
	done := false
	msg := ""
	func() {
		defer func() {
			if !done {
				msg = fmt.Sprintf("internal error: %v", recover())
			}
		}()
		res = f()
		done = true
	}()
	if !done {
		return onPanic(msg)
	}
	return res
}
