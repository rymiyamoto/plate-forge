package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const (
	subActionlint = "actionlint"
	subShellcheck = "shellcheck"
	subShfmt      = "shfmt"
	subShfmtWrite = "shfmt-write"
	subZizmor     = "zizmor"
)

// actionlint は shellcheck を起こせないと黙って run: の中を見ないので、版まで確かめたものを絶対パスで渡す。
// pyflakes は mise で入れていないので、手元にあっても使わせない
func (c *checker) actionlint(ctx context.Context, _ options) int {
	bin, err := c.pinned(ctx, subActionlint)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	sc, err := c.pinned(ctx, subShellcheck)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}

	return c.jobs(ctx, []job{
		{title: "actionlint（run: は shellcheck）", name: bin, args: []string{"-shellcheck=" + sc, "-pyflakes="}},
	}, "actionlint は通った")
}

// 手元と CI で結果が変わらないようにする。--offline が無いと、環境変数にトークンがあるときだけ GitHub に問い合わせる。
// --collect=all が無いと、個人の git の ignore に当たる workflow を黙って飛ばす。
// --no-config は zizmor.yml を読ませない
func (c *checker) zizmor(ctx context.Context, _ options) int {
	bin, err := c.pinned(ctx, subZizmor)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}

	return c.jobs(ctx, []job{{
		title: subZizmor, name: bin,
		args: []string{"--offline", "--no-progress", "--strict-collection", "--collect=all", "--no-config", ".github"},
	}}, "zizmor は通った")
}

// ホームの .shellcheckrc で結果が変わらないよう --norc を付ける
func (c *checker) shellcheck(ctx context.Context, _ options) int {
	return c.shell(ctx, subShellcheck, "shellcheck は通った", "--norc")
}

// -i を渡すと、上の階層の .editorconfig を読まない。0 はタブ
func (c *checker) shfmt(ctx context.Context, _ options) int {
	return c.shell(ctx, subShfmt, "shfmt にかけてある", "-i", "0", "-d")
}

func (c *checker) shfmtWrite(ctx context.Context, _ options) int {
	return c.shell(ctx, subShfmt, "shfmt にかけた", "-i", "0", "-w")
}

func (c *checker) shell(ctx context.Context, tool, success string, flags ...string) int {
	bin, err := c.pinned(ctx, tool)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	files, err := c.shellFiles(ctx)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}

	return c.jobs(ctx, []job{{
		title: fmt.Sprintf("%s（%d 個）", tool, len(files)), name: bin, args: slices.Concat(flags, []string{"--"}, files),
	}}, success)
}

var (
	errNoShell       = errors.New("git が追っている *.sh が無い")
	errPinnedVersion = errors.New("mise.toml の版と違う（mise install で入れ、mise exec -- を付けて流す）")
)

// git ls-files -s が出すシンボリックリンクのモード
const symlinkMode = "120000 "

// リンクは指す先のファイルとして 1 度だけ見る
func (c *checker) shellFiles(ctx context.Context) ([]string, error) {
	out, err := c.output(ctx, "", "git", "ls-files", "-s", "-z", "--", "*.sh")
	if err != nil {
		return nil, fmt.Errorf("git ls-files を流せない: %w", err)
	}
	var files []string
	for entry := range strings.SplitSeq(out, "\x00") {
		if _, file, ok := strings.Cut(entry, "\t"); ok && !strings.HasPrefix(entry, symlinkMode) {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return nil, errNoShell
	}

	return files, nil
}

// 版ごとに検査の結果が変わるので、mise.toml と違う版は止める
func (c *checker) pinned(ctx context.Context, tool string) (string, error) {
	bin, err := command.Resolve(tool, c.home, c.lookPath)
	if err != nil {
		return "", fmt.Errorf("mise で入れる道具を使えない: %w", err)
	}
	want, err := c.output(ctx, "", "sh", ".github/scripts/tool-pin.sh", "series", tool)
	if err != nil {
		return "", err
	}
	want = command.TrimOutput(want)
	got, err := c.output(ctx, "", bin, "--version")
	if err != nil {
		return "", fmt.Errorf("%s を動かせない: %w", bin, err)
	}
	// 版の前後に付く文は道具ごとに違うので、語として含むかを見る
	if !slices.ContainsFunc(strings.Fields(got), func(w string) bool { return strings.TrimPrefix(w, "v") == want }) {
		return "", fmt.Errorf("%w: %s を使う: %s は %q", errPinnedVersion, want, bin, command.TrimOutput(got))
	}

	return bin, nil
}
