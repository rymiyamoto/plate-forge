package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

type repo struct {
	root string
	// git ls-files の一覧。コミットされないファイルで結果が変わらないよう、作業ツリーにだけあるものは数えない
	files []string
}

func (r *repo) read(name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(name)))
	if err != nil {
		return "", fmt.Errorf("%s を読めない: %w", name, err)
	}

	return string(b), nil
}

func (r *repo) exists(name string) bool {
	st, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(name)))

	return err == nil && st.Mode().IsRegular()
}

func (r *repo) isSymlink(name string) bool {
	st, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(name)))

	return err == nil && st.Mode()&os.ModeSymlink != 0
}

var errNotWorkTree = errors.New("git の作業ツリーの中で動かす")

// go -C tools run で呼ぶと tools/ で動くので、最上位は git に聞く
func openRepo(ctx context.Context, dir string, run commander) (*repo, error) {
	top, err := run(ctx, dir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotWorkTree, err)
	}
	root := strings.TrimSuffix(top, "\n")
	// 改行を含む名前も 1 つのファイルとして読むよう -z で区切る。core.quotePath を切らないと
	// 日本語などの名前が "\346..." と引用されて名前で比べられない
	list, err := run(ctx, root, "git", "-c", "core.quotePath=false", "ls-files", "-z")
	if err != nil {
		return nil, fmt.Errorf("git ls-files を実行できない: %w", err)
	}
	var files []string
	for f := range strings.SplitSeq(list, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}

	return &repo{root: root, files: files}, nil
}

// git は失敗した理由を標準エラーに書くので、それがあれば「exit status 1」より先にそれを見せる
type commandError struct {
	stderr string
	err    error
}

func (e *commandError) Error() string {
	if e.stderr != "" {
		return e.stderr
	}

	return e.err.Error()
}

func (e *commandError) Unwrap() error { return e.err }

// git を起動するところ。テストではフェイクに差し替える
type commander func(ctx context.Context, dir, name string, args ...string) (string, error)

// hook から渡る GIT_DIR などを引き継ぐと dir でなくそのリポジトリを読むので外す
func newCommander(environ []string) commander {
	env := command.WithoutGitEnv(environ)

	return func(ctx context.Context, dir, name string, args ...string) (string, error) {
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = dir
		cmd.Env = env
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return "", &commandError{
				stderr: strings.TrimSpace(stderr.String()),
				err:    fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err),
			}
		}

		return stdout.String(), nil
	}
}
