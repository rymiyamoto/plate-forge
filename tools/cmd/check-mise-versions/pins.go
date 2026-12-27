package main

import (
	"slices"

	"github.com/rymiyamoto/plate-forge/tools/internal/misepin"
)

// CI が mise で入れるツール。mise.toml から消えても気づけるよう、ここにも並べる
func ciTools() []string {
	return []string{"go", "tinygo", "golangci-lint", "node", "actionlint", "shellcheck", "shfmt", "zizmor", "lychee"}
}

func checkCITools(series map[string]string) []string {
	var problems []string
	for _, tool := range ciTools() {
		if _, ok := series[tool]; !ok {
			problems = append(problems, noSeries(tool))
		}
	}

	return problems
}

func noSeries(tool string) string {
	return "mise.toml の [tools] から " + tool + " のバージョンを読めない"
}

// mise lock だけでは直らない場合があるので、手順のある所を示す
const lockHint = "mise.lock の直し方は docs/development/tool-versions.md の「上げ方」にある"

func checkPins(r *repo, series map[string]string) []string {
	lock, err := r.read(miseLockFile)
	if err != nil {
		return []string{err.Error()}
	}

	problems := misepin.CheckLock(lock, series)
	if len(problems) > 0 {
		problems = append(problems, lockHint)
	}

	return slices.Concat(checkCITools(series), problems)
}
