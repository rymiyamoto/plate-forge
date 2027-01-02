package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const (
	makeWasmGC = "wasm-gc"
	gcWasm     = binDir + "/core-gc.wasm"
	gcJS       = binDir + "/wasm_exec-gc.js"
	// TinyGo は TINYGOROOT のパスごとに手元のキャッシュを作るので、実行するたびに変わる一時ディレクトリにはしない
	gcRoot   = binDir + "/tinygo-gc"
	gcSource = "src/runtime/gc_blocks.go"
)

var errGCSource = errors.New("TinyGo の " + gcSource + " が変わっていて書き換えられない。" +
	"tools/cmd/wasmtool/gc.go の editGC を今のバージョンに合わせる")

// 使用中のメモリを回収する誤りは、その瞬間に GC が走り、空いた場所が書き換わったときだけ形に出る。
// GC を 8 KiB の確保ごとに走らせ、解放したメモリをすぐ上書きして、誤りがあれば出やすくする。
// gcRuns は、この実装が使われたことを gc.mjs が確かめるための入口
func editGC(src string) (string, error) {
	for _, e := range []struct{ before, add, after string }{
		{"\n", "\tstressBlocks += neededBlocks\n\tif stressBlocks > 512 {\n\t\tstressBlocks = 0\n\t\trunGC()\n\t}\n",
			"\t// Acquire a range of free blocks.\n"},
		{"\t\t\tblock--\n", "\t\t\tif block.state() != blockStateFree {\n\t\t\t\t*(*[4]uint32)(block.pointer()) = " +
			"[4]uint32{0x01010101, 0x01010101, 0x01010101, 0x01010101}\n\t\t\t}\n", "\t\t\tblock.free()\n"},
	} {
		if n := strings.Count(src, e.before+e.after); n != 1 {
			return "", fmt.Errorf("%w: %q が %d か所", errGCSource, e.before+e.after, n)
		}
		src = strings.Replace(src, e.before+e.after, e.before+e.add+e.after, 1)
	}

	return src + "\nvar stressBlocks uintptr\n\n//export gcRuns\nfunc gcRuns() uint32 { return gcNumGC }\n", nil
}

func (b *builder) buildGC(ctx context.Context, _ options) int {
	var tinygoroot, js string

	return b.stages(ctx, []stage{
		{title: "置き場所にシンボリックリンクが無い（" + gcRoot + "）", do: func() error { return b.noLink(gcRoot) }},
		b.findTinygo(ctx, &tinygoroot, &js),
		{title: "GC の実装だけを差し替えた TinyGo を組み立てる（" + gcRoot + "）", do: func() error {
			if err := errors.Join(b.removeGCRoot(), b.mkdir(gcRoot)); err != nil {
				return err
			}

			return linkTinygo(tinygoroot, b.abs(gcRoot))
		}},
		{title: "TinyGo でビルドする（" + gcWasm + "）", do: func() error {
			return b.tinygoBuild(ctx, gcWasm, []string{"TINYGOROOT=" + b.abs(gcRoot)}, "-tags", "gccheck")
		}},
		{title: "wasm_exec.js をコピーする（" + gcJS + "）", do: func() error { return putJS(js, b.abs(gcJS)) }},
	}, binDir+" に core-gc.wasm と wasm_exec-gc.js を作った")
}

// 中のリンクはたどらずに消す（元の TinyGo は残る）
func (b *builder) removeGCRoot() error {
	if err := os.RemoveAll(b.abs(gcRoot)); err != nil {
		return fmt.Errorf("組み立てた TinyGo を消せない: %w", err)
	}

	return nil
}

// TinyGo は src の下のディレクトリへのリンクをファイルとして扱うので、ディレクトリは作り、ファイルだけをリンクにする
func linkTinygo(from, to string) error {
	src := os.DirFS(from)
	content, err := fs.ReadFile(src, gcSource)
	if err != nil {
		return fmt.Errorf("TinyGo の GC の実装を読めない: %w", err)
	}
	edited, err := editGC(string(content))
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return fmt.Errorf("置き場所を開けない: %w", err)
	}
	err = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || p == ".":
			return err
		case d.IsDir():
			return root.Mkdir(p, dirPerm)
		case p == gcSource:
			return root.WriteFile(p, []byte(edited), filePerm)
		default:
			return root.Symlink(filepath.Join(from, p), p)
		}
	})
	if err = errors.Join(err, root.Close()); err != nil {
		return fmt.Errorf("TinyGo を組み立てられない: %w", err)
	}

	return nil
}

func (b *builder) checkGC(ctx context.Context, _ options) int {
	return b.stages(ctx, []stage{
		b.builtStage(makeWasmGC, gcWasm, gcJS),
		b.freshStage(makeWasmGC, gcWasm),
		b.builtStage(makeWasmStd, stdWasm, stdJS),
		b.freshStage(makeWasmStd, stdWasm),
		{title: "GC を頻繁に走らせても、標準の Go と同じ形になる", do: func() error {
			_, err := b.command(ctx, command.Call{
				Dir: b.root, Name: b.tool, Stream: true,
				Args: []string{coreDir + "/cmd/wasm/gc.mjs", gcJS, gcWasm, stdJS, stdWasm},
			})

			return err
		}},
	}, gcWasm+" は使用中のメモリを回収していない")
}
