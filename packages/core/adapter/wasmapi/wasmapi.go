// WASM の入口のうち syscall/js に依存しない部分（ネイティブでテストできる）
package wasmapi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/font"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/paramsjson"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/png"
	"github.com/rymiyamoto/plate-forge/packages/core/adapter/raster"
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
	if err == nil {
		err = p.ValidateText()
	}
	if err == nil {
		err = p.ValidateLogoArea()
	}
	if err != nil {
		return params.Params{}, fmt.Errorf("invalid params: %w", err)
	}
	return p, nil
}

// 土台だけを作った。画面が文言に置き換える
const (
	// 塗りの図形がない、埋め込んだ画像の暗い所が細かすぎる、viewBox の外にしかない、白い塗りがすべて覆っている、
	// プレートが小さすぎてつぶれる、のどれか
	WarnSVGNoShapes = "svg_no_shapes"
	// すべて透明、盛り上げる所がないか細かすぎる、プレートが小さすぎてつぶれる、のどれか
	WarnImageNoShapes = "image_no_shapes"
)

// 呼び出しをまたいで使うものを持つ。ゼロ値でも使え、同時には呼べない
type Core struct {
	// 渡されるまで nil
	font *font.Font
}

// logoData は SVG か PNG。空ならロゴなし
func (c *Core) Generate(paramsJSON string, logoData []byte) (generate.Result, error) {
	p, err := ParseParams(paramsJSON)
	if err != nil {
		return generate.Result{}, err
	}
	source := sourceOf(logoData)
	logo, warnings, err := source.parse(logoData, p.LogoArea)
	if err != nil {
		return generate.Result{}, source.invalid(err)
	}
	text, err := c.drawText(p)
	if err != nil {
		return generate.Result{}, err
	}
	res, err := generate.Plate(p, logo, text.shape)
	if errors.Is(err, generate.ErrText) {
		return generate.Result{}, invalidText(err)
	}
	if err != nil {
		// 寸法は確かめてあるので、ロゴの誤りしか残っていない
		return generate.Result{}, source.invalid(err)
	}
	res.Warnings = append(res.Warnings, warnings...)
	if res.LogoEmpty {
		res.Warnings = append(res.Warnings, source.noShapes)
	}
	if res.TextEmpty {
		// 何も盛り上げていないので、普通の字形にしたとは知らせない
		text.warnings = slices.DeleteFunc(text.warnings, func(w string) bool { return w == font.WarnVariationIgnored })
	}
	res.Warnings = append(res.Warnings, text.warnings...)
	if res.TextEmpty && !text.unreadable() {
		res.Warnings = append(res.Warnings, WarnTextNoShapes)
	}
	return res, nil
}

const (
	FormatSTL = "stl"
	Format3MF = "3mf"
	// タブを差す台座だけの STL。形を変えるのはプレートの縦だけ
	FormatStand = "stand"
)

// 画面の表示と食い違わないよう、部品を受け取らずに同じ入力から作り直す
func (c *Core) Export(format, paramsJSON string, logoData []byte) ([]byte, error) {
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
	res, err := c.Generate(paramsJSON, logoData)
	if err != nil {
		return nil, err
	}
	return write(res.Parts), nil
}

// 色替えの一時停止がプレートの層の高さで効いてしまうので、プレートとは別のファイルにする
func exportStand(paramsJSON string) ([]byte, error) {
	p, err := ParseParams(paramsJSON)
	if err != nil {
		return nil, err
	}
	positions, err := generate.Stand(p)
	if err != nil {
		return nil, fmt.Errorf("make the stand: %w", err)
	}
	return stl.Write([]plate.Part{{Positions: positions}}), nil
}

// ロゴの形式ごとの違い
type source struct {
	name     string
	noShapes string
	parse    func(data []byte, area params.LogoArea) (*generate.Logo, []string, error)
}

func sourceOf(data []byte) source {
	if png.Is(data) {
		return source{name: "image", noShapes: WarnImageNoShapes, parse: parseImage}
	}
	return source{name: "svg", noShapes: WarnSVGNoShapes, parse: parseSVG}
}

// 画面はこの接頭辞で、寸法の誤りと見分ける
func (s source) invalid(err error) error { return fmt.Errorf("invalid %s: %w", s.name, err) }

func parseImage(data []byte, area params.LogoArea) (*generate.Logo, []string, error) {
	drawing, err := raster.Parse(data, area)
	return &generate.Logo{Fills: drawing.Fills}, drawing.Warnings, err //nolint:wrapcheck // 呼び出し側が invalid で包む
}

// 埋め込んだ画像は、いつも濃い所を盛り上げる
func parseSVG(data []byte, _ params.LogoArea) (*generate.Logo, []string, error) {
	if len(data) == 0 {
		return nil, nil, nil
	}
	drawing, err := svg.Parse(data)
	// 図形がないときも土台は作れて、読めなかったものの警告も残っている
	if err != nil && !errors.Is(err, svg.ErrNoShapes) {
		return nil, nil, err //nolint:wrapcheck // 呼び出し側が invalid で包む
	}
	return &generate.Logo{Fills: drawing.Fills, Clip: drawing.ViewBox}, drawing.Warnings, nil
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
