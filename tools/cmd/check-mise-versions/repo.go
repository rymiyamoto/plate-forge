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
)

// 検査が読むリポジトリ。tool-pin.sh を呼ぶところをテストで差し替えられるよう関数で持つ
type repo struct {
	root string
	// git ls-files の一覧。コミットされないファイルで結果が変わらないよう、作業ツリーにだけあるものは数えない
	files []string
	pin   func(args ...string) (string, error)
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

var errNotWorkTree = errors.New("git の作業ツリーの中で動かす")

// go -C tools run で呼ぶと tools/ で動くので、最上位は git に聞く
func openRepo(ctx context.Context, dir string, command commander) (*repo, error) {
	top, err := command(ctx, dir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotWorkTree, err)
	}
	root := strings.TrimSuffix(top, "\n")
	// 改行を含む名前も 1 つのファイルとして読むよう -z で区切る。core.quotePath を切らないと
	// 日本語などの名前が "\346..." と引用されて名前で比べられない
	list, err := command(ctx, root, "git", "-c", "core.quotePath=false", "ls-files", "-z")
	if err != nil {
		return nil, fmt.Errorf("git ls-files を流せない: %w", err)
	}
	var files []string
	for f := range strings.SplitSeq(list, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}

	return &repo{
		root:  root,
		files: files,
		// URL の形の決まりを 1 か所に保つため、mise.lock の中身は CI が道具を入れるときと同じ tool-pin.sh で確かめる
		pin: func(args ...string) (string, error) {
			return command(ctx, root, "sh", append([]string{".github/scripts/tool-pin.sh"}, args...)...)
		},
	}, nil
}

// tool-pin.sh は落ちた理由を標準エラーに書くので、それがあれば「exit status 1」より先にそれを見せる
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

// git と tool-pin.sh を起こすところ。テストでは偽物に差し替えて、変異ごとに数百のプロセスを起こさないようにする
type commander func(ctx context.Context, dir, name string, args ...string) (string, error)

// git は hook に GIT_DIR・GIT_INDEX_FILE などを渡す。引き継ぐと dir でなくそのリポジトリを読み書きし、
// GIT_DIR だけがあると今いるディレクトリを最上位と取り違えるので外す。どれが効くかは git の版で増えるので
// GIT_ で始まるものはすべて外す
func newCommander(environ []string) commander {
	env := withoutGitEnv(environ)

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

// 親の環境をそのまま渡さないよう、空でも nil にしない（[exec.Cmd] の Env は nil なら親の環境を使う）
func withoutGitEnv(environ []string) []string {
	env := []string{}
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}

	return env
}
