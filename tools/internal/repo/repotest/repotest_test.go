package repotest_test

import (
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
}
