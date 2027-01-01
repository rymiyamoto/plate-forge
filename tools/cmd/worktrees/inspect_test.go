package main

import (
	"testing"
)

func TestListedReason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		w    worktree
		want string
	}{
		{name: "調べる", w: worktree{branch: "a"}},
		{name: "最初の checkout", w: worktree{branch: "a", main: true}, want: "最初の checkout"},
		{name: "lock", w: worktree{branch: "a", locked: true}, want: "lock されている"},
		{
			name: "ディレクトリが無い", w: worktree{branch: "a", prunable: true},
			want: "ディレクトリが無い（git worktree prune で一覧から消せる）",
		},
		{name: "detached", w: worktree{}, want: "ブランチを指していない"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := listedReason(tt.w); got != tt.want {
				t.Errorf("= %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrunableReason(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	left := ".git が無く、中身だけが残っている。要るものが無ければ " + dir + " を消し、git worktree prune"
	tests := []struct {
		name string
		w    worktree
		want string
	}{
		{name: "無い", w: worktree{path: dir + "/x"}, want: "ディレクトリが無い（git worktree prune で一覧から消せる）"},
		{name: "残っている", w: worktree{path: dir, branch: "a"}, want: left + " を実行する。ブランチ a は、コミットがマージ済みか push 済みかを確かめてから消す"},
		{name: "detached が残っている", w: worktree{path: dir}, want: left + " を実行する"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := prunableReason(tt.w); got != tt.want {
				t.Errorf("= %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRebuildable(t *testing.T) {
	t.Parallel()
	tests := map[string]bool{
		"bin/wasm/core.wasm":                    true,
		"bin/trial-print/stand.stl":             false,
		"x/bin/wasm/core.wasm":                  false,
		"apps/web/public/wasm/wasm_exec.js":     true,
		"apps/web/public/a.wasm":                false,
		"apps/web/.cloudflare/output/a":         true,
		"apps/web/.cloudflare/types/index.d.ts": true,
		"apps/web/.cloudflare/state/v3/d1/a":    false,
		"apps/web/reports/a":                    true,
		"apps/web/.stryker-tmp/a":               true,
		"apps/web/test-results/a":               true,
		"apps/web/playwright-report/a":          true,
		"apps/web/blob-report/a":                true,
		"apps/web/node_modules/a/.env":          true,
		"apps/web/node_modules/a/":              false,
		"node_modules/a":                        false,
		"apps/.DS_Store":                        true,
		"packages/core/.gomu_history.json":      true,
		"mutation-report.txt":                   true,
		"tools/mutation-report.json":            true,
		"apps/web/.dev.vars":                    false,
		".env":                                  false,
		".env.local":                            false,
		"mise.local.toml":                       false,
		".claude/worktrees/a/":                  false,
		"debug.log":                             false,
	}
	for file, want := range tests {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			if got := rebuildable(file); got != want {
				t.Errorf("= %t, want %t", got, want)
			}
		})
	}
}
