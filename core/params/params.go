// Package params はプレートの寸法を読み、検査する。単位はすべて mm
package params

import "fmt"

// Bambu Lab A1 mini のベッドと、そこで確かめた土台の厚さの推奨範囲
const (
	BedSizeMM = 180.0
	MinBaseMM = 2.4
	MaxBaseMM = 3.0
)

// 刷れるかどうかではなく、float32 の頂点座標が 0 や Inf に潰れないための範囲
const (
	minDimMM = 0.1
	maxDimMM = 1000.0
)

// Params はプレートの寸法。BaseMM は 1 色目の土台の厚さ、RaiseMM は 2 色目の盛り上げの高さ
type Params struct {
	WidthMM  float64
	HeightMM float64
	BaseMM   float64
	RaiseMM  float64
}

// Default は A1 mini でうまく刷れた値を返す
func Default() Params {
	return Params{WidthMM: 170, HeightMM: 100, BaseMM: 2.6, RaiseMM: 1.6}
}

// 警告コード。UI が文言に置き換える
const (
	WarnExceedsBed   = "exceeds_bed"
	WarnBaseTooThin  = "base_too_thin"
	WarnBaseTooThick = "base_too_thick"
)

// Parse は JSON のオブジェクトを読む。省略した項目は Default の値になる。
// JS の NaN は JSON.stringify で null になるので、null や綴りの誤りを既定値で黙って埋めずにエラーにする。
// encoding/json を使うと TinyGo の WASM が約 4 倍になる（TinyGo 0.42.0 で 0.25 MB → 1.08 MB）ので、この形だけを読む。
// 受け付ける範囲は encoding/json より狭く、エスケープを含むキーはエラーにする
func Parse(data []byte) (Params, error) {
	p := Default()
	fields := map[string]*float64{
		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,
	}
	r := reader{data: data}
	if err := r.object(func(key string) error {
		dst, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown key %q", key)
		}
		v, err := r.number(key)
		if err != nil {
			return err
		}
		*dst = v
		return nil
	}); err != nil {
		return Params{}, err
	}
	return p, nil
}

// Validate は範囲の外ならエラーを、刷れるが仕上がりが悪くなりそうなら警告コードを返す
func (p Params) Validate() (warnings []string, err error) {
	// NaN も弾くため、範囲の中にあることを肯定形で確かめる
	for _, f := range []struct {
		name string
		v    float64
	}{
		{"widthMm", p.WidthMM},
		{"heightMm", p.HeightMM},
		{"baseMm", p.BaseMM},
	} {
		if !(f.v >= minDimMM && f.v <= maxDimMM) {
			return nil, fmt.Errorf("%s must be between %g and %g mm: %g", f.name, minDimMM, maxDimMM, f.v)
		}
	}
	// 0 は盛り上げなし
	if !(p.RaiseMM == 0 || (p.RaiseMM >= minDimMM && p.RaiseMM <= maxDimMM)) {
		return nil, fmt.Errorf("raiseMm must be 0 or between %g and %g mm: %g", minDimMM, maxDimMM, p.RaiseMM)
	}
	warnings = []string{}
	if p.WidthMM > BedSizeMM || p.HeightMM > BedSizeMM {
		warnings = append(warnings, WarnExceedsBed)
	}
	if p.BaseMM < MinBaseMM {
		warnings = append(warnings, WarnBaseTooThin)
	}
	if p.BaseMM > MaxBaseMM {
		warnings = append(warnings, WarnBaseTooThick)
	}
	return warnings, nil
}
