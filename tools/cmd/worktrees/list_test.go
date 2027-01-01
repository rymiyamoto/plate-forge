package main

import (
	"slices"
	"testing"
)

func TestParseWorktrees(t *testing.T) {
	t.Parallel()
	out := "worktree /r\x00bare\x00\x00" +
		"worktree /a b\nc\x00HEAD 1\x00branch refs/heads/feat/a\x00\x00" +
		"worktree /d\x00HEAD 2\x00detached\x00\x00" +
		"worktree /l\x00HEAD 3\x00branch refs/heads/l\x00locked 理由\x00\x00" +
		"worktree /p\x00HEAD 4\x00branch refs/heads/p\x00prunable gitdir file points to non-existent location\x00\x00"
	want := []worktree{
		{path: "/r", main: true},
		{path: "/a b\nc", head: "1", branch: "feat/a"},
		{path: "/d", head: "2"},
		{path: "/l", head: "3", branch: "l", locked: true},
		{path: "/p", head: "4", branch: "p", prunable: true},
	}
	if got := parseWorktrees(out); !slices.Equal(got, want) {
		t.Errorf("= %+v\nwant %+v", got, want)
	}
	if got := parseWorktrees("HEAD 1\x00"); got != nil {
		t.Errorf("worktree の前の項目 = %+v", got)
	}
}
