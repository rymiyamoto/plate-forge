package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// 変異で途中で落ちたテストは、権限を落としたディレクトリを戻さずに残すことがあるので、権限を付けてから消す
func removeAll(dir string) error {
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
	// WalkDir は中を読む前に呼ぶので、読めないディレクトリもここで権限を付ければたどれる
	walked := fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		// 最上位の情報を読めないとき
		if d == nil {
			return err
		}
		if d.IsDir() {
			return root.Chmod(p, dirPerm)
		}

		return nil
	})

	return errors.Join(walked, root.Close())
}
