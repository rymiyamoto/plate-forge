// Package plate はプレートの各色の立体を組み立てる。
// 標準 Go でテストし TinyGo で WASM にするため、syscall/js には依存させない
package plate

import (
	"github.com/rymiyamoto/plate-forge/core/mesh"
	"github.com/rymiyamoto/plate-forge/core/params"
)

// Part はプレートの 1 色分の立体
type Part struct {
	Name string
	// Filament は 1 始まり。Bambu Studio の 3MF でパーツに割り当てる extruder 番号に合わせている
	Filament int
	// Positions はインデックスなしの三角形の並び（頂点ごとに x, y, z、単位は mm）。
	// Z が上・底面が z=0・単位 mm・三角形は外から見て反時計回り、は 3MF と同じ。
	// xy の中心を原点にしているので、3MF に書くときは build の transform で正の象限へ動かす。
	// three.js の既定は Y が上なので、表示する側で向きを変える（回転で変える。y と z を入れ替えるだけだと鏡映になり、表裏が逆になる）。
	// 反時計回りが表面なのは three.js も同じ
	Positions []float32
}

const PartBase = "base"

// WarnSVGNotSupported は、SVG をまだ押し出していないことを表す警告コード。実装したら消す
const WarnSVGNotSupported = "svg_not_supported"

// Result は Generate の出力。Warnings は警告がなければ空（nil ではない）
type Result struct {
	Parts    []Part
	Warnings []string
}

// Generate はプレートのメッシュを作る。
//
// TODO: 土台の上にロゴ（SVG）と文字を押し出す。
// 今は UI からプレビューまでの流れを通すため、土台だけを作る
func Generate(p params.Params, svg []byte) (Result, error) {
	warnings, err := p.Validate()
	if err != nil {
		return Result{}, err
	}
	if len(svg) > 0 {
		warnings = append(warnings, WarnSVGNotSupported)
	}
	base := Part{
		Name:      PartBase,
		Filament:  1,
		Positions: mesh.Box(-p.WidthMM/2, -p.HeightMM/2, 0, p.WidthMM/2, p.HeightMM/2, p.BaseMM),
	}
	return Result{Parts: []Part{base}, Warnings: warnings}, nil
}
