// Package plate builds the meshes of a two-colour plate.
// It must stay free of syscall/js so that it can be tested with standard Go
// and compiled to WebAssembly with TinyGo.
package plate

import (
	"errors"
	"fmt"
)

// Printer limits and recommended values (Bambu Lab A1 mini).
const (
	BedSizeMM         = 180.0
	MinBaseMM         = 2.4
	MaxBaseMM         = 3.0
	MinJapaneseTextMM = 6.0
)

// Params is the JSON input of Generate.
type Params struct {
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
	// BaseMM is the thickness of the base (first colour).
	BaseMM float64 `json:"baseMm"`
	// RaiseMM is the height of lines and text on top of the base (second colour).
	RaiseMM float64 `json:"raiseMm"`
}

// DefaultParams returns the values that have worked on the A1 mini.
func DefaultParams() Params {
	return Params{WidthMM: 170, HeightMM: 100, BaseMM: 2.6, RaiseMM: 1.6}
}

// Warning codes. The UI maps them to localized messages.
const (
	WarnExceedsBed   = "exceeds_bed"
	WarnBaseTooThin  = "base_too_thin"
	WarnBaseTooThick = "base_too_thick"
)

// Validate returns an error for impossible values and warning codes for
// values that can be printed but are likely to give a poor result.
func (p Params) Validate() (warnings []string, err error) {
	if p.WidthMM <= 0 || p.HeightMM <= 0 {
		return nil, fmt.Errorf("plate size must be positive: %gx%g", p.WidthMM, p.HeightMM)
	}
	if p.BaseMM <= 0 {
		return nil, errors.New("base thickness must be positive")
	}
	if p.RaiseMM < 0 {
		return nil, errors.New("raise height must not be negative")
	}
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
