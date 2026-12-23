//go:build js && wasm && gccheck

package main

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

// golangci-lint の unused は go:wasmexport を呼び出しに数えない
var _ = gcProbe

// リンク時のインライン化を止めないと使用中のメモリを回収される形（外の変数を append で伸ばすクロージャ）を、
// 直さずに残した見張り。配るコードはこの形を避けていて、フラグが効かなくなっても形が変わらない。
// 壊れるかはインライン化の判断しだいで、append を 1 つにするだけでも壊れなくなる。
// 書き換えるときは、フラグを外したビルドで壊れることを確かめる
//
//go:wasmexport gcProbe
func gcProbe(rounds int32) int32 {
	const sizes = 120
	broken := int32(0)
	for i := range rounds {
		// 同じ大きさを繰り返すと、GC がいつも同じところで走り、危ない append に重ならないことがある
		if !intact(grow(int(i)%sizes + 1)) {
			broken++
		}
	}
	return broken
}

func grow(n int) outline.Ring {
	ring := outline.Ring{probePoint(0)}
	push := func(p, q outline.Point) {
		ring = append(ring, p)
		ring = append(ring, q)
	}
	for i := 1; i <= n; i += 2 {
		push(probePoint(i), probePoint(i+1))
	}
	return ring
}

func intact(ring outline.Ring) bool {
	for i, p := range ring {
		if p != probePoint(i) {
			return false
		}
	}
	return true
}

func probePoint(i int) outline.Point {
	return outline.Point{X: float64(i), Y: float64(-i)}
}
