// リンク時のインライン化を止めるフラグ（tools/cmd/wasmtool/build.go の linkFlags）が効いているかを確かめるプローブ。
// GC の検査用のコアだけに入れるため、タグ gccheck の付いた
// packages/core/cmd/wasm/gcprobe.go だけが import する
package gcprobe

import "github.com/rymiyamoto/plate-forge/packages/core/domain/outline"

const sizes = 60

// 壊れた回数を返す
//
//go:wasmexport gcProbe
func Broken(rounds int32) int32 { return count(rounds, grow) }

func count(rounds int32, grow func(pairs int) outline.Ring) int32 {
	broken := int32(0)
	for i := range rounds {
		// 同じ大きさを繰り返すと、GC がいつも同じところで走り、危ない append に重ならないことがある
		if !intact(grow(int(i)%sizes + 1)) {
			broken++
		}
	}
	return broken
}

// リンク時のインライン化を止めないと使用中のメモリを回収される形（外の変数を append で伸ばすクロージャ）を、
// 直さずに残している。公開するコードはこの形を避けていて、フラグが効かなくなっても形が変わらない。
// 壊れるかはインライン化の判断しだいで、append を 1 つにするだけでも壊れなくなる。
// 書き換えるときは、フラグを外したビルドで壊れることを確かめる
func grow(pairs int) outline.Ring {
	ring := outline.Ring{point(0)}
	push := func(p, q outline.Point) {
		ring = append(ring, p)
		ring = append(ring, q)
	}
	for i := range pairs {
		first := i + i + 1
		push(point(first), point(first+1))
	}
	return ring
}

func intact(ring outline.Ring) bool {
	for i, p := range ring {
		if p != point(i) {
			return false
		}
	}
	return true
}

func point(i int) outline.Point {
	return outline.Point{X: float64(i), Y: float64(-i)}
}
