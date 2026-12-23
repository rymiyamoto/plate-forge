package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// mkdir -p で作った途中のディレクトリは、前からあったものと区別できないので残す
func (b *builder) clean(ctx context.Context, o options) int {
	return b.stages(ctx, []stage{
		{title: "置き場所にシンボリックリンクが無い（" + o.dir + "・" + binDir + "）", do: func() error {
			if err := b.noLink(o.dir); err != nil {
				return err
			}

			return b.noLink(binDir)
		}},
		{title: "成果物を消す", do: func() error {
			files := []string{
				stdWasm, stdJS, stdJS + tmpSuffix, gcWasm, gcJS, gcJS + tmpSuffix,
				o.dir + "/core.wasm", o.dir + "/wasm_exec.js", o.dir + "/wasm_exec.js" + tmpSuffix,
			}
			errs := make([]error, len(files))
			for i, f := range files {
				errs[i] = removeFile(b.abs(f))
			}

			return errors.Join(b.removeGCRoot(), errors.Join(errs...))
		}},
		{title: "空になった置き場所を消す（" + o.dir + "・" + binDir + "）", do: func() error {
			return errors.Join(b.removeEmptyDir(o.dir), b.removeEmptyDir(binDir))
		}},
	}, "WASM の成果物を消した")
}

// ディレクトリでなければ（[ -d ] と同じくリンクの先を見る）何もしない
func (b *builder) removeEmptyDir(rel string) error {
	st, err := os.Stat(b.abs(rel))
	if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir() {
		return nil
	}
	if err != nil {
		return fmt.Errorf("置き場所を確かめられない: %w", err)
	}
	entries, err := os.ReadDir(b.abs(rel))
	if err != nil {
		return fmt.Errorf("置き場所を読めない: %w", err)
	}
	if len(entries) == 0 {
		if err := os.Remove(b.abs(rel)); err != nil {
			return fmt.Errorf("置き場所を消せない: %w", err)
		}
	}

	return nil
}
