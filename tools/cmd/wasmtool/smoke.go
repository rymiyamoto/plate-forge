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

// 古いときに実行させる make のターゲット
const (
	makeWasm    = "wasm"
	makeWasmStd = "wasm-std"
)

// smoke・smoke-std はビルドしない（make wasm smoke のように並べる）
func (b *builder) smoke(ctx context.Context, o options) int {
	return b.smokeFiles(ctx, o.dir+"/wasm_exec.js", o.dir+"/core.wasm", makeWasm)
}

func (b *builder) smokeStd(ctx context.Context, _ options) int {
	return b.smokeFiles(ctx, stdJS, stdWasm, makeWasmStd)
}

var (
	errNotBuilt = errors.New("成果物が無い")
	errStale    = errors.New("packages/core のソースより古い")
)

// 古さを知らせるときに挙げるファイルの数。git checkout の直後などはすべてが新しくなり、並べても読めない
const staleShown = 5

func (b *builder) smokeFiles(ctx context.Context, js, wasm, target string) int {
	return b.stages(ctx, []stage{
		b.builtStage(target, wasm, js),
		b.freshStage(target, wasm),
		{title: "Node で入口を確かめる", do: func() error {
			_, err := b.command(ctx, command.Call{
				Dir: b.root, Name: b.tool, Args: []string{coreDir + "/cmd/wasm/smoke.mjs", js, wasm}, Stream: true,
			})

			return err
		}},
	}, wasm+" の入口は動いた")
}

func (b *builder) builtStage(target string, files ...string) stage {
	return stage{title: "成果物がある（" + strings.Join(files, "・") + "）", do: func() error {
		for _, f := range files {
			if st, err := os.Stat(b.abs(f)); err != nil || !st.Mode().IsRegular() {
				return fmt.Errorf("%w: %s。先に make %s を実行する", errNotBuilt, f, target)
			}
		}

		return nil
	}}
}

func (b *builder) freshStage(target, wasm string) stage {
	return stage{title: "packages/core のソースより新しい", do: func() error {
		newer, err := b.newerSources(wasm)
		if err != nil {
			return err
		}
		if len(newer) == 0 {
			return nil
		}
		shown := newer[:min(len(newer), staleShown)]
		if rest := len(newer) - len(shown); rest > 0 {
			shown = append(shown, fmt.Sprintf("ほか %d 件", rest))
		}

		return fmt.Errorf("%s が %w。先に make %s を実行する。新しいもの:\n%s", wasm, errStale, target, strings.Join(shown, "\n"))
	}}
}

// find -newer と同じく mtime だけを見る。ディレクトリも数えるので、packages/core の下でファイルを
// 足したり消したりしても古いとみなす。シンボリックリンクはたどらず、リンクそのものの時刻を見る
func (b *builder) newerSources(ref string) ([]string, error) {
	st, err := os.Lstat(b.abs(ref))
	if err != nil {
		return nil, fmt.Errorf("成果物の時刻を読めない: %w", err)
	}
	var newer []string
	err = filepath.WalkDir(b.abs(coreDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !isSource(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("時刻を読めない: %w", err)
		}
		if info.ModTime().After(st.ModTime()) {
			newer = append(newer, b.rel(p))
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("packages/core を読めない: %w", err)
	}

	return newer, nil
}

// WalkDir が root の下で見つけたものだけを渡すので、前を落とすだけでよい
func (b *builder) rel(p string) string {
	return filepath.ToSlash(strings.TrimPrefix(p, b.root+string(filepath.Separator)))
}

func isSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") || name == "go.mod" || name == "go.sum"
}
