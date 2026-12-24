// WASM の入口のうち syscall/js に依存しない部分（ネイティブでテストできる）
package wasmapi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/paramsjson"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/stl"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/svg"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/threemf"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/plate"
	"github.com/rymiyamoto/plate-forge/packages/core/usecase/generate"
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

// 塗りの図形がない、画像の暗い所が細かすぎる、viewBox の外にしかない、白い塗りがすべて覆っている、
// プレートが小さすぎてつぶれる、のどれかで、土台だけを作った。
// 画面が文言に置き換える
const WarnSVGNoShapes = "svg_no_shapes"

// svgData が空ならロゴなし
func Generate(paramsJSON string, svgData []byte) (generate.Result, error) {
	p, err := ParseParams(paramsJSON)
	if err != nil {
		return generate.Result{}, err
	}
	logo, warnings, err := parseLogo(svgData)
	if err != nil {
		return generate.Result{}, err
	}
	res, err := generate.Plate(p, logo)
	if err != nil {
		// 寸法は確かめてあるので、ロゴの誤りしか残っていない
		return generate.Result{}, invalidSVG(err)
	}
	res.Warnings = append(res.Warnings, warnings...)
	if res.LogoEmpty {
		res.Warnings = append(res.Warnings, WarnSVGNoShapes)
	}
	return res, nil
}

const (
	FormatSTL = "stl"
	Format3MF = "3mf"
	// タブを差す台座だけの STL。寸法と SVG に左右されない
	FormatStand = "stand"
)

// 画面の表示と食い違わないよう、部品を受け取らずに同じ入力から作り直す
func Export(format, paramsJSON string, svgData []byte) ([]byte, error) {
	var write func([]plate.Part) []byte
	switch format {
	case FormatSTL:
		write = stl.Write
	case Format3MF:
		write = threemf.Write
	case FormatStand:
		return exportStand(paramsJSON)
	default:
		return nil, fmt.Errorf("unknown format %.32q", format)
	}
	res, err := Generate(paramsJSON, svgData)
	if err != nil {
		return nil, err
	}
	return write(res.Parts), nil
}

// 色替えの一時停止がプレートの層の高さで効いてしまうので、プレートとは別のファイルにする
func exportStand(paramsJSON string) ([]byte, error) {
	if _, err := ParseParams(paramsJSON); err != nil {
		return nil, err
	}
	positions, err := generate.Stand()
	if err != nil {
		return nil, fmt.Errorf("make the stand: %w", err)
	}
	return stl.Write([]plate.Part{{Positions: positions}}), nil
}

func parseLogo(svgData []byte) (*generate.Logo, []string, error) {
	if len(svgData) == 0 {
		return nil, nil, nil
	}
	drawing, err := svg.Parse(svgData)
	// 図形がないときも土台は作れて、読めなかったものの警告も残っている
	if err != nil && !errors.Is(err, svg.ErrNoShapes) {
		return nil, nil, invalidSVG(err)
	}
	return &generate.Logo{Fills: drawing.Fills, Clip: drawing.ViewBox}, drawing.Warnings, nil
}

func invalidSVG(err error) error { return fmt.Errorf("invalid svg: %w", err) }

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
