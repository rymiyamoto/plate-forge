package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveAll(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 一時の場所の中の、権限を落とすディレクトリ（深い順）
		dirs []string
		perm os.FileMode
		// 一時の場所を置くディレクトリの権限
		parent  os.FileMode
		wantErr error
	}{
		{name: "権限はそのまま", dirs: []string{"a"}, perm: 0o700, parent: 0o700},
		{name: "何もできない入れ子", dirs: []string{"a/b/c", "a/b", "a"}, perm: 0, parent: 0o700},
		{name: "読めるが書けない", dirs: []string{"a/b"}, perm: 0o500, parent: 0o700},
		{name: "それでも消せない", dirs: []string{"a"}, perm: 0, parent: 0o500, wantErr: fs.ErrPermission},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			parent, outside := filepath.Join(base, "parent"), filepath.Join(base, "outside")
			tmp := filepath.Join(parent, "tmp")
			for _, d := range append([]string{outside}, joinAll(tmp, tt.dirs)...) {
				if err := os.MkdirAll(filepath.Join(d, "x"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(outside, filepath.Join(tmp, tt.dirs[0], "link")); err != nil {
				t.Fatal(err)
			}
			chmod(t, outside, 0o500)
			for _, d := range joinAll(tmp, tt.dirs) {
				chmod(t, d, tt.perm)
			}
			chmod(t, parent, tt.parent)

			if err := removeAll(tmp); !errors.Is(err, tt.wantErr) {
				t.Errorf("removeAll() = %v, want %v", err, tt.wantErr)
			}
			if _, err := os.Lstat(tmp); errors.Is(err, fs.ErrNotExist) != (tt.wantErr == nil) {
				t.Errorf("一時の場所の Lstat = %v", err)
			}
			checkPerm(t, outside, 0o500)
			checkPerm(t, parent, tt.parent)
			if _, err := os.Stat(filepath.Join(outside, "x")); err != nil {
				t.Errorf("外の中身: %v", err)
			}
		})
	}
}

func joinAll(base string, names []string) []string {
	paths := make([]string, 0, len(names))
	for _, n := range names {
		paths = append(paths, filepath.Join(base, n))
	}

	return paths
}

// 失敗しても t.TempDir が消せるように戻す
func chmod(t *testing.T, p string, perm os.FileMode) {
	t.Helper()
	if err := os.Chmod(p, perm); err != nil {
		t.Fatal(err)
	}
	writable := perm | 0o700
	t.Cleanup(func() { _ = os.Chmod(p, writable) })
}

func checkPerm(t *testing.T, p string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != want {
		t.Errorf("%s の権限 = %o, want %o", p, info.Mode().Perm(), want)
	}
}
