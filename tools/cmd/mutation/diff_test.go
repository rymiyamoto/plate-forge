package main

import (
	"bytes"
	"maps"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

const lsTree = ": git ls-tree -r -z HEAD"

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
		{name: "テストと testdata だけなら実行しない", names: []string{"packages/core/a_test.go", "tools/x/testdata/a.txt"}},
		{
			name: "テストも変えたら変えた Go のファイルだけを対象にする", names: []string{"packages/core/a/b_test.go", "packages/core/c.go"},
			want: plan{diff: true},
		},
		{name: "最上位の .gomuignore はモジュール全体を対象にする", names: []string{".gomuignore"}, want: plan{modules: true}},
		{name: "名前が .gomuignore で終わるだけ", names: []string{"packages/core/x.gomuignore"}},
		{
			name: "モジュールの中の Go はモジュール全体の対象に入る", names: []string{".gomuignore", "packages/core/a.go", "tools/a.go"},
			want: plan{modules: true},
		},
		{
			name: "モジュールの外の Go はモジュール全体を対象にしても差分で対象にする", names: []string{".gomuignore", "packages/coreX/a.go"},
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
		{name: "対象が無い"},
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
		{name: ".git が無い", base: "main", noGit: true, wantErr: ".git が無いと gomu が差分でなくすべてを対象にする"},
		{
			name: "コミットでない", base: "main", replies: with(revParse, reply{Err: commandtest.ErrExit}),
			wantErr: "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main",
		},
		{
			name: "改行を含む名前", base: "main", replies: with(lsHead, reply{Out: "a\nb\x00"}),
			wantErr: "HEAD のツリーに改行を含むファイル名があり、移動やゲートの対象から外れたファイルを名前で突き合わせられない: \"a\\nb\"",
		},
		{
			name: "HEAD のツリーを読めない", base: "main", replies: with(lsTree, reply{Err: commandtest.ErrExit}),
			wantErr: "HEAD のツリーを読めない: exit status 1",
		},
		{
			name: ".gomuignore も変えたらモジュール全体を対象にするので、最上位からの対象は見ない", base: "main",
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

func TestDiff(t *testing.T) {
	t.Parallel()
	gitCalls := []string{revParse, lsBase, lsHead, diffKey, lsTree}
	ignoreFail := map[string]reply{renKey: {Err: commandtest.ErrExit}}
	tests := []struct {
		name string
		// git diff の名前の一覧
		names     string
		replies   map[string]reply
		effects   map[string]effect
		wantCalls []string
		wantOut   string
		wantErr   string
		wantCode  int
	}{
		{
			name: "差分を読めない", replies: map[string]reply{revParse: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, revParse},
			wantErr:   "NG MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main\n", wantCode: 1,
		},
		{
			name: "外れるファイルを確かめられなければ gomu は実行しない", names: "packages/core/x.go\x00", replies: ignoreFail,
			effects: map[string]effect{installKey: installEffect},
			wantCalls: append(append([]string{goVersion}, gitCalls...),
				installKey, goFlagsKey, testCoreKey, testToolsKey, scopeKey("packages/core"), scopeKey("tools"), renKey),
			wantOut: preparedOut + "[4/5] NG " + ignoreTitle + "\n",
			wantErr: "      MUTATION_BASE から HEAD への移動を読めない: exit status 1\n" +
				"NG ゲートの対象から外れるファイルが増えたので gomu は実行しない\n",
			wantCode: 1,
		},
		{
			name: "テストが落ちたら外れるファイルも確かめない", names: "packages/core/x.go\x00",
			replies:   map[string]reply{testCoreKey: {Err: commandtest.ErrExit}},
			effects:   map[string]effect{installKey: installEffect},
			wantCalls: append(append([]string{goVersion}, gitCalls...), installKey, goFlagsKey, testCoreKey, testToolsKey),
			wantOut:   "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr:   "      packages/core: exit status 1\nNG テストが落ちたので gomu は実行しない\n", wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			all := map[string]reply{revParse: {Out: "abc\n"}, diffKey: {Out: tt.names}}
			maps.Copy(all, tt.replies)
			f := newFixture(t, all, tt.effects)
			f.env["MUTATION_BASE"] = "main"
			writeFile(t, filepath.Join(f.root, ".git"), "", 0o600)
			got := f.run("diff")
			if got.code != tt.wantCode || got.out != tt.wantOut || got.errOut != tt.wantErr {
				t.Errorf("run(diff) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					got.code, got.out, got.errOut, tt.wantCode, tt.wantOut, tt.wantErr)
			}
			checkList(t, "呼んだもの", got.calls, tt.wantCalls)
		})
	}
}

// gomu を実行するところまでは、本物の git と偽物の gomu で確かめる
func TestDiffRuns(t *testing.T) {
	t.Parallel()
	ok := func(d string) []func() (string, reply) { return lists(d, []string{"a.go"}, []string{"a.go"}, nil, nil) }
	dryRuns := replies(append(append(ok("."), ok("packages/core")...), ok("tools")...)...)
	tests := []struct {
		name string
		// HEAD で変えるファイル
		head    map[string]string
		replies map[string]reply
		effects func(base string) map[string]effect
		// この呼び出しの最中に止められたことにする（空なら止めない）
		cancelAt func(base string) string
		wantOut  []string
		wantErr  string
		wantCode int
	}{
		{
			name: "テストを変えても差分のファイルだけを対象にする",
			head: map[string]string{"packages/core/a.go": "package x // 1\n", "tools/b/b_test.go": "package b\n"},
			effects: func(base string) map[string]effect {
				return map[string]effect{
					installKey:                        installEffect,
					gomuKey(".", " --base-sha "+base): reportEffect(".", "diff report\n"),
				}
			},
			wantOut: []string{
				"[4/5] OK " + ignoreTitle, "diff report", "[5/5] OK gomu（差分のファイル）", "OK ミューテーションテストのゲートを通った",
			},
		},
		{
			name: "テストだけを変えたら実行しない", head: map[string]string{"tools/b/b_test.go": "package b\n"},
			effects: func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			wantOut: []string{
				"[4/4] OK " + ignoreTitle, "差分に変異の対象の Go ファイルがないので実行しない", "OK ミューテーションテストのゲートを通った",
			},
		},
		{
			name: ".gomuignore を変えたらモジュール全体を対象にする",
			head: map[string]string{".gomuignore": "x\n", "packages/core/a.go": "package x // 1\n"},
			effects: func(string) map[string]effect {
				return map[string]effect{
					installKey: installEffect,
					gomuKey("packages/core", " "+notIncremental): reportEffect("packages/core", "core report\n"),
					gomuKey("tools", " "+notIncremental):         reportEffect("tools", "tools report\n"),
				}
			},
			wantOut: []string{
				"[4/6] OK " + ignoreTitle, "core report", "[5/6] OK gomu（packages/core）", "tools report",
				"[6/6] OK gomu（tools）", "OK ミューテーションテストのゲートを通った",
			},
		},
		{
			name: "止められた gomu が対象なしでも実行しなかったとは言わない", head: map[string]string{"packages/core/a.go": "package x // 1\n"},
			effects:  func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			cancelAt: func(base string) string { return gomuKey(".", " --base-sha "+base) },
			wantOut:  []string{"[4/5] OK " + ignoreTitle, "[5/5] OK gomu（差分のファイル）"},
			wantErr:  "NG 止められた\n", wantCode: 1,
		},
		{
			name: "Go のファイルを変えていなければ実行しない", head: map[string]string{"README.md": "x\n"},
			effects: func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			wantOut: []string{
				"[4/4] OK " + ignoreTitle, "差分に変異の対象の Go ファイルがないので実行しない", "OK ミューテーションテストのゲートを通った",
			},
		},
		{
			name: "対象が無くても落ちたら実行しなかったとは言わない", head: map[string]string{"packages/core/a.go": "package x // 1\n"},
			replies: map[string]reply{}, wantCode: 1,
			effects: func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			wantOut: []string{"[4/5] OK " + ignoreTitle, "[5/5] NG gomu（差分のファイル）"},
			wantErr: "      exit status 1\nNG ミューテーションテストのゲートで落ちた\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, dryRuns, nil)
			maps.Copy(f.fake.Replies, tt.replies)
			git(t, f.root, "init", "-q")
			base := commit(t, f.root, withMods(map[string]string{"packages/core/a.go": "package x\n"}))
			commit(t, f.root, tt.head)
			f.fake.Replies[": "+gomuEnvKey+" "+gomuBin+" run . --dry-run --base-sha "+base] = reply{
				Out: "packages/core/a.go (1 mutants)\n\nTotal: 1 mutant(s) across 1 file(s)\n",
			}
			if tt.replies != nil {
				f.fake.Replies[gomuKey(".", " --base-sha "+base)] = reply{Err: commandtest.ErrExit}
			}
			f.effects = tt.effects(base)
			if tt.cancelAt != nil {
				f.cancelAt = tt.cancelAt(base)
			}
			f.env["MUTATION_BASE"] = base
			d := f.deps()
			d.command = mixedCommand(command.New(gitEnv(), nil, nil), f)
			var out, errOut bytes.Buffer
			code := run(f.context(), []string{"diff"}, d, ui.New(&out, &errOut, false), &out, &errOut)
			lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
			if code != tt.wantCode || errOut.String() != tt.wantErr || len(lines) < len(tt.wantOut) ||
				strings.Join(lines[len(lines)-len(tt.wantOut):], "\n") != strings.Join(tt.wantOut, "\n") {
				t.Errorf("run(diff) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q で終わる, %q",
					code, out.String(), errOut.String(), tt.wantCode, tt.wantOut, tt.wantErr)
			}
		})
	}
}
