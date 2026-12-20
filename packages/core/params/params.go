// 単位はすべて mm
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

type Params struct {
	WidthMM  float64
	HeightMM float64
	BaseMM   float64 // 1 色目の土台の厚さ
	RaiseMM  float64 // 2 色目の盛り上げの高さ
}

// A1 mini でうまく刷れた値
const (
	defaultWidthMM  = 170.0
	defaultHeightMM = 100.0
	defaultBaseMM   = 2.6
	defaultRaiseMM  = 1.6
)

func Default() Params {
	return Params{WidthMM: defaultWidthMM, HeightMM: defaultHeightMM, BaseMM: defaultBaseMM, RaiseMM: defaultRaiseMM}
}

// 正しい入力は JSON.stringify で 200 バイトに満たない。巨大な入力を読み進めない
const maxParamsBytes = 4096

// UI が文言に置き換える
const (
	WarnExceedsBed   = "exceeds_bed"
	WarnBaseTooThin  = "base_too_thin"
	WarnBaseTooThick = "base_too_thick"
)

// JS の NaN は JSON.stringify で null になるので、null や綴りの誤りはエラーにする。
// encoding/json は TinyGo の WASM を約 4 倍にする（0.42.0 で 0.25 MB → 1.08 MB）ので使わない
func Parse(data []byte) (Params, error) {
	if len(data) > maxParamsBytes {
		return Params{}, fmt.Errorf("params must be at most %d bytes", maxParamsBytes)
	}
	p := Default()
	fields := map[string]*float64{
		"widthMm":  &p.WidthMM,
		"heightMm": &p.HeightMM,
		"baseMm":   &p.BaseMM,
		"raiseMm":  &p.RaiseMM,
	}
	r := reader{data: data}
	setField := func(key string) error {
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
		return Params{}, err
	}
	return p, nil
}

func (p Params) Validate() ([]string, error) {
	if err := p.checkRange(); err != nil {
		return nil, err
	}
	return p.warnings(), nil
}

func (p Params) checkRange() error {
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
			return fmt.Errorf("%s must be between %g and %g mm: %g", f.name, minDimMM, maxDimMM, f.v)
		}
	}
	// 0 は盛り上げなし
	if !(p.RaiseMM == 0 || (p.RaiseMM >= minDimMM && p.RaiseMM <= maxDimMM)) {
		return fmt.Errorf("raiseMm must be 0 or between %g and %g mm: %g", minDimMM, maxDimMM, p.RaiseMM)
	}
	return nil
}

// JS に null でなく空の配列で渡すため、警告がなくても空のスライスにする
func (p Params) warnings() []string {
	warnings := []string{}
	if p.WidthMM > BedSizeMM || p.HeightMM > BedSizeMM {
		warnings = append(warnings, WarnExceedsBed)
	}
	if p.BaseMM < MinBaseMM {
		warnings = append(warnings, WarnBaseTooThin)
	}
	if p.BaseMM > MaxBaseMM {
		warnings = append(warnings, WarnBaseTooThick)
	}
	return warnings
}
