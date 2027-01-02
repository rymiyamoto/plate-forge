package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func missingProblem(names ...string) string {
	return "gomu の対象に無いファイルがある:\n  " + strings.Join(names, "\n  ") +
		"\n抜けたのなら、.gomuignore の当たり方（末尾が合えば当たる）・ファイルの名前・生成コードの印・gomu のバージョンを見直す。" +
		"型や定数だけのファイルか、外すと決めたものなら、tools/cmd/mutation/scope.go の noMutantFiles に理由を付けて足す"
}

func staleProblem(name, why string) string {
	return name + ": " + why + "ので、tools/cmd/mutation/scope.go の noMutantFiles から外す"
}

func TestScopeProblems(t *testing.T) {
	t.Parallel()
	sources := []string{"tools/a.go", "tools/b/b.go", "tools/types.go"}
	exempt := []string{"tools/types.go"}
	tests := []struct {
		name      string
		counts    map[string]int
		noMutants []string
		want      []string
	}{
		{name: "抜けなし", counts: map[string]int{"tools/a.go": 1, "tools/b/b.go": 1}, noMutants: exempt},
		{
			name: "1 つ抜け", counts: map[string]int{"tools/a.go": 1}, noMutants: exempt,
			want: []string{missingProblem("tools/b/b.go")},
		},
		{
			name: "変異が 0 件として出ても抜けとみなす", counts: map[string]int{"tools/a.go": 1, "tools/b/b.go": 0}, noMutants: exempt,
			want: []string{missingProblem("tools/b/b.go")},
		},
		{name: "複数抜け", noMutants: exempt, want: []string{missingProblem("tools/a.go", "tools/b/b.go")}},
		{
			name: "一覧に無い型だけのファイル", counts: map[string]int{"tools/a.go": 1, "tools/b/b.go": 1},
			want: []string{missingProblem("tools/types.go")},
		},
		{
			name: "一覧のファイルに変異がある", counts: map[string]int{"tools/a.go": 1, "tools/b/b.go": 1, "tools/types.go": 1},
			noMutants: exempt, want: []string{staleProblem("tools/types.go", "変異がある")},
		},
		{
			name: "一覧のファイルが無い", counts: map[string]int{"tools/a.go": 1, "tools/b/b.go": 1},
			noMutants: []string{"tools/gone.go", "tools/types.go"},
			want:      []string{staleProblem("tools/gone.go", "ファイルが無い")},
		},
		{
			name: "抜けと古い一覧を両方出す", counts: map[string]int{"tools/a.go": 1, "tools/types.go": 1}, noMutants: exempt,
			want: []string{missingProblem("tools/b/b.go"), staleProblem("tools/types.go", "変異がある")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkList(t, "scopeProblems", scopeProblems(sources, tt.counts, tt.noMutants), tt.want)
		})
	}
}

func TestGoSources(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, f := range []string{
		"tools/a.go", "tools/a_test.go", "tools/.hidden.go", "tools/.dir/x.go", "tools/b/c/d.go", "tools/b/testdata/x.go",
		"tools/testdata.go", "tools/dir.go/readme.md", "tools/go.mod", "tools/go", "tools/mytestdata/y.go", "other/z.go",
	} {
		writeFile(t, filepath.Join(root, filepath.FromSlash(f)), "", 0o600)
	}
	got, err := goSources(root, "tools")
	if err != nil {
		t.Fatal(err)
	}
	checkList(t, "goSources", got, []string{
		"tools/.dir/x.go", "tools/.hidden.go", "tools/a.go", "tools/b/c/d.go", "tools/mytestdata/y.go", "tools/testdata.go",
	})
	if _, err := goSources(root, "gone"); !strings.HasPrefix(errString(err), "gone の Go のファイルを探せない: ") {
		t.Errorf("無いモジュール = %v", err)
	}
}

// このリポジトリの一覧のファイルが、ゲートの対象にするモジュールの下に在る
func TestNoMutantFilesExist(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..")
	var sources []string
	for _, m := range modules() {
		files, err := goSources(root, m)
		if err != nil {
			t.Fatal(err)
		}
		sources = append(sources, files...)
	}
	for _, f := range noMutantFiles() {
		if !slices.Contains(sources, f) {
			t.Errorf("%s が無い", f)
		}
	}
}

