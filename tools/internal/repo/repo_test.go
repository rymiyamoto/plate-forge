package repo_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/repo"
)

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

// 中身が "file" ならファイル、"dir" ならディレクトリ、"link:<先>" ならリンク、空なら置かない
func makeTree(t *testing.T, root string, tree map[string]string) {
	t.Helper()
	for name, kind := range tree {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		var err error
		switch {
		case kind == "file":
			err = os.WriteFile(p, nil, 0o600)
		case kind == "dir":
			err = os.Mkdir(p, 0o750)
		case strings.HasPrefix(kind, "link:"):
			err = os.Symlink(strings.TrimPrefix(kind, "link:"), p)
		default:
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestRoot(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 置くもの。"file" か "dir" か "link:<先>"
		tree map[string]string
		ok   bool
	}{
		{name: "最上位", ok: true},
		{name: "Makefile が無い", tree: map[string]string{"Makefile": ""}},
		{name: "Makefile がディレクトリ", tree: map[string]string{"Makefile": "dir"}},
		{name: "Makefile がリンク", tree: map[string]string{"Makefile": "link:real.mk", "real.mk": "file"}},
		{name: "packages/core/go.mod が無い", tree: map[string]string{"packages/core/go.mod": ""}},
		{name: "packages/core/go.mod がディレクトリ", tree: map[string]string{"packages/core/go.mod": "dir"}},
		{
			name: "packages/core/go.mod はリンクでもよい", ok: true,
			tree: map[string]string{"packages/core/go.mod": "link:real.mod", "packages/core/real.mod": "file"},
		},
		{name: "tools/go.mod が無い", tree: map[string]string{"tools/go.mod": ""}},
		{name: "tools/go.mod がディレクトリ", tree: map[string]string{"tools/go.mod": "dir"}},
		{
			name: "tools/go.mod はリンクでもよい", ok: true,
			tree: map[string]string{"tools/go.mod": "link:real.mod", "tools/real.mod": "file"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			tree := map[string]string{"Makefile": "file", "packages/core/go.mod": "file", "tools/go.mod": "file"}
			maps.Copy(tree, tt.tree)
			makeTree(t, root, tree)
			want, wantErr := root, ""
			if !tt.ok {
				want, wantErr = "", "リポジトリの最上位で実行する（make -C <repo>）: "+root
			}
			got, err := repo.Root(filepath.Join(root, "tools"))
			if got != want || errString(err) != wantErr {
				t.Errorf("Root() = %q, %v, want %q, %q", got, err, want, wantErr)
			}
		})
	}
}
