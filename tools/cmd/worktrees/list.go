package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const worktreeCmd = "worktree"

type worktree struct {
	path, head string
	// refs/heads/ を除いた名前。detached と bare では空
	branch string
	// git は最初の checkout を必ず先頭に出す
	main, locked, prunable bool
}

func (w worktree) String() string {
	if w.branch == "" {
		return w.path
	}

	return w.path + "（" + w.branch + "）"
}

// 見るだけの git status が index を書き換えると、最後に使った時刻が変わるので止める
func (c *cleaner) git(ctx context.Context, dir string, args ...string) (string, error) {
	return c.command(ctx, gitCall(dir, args))
}

// 読めないディレクトリがあっても、git は警告を出すだけで、中を見ないまま成功で終わる
func (c *cleaner) gitFiles(ctx context.Context, dir string, args ...string) (string, error) {
	call := gitCall(dir, args)
	call.FailOnStderr = true

	return c.command(ctx, call)
}

func gitCall(dir string, args []string) command.Call {
	return command.Call{Dir: dir, Name: "git", Args: append([]string{"--no-optional-locks"}, args...)}
}

func (c *cleaner) list(ctx context.Context) ([]worktree, error) {
	out, err := c.git(ctx, c.root, worktreeCmd, "list", "--porcelain", "-z")
	if err != nil {
		return nil, fmt.Errorf("worktree の一覧を読めない: %w", err)
	}

	return parseWorktrees(out), nil
}

// 1 つの項目を NUL、worktree の間を空の項目で区切った形
func parseWorktrees(out string) []worktree {
	var list []worktree
	for item := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(item, " ")
		if key == worktreeCmd {
			list = append(list, worktree{path: value, main: len(list) == 0})

			continue
		}
		if len(list) == 0 {
			continue
		}
		w := &list[len(list)-1]
		switch key {
		case "HEAD":
			w.head = value
		case "branch":
			w.branch = strings.TrimPrefix(value, "refs/heads/")
		case "locked":
			w.locked = true
		case "prunable":
			w.prunable = true
		default:
		}
	}

	return list
}

var errGitDirs = errors.New("git dir の場所を読めない")

type gitDirs struct {
	// その worktree だけのもの
	own string
	// すべての worktree で共有するもの
	common string
}

func (c *cleaner) readGitDirs(ctx context.Context, dir string) (gitDirs, error) {
	out, err := c.git(ctx, dir, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return gitDirs{}, fmt.Errorf("%w: %w", errGitDirs, err)
	}
	own, common, ok := strings.Cut(command.TrimOutput(out), "\n")
	if !ok || strings.Contains(common, "\n") {
		return gitDirs{}, fmt.Errorf("%w: %q", errGitDirs, out)
	}

	return gitDirs{own: own, common: common}, nil
}
