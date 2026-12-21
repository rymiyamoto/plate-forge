package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// 差分版で gomu の前に流す手順（gomu を入れる・テスト・外れるファイルの確かめ）の数
const diffSteps = prepareSteps + 1

// MUTATION_BASE からの差分を gomu にかける。
// gomu は渡した場所の直下に .git が無いと黙ってすべてを流し、git diff のパスを
// その場所からの相対で読むので、差分だけを流す回はリポジトリの最上位で動かす。
// gomu は _test.go と testdata の変更を見ず、テストを弱めただけの差分が通ってしまうので、
// それらを変えたパッケージはディレクトリごと流す。外れるファイルが増えていないかは毎回確かめ、
// .gomuignore を変えたときは、外すのをやめたファイルも門に掛かるよう、門に掛けるモジュールごと流す
func (r *runner) diff(ctx context.Context) bool {
	base, pl, err := r.diffPlan(ctx)
	if err != nil {
		r.p.Fail(err.Error())

		return false
	}
	runs := r.gomuRuns(pl, base)
	progress := r.p.Steps(diffSteps + len(runs))
	if !r.prepare(ctx, progress) {
		return false
	}
	if !progress.Report(ignoreTitle, r.ignoreCheck(ctx, base, pl.ignoreDirs)) {
		r.p.Fail("門から外れるファイルが増えたので gomu は流さない")

		return false
	}
	failed, ran := r.gomuEach(ctx, progress, runs)
	if !ran && failed == 0 && ctx.Err() == nil {
		_, _ = fmt.Fprintln(r.out, "差分に変異の対象の Go ファイルがないので流さない")
	}

	return r.finish(ctx, failed)
}

// 落ちた回の数と、どれかの回がレポートを書いたかを返す。止められたら残りは流さない
func (r *runner) gomuEach(ctx context.Context, progress *ui.Steps, runs []gomuRun) (int, bool) {
	failed, ran := 0, false
	for _, g := range runs {
		if ctx.Err() != nil {
			break
		}
		wrote, problems := r.gomuIn(ctx, g.rel, g.flags...)
		ran = ran || wrote
		if !progress.Report(g.title, problems) {
			failed++
		}
	}

	return failed, ran
}

var (
	errNoBase = errors.New("MUTATION_BASE が空（make mutation-diff MUTATION_BASE=<ref>）")
	errNoGit  = errors.New(".git が無いと gomu が差分でなくすべてを流す")
)

func (r *runner) diffPlan(ctx context.Context) (string, plan, error) {
	ref := r.getenv("MUTATION_BASE")
	if ref == "" {
		return "", plan{}, errNoBase
	}
	if _, err := os.Stat(r.abs(".git")); err != nil {
		return "", plan{}, errNoGit
	}
	base, err := r.resolveBase(ctx, ref)
	if err != nil {
		return "", plan{}, err
	}
	if nlErr := r.noNewlineNames(ctx, base); nlErr != nil {
		return "", plan{}, nlErr
	}
	names, err := r.diffNames(ctx, base)
	if err != nil {
		return "", plan{}, err
	}

	return base, planDiff(names), nil
}

type gomuRun struct {
	title, rel string
	flags      []string
}

// gomu はディレクトリを下の階層まで流すので、差分の Go ファイルがどれもディレクトリごと流す所にあるなら、
// 差分だけを流す回は省く。ディレクトリごと流す所が HEAD に無ければ（消したもの）流さない
func (r *runner) gomuRuns(pl plan, base string) []gomuRun {
	var runs []gomuRun
	switch {
	case pl.diff:
		runs = append(runs, gomuRun{title: "gomu（差分のファイル）", rel: ".", flags: []string{"--base-sha", base}})
	case pl.covered:
		_, _ = fmt.Fprintln(r.out, "差分の Go ファイルはどれもディレクトリごと流すので、差分だけを流す回は省く")
	default:
	}
	for _, d := range pl.dirs {
		if isDir(r.abs(d)) {
			runs = append(runs, gomuRun{
				title: "gomu（" + d + " をディレクトリごと。テストか testdata か .gomuignore を変えた）",
				rel:   d, flags: []string{notIncremental},
			})
		}
	}

	return runs
}

type plan struct {
	// 差分の Go ファイル（_test.go を除く）に、ディレクトリごと流す所の外のものがある
	diff bool
	// 差分の Go ファイルがあり、どれもディレクトリごと流す所にある
	covered bool
	// ディレクトリごと流す所。ほかの所の下にあるものは除く
	dirs []string
	// 変えた .gomuignore のある、門に掛けるモジュールの中のディレクトリ
	ignoreDirs []string
}

type change int

const (
	otherChange change = iota
	// .gomuignore。門に掛けるモジュールの中なら、そのディレクトリも返す
	ignoreChange
	// テストか testdata。ディレクトリごと流す所も返す
	testChange
	// _test.go でない Go ファイル
	sourceChange
)

const testdata = "/testdata/"

func classify(name string) (change, string) {
	if path.Base(name) == ignoreFile {
		if inModule(name) {
			return ignoreChange, path.Dir(name)
		}

		return ignoreChange, ""
	}
	if dir, _, ok := strings.Cut(name, testdata); ok {
		if inModule(name) {
			return testChange, dir
		}

		return otherChange, ""
	}
	switch {
	case !strings.HasSuffix(name, ".go"):
		return otherChange, ""
	case !strings.HasSuffix(name, "_test.go"):
		return sourceChange, ""
	case inModule(name):
		return testChange, path.Dir(name)
	default:
		return otherChange, ""
	}
}

func inModule(name string) bool {
	return slices.ContainsFunc(modules(), func(m string) bool { return strings.HasPrefix(name, m+"/") })
}

func under(name string, dirs map[string]bool) bool {
	for d := range dirs {
		if strings.HasPrefix(name, d+"/") {
			return true
		}
	}

	return false
}

type changes struct {
	dirs, ignoreDirs map[string]bool
	srcs             []string
}

func (c *changes) add(name string) {
	kind, dir := classify(name)
	if kind == ignoreChange {
		for _, m := range modules() {
			c.dirs[m] = true
		}
		if dir != "" {
			c.ignoreDirs[dir] = true
		}
	}
	if kind == testChange {
		c.dirs[dir] = true
	}
	if kind == sourceChange {
		c.srcs = append(c.srcs, name)
	}
}

func planDiff(names []string) plan {
	c := changes{dirs: map[string]bool{}, ignoreDirs: map[string]bool{}}
	for _, n := range names {
		c.add(n)
	}
	pl := plan{ignoreDirs: slices.Sorted(maps.Keys(c.ignoreDirs))}
	for _, d := range slices.Sorted(maps.Keys(c.dirs)) {
		if !under(d, c.dirs) {
			pl.dirs = append(pl.dirs, d)
		}
	}
	pl.diff = slices.ContainsFunc(c.srcs, func(s string) bool { return !under(s, c.dirs) })
	pl.covered = !pl.diff && len(c.srcs) > 0

	return pl
}
