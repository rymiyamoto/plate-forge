package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/misepin"
)

const (
	subActionlint = "actionlint"
	subShellcheck = "shellcheck"
	subShfmt      = "shfmt"
	subShfmtWrite = "shfmt-write"
	subZizmor     = "zizmor"
	subLychee     = "lychee"
)

// actionlint は shellcheck を起動できないと黙って run: の中を見ないので、バージョンまで確かめたものを絶対パスで渡す。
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
	return c.tracked(ctx, subShellcheck, shellFiles, "shellcheck は通った", "--norc")
}

// -i を渡すと、上の階層の .editorconfig を読まない。0 はタブ
func (c *checker) shfmt(ctx context.Context, _ options) int {
	return c.tracked(ctx, subShfmt, shellFiles, "shfmt にかけてある", "-i", "0", "-d")
}

func (c *checker) shfmtWrite(ctx context.Context, _ options) int {
	return c.tracked(ctx, subShfmt, shellFiles, "shfmt にかけた", "-i", "0", "-w")
}

// 外の URL は、相手が落ちたり制限したりすると理由なく落ちるので見ない。
// --config と --include は、lychee.toml と .lycheeignore で検査が緩まないようにする
func (c *checker) lychee(ctx context.Context, _ options) int {
	return c.tracked(ctx, subLychee, markdownFiles, "リンクは切れていない",
		"--offline", "--include-fragments", "--no-progress", "--root-dir", c.root,
		configFlag, "/dev/null", "--include", "^file:")
}

// git が追っているファイルのうち pattern に当たるものを tool に渡す
func (c *checker) tracked(ctx context.Context, tool, pattern, success string, flags ...string) int {
	bin, err := c.pinned(ctx, tool)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}
	files, err := c.trackedFiles(ctx, pattern)
	if err != nil {
		return fail(ctx, c.p, err.Error())
	}

	return c.jobs(ctx, []job{{
		title: fmt.Sprintf("%s（%d 個）", tool, len(files)), name: bin, args: slices.Concat(flags, []string{"--"}, files),
	}}, success)
}

var (
	errNoFiles       = errors.New("git が追っているファイルが無い")
	errPinnedVersion = errors.New("mise.toml のバージョンと違う（mise install で入れ、mise exec -- を付けて実行する）")
)

const (
	shellFiles    = "*.sh"
	markdownFiles = "*.md"
	// git ls-files -s が出すシンボリックリンクのモード
	symlinkMode = "120000 "
)

// リンクは指す先のファイルとして 1 度だけ見る
func (c *checker) trackedFiles(ctx context.Context, pattern string) ([]string, error) {
	out, err := c.output(ctx, "", "git", "ls-files", "-s", "-z", "--", pattern)
	if err != nil {
		return nil, fmt.Errorf("git ls-files を実行できない: %w", err)
	}
	var files []string
	for entry := range strings.SplitSeq(out, "\x00") {
		if _, file, ok := strings.Cut(entry, "\t"); ok && !strings.HasPrefix(entry, symlinkMode) {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: %s", errNoFiles, pattern)
	}

	return files, nil
}

// バージョンごとに検査の結果が変わるので、mise.toml と違うバージョンは止める
func (c *checker) pinned(ctx context.Context, tool string) (string, error) {
	bin, err := command.Resolve(tool, c.home, c.lookPath)
	if err != nil {
		return "", fmt.Errorf("mise で入れるツールを使えない: %w", err)
	}
	miseTOML, err := os.ReadFile(filepath.Join(c.root, "mise.toml"))
	if err != nil {
		return "", fmt.Errorf("mise.toml を読めない: %w", err)
	}
	want, err := misepin.Series(string(miseTOML), tool)
	if err != nil {
		return "", fmt.Errorf("%s のバージョンが決まらない: %w", tool, err)
	}
	got, err := c.output(ctx, "", bin, "--version")
	if err != nil {
		return "", fmt.Errorf("%s を動かせない: %w", bin, err)
	}
	// バージョンの前後に付く文はツールごとに違うので、語として含むかを見る
	if !slices.ContainsFunc(strings.Fields(got), func(w string) bool { return strings.TrimPrefix(w, "v") == want }) {
		return "", fmt.Errorf("%w: %s を使う: %s は %q", errPinnedVersion, want, bin, command.TrimOutput(got))
	}

	return bin, nil
}
