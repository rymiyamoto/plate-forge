package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

const (
	head      = "HEAD"
	lsTreeCmd = "ls-tree"
)

func (r *runner) git(ctx context.Context, env []string, args ...string) (string, error) {
	return r.command(ctx, command.Call{Dir: r.root, Env: env, Name: "git", Args: args})
}

// -z で読んだものを名前ごとに分ける（最後の NUL の後ろの空は名前でない）
func splitNUL(out string) []string {
	if out == "" {
		return nil
	}

	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
}

var errBase = errors.New("MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）")

func (r *runner) resolveBase(ctx context.Context, ref string) (string, error) {
	out, err := r.git(ctx, nil, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	base := command.TrimOutput(out)
	if err != nil || base == "" {
		return "", fmt.Errorf("%w: %s", errBase, ref)
	}

	return base, nil
}

var errNewline = errors.New("のツリーに改行を含むファイル名があり、移動やゲートの対象から外れたファイルを名前で突き合わせられない")

// 移動の対・.gomuignore の一覧・gomu --dry-run の出力は 1 行に 1 つの名前として読み比べるので、
// base か HEAD のツリーに改行を含む名前があると別のファイルと取り違える。そうなる前に止める
func (r *runner) noNewlineNames(ctx context.Context, base string) error {
	for _, c := range []string{base, head} {
		out, err := r.git(ctx, nil, lsTreeCmd, "-r", "-z", "--name-only", c)
		if err != nil {
			return fmt.Errorf("%s のツリーのファイル名を読めない: %w", c, err)
		}
		for _, name := range splitNUL(out) {
			if strings.Contains(name, "\n") {
				return fmt.Errorf("%s %w: %q", c, errNewline, name)
			}
		}
	}

	return nil
}

func (r *runner) diffNames(ctx context.Context, base string) ([]string, error) {
	out, err := r.git(ctx, nil, "diff", "-z", "--no-renames", "--name-only", base, head)
	if err != nil {
		return nil, fmt.Errorf("MUTATION_BASE からの差分のファイルを読めない: %w", err)
	}

	return splitNUL(out), nil
}

// HEAD から targets を除いたツリーを作る。手元の index と作業ツリーを変えないよう、一時的な index で作る
func (r *runner) treeWithout(ctx context.Context, targets []target) (string, error) {
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(r.tmp, "index.shard")}
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = t.name
	}
	remove := append([]string{"update-index", "--force-remove", "--"}, names...)
	var out string
	for _, args := range [][]string{{"read-tree", head}, remove, {"write-tree"}} {
		var err error
		if out, err = r.git(ctx, env, args...); err != nil {
			return "", fmt.Errorf("HEAD から担当のファイルを除いたツリーを作れない: %w", err)
		}
	}

	return command.TrimOutput(out), nil
}

var (
	errRenames = errors.New("MUTATION_BASE から HEAD への移動を読めない")
	renameMeta = regexp.MustCompile(`^:[0-7]+ [0-7]+ [0-9a-f]+ [0-9a-f]+ R[0-9]+$`)
)

// base から HEAD への移動（中身の 9 割以上が同じもの）を、移動先から移動元を引けるように返す。
// git の既定（5 割）より上げるのは、名前が同じだけの別のファイルを移したものと取り違えないため
// （import の書き換えで 9 割を切ると対にならず、安全側に落ちる）
func (r *runner) renames(ctx context.Context, base string) (map[string]string, error) {
	out, err := r.git(ctx, nil, "diff", "-z", "--raw", "--no-abbrev", "-M90%", "--diff-filter=R", base, head)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRenames, err)
	}

	return parseRenames(out)
}

// 1 つの移動は「:<mode> <mode> <sha> <sha> R<類似度>」・移動元・移動先の 3 つ
func parseRenames(out string) (map[string]string, error) {
	fields := splitNUL(out)
	if len(fields)%3 != 0 {
		return nil, fmt.Errorf("%w: 移動の対が揃わない", errRenames)
	}
	moved := map[string]string{}
	for i := 0; i < len(fields); i += 3 {
		if !renameMeta.MatchString(fields[i]) {
			return nil, fmt.Errorf("%w: %q", errRenames, fields[i])
		}
		moved[fields[i+2]] = fields[i+1]
	}

	return moved, nil
}
