package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRemoveAll(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 一時ディレクトリの中の、権限を落とすディレクトリ（深い順）。無ければ一時ディレクトリを作らない
		dirs []string
		perm os.FileMode
		// 一時ディレクトリを置くディレクトリの権限
		parent os.FileMode
		// エラーに入る文。無ければ消せる
		wantErr []string
	}{
		{name: "権限はそのまま", dirs: []string{"a"}, perm: 0o700, parent: 0o700},
		{name: "何もできない入れ子", dirs: []string{"a/b/c", "a/b", "a"}, perm: 0, parent: 0o700},
		{name: "読めるが書けない", dirs: []string{"a/b"}, perm: 0o500, parent: 0o700},
		{name: "もう無い", parent: 0o700},
		{name: "それでも消せない", dirs: []string{"a"}, perm: 0, parent: 0o500, wantErr: []string{"parent/tmp: permission denied"}},
		{
			name: "一時ディレクトリを開けない", dirs: []string{"."}, perm: 0, parent: 0o700,
			wantErr: []string{"parent/tmp: permission denied\n", "権限を付けられない: open"},
		},
		{
			name: "一時ディレクトリを開けても中をたどれない", dirs: []string{"."}, perm: 0o400, parent: 0o700,
			wantErr: []string{"parent/tmp", "\nstatat .: permission denied"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			parent := filepath.Join(t.TempDir(), "parent")
			tmp := filepath.Join(parent, "tmp")
			mkdir(t, parent)
			for _, d := range tt.dirs {
				mkdir(t, filepath.Join(tmp, d, "x"))
			}
			for _, d := range tt.dirs {
				chmod(t, filepath.Join(tmp, d), tt.perm)
			}
			chmod(t, parent, tt.parent)

			err := removeAll(tmp)
			if (err != nil) != (tt.wantErr != nil) {
				t.Fatalf("removeAll() = %v, want %q", err, tt.wantErr)
			}
			for _, w := range tt.wantErr {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("removeAll() = %v, want %q を含む", err, w)
				}
			}
			if _, err := os.Lstat(tmp); errors.Is(err, fs.ErrNotExist) != (tt.wantErr == nil) {
				t.Errorf("一時ディレクトリの Lstat = %v", err)
			}
		})
	}
}

func TestGrantDirs(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	tests := []struct {
		name, path string
		perm, want os.FileMode
	}{
		{name: "何もできない", path: "tmp/a", perm: 0, want: 0o700},
		{name: "その中", path: "tmp/a/b", perm: 0o500, want: 0o700},
		{name: "ファイル", path: "tmp/a/b/file", perm: 0o400, want: 0o400},
		{name: "リンクの先のディレクトリ", path: "outside", perm: 0o500, want: 0o500},
		{name: "リンクの先のファイル", path: "outside/file", perm: 0o400, want: 0o400},
	}
	writeFile(t, filepath.Join(base, "tmp", "a", "b", "file"), "", 0o600)
	writeFile(t, filepath.Join(base, "outside", "file"), "", 0o600)
	for link, to := range map[string]string{"dir": "outside", "link": "outside/file"} {
		if err := os.Symlink(filepath.Join(base, to), filepath.Join(base, "tmp", "a", link)); err != nil {
			t.Fatal(err)
		}
	}
	// 親の権限を先に落とすと、中のものを変えられない
	for _, tt := range slices.Backward(tests) {
		chmod(t, filepath.Join(base, tt.path), tt.perm)
	}
	if err := grantDirs(filepath.Join(base, "tmp")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			info, err := os.Stat(filepath.Join(base, tt.path))
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != tt.want {
				t.Errorf("権限 = %o, want %o", got, tt.want)
			}
		})
	}
}

func mkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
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
