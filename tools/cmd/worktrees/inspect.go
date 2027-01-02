package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 使用中の作業を消さないための猶予
const idle = 24 * time.Hour

// 残す理由を返す。消してよければ空。PR はネットに聞くので、ここでは見ない
func (c *cleaner) keepReason(ctx context.Context, w worktree) string {
	if reason := listedReason(w); reason != "" {
		return reason
	}
	checks := []func(context.Context, worktree) (string, error){c.gitDirReason, c.filesReason, c.processReason}
	for _, check := range checks {
		reason, err := check(ctx, w)
		if err != nil {
			return "調べられない: " + err.Error()
		}
		if reason != "" {
			return reason
		}
	}

	return ""
}

func listedReason(w worktree) string {
	switch {
	case w.main:
		return "最初の checkout"
	case w.locked:
		return "lock されている"
	case w.prunable:
		return prunableReason(w)
	case w.branch == "":
		return "ブランチを指していない"
	default:
		return ""
	}
}

// 消している途中で止まると、.git と登録だけが食い違って中身とブランチが残る。prune は中身もブランチも消さない
func prunableReason(w worktree) string {
	if _, err := os.Lstat(w.path); errors.Is(err, fs.ErrNotExist) {
		return "ディレクトリが無い（git worktree prune で一覧から消せる）"
	}
	reason := ".git が無く、中身だけが残っている。要るものが無ければ " + w.path + " を消し、git worktree prune"
	if w.branch != "" {
		return reason + " を実行する。ブランチ " + w.branch + " は、コミットがマージ済みか push 済みかを確かめてから消す"
	}

	return reason + " を実行する"
}

// 途中で止まっている操作の印と、いま動いている git の lock
func busyFiles() []string {
	return []string{
		"rebase-merge", "rebase-apply", "sequencer", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG",
		"index.lock", "HEAD.lock",
	}
}

func (c *cleaner) gitDirReason(ctx context.Context, w worktree) (string, error) {
	dirs, err := c.readGitDirs(ctx, w.path)
	if err != nil {
		return "", err
	}
	if dirs.own == c.dirs.own {
		return "いま実行している worktree", nil
	}
	// worktree の .git が壊れていると、git は外側のリポジトリを答える
	if filepath.Dir(dirs.own) != filepath.Join(c.dirs.common, "worktrees") {
		return "git dir がこのリポジトリの worktree のものでない: " + dirs.own, nil
	}
	entries, err := os.ReadDir(dirs.own)
	if err != nil {
		return "", fmt.Errorf("git dir を読めない: %w", err)
	}
	for _, e := range entries {
		if slices.Contains(busyFiles(), e.Name()) {
			return "git の操作の途中（" + e.Name() + "）", nil
		}
	}
	used, err := lastUsed(dirs.own)
	if err != nil {
		return "", err
	}
	if c.now().Sub(used) < idle {
		return "最後に git を使ってから 24 時間たっていない（" + used.In(c.now().Location()).Format("2006-01-02 15:04") + "）", nil
	}

	return "", nil
}

// git dir の中のファイルでいちばん新しい更新時刻。
// add と commit は index、switch は HEAD、fetch は FETCH_HEAD と、操作ごとに
// 書くファイルが違うので、すべてを見る。git log や diff では変わらず、git status と
// git gc では新しくなることがあるが、残す側にずれるだけなので構わない。
// ディレクトリの時刻は、lock を作って消すだけでも変わるので見ない
func lastUsed(gitDir string) (time.Time, error) {
	var last time.Time
	err := filepath.WalkDir(gitDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("%s: %w", d.Name(), err)
		}
		if info.ModTime().After(last) {
			last = info.ModTime()
		}

		return nil
	})
	if err != nil {
		return last, fmt.Errorf("最後に使った時刻を読めない: %w", err)
	}

	return last, nil
}

func (c *cleaner) filesReason(ctx context.Context, w worktree) (string, error) {
	// 手元の設定（status.showUntrackedFiles など）で隠れないよう、見るものを引数で決める
	out, err := c.gitFiles(ctx, w.path, "status", "--porcelain", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return "", fmt.Errorf("変更を読めない: %w", err)
	}
	if out != "" {
		return "コミットしていない変更か、追跡していないファイルがある", nil
	}
	// assume-unchanged（小文字）と skip-worktree（S）のファイルは、変えても status に出ない
	if out, err = c.gitFiles(ctx, w.path, "ls-files", "-v", "-z"); err != nil {
		return "", fmt.Errorf("追跡しているファイルを読めない: %w", err)
	}
	for _, f := range splitNUL(out) {
		if !strings.HasPrefix(f, "H ") {
			return "変更を git に見せない印の付いたファイルがある: " + f[min(len(f), len("H ")):], nil
		}
	}
	if out, err = c.gitFiles(ctx, w.path, "ls-files", "--others", "--ignored", "--exclude-standard", "-z"); err != nil {
		return "", fmt.Errorf("無視しているファイルを読めない: %w", err)
	}
	for _, f := range splitNUL(out) {
		if !rebuildable(f) {
			return "作り直せるとは限らないファイルがある: " + f, nil
		}
	}

	return "", nil
}

func splitNUL(out string) []string {
	if out == "" {
		return nil
	}

	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
}

// make のターゲットか npm・gomu・macOS が作り直すもの。bin の下には手で書き出した STL も置くので、bin/wasm に限る。
// apps/web/.cloudflare は、開発サーバーのデータ（state）が作り直せないことがあるので、output と types に限る
func rebuildableDirs() []string {
	return []string{
		"bin/wasm/", "apps/web/public/wasm/", "apps/web/.cloudflare/output/", "apps/web/.cloudflare/types/",
		"apps/web/reports/", "apps/web/.stryker-tmp/", "apps/web/test-results/", "apps/web/playwright-report/",
		"apps/web/blob-report/", "apps/web/node_modules/",
	}
}

func rebuildableNames() []string {
	return []string{".DS_Store", ".gomu_history.json", "mutation-report.txt", "mutation-report.json"}
}

func rebuildable(file string) bool {
	// git は中に別のリポジトリがあるディレクトリを、中を見ずに / で終わる名前で出す
	if strings.HasSuffix(file, "/") {
		return false
	}

	return slices.Contains(rebuildableNames(), path.Base(file)) ||
		slices.ContainsFunc(rebuildableDirs(), func(dir string) bool { return strings.HasPrefix(file, dir) })
}
