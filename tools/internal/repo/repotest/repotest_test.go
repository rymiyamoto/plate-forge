package repotest_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/repo"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

func TestNewRoot(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	got, err := repo.Root(filepath.Join(root, "tools"))
	if err != nil || got != root {
		t.Errorf("repo.Root() = %q, %v, want %q", got, err, root)
	}
	// ほかの利用者には開けない（umask で削られることはあっても、足されることはない）
	for name, want := range map[string]fs.FileMode{"packages": 0o750, "Makefile": 0o600} {
		st, err := os.Stat(filepath.Join(root, name))
		if err != nil || st.Mode().Perm()&^want != 0 || st.Mode().Perm()&0o700 != want&0o700 {
			t.Errorf("%s のモード = %v, %v, want %v", name, st.Mode(), err, want)
		}
	}
}

// 作れないときに止めることを、Fatal を覚えるだけのフェイクで確かめる
type recordTB struct {
	testing.TB

	dir     string
	helpers int
	fatals  []string
}

func (r *recordTB) TempDir() string { return r.dir }
func (r *recordTB) Helper()         { r.helpers++ }
func (r *recordTB) Fatal(args ...any) {
	r.fatals = append(r.fatals, fmt.Sprint(args...))
}

func TestNewRootFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 一時ディレクトリに先に置くファイル
		file       string
		wantFatals int
	}{
		// packages がファイルなので packages/core を作れず、その中の go.mod も書けない
		{name: "途中がファイル", file: "packages", wantFatals: 2},
		// Makefile の場所がディレクトリだと書けない
		{name: "置く場所がディレクトリ", file: "Makefile/x", wantFatals: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			p := filepath.Join(dir, filepath.FromSlash(tt.file))
			if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			r := &recordTB{TB: t, dir: dir}
			if got := repotest.NewRoot(r); got != dir {
				t.Errorf("NewRoot() = %q, want %q", got, dir)
			}
			if len(r.fatals) != tt.wantFatals || r.helpers != 1 {
				t.Errorf("Fatal %d 回 %q・Helper %d 回, want %d 回・1 回", len(r.fatals), r.fatals, r.helpers, tt.wantFatals)
			}
		})
	}
}
