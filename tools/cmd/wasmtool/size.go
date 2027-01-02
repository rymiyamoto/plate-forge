package main

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// core.wasm の上限（バイト。1 KB = 1000 バイト）。小さな揺れでは落とさず、unicode の表が残ったとき
// （約 0.12 MB）のような増え方は落とす。見直し方は docs/development/conventions.md にある
const sizeLimit = 850_000

var (
	errEmpty  = errors.New("0 バイト（ビルドに失敗している）")
	errTooBig = errors.New("上限を超えた")
)

// smoke と同じくビルドしない
func (b *builder) size(ctx context.Context, o options) int {
	wasm := o.dir + "/core.wasm"
	var size int64
	code := b.runStages(ctx, []stage{
		b.builtStage(makeWasm, wasm),
		b.freshStage(makeWasm, wasm),
		{title: "大きさが上限を超えていない", do: func() error {
			st, err := os.Stat(b.abs(wasm))
			if err != nil {
				return fmt.Errorf("大きさを読めない: %w", err)
			}
			size = st.Size()

			return checkSize(wasm, size)
		}},
	})
	if code != 0 {
		return code
	}
	b.p.Succeed(fmt.Sprintf("%s は %d バイト（上限 %d バイト）", wasm, size, sizeLimit))

	return 0
}

func checkSize(wasm string, size int64) error {
	if size == 0 {
		return fmt.Errorf("%s が %w。make %s を再実行する", wasm, errEmpty, makeWasm)
	}
	if size > sizeLimit {
		return fmt.Errorf("%s が%w: %d バイト（上限 %d バイト、超えた量 %d バイト）\n"+
			"意図した増加なら tools/cmd/wasmtool/size.go の sizeLimit を上げる\n"+
			"意図していなければ、packages/core の import の順（cmd/wasm/main.go の _ \"bytes\" など）と増えた依存を疑う",
			wasm, errTooBig, size, sizeLimit, size-sizeLimit)
	}

	return nil
}
