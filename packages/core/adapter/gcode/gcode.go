// Bambu Studio の「Layer change G-code」に足す行
package gcode

import (
	"strconv"

	"github.com/rymiyamoto/plate-forge/packages/core/domain/params"
)

// 色を替える層を刷る前に、フィラメントを替えられるよう一時停止する。layer_z の小数の誤差で外れないよう、
// 前後の層との中ほどではさむ
func PauseLine(c params.ColorChange) string {
	return "{if layer_z > " + mm(c.TopUM+c.TopUM-c.PitchUM) +
		" and layer_z < " + mm(c.TopUM+c.TopUM+c.PitchUM) + "}M400 U1{endif}"
}

// ピッチの半分が µm に収まらないことがあるので、0.5 µm を単位に受け取る
func mm(halfUM int64) string {
	const (
		perMM = 2000
		bits  = 64
	)
	return strconv.FormatFloat(float64(halfUM)/perMM, 'f', -1, bits)
}