// 全体でも差分でも、抜けがあれば gomu を実行しない。MUTATION_ALLOW_IGNORE では通さない
func TestScopeStep(t *testing.T) {
	t.Parallel()
	const stopped = "NG ゲートの対象になるファイルを確かめられないので gomu は実行しない\n"
	indent := func(s string) string { return "      " + strings.ReplaceAll(s, "\n", "\n      ") + "\n" }
	tests := []struct {
		name string
		// 偽物の gomu が挙げないファイル
		drop    string
		dryErr  error
		exempt  []string
		wantErr string
	}{
		{name: "抜け", drop: "tools/c.go", exempt: []string{"packages/core/none.go"}, wantErr: missingProblem("tools/c.go")},
		{name: "一覧に無い", wantErr: missingProblem("packages/core/none.go")},
		{name: "dry-run が落ちる", dryErr: commandtest.ErrExit, wantErr: "gomu --dry-run: exit status 1"},
	}
	for _, tt := range tests {
		// どちらも 5 手順（全体は確認のあとに 2 モジュール、差分は外れるファイルの確認と差分の 1 回）
		for _, sub := range []string{"all", subDiff} {
			t.Run(tt.name+"（"+sub+"）", func(t *testing.T) {
				t.Parallel()
				f, g, base := shardFixture(t, map[string]string{"packages/core/a.go": "package x // 1\n"})
				delete(g.mutants, tt.drop)
				g.dryErr, f.noMutants = tt.dryErr, tt.exempt
				f.effects = map[string]effect{installKey: installEffect}
				f.env["MUTATION_BASE"], f.env["MUTATION_ALLOW_IGNORE"] = base, "true"
				got := f.runWith(g.mixed(f), sub)
				wantOut := "[1/5] OK " + installTitle + "\n[2/5] OK " + testTitle + "\n[3/5] NG " + scopeTitle + "\n"
				if got.code != 1 || got.out != wantOut || got.errOut != indent(tt.wantErr)+stopped || len(g.ran) != 0 {
					t.Errorf("run(%s) = %d, 標準出力 %q, 標準エラー %q（実行した %v）\nwant 1, %q, %q",
						sub, got.code, got.out, got.errOut, g.ran, wantOut, indent(tt.wantErr)+stopped)
				}
			})
		}
	}
}

func TestScopeCannotWalk(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	r, _ := f.runner()
	if err := os.RemoveAll(filepath.Join(f.root, "tools")); err != nil {
		t.Fatal(err)
	}
	problems := r.scopeCheck(t.Context())
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "tools の Go のファイルを探せない: ") {
		t.Errorf("scopeCheck() = %q", problems)
	}
}

func notTargets(names ...string) string {
	return "差分のファイルが、最上位から実行すると gomu の対象に無い:\n  " + strings.Join(names, "\n  ") +
		"\n最上位から実行したときのパスが .gomuignore の行に当たるか、git が引用する文字（\" や \\ など）が名前にある。" +
		".gomuignore の行かファイルの名前を直す"
}

func TestCheckWanted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		want    []string
		counts  map[string]int
		wantErr string
	}{
		{name: "確かめるものが無い"},
		{name: "抜けなし", want: []string{"tools/a.go"}, counts: map[string]int{"tools/a.go": 1, "tools/b.go": 1}},
		{
			name: "1 つ抜け", want: []string{"tools/a.go", "tools/b.go"}, counts: map[string]int{"tools/a.go": 1},
			wantErr: notTargets("tools/b.go"),
		},
		{
			name: "複数抜け", want: []string{"tools/a.go", `tools/b"c.go`}, counts: map[string]int{"tools/a.go": 0},
			wantErr: notTargets("tools/a.go", `tools/b"c.go`),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := errString(checkWanted(tt.want, tt.counts)); got != tt.wantErr {
				t.Errorf("checkWanted() = %q, want %q", got, tt.wantErr)
			}
		})
	}
}

