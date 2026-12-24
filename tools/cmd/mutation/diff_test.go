package main

import (
	"maps"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestPlanDiff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		names []string
		want  plan
	}{
		{name: "差分が無い"},
		{name: "Go でない", names: []string{"README.md", "packages/core/a.go.txt", "packages/core/go.mod"}},
		{name: "Go のファイル", names: []string{"packages/core/a.go"}, want: plan{diff: true}},
		{name: "モジュールの外の Go のファイル", names: []string{"apps/a.go"}, want: plan{diff: true}},
		{name: "テストと testdata だけなら流さない", names: []string{"packages/core/a_test.go", "tools/x/testdata/a.txt"}},
		{
			name: "テストも変えたら変えた Go のファイルだけを流す", names: []string{"packages/core/a/b_test.go", "packages/core/c.go"},
			want: plan{diff: true},
		},
		{name: "最上位の .gomuignore はモジュールごと流す", names: []string{".gomuignore"}, want: plan{modules: true}},
		{name: "名前が .gomuignore で終わるだけ", names: []string{"packages/core/x.gomuignore"}},
		{
			name: "モジュールの中の Go はモジュールごと流すものに入る", names: []string{".gomuignore", "packages/core/a.go", "tools/a.go"},
			want: plan{modules: true},
		},
		{
			name: "モジュールの外の Go はモジュールごと流しても差分で流す", names: []string{".gomuignore", "packages/coreX/a.go"},
			want: plan{diff: true, modules: true},
		},
		{
			name:  "モジュールの中の .gomuignore はその場所も比べる",
			names: []string{"apps/.gomuignore", "packages/core/cmd/wasm/.gomuignore", "tools/.gomuignore"},
			want:  plan{modules: true, ignoreDirs: []string{"packages/core/cmd/wasm", "tools"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := planDiff(tt.names); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("planDiff(%q) = %+v, want %+v", tt.names, got, tt.want)
			}
		})
	}
}

func TestGomuRuns(t *testing.T) {
	t.Parallel()
	diffRun := gomuRun{title: "gomu（差分のファイル）", rel: ".", flags: []string{"--base-sha", "abc"}}
	coreRun := gomuRun{title: "gomu（packages/core）", rel: "packages/core", flags: []string{notIncremental}}
	toolsRun := gomuRun{title: "gomu（tools）", rel: "tools", flags: []string{notIncremental}}
	tests := []struct {
		name string
		pl   plan
		want []gomuRun
	}{
		{name: "流すものが無い"},
		{name: "差分", pl: plan{diff: true}, want: []gomuRun{diffRun}},
		{
			name: "対象にあるはずのファイル", pl: plan{diff: true, targets: []string{"tools/a.go"}},
			want: []gomuRun{{title: diffRun.title, rel: ".", flags: diffRun.flags, want: []string{"tools/a.go"}}},
		},
		{name: "モジュールごと", pl: plan{modules: true}, want: []gomuRun{coreRun, toolsRun}},
		{name: "差分とモジュールごと", pl: plan{diff: true, modules: true}, want: []gomuRun{diffRun, coreRun, toolsRun}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := gomuRuns(tt.pl, "abc"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("gomuRuns() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDiffPlan(t *testing.T) {
	t.Parallel()
	ok := map[string]reply{
		revParse: {Out: "abc\n"}, lsBase: {Out: "a.go\x00"}, lsHead: {Out: "a.go\x00"},
		diffKey: {Out: "packages/core/a.go\x00"}, lsTree: {Out: "100644 blob aa\tpackages/core/a.go\x00"},
	}
	with := func(k string, r reply) map[string]reply {
		m := maps.Clone(ok)
		m[k] = r

		return m
	}
	tests := []struct {
		name    string
		base    string
		noGit   bool
		replies map[string]reply
		want    plan
		wantErr string
	}{
		{name: "差分を読む", base: "main", replies: ok, want: plan{diff: true, targets: []string{"packages/core/a.go"}}},
		{name: "MUTATION_BASE が空", wantErr: "MUTATION_BASE が空（make mutation-diff MUTATION_BASE=<ref>）"},
		{name: ".git が無い", base: "main", noGit: true, wantErr: ".git が無いと gomu が差分でなくすべてを流す"},
		{
			name: "コミットでない", base: "main", replies: with(revParse, reply{Err: commandtest.ErrExit}),
			wantErr: "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main",
		},
		{
			name: "改行を含む名前", base: "main", replies: with(lsHead, reply{Out: "a\nb\x00"}),
			wantErr: "HEAD の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない: \"a\\nb\"",
		},
		{
			name: "HEAD の木を読めない", base: "main", replies: with(lsTree, reply{Err: commandtest.ErrExit}),
			wantErr: "HEAD の木を読めない: exit status 1",
		},
		{
			name: ".gomuignore も変えたらモジュールごと流すので、最上位からの対象は見ない", base: "main",
			replies: with(diffKey, reply{Out: ".gomuignore\x00packages/core/a.go\x00x.go\x00"}),
			want:    plan{diff: true, modules: true},
		},
		{
			name: "差分を読めない", base: "main", replies: with(diffKey, reply{Err: commandtest.ErrExit}),
			wantErr: "MUTATION_BASE からの差分のファイルを読めない: exit status 1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, nil)
			f.env["MUTATION_BASE"] = tt.base
			if !tt.noGit {
				writeFile(t, filepath.Join(f.root, ".git"), "gitdir: x\n", 0o600)
			}
			r, _ := f.runner()
			base, pl, err := r.diffPlan(t.Context())
			wantBase := "abc"
			if tt.wantErr != "" {
				wantBase = ""
			}
			if base != wantBase || !reflect.DeepEqual(pl, tt.want) || errString(err) != tt.wantErr {
				t.Errorf("diffPlan() = %q, %+v, %v, want %q, %+v, %q", base, pl, err, wantBase, tt.want, tt.wantErr)
			}
		})
	}
}
