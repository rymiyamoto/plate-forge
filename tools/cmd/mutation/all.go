package main

import (
	"context"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// 両方の版で gomu の前に流す手順（gomu を入れる・テスト）の数
const prepareSteps = 2

const (
	installTitle = "gomu を一時の場所に入れる（sum.golang.org と照らす）"
	testTitle    = "go test（packages/core・tools）"
)

// gomu を入れてテストを流す。どちらかで落ちたら gomu は流さない
func (r *runner) prepare(ctx context.Context, progress *ui.Steps) bool {
	if !progress.Report(installTitle, r.installGomu(ctx)) {
		r.p.Fail("gomu を入れられないので止めた")

		return false
	}
	if !progress.Report(testTitle, r.testModules(ctx)) {
		r.p.Fail("テストが落ちたので gomu は流さない")

		return false
	}

	return true
}

func (r *runner) all(ctx context.Context) bool {
	progress := r.p.Steps(prepareSteps + len(modules()))
	if !r.prepare(ctx, progress) {
		return false
	}
	failed := 0
	for _, m := range modules() {
		if ctx.Err() != nil {
			break
		}
		_, problems := r.gomuIn(ctx, m, notIncremental)
		if !progress.Report("gomu（"+m+"）", problems) {
			failed++
		}
	}

	return r.finish(ctx, failed)
}

// 止められたら、落ちた数でなく止められたことを run が出すので、ここでは何も出さない
func (r *runner) finish(ctx context.Context, failed int) bool {
	if ctx.Err() != nil {
		return false
	}
	if failed > 0 {
		r.p.Fail("ミューテーションテストの門で落ちた")

		return false
	}
	r.p.Succeed("ミューテーションテストの門を通った")

	return true
}
