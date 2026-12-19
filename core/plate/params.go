// Package plate は 2 色プレートのメッシュを作る。
// 標準 Go でテストし TinyGo で WASM にするため、syscall/js には依存させない
package plate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// 推奨値は Bambu Lab A1 mini で確かめたもの。単位は mm
const (
	BedSizeMM = 180.0
	MinBaseMM = 2.4
	MaxBaseMM = 3.0
)

// 寸法として受け付ける範囲（mm）。
// float32 にしたとき 0 や Inf に潰れないための安全な範囲で、刷れるかどうかは見ていない。
// 下限は、ノズル径（0.4 mm）より小さい寸法も受け付ける。盛り上げ（raiseMm）だけは 0（盛り上げなし）も受け付ける。
// 上限は、家庭用プリンターのベッド（A1 mini は 180 mm）より大きい値も受け付ける。
// 平面（幅・高さ）がベッドを超えると exceeds_bed で警告する。高さ方向（Z、A1 mini は 180 mm）のベッドの限界は見ない。
// 土台の厚さは MinBaseMM〜MaxBaseMM の外で別に警告し、盛り上げ（raiseMm）には警告がない
const (
	minDimMM = 0.1
	maxDimMM = 1000.0
)

// Params は Generate の入力。長さの単位はすべて mm
type Params struct {
	WidthMM  float64
	HeightMM float64
	// BaseMM は土台（1 色目）の厚さ
	BaseMM float64
	// RaiseMM は土台の上に盛り上げる線や文字（2 色目）の高さ
	RaiseMM float64
}

// DefaultParams は A1 mini でうまく刷れた値を返す
func DefaultParams() Params {
	return Params{WidthMM: 170, HeightMM: 100, BaseMM: 2.6, RaiseMM: 1.6}
}

// 警告コード。UI が各言語の文言に置き換える
const (
	WarnExceedsBed   = "exceeds_bed"
	WarnBaseTooThin  = "base_too_thin"
	WarnBaseTooThick = "base_too_thick"
	// SVG はまだ押し出していない。実装したら消す
	WarnSVGNotSupported = "svg_not_supported"
)

// ParseParams は JSON のオブジェクトを Params にする。省略した項目は DefaultParams の値になる。
//
// encoding/json の Unmarshal より厳しくしている。
// キー名の大文字小文字違い・知らないキー・重複キー・null の値・最上位が null や配列・後ろの余計なデータはエラーにする。
// JS の NaN や Infinity は JSON.stringify で null になるので、null を既定値にすると誤りに気づけないため
func ParseParams(data []byte) (Params, error) {
	p := DefaultParams()
	fields := map[string]*float64{
		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil {
		return Params{}, err
	} else if tok != json.Delim('{') {
		return Params{}, fmt.Errorf("params must be a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return Params{}, err
		}
		key, _ := tok.(string)
		dst, ok := fields[key]
		if !ok {
			return Params{}, fmt.Errorf("unknown key %q", key)
		}
		if seen[key] {
			return Params{}, fmt.Errorf("duplicate key %q", key)
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return Params{}, err
		}
		if string(raw) == "null" {
			return Params{}, fmt.Errorf("%s must be a number, got null", key)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return Params{}, fmt.Errorf("%s: %w", key, err)
		}
	}
	if _, err := dec.Token(); err != nil {
		return Params{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Params{}, fmt.Errorf("unexpected data after the JSON object")
	}
	return p, nil
}

// Validate は、ありえない値ならエラーを返し、刷れるが仕上がりが悪くなりそうな値なら警告コードを返す
func (p Params) Validate() (warnings []string, err error) {
	// 範囲の外と NaN を一度に弾くため、範囲の中にあることを肯定形で確かめる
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
	// 0 は盛り上げなし（土台だけ）。それ以外は下限を寸法の下限（minDimMM）とそろえる。
	// 極端に小さい値は float32 で 0 にも潰れる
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
