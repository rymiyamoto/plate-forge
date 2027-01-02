package repo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var errNotRoot = errors.New("リポジトリの最上位で実行する（make -C <repo>）")

// make でも手動で実行する go -C tools run でも tools/ で動くので、今いる tools/ の親を最上位とみなし、
// Makefile（シンボリックリンクでないもの）と 2 つの go.mod があることで確かめる
func Root(cwd string) (string, error) {
	root := filepath.Dir(cwd)
	if !isFile(os.Lstat, filepath.Join(root, "Makefile")) ||
		!isFile(os.Stat, filepath.Join(root, "packages", "core", "go.mod")) ||
		!isFile(os.Stat, filepath.Join(root, "tools", "go.mod")) {
		return "", fmt.Errorf("%w: %s", errNotRoot, root)
	}

	return root, nil
}

// go.mod はシェルの [ -f ] と同じくリンクの先を見る（os.Stat）。Makefile はリンクを通さない（os.Lstat）
func isFile(stat func(string) (os.FileInfo, error), p string) bool {
	st, err := stat(p)

	return err == nil && st.Mode().IsRegular()
}
