package main

import (
	"slices"
	"sync"
)

// CI が mise.lock から読んで入れる道具。mise.toml から消されても確かめる
func ciTools() []string {
	return []string{"go", "tinygo", "golangci-lint", "node", "actionlint", "shellcheck", "shfmt", "zizmor", "lychee"}
}

func platforms() []string { return []string{"linux-x64", "linux-arm64", "macos-x64", "macos-arm64"} }

// mise.toml の道具と CI が読む道具を、mise.lock の 4 つの platform すべてで tool-pin.sh に通す
func checkPins(r *repo, miseTOML string) []string {
	tools := slices.Concat(miseTools(miseTOML), ciTools())
	slices.Sort(tools)
	tools = slices.Compact(tools)
	// tool-pin.sh は 1 回ごとに awk などを十数回起こすので、並べて流し、結果は道具・platform の順に並べ直す
	errs := make([]error, len(tools)*len(platforms()))
	var wg sync.WaitGroup
	for i, t := range tools {
		for j, p := range platforms() {
			wg.Go(func() {
				_, errs[i*len(platforms())+j] = r.pin(p, t)
			})
		}
	}
	wg.Wait()
	var problems []string
	for _, err := range errs {
		// 版が読めないときなどは 4 つの platform で同じ理由になるので 1 つにまとめる
		if err != nil && !slices.Contains(problems, err.Error()) {
			problems = append(problems, err.Error())
		}
	}

	return problems
}
