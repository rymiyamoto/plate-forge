// tools/cmd の道具のテストで使う、リポジトリの最上位に見える一時のディレクトリ
package repotest

import (
	"os"
	"path/filepath"
	"testing"
)

const (
	dirPerm  = 0o750
	filePerm = 0o600
)

// Makefile と 2 つの go.mod だけを置き、repo.Root が最上位とみなす場所を作る
func NewRoot(tb testing.TB) string {
	tb.Helper()
	root := tb.TempDir()
	for _, f := range []string{"Makefile", "packages/core/go.mod", "tools/go.mod"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), dirPerm); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(p, nil, filePerm); err != nil {
			tb.Fatal(err)
		}
	}

	return root
}
