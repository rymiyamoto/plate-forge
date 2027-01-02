package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
)

// 差分版で gomu の前に実行する手順（prepare の手順・外れるファイルの確認）の数
const diffSteps = prepareSteps + 1

// MUTATION_BASE からの差分を gomu にかける。
// gomu は渡した場所の直下に .git が無いと黙ってすべてを実行し、git diff のパスを
// その場所からの相対で読むので、差分だけを実行するときはリポジトリの最上位で動かす。
// PR を待たせないよう、実行するのは変えた Go ファイル（_test.go を除く）だけにする。テストか testdata だけを
// 弱めた変更はここでは見えず、毎晩の全体で見つける。外れるファイルが増えていないかは毎回確かめ、
// .gomuignore を変えたときは、外すのをやめたファイルもゲートの対象になるよう、ゲートの対象にするモジュールごと実行する
func (r *runner) diff(ctx context.Context) bool {
	base, pl, err := r.diffPlan(ctx)
	if err != nil {
		return r.stop(ctx, err.Error())
	}
	runs := gomuRuns(pl, base)
	progress := r.p.Steps(diffSteps + r.gateSteps(runs))
	if !r.prepare(ctx, progress) {
		return false
	}
	if !progress.Report(ignoreTitle, r.ignoreCheck(ctx, base, pl.ignoreDirs)) {
		return r.stop(ctx, "ゲートの対象から外れるファイルが増えたので gomu は実行しない")
	}
	failed, ran := r.gomuEach(ctx, progress, runs)
	if !ran && failed == 0 && ctx.Err() == nil {
		_, _ = fmt.Fprintln(r.out, "差分に変異の対象の Go ファイルがないので実行しない")
	}

	return r.finish(ctx, failed)
}

var (
	errNoBase = errors.New("MUTATION_BASE が空（make mutation-diff MUTATION_BASE=<ref>）")
	errNoGit  = errors.New(".git が無いと gomu が差分でなくすべてを実行する")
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

	pl := planDiff(names)
	// モジュールごと実行するなら、scopeCheck と同じ場所で実行するので確認済み
	if pl.diff && !pl.modules {
		if pl.targets, err = r.expectedTargets(ctx, names); err != nil {
			return "", plan{}, err
		}
	}

	return base, pl, nil
}

func gomuRuns(pl plan, base string) []gomuRun {
	var runs []gomuRun
	if pl.diff {
		runs = append(runs, gomuRun{
			title: "gomu（差分のファイル）", rel: ".", flags: []string{"--base-sha", base}, want: pl.targets,
		})
	}
	if pl.modules {
		runs = append(runs, moduleRuns()...)
	}

	return runs
}

type plan struct {
	// 差分の Go ファイル（_test.go を除く）に、モジュールごと実行するものの外のものがある
	diff bool
	// .gomuignore を変えたので、ゲートの対象にするモジュールごと実行する
	modules bool
	// 変えた .gomuignore のある、ゲートの対象にするモジュールの中のディレクトリ
	ignoreDirs []string
	// 差分のうち、最上位から実行しても対象にあるはずのファイル
	targets []string
}

func inModule(name string) bool {
	return slices.ContainsFunc(modules(), func(m string) bool { return strings.HasPrefix(name, m+"/") })
}

func isGoSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

func planDiff(names []string) plan {
	var pl plan
	for _, n := range names {
		if path.Base(n) != ignoreFile {
			continue
		}
		pl.modules = true
		if inModule(n) {
			pl.ignoreDirs = append(pl.ignoreDirs, path.Dir(n))
		}
	}
	pl.diff = slices.ContainsFunc(names, func(n string) bool {
		return isGoSource(n) && (!pl.modules || !inModule(n))
	})

	return pl
}
