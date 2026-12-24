package main

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

const scopeTitle = "門に掛かるはずのファイルが gomu の対象から抜けていない"

// 変異が無くてよいファイル。gomu は変異が 0 件のファイルを出さず、対象から抜けたのと見分けられないので、
// ここに無いものが対象に無ければ落とす。足すときは理由を書く
func noMutantFiles() []string {
	return []string{
		// js/wasm 向けにしかビルドできないので .gomuignore で外している
		"packages/core/cmd/wasm/main.go",
		// import だけ
		"packages/core/cmd/wasm/gcprobe.go",
		// 型と定数だけ
		"packages/core/domain/outline/outline.go",
	}
}

// ignoreCheck は base と HEAD を同じ gomu で比べるので、どちらでも外れるもの（前からある .gomuignore の行に
// 末尾が合う名前で足したファイルなど）や、gomu の版上げで拾われなくなったものは見えない。
// gomu に頼らずにたどったファイルと比べて見つける
func (r *runner) scopeCheck(ctx context.Context) []string {
	counts := map[string]int{}
	var sources []string
	for _, g := range moduleRuns() {
		found, err := r.mutantCounts(ctx, g)
		if err != nil {
			return []string{err.Error()}
		}
		maps.Copy(counts, found)
		files, err := goSources(r.root, g.rel)
		if err != nil {
			return []string{err.Error()}
		}
		sources = append(sources, files...)
	}

	return scopeProblems(sources, counts, r.noMutants)
}

// module の下の、_test.go を除く Go のファイル（最上位からのパス）。testdata は go がビルドしないので除く
func goSources(root, module string) ([]string, error) {
	var files []string
	dir := filepath.Join(root, filepath.FromSlash(module))
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == "testdata":
			return filepath.SkipDir
		case !d.IsDir() && isGoSource(d.Name()):
			rel, _ := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
		default:
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s の Go のファイルを探せない: %w", module, err)
	}

	return files, nil
}

func scopeProblems(sources []string, counts map[string]int, noMutants []string) []string {
	var missing, problems []string
	for _, f := range sources {
		if counts[f] == 0 && !slices.Contains(noMutants, f) {
			missing = append(missing, "  "+f)
		}
	}
	if len(missing) > 0 {
		problems = append(problems, "gomu の対象に無いファイルがある:\n"+strings.Join(missing, "\n")+
			"\n抜けたのなら、.gomuignore の当たり方（末尾が合えば当たる）・ファイルの名前・生成コードの印・gomu の版を見直す。"+
			"型や定数だけのファイルか、外すと決めたものなら、tools/cmd/mutation/scope.go の noMutantFiles に理由を付けて足す")
	}
	for _, f := range noMutants {
		var why string
		switch {
		case !slices.Contains(sources, f):
			why = "ファイルが無い"
		case counts[f] > 0:
			why = "変異がある"
		default:
			continue
		}
		problems = append(problems, f+": "+why+"ので、tools/cmd/mutation/scope.go の noMutantFiles から外す")
	}

	return problems
}
