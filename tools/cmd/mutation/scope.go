package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

const testdataDir = "testdata"

const scopeTitle = "ゲートの対象になるはずのファイルが gomu の対象から抜けていない"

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

// ignoreCheck は base と HEAD を同じ gomu で比べるので、どちらでも外れるもの（足したファイルの名前の末尾が、
// 前からある .gomuignore の行に合うときなど）や、gomu のバージョンアップで対象にされなくなったものは見えない。
// gomu に頼らずにたどったファイルと比べて見つける。
// 実行するのはモジュールの場所なので、最上位から実行するときだけ外れるものは見えない（差分版は checkWanted、
// 分けて実行する全体は checkRan で見つける）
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
		case d.IsDir() && d.Name() == testdataDir:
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
			"\n抜けたのなら、.gomuignore の当たり方（末尾が合えば当たる）・ファイルの名前・生成コードの印・gomu のバージョンを見直す。"+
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

// 差分のうち、最上位から実行しても gomu の対象にあるはずのファイル。モジュールの外のもの、消したもの、
// 通常のファイルでないもの、変異が無くてよいものは除く
func (r *runner) expectedTargets(ctx context.Context, names []string) ([]string, error) {
	candidates := slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		return !isGoSource(n) || !inModule(n) || slices.Contains(strings.Split(n, "/"), testdataDir) ||
			slices.Contains(r.noMutants, n)
	})
	if len(candidates) == 0 {
		return nil, nil
	}
	out, err := r.git(ctx, nil, lsTreeCmd, "-r", "-z", head)
	if err != nil {
		return nil, fmt.Errorf("HEAD のツリーを読めない: %w", err)
	}
	regular := map[string]bool{}
	for _, e := range splitNUL(out) {
		meta, name, _ := strings.Cut(e, "\t")
		regular[name] = strings.HasPrefix(meta, "100")
	}

	return slices.DeleteFunc(candidates, func(n string) bool { return !regular[n] }), nil
}

var errNotTargets = errors.New("差分のファイルが、最上位から実行すると gomu の対象に無い")

// gomu は .gomuignore を実行した場所からの相対パスで比べ、git が引用する名前は --base-sha のときだけ飛ばすので、
// モジュールの場所で実行して対象にあっても、最上位から差分だけを対象にすると抜けることがある
func checkWanted(want []string, counts map[string]int) error {
	var missing []string
	for _, n := range want {
		if counts[n] == 0 {
			missing = append(missing, "  "+n)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	return fmt.Errorf("%w:\n%s\n最上位から実行したときのパスが .gomuignore の行に当たるか、"+
		`git が引用する文字（" や \ など）が名前にある。.gomuignore の行かファイルの名前を直す`,
		errNotTargets, strings.Join(missing, "\n"))
}
