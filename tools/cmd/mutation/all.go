package main

import (
	"context"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// 全体と差分版のどちらでも gomu の前に実行する手順（gomu を入れる・テスト・対象の抜けの確認）の数
const prepareSteps = 3

const (
	installTitle = "gomu を一時ディレクトリに入れる（sum.golang.org と照合する）"
	testTitle    = "go test（packages/core・tools）"
)

// gomu を入れてテストを実行し、対象が抜けていないかを確かめる。どれかで落ちたら gomu は実行しない
func (r *runner) prepare(ctx context.Context, progress *ui.Steps) bool {
	if !progress.Report(installTitle, r.installGomu(ctx)) {
		return r.stop(ctx, "gomu を入れられないので止めた")
	}
	if !progress.Report(testTitle, r.testModules(ctx)) {
		return r.stop(ctx, "テストが落ちたので gomu は実行しない")
	}
	if !progress.Report(scopeTitle, r.scopeCheck(ctx)) {
		return r.stop(ctx, "ゲートの対象になるファイルを確かめられないので gomu は実行しない")
	}

	return true
}

func (r *runner) all(ctx context.Context) bool {
	runs := moduleRuns()
	progress := r.p.Steps(prepareSteps + r.gateSteps(runs))
	if !r.prepare(ctx, progress) {
		return false
	}
	failed, _ := r.gomuEach(ctx, progress, runs)

	return r.finish(ctx, failed)
}

type gomuRun struct {
	title, rel string
	flags      []string
	// 対象に無ければ落とすファイル（最上位からのパス）
	want []string
}

func moduleRuns() []gomuRun {
	mods := modules()
	runs := make([]gomuRun, 0, len(mods))
	for _, m := range mods {
		runs = append(runs, gomuRun{title: "gomu（" + m + "）", rel: m, flags: []string{notIncremental}})
	}

	return runs
}

func (r *runner) gateSteps(runs []gomuRun) int {
	if r.shard.split() {
		return shardSteps
	}

	return len(runs)
}

// 落ちた回の数と、どれかの回がレポートを書いたか（分けたときは担当の有無を自分で出すので true）を返す。
// 止められたら残りは実行しない
func (r *runner) gomuEach(ctx context.Context, progress *ui.Steps, runs []gomuRun) (int, bool) {
	if r.shard.split() {
		return r.gomuShard(ctx, progress, runs), true
	}
	failed, ran := 0, false
	for _, g := range runs {
		if ctx.Err() != nil {
			break
		}
		if len(g.want) > 0 {
			if _, err := r.mutantCounts(ctx, g); err != nil {
				progress.Report(g.title, []string{err.Error()})
				failed++

				continue
			}
		}
		wrote, problems := r.gomuIn(ctx, g.rel, g.flags...)
		ran = ran || wrote
		if !progress.Report(g.title, problems) {
			failed++
		}
	}

	return failed, ran
}

// 止められたら、落ちた数でなく止められたことを run が出すので、ここでは何も出さない
func (r *runner) finish(ctx context.Context, failed int) bool {
	if ctx.Err() != nil {
		return false
	}
	if failed > 0 {
		r.p.Fail("ミューテーションテストのゲートで落ちた")

		return false
	}
	msg := "ミューテーションテストのゲートを通った"
	if r.shard.split() {
		msg += "（シャード " + r.shard.String() + " の担当だけ）"
	}
	r.p.Succeed(msg)

	return true
}
