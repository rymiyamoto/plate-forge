package paramsjson

import (
	"fmt"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

// 正しい入力は、文字を除けば JSON.stringify で 300 バイトに満たない。文字は 200 文字までで、すべてが
// サロゲートの組の \uXXXX\uXXXX でも 2400 バイトに収まる。巨大な入力を読み進めない
const maxParamsBytes = 4096

// JS の NaN は JSON.stringify で null になるので、null や綴りの誤りはエラーにする。
// encoding/json は TinyGo の WASM を約 4 倍にする（0.42.0 で 0.25 MB → 1.08 MB）ので使わない
func Parse(data []byte) (params.Params, error) {
	if len(data) > maxParamsBytes {
		return params.Params{}, fmt.Errorf("params must be at most %d bytes", maxParamsBytes)
	}
	p := params.Default()
	fields := map[string]*float64{
		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,

		"layerMm":      &p.LayerMM,
		"firstLayerMm": &p.FirstLayerMM,

		"textMm": &p.TextMM,
	}
	r := reader{data: data}
	setField := func(key string) error {
		switch key {
		case "tab":
			v, err := r.boolean(key)
			p.Tab = v
			return err
		case "text":
			v, err := r.text(key)
			p.Text = v
			return err
		case "logoArea":
			v, err := r.text(key)
			p.LogoArea = params.LogoArea(v)
			return err
		default:
		}
		dst, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown key %.32q", key)
		}
		v, err := r.number(key)
		if err != nil {
			return err
		}
		*dst = v
		return nil
	}
	if err := r.object(setField); err != nil {
		return params.Params{}, err
	}
	return p, nil
}
