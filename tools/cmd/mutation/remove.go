package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// 変異で途中で落ちたテストは、権限を落としたディレクトリを戻さずに残すことがあるので、消せなければ権限を付けて消し直す
func removeAll(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	granted := grantDirs(dir)
	if err := os.RemoveAll(dir); err != nil {
		return errors.Join(err, granted)
	}

	return nil
}

// リンクの先（dir の外）の権限を変えないよう、os.Root の中だけでたどる
func grantDirs(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("権限を付けられない: %w", err)
	}
	defer func() { _ = root.Close() }()
	// WalkDir は中を読む前に呼ぶので、読めないディレクトリもここで権限を付ければたどれる
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}

		return root.Chmod(p, dirPerm)
	})
	if err != nil {
		return fmt.Errorf("権限を付けられない: %w", err)
	}

	return nil
}
