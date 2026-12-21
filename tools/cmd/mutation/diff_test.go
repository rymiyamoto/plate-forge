package main

import (
	"maps"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		wantKind change
		wantDir  string
	}{
		{name: ".gomuignore", wantKind: ignoreChange},
		{name: "apps/.gomuignore", wantKind: ignoreChange},
		{name: "packages/core/.gomuignore", wantKind: ignoreChange, wantDir: "packages/core"},
		{name: "packages/core/cmd/wasm/.gomuignore", wantKind: ignoreChange, wantDir: "packages/core/cmd/wasm"},
		{name: "tools/cmd/.gomuignore", wantKind: ignoreChange, wantDir: "tools/cmd"},
		{name: "packages/core/x.gomuignore", wantKind: otherChange},
		{name: "packages/core/testdata/a.txt", wantKind: testChange, wantDir: "packages/core"},
		{name: "packages/core/a/testdata/b/c.go", wantKind: testChange, wantDir: "packages/core/a"},
		{name: "tools/cmd/x/testdata/a", wantKind: testChange, wantDir: "tools/cmd/x"},
		{name: "apps/testdata/a.go", wantKind: otherChange},
		{name: "testdata/a.go", wantKind: sourceChange},
		{name: "packages/core/mytestdata/a.txt", wantKind: otherChange},
		{name: "packages/core/a_test.go", wantKind: testChange, wantDir: "packages/core"},
		{name: "tools/cmd/x/a_test.go", wantKind: testChange, wantDir: "tools/cmd/x"},
		{name: "apps/a_test.go", wantKind: otherChange},
		{name: "packages/core/a.go", wantKind: sourceChange},
		{name: "apps/a.go", wantKind: sourceChange},
		{name: "packages/core/a.go.txt", wantKind: otherChange},
		{name: "packages/core/go.mod", wantKind: otherChange},
		{name: "packages/coreX/a_test.go", wantKind: otherChange},
		{name: "packages/coreX/testdata/a", wantKind: otherChange},
		{name: "packages/core", wantKind: otherChange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			kind, dir := classify(tt.name)
			if kind != tt.wantKind || dir != tt.wantDir {
				t.Errorf("classify(%q) = %v, %q, want %v, %q", tt.name, kind, dir, tt.wantKind, tt.wantDir)
			}
		})
	}
}

func TestPlanDiff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		names []string
		want  plan
	}{
		{name: "差分が無い"},
		{name: "Go でない", names: []string{"README.md", "apps/a_test.go"}},
		{name: "Go のファイル", names: []string{"packages/core/a.go"}, want: plan{diff: true}},
		{
			name: "テストを変えたパッケージの中だけ", names: []string{"packages/core/a/b.go", "packages/core/a/b_test.go"},
			want: plan{covered: true, dirs: []string{"packages/core/a"}},
		},
		{
			name:  "テストを変えたパッケージの外もある",
			names: []string{"packages/core/a/b.go", "packages/core/c.go", "packages/core/a/b_test.go"},
			want:  plan{diff: true, dirs: []string{"packages/core/a"}},
		},
		{
			name: "下の階層もディレクトリごと流す所に入る", names: []string{"packages/core/a/b/c.go", "packages/core/a/x_test.go"},
			want: plan{covered: true, dirs: []string{"packages/core/a"}},
		},
		{
			name: "名前の前が同じだけのディレクトリは入らない", names: []string{"packages/core/ab/c.go", "packages/core/a/x_test.go"},
			want: plan{diff: true, dirs: []string{"packages/core/a"}},
		},
		{
			name:  "下の階層のディレクトリは上のものにまとめる",
			names: []string{"tools/a/b/x_test.go", "tools/a/y_test.go", "tools/c/testdata/z", "tools/a/b/c/w_test.go"},
			want:  plan{dirs: []string{"tools/a", "tools/c"}},
		},
		{
			name: "最上位の .gomuignore はモジュールごと流す", names: []string{".gomuignore", "packages/core/a/x_test.go", "tools/a.go"},
			want: plan{covered: true, dirs: []string{"packages/core", "tools"}},
		},
		{
			name: "モジュールの中の .gomuignore はその場所も比べる", names: []string{"packages/core/cmd/wasm/.gomuignore", "tools/.gomuignore"},
			want: plan{dirs: []string{"packages/core", "tools"}, ignoreDirs: []string{"packages/core/cmd/wasm", "tools"}},
		},
		{
			name: "モジュールの外の Go はモジュールごと流しても差分だけを流す", names: []string{".gomuignore", "apps/a.go"},
			want: plan{diff: true, dirs: []string{"packages/core", "tools"}},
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
	dirRun := func(d string) gomuRun {
		return gomuRun{
			title: "gomu（" + d + " をディレクトリごと。テストか testdata か .gomuignore を変えた）",
			rel:   d, flags: []string{notIncremental},
		}
	}
	diffRun := gomuRun{title: "gomu（差分のファイル）", rel: ".", flags: []string{"--base-sha", "abc"}}
	tests := []struct {
		name    string
		pl      plan
		want    []gomuRun
		wantOut string
	}{
		{name: "流すものが無い"},
		{name: "差分", pl: plan{diff: true}, want: []gomuRun{diffRun}},
		{
			name: "差分とディレクトリ", pl: plan{diff: true, dirs: []string{"packages/core/a", "tools"}},
			want: []gomuRun{diffRun, dirRun("packages/core/a"), dirRun("tools")},
		},
		{
			name: "ディレクトリだけ", pl: plan{covered: true, dirs: []string{"packages/core/a"}},
			want:    []gomuRun{dirRun("packages/core/a")},
			wantOut: "差分の Go ファイルはどれもディレクトリごと流すので、差分だけを流す回は省く\n",
		},
		{name: "HEAD に無いディレクトリは流さない", pl: plan{dirs: []string{"packages/core/gone", "packages/core/file"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			writeFile(t, filepath.Join(f.root, "packages", "core", "a", "x.go"), "", 0o600)
			writeFile(t, filepath.Join(f.root, "packages", "core", "file"), "", 0o600)
			r, out := f.runner()
			got := r.gomuRuns(tt.pl, "abc")
			if !reflect.DeepEqual(got, tt.want) || out.String() != tt.wantOut {
				t.Errorf("gomuRuns() = %+v, %q, want %+v, %q", got, out.String(), tt.want, tt.wantOut)
			}
		})
	}
}

func TestDiffPlan(t *testing.T) {
	t.Parallel()
	ok := map[string]reply{
		revParse: {Out: "abc\n"}, lsBase: {Out: "a.go\x00"}, lsHead: {Out: "a.go\x00"},
		diffKey: {Out: "packages/core/a.go\x00"},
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
		{name: "差分を読む", base: "main", replies: ok, want: plan{diff: true}},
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