func TestExpectedTargets(t *testing.T) {
	t.Parallel()
	const quoted = `packages/core/la"bel.go`
	f, r := repoFixture(t, nil)
	r.noMutants = []string{"tools/types.go"}
	commit(t, f.root, withMods(map[string]string{
		"packages/core/a.go": "package x\n", quoted: "package x\n", "tools/a_test.go": "package y\n",
		"tools/types.go": "package y\n", "tools/testdata/x.go": "package y\n", "tools/b/testdata/c/x.go": "package y\n",
		"tools/mytestdata/x.go": "package y\n", "other/x.go": "package z\n",
	}))
	symlink(t, "types.go", filepath.Join(f.root, "tools", "link.go"))
	commit(t, f.root, map[string]string{"README.md": "x\n"})
	tests := []struct {
		name  string
		names []string
		want  []string
	}{
		{name: "差分が無い"},
		{name: "引用される名前も入れる", names: []string{"packages/core/a.go", quoted}, want: []string{"packages/core/a.go", quoted}},
		{name: "消したファイル", names: []string{"tools/gone.go"}},
		{
			name: "testdata の中", names: []string{"tools/testdata/x.go", "tools/b/testdata/c/x.go", "tools/mytestdata/x.go"},
			want: []string{"tools/mytestdata/x.go"},
		},
		{name: "変異が無くてよいファイル", names: []string{"tools/types.go"}},
		{name: "リンク", names: []string{"tools/link.go"}},
		{name: "モジュールの外とテストと Go でないもの", names: []string{"other/x.go", "tools/a_test.go", "tools/go.mod"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := r.expectedTargets(t.Context(), tt.names)
			if err != nil {
				t.Fatal(err)
			}
			checkList(t, "expectedTargets", got, tt.want)
		})
	}
}

// モジュールの場所では対象にあるのに、最上位から差分だけを対象にすると外れるファイル
func TestDiffNotTargets(t *testing.T) {
	t.Parallel()
	const lost = "tools/lost.go"
	tests := []struct {
		name, part string
		// HEAD で変えるもの
		head    map[string]string
		wantRan int
		wantOut string
		wantErr string
	}{
		{
			name: "分けない", head: map[string]string{lost: "package y // 1\n", "tools/c.go": "package y // 1\n"},
			wantOut: "[5/5] NG gomu（差分のファイル）\n", wantErr: notTargets(lost),
		},
		{
			name: "分ける", part: "1/2", head: map[string]string{lost: "package y // 1\n"},
			wantOut: "[5/6] NG " + splitTitle + "\n", wantErr: notTargets(lost),
		},
		{
			name: "分けずに、消しただけなら通る", head: map[string]string{lost: "", "tools/c.go": "package y // 1\n"},
			wantRan: 1, wantOut: "OK ミューテーションテストのゲートを通った\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, g, _ := shardFixture(t, map[string]string{lost: "package y\n"})
			base := strings.TrimSpace(git(t, f.root, "rev-parse", "HEAD"))
			commit(t, f.root, tt.head)
			if tt.head[lost] != "" {
				g.mutants[lost] = 2
			}
			g.lostAtRoot = lost
			f.effects = map[string]effect{installKey: installEffect}
			f.env["MUTATION_BASE"], f.env["MUTATION_SHARD"], f.env["MUTATION_ALLOW_IGNORE"] = base, tt.part, "true"
			got := f.runWith(g.mixed(f), subDiff)
			wantErr := ""
			if tt.wantErr != "" {
				wantErr = "      " + strings.ReplaceAll(tt.wantErr, "\n", "\n      ") + "\nNG ミューテーションテストのゲートで落ちた\n"
			}
			if (got.code != 0) != (tt.wantErr != "") || !strings.HasSuffix(got.out, tt.wantOut) || got.errOut != wantErr ||
				len(g.ran) != tt.wantRan {
				t.Errorf("run(diff) = %d, 標準出力 %q, 標準エラー %q（実行した %v）\nwant %q で終わる, %q",
					got.code, got.out, got.errOut, g.ran, tt.wantOut, wantErr)
			}
		})
	}
}
