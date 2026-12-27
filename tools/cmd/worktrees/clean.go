package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

type cleaner struct {
	root string
	// いま実行している worktree のもの
	dirs    gitDirs
	now     func() time.Time
	command command.Func
	p       *ui.Printer
	out     io.Writer
	dryRun  bool
}

// lefthook は成功したジョブの出力を見せないので、自動で消したものはここから探す。共有の git dir に置く
const (
	logFile = "worktree-clean.log"
	logPerm = 0o600
)

func (c *cleaner) log(line string) error {
	f, err := os.OpenFile(filepath.Join(c.dirs.common, logFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, logPerm)
	if err != nil {
		return fmt.Errorf("記録を開けない: %w", err)
	}
	_, err = fmt.Fprintf(f, "%s %s\n", c.now().Format(time.RFC3339), line)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("記録を書けない: %w", err)
	}

	return nil
}

func (c *cleaner) fail(msg string) {
	c.p.Fail(msg)
	if !c.dryRun {
		// 画面には出しているので、記録に書けなくても続ける
		_ = c.log("失敗: " + msg)
	}
}

func (c *cleaner) clean(ctx context.Context) int {
	list, err := c.list(ctx)
	if err != nil {
		c.fail(err.Error())

		return 1
	}
	code := 0
	for _, w := range list {
		if ctx.Err() != nil {
			c.fail("時間切れか中断で止めた。残りは次に調べる")

			return 1
		}
		reason, err := c.cleanOne(ctx, w)
		if err != nil {
			c.fail(err.Error())
			code = 1
			// 聞けないものを worktree の数だけ待たない
			if errors.Is(err, errPulls) {
				return code
			}
		}
		if reason != "" {
			_, _ = fmt.Fprintf(c.out, "残す: %s: %s\n", w, reason)
		}
	}

	return code
}

// 残したなら理由を、消せなかったならエラーを返す
func (c *cleaner) cleanOne(ctx context.Context, w worktree) (string, error) {
	if reason := c.keepReason(ctx, w); reason != "" {
		return reason, nil
	}
	pulls, err := c.pulls(ctx, w.branch)
	if err != nil {
		return "", err
	}
	number, reason := merged(pulls, w)
	if reason != "" {
		return reason, nil
	}
	line := fmt.Sprintf("%s %s %s PR #%d", w.path, w.branch, w.head, number)
	if c.dryRun {
		_, _ = fmt.Fprintf(c.out, "消せる: %s\n", line)

		return "", nil
	}
	// PR を聞いている間に使われ始めたかもしれない
	if reason := c.changedReason(ctx, w); reason != "" {
		return reason, nil
	}

	return "", c.remove(ctx, w, line)
}

func (c *cleaner) changedReason(ctx context.Context, w worktree) string {
	list, err := c.list(ctx)
	if err != nil {
		return "消す前に確かめ直せない: " + err.Error()
	}
	if !slices.Contains(list, w) {
		return "調べている間に変わった"
	}

	return c.keepReason(ctx, w)
}

func (c *cleaner) remove(ctx context.Context, w worktree, line string) error {
	// 途中で止めると中身が半分だけ消えた worktree が残るので、始めたら終わるまで待つ
	ctx = context.WithoutCancel(ctx)
	// 途中で落ちても戻せるよう、消す前に書く
	if err := c.log("消す: " + line); err != nil {
		return fmt.Errorf("%sを消さない: %w", w, err)
	}
	if _, err := c.git(ctx, c.root, worktreeCmd, "remove", "--", w.path); err != nil {
		return fmt.Errorf("%sを消せない: %w", w, err)
	}
	if err := c.removeBranch(ctx, w); err != nil {
		return fmt.Errorf("%sの worktree は消したが、ブランチを消せない: %w", w, err)
	}
	c.p.Succeed("消した: " + line)

	return nil
}

var errMoved = errors.New("ブランチの指すコミットが変わった")

func (c *cleaner) removeBranch(ctx context.Context, w worktree) error {
	out, err := c.git(ctx, c.root, "rev-parse", "--verify", "refs/heads/"+w.branch)
	if err != nil {
		return fmt.Errorf("ブランチを読めない: %w", err)
	}
	if head := command.TrimOutput(out); head != w.head {
		return fmt.Errorf("%w: %s", errMoved, head)
	}
	if _, err := c.git(ctx, c.root, "branch", "-D", "--", w.branch); err != nil {
		return fmt.Errorf("git branch -D: %w", err)
	}

	return nil
}
