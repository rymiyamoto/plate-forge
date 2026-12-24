package main

import (
	"bytes"
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

func TestRunArgs(t *testing.T) {
	t.Parallel()
	const notSplit = "NG MUTATION_OUT と MUTATION_RECORDS は、MUTATION_SHARD で 2 台以上に分けたときだけ使える\n"
	tests := []struct {
		name     string
		args     []string
		getwdErr bool
		notRoot  bool
		shard    string
		outDir   string
		records  string
		wantCode int
		// 使い方などの出力の始まり
		wantOut string
	}{
		{name: "引数なし", wantCode: 2, wantOut: usageLine},
		{name: "知らない処理", args: []string{"x"}, wantCode: 2, wantOut: "知らない処理: x\n" + usageLine},
		{name: "フラグが先", args: []string{"-go", "go", "all"}, wantCode: 2, wantOut: "知らない処理: -go\n" + usageLine},
		{name: "使い方", args: []string{"all", "-h"}, wantCode: 0, wantOut: usageLine + "  -go string\n"},
		{
			name: "知らないフラグ", args: []string{"diff", "-x"}, wantCode: 2,
			wantOut: "flag provided but not defined: -x\n" + usageLine,
		},
		{name: "引数は取らない", args: []string{"all", "a"}, wantCode: 2, wantOut: usageLine},
		{name: "空の引数も取らない", args: []string{"diff", ""}, wantCode: 2, wantOut: usageLine},
		{name: "今いる場所を読めない", args: []string{"all"}, getwdErr: true, wantCode: 1,
			wantOut: "NG 今いるディレクトリを読めない: not found\n"},
		{name: "最上位でない", args: []string{"all"}, notRoot: true, wantCode: 1,
			wantOut: "NG 最上位を決められない: リポジトリの最上位で実行する（make -C <repo>）: "},
		{name: "台の指定の形が違う", args: []string{"all"}, shard: "0/4", wantCode: 1,
			wantOut: "NG MUTATION_SHARD は <何台目>/<台数>（1/4 など、1 始まり）で渡す（渡された値は \"0/4\"）\n"},
		{name: "相対パスの結果の置き場所", args: []string{"merge"}, outDir: "out", wantCode: 1,
			wantOut: "NG MUTATION_OUT と MUTATION_RECORDS は、道具が tools/ で動くので絶対パスで渡す（渡された値は \"out\"）\n"},
		{name: "相対パスの記録", args: []string{"all"}, outDir: "/out", records: "r.json", wantCode: 1,
			wantOut: "NG MUTATION_OUT と MUTATION_RECORDS は、道具が tools/ で動くので絶対パスで渡す（渡された値は \"r.json\"）\n"},
		{name: "分けないのに結果の置き場所", args: []string{"all"}, outDir: "/out", wantCode: 1, wantOut: notSplit},
		{name: "分けないのに記録", args: []string{"diff"}, records: "/r.json", wantCode: 1, wantOut: notSplit},
		{name: "1 台なのに結果の置き場所", args: []string{"all"}, shard: "1/1", outDir: "/out", wantCode: 1, wantOut: notSplit},
		{name: "空の go", args: []string{"all", "-go", ""}, wantCode: 1, wantOut: "NG GO: 空\n"},
		{name: "相対パスの go", args: []string{"diff", "-go", "bin/go"}, wantCode: 1,
			wantOut: "NG GO: 流す場所がリポジトリの最上位と違うので、絶対パスか PATH 上のコマンド名で渡す: bin/go\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			f.env["MUTATION_SHARD"], f.env["MUTATION_OUT"], f.env["MUTATION_RECORDS"] = tt.shard, tt.outDir, tt.records
			d := f.deps()
			if tt.getwdErr {
				d.getwd = func() (string, error) { return "", commandtest.ErrNotFound }
			}
			if tt.notRoot {
				d.getwd = func() (string, error) { return f.root, nil }
			}
			var out bytes.Buffer
			code := run(t.Context(), tt.args, d, ui.New(&out, &out, false), &out, &out)
			if code != tt.wantCode || !strings.HasPrefix(out.String(), tt.wantOut) || len(f.fake.Calls()) != 0 {
				t.Errorf("run(%q) = %d, %q（%d 回呼んだ）, want %d で %q で始まる", tt.args, code, out.String(),
					len(f.fake.Calls()), tt.wantCode, tt.wantOut)
			}
		})
	}
}

func TestGoVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		args    []string
		replies map[string]reply
		wantErr string
	}{
		{
			name: "GO が go でない（GO=true）", args: []string{"all", "-go", "true"},
			replies: map[string]reply{": /p/true version": {}},
			wantErr: "NG GO: 版の出力の形が違う: /p/true version: \"\"\n",
		},
		{name: "GO が動かない", args: []string{"all"}, replies: map[string]reply{goVersion: {Err: commandtest.ErrExit}},
			wantErr: "NG GO: 版を読めない: exit status 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := newFixture(t, tt.replies, nil).run(tt.args...)
			if got.code != 1 || got.errOut != tt.wantErr || len(got.calls) != 1 {
				t.Errorf("run(%q) = %d, %q, %q", tt.args, got.code, got.errOut, got.calls)
			}
		})
	}
}

func TestAll(t *testing.T) {
	t.Parallel()
	core, tools := gomuKey("packages/core", " "+notIncremental), gomuKey("tools", " "+notIncremental)
	scopeCore, scopeTools := scopeKey("packages/core"), scopeKey("tools")
	effects := map[string]effect{
		installKey: installEffect,
		core:       reportEffect("packages/core", "core report\n"),
		tools:      reportEffect("tools", "tools report\n"),
	}
	tests := []struct {
		name    string
		replies map[string]reply
		effects map[string]effect
		// この呼び出しの最中に止められたことにする（空なら止めない）
		cancelAt  string
		wantCalls []string
		wantOut   string
		wantErr   string
		wantCode  int
	}{
		{
			name: "通る", effects: effects,
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core, tools},
			wantOut: preparedOut + "core report\n[4/5] OK gomu（packages/core）\n" +
				"tools report\n[5/5] OK gomu（tools）\nOK ミューテーションテストの門を通った\n",
		},
		{
			name: "gomu が落ちても残りを流す", effects: effects, replies: map[string]reply{core: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core, tools},
			wantOut: preparedOut + "core report\n[4/5] NG gomu（packages/core）\n" +
				"tools report\n[5/5] OK gomu（tools）\n",
			wantErr: "      exit status 1\nNG ミューテーションテストの門で落ちた\n", wantCode: 1,
		},
		{
			name: "テストが落ちたら gomu は流さない", effects: effects, replies: map[string]reply{testToolsKey: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey},
			wantOut:   "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr:   "      tools: exit status 1\nNG テストが落ちたので gomu は流さない\n", wantCode: 1,
		},
		{
			name: "1 つ目の gomu で止められたら残りを流さない", effects: effects, cancelAt: core,
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core},
			wantOut: preparedOut + "core report\n[4/5] OK gomu（packages/core）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "最後の gomu で止められる", effects: effects, cancelAt: tools,
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core, tools},
			wantOut: preparedOut + "core report\n[4/5] OK gomu（packages/core）\n" +
				"tools report\n[5/5] OK gomu（tools）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "止められた gomu が落ちたら、その手順の理由は残し門で落ちたとは出さない", effects: effects, cancelAt: core,
			replies: map[string]reply{core: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey, goFlagsKey, testCoreKey, testToolsKey, scopeCore, scopeTools,
				core},
			wantOut: preparedOut + "core report\n[4/5] NG gomu（packages/core）\n",
			wantErr: "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
		{
			name: "gomu を入れられなければテストも流さない", replies: map[string]reply{installKey: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, installKey},
			wantOut:   "[1/5] NG " + installTitle + "\n",
			wantErr:   "      exit status 1\nNG gomu を入れられないので止めた\n", wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, tt.effects)
			f.cancelAt = tt.cancelAt
			got := f.run("all")
			if got.code != tt.wantCode || got.out != tt.wantOut || got.errOut != tt.wantErr {
				t.Errorf("run(all) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					got.code, got.out, got.errOut, tt.wantCode, tt.wantOut, tt.wantErr)
			}
			checkList(t, "呼んだもの", got.calls, tt.wantCalls)
			if _, err := os.Stat(filepath.Join(f.root, "tmp")); err == nil {
				t.Error("一時の場所が残っている")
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
			name: "外れるファイルを確かめられなければ gomu は流さない", names: "packages/core/x.go\x00", replies: ignoreFail,
			effects: map[string]effect{installKey: installEffect},
			wantCalls: append(append([]string{goVersion}, gitCalls...),
				installKey, goFlagsKey, testCoreKey, testToolsKey, scopeKey("packages/core"), scopeKey("tools"), renKey),
			wantOut: preparedOut + "[4/5] NG " + ignoreTitle + "\n",
			wantErr: "      MUTATION_BASE から HEAD への移動を読めない: exit status 1\n" +
				"NG 門から外れるファイルが増えたので gomu は流さない\n",
			wantCode: 1,
		},
		{
			name: "テストが落ちたら外れるファイルも確かめない", names: "packages/core/x.go\x00",
			replies:   map[string]reply{testCoreKey: {Err: commandtest.ErrExit}},
			effects:   map[string]effect{installKey: installEffect},
			wantCalls: append(append([]string{goVersion}, gitCalls...), installKey, goFlagsKey, testCoreKey, testToolsKey),
			wantOut:   "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr:   "      packages/core: exit status 1\nNG テストが落ちたので gomu は流さない\n", wantCode: 1,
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

// gomu を流すところまでは、本物の git と偽物の gomu で確かめる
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
			name: "テストを変えても差分のファイルだけを流す",
			head: map[string]string{"packages/core/a.go": "package x // 1\n", "tools/b/b_test.go": "package b\n"},
			effects: func(base string) map[string]effect {
				return map[string]effect{
					installKey:                        installEffect,
					gomuKey(".", " --base-sha "+base): reportEffect(".", "diff report\n"),
				}
			},
			wantOut: []string{
				"[4/5] OK " + ignoreTitle, "diff report", "[5/5] OK gomu（差分のファイル）", "OK ミューテーションテストの門を通った",
			},
		},
		{
			name: "テストだけを変えたら流さない", head: map[string]string{"tools/b/b_test.go": "package b\n"},
			effects: func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			wantOut: []string{
				"[4/4] OK " + ignoreTitle, "差分に変異の対象の Go ファイルがないので流さない", "OK ミューテーションテストの門を通った",
			},
		},
		{
			name: ".gomuignore を変えたらモジュールごと流す",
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
				"[6/6] OK gomu（tools）", "OK ミューテーションテストの門を通った",
			},
		},
		{
			name: "止められた gomu が対象なしでも流さなかったとは言わない", head: map[string]string{"packages/core/a.go": "package x // 1\n"},
			effects:  func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			cancelAt: func(base string) string { return gomuKey(".", " --base-sha "+base) },
			wantOut:  []string{"[4/5] OK " + ignoreTitle, "[5/5] OK gomu（差分のファイル）"},
			wantErr:  "NG 止められた\n", wantCode: 1,
		},
		{
			name: "Go のファイルを変えていなければ流さない", head: map[string]string{"README.md": "x\n"},
			effects: func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			wantOut: []string{
				"[4/4] OK " + ignoreTitle, "差分に変異の対象の Go ファイルがないので流さない", "OK ミューテーションテストの門を通った",
			},
		},
		{
			name: "対象が無くても落ちたら流さなかったとは言わない", head: map[string]string{"packages/core/a.go": "package x // 1\n"},
			replies: map[string]reply{}, wantCode: 1,
			effects: func(string) map[string]effect { return map[string]effect{installKey: installEffect} },
			wantOut: []string{"[4/5] OK " + ignoreTitle, "[5/5] NG gomu（差分のファイル）"},
			wantErr: "      exit status 1\nNG ミューテーションテストの門で落ちた\n",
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

// 止められていれば、作れない理由でなく止められたことだけを出す
func TestWithTempCannotCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 一時の場所の下の t を作れないようにするか（でなければ一時の場所そのものを作れない）
		under    bool
		canceled bool
		want     string
	}{
		{name: "作れない", want: "NG 一時の場所を作れない: not found\n"},
		{name: "作れずに止められた", canceled: true, want: "NG 止められた\n"},
		{name: "下に作れない", under: true, want: "NG 一時の場所を作れない: "},
		{name: "下に作れずに止められた", under: true, canceled: true, want: "NG 止められた\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d := f.deps()
			p := filepath.Join(f.root, "tmp")
			d.mkdirTemp = func(string, string) (string, error) {
				if tt.canceled {
					cancel()
				}
				if !tt.under {
					return "", commandtest.ErrNotFound
				}
				writeFile(t, filepath.Join(p, "t"), "", 0o600)

				return p, nil
			}
			var out bytes.Buffer
			code := run(ctx, []string{"all"}, d, ui.New(&out, &out, false), &out, &out)
			if code != 1 || !strings.HasPrefix(out.String(), tt.want) || strings.Count(out.String(), "\n") != 1 {
				t.Errorf("run() = %d, %q, want 1, %q で始まる一行", code, out.String(), tt.want)
			}
			if _, err := os.Stat(p); err == nil {
				t.Error("一時の場所が残っている")
			}
		})
	}
}

// 手順が通っても、消せなければ落ちたことにする
func TestWithTempCannotRemove(t *testing.T) {
	t.Parallel()
	r, out := newFixture(t, nil, nil).runner()
	tmp := filepath.Join(t.TempDir(), "tmp")
	r.mkdir = func(string, string) (string, error) { return tmp, os.Mkdir(tmp, 0o700) }
	var removed string
	r.removeAll = func(p string) error {
		removed = p

		return commandtest.ErrNotFound
	}
	var ran bool
	passed := r.withTemp(t.Context(), func(r *runner, _ context.Context) bool {
		ran = r.tmp == tmp

		return true
	})
	if passed || !ran || removed != tmp || out.String() != "NG 一時の場所を消せない: not found\n" {
		t.Errorf("withTemp() = %v, 手順で一時の場所を使えた %v, %q を消した, %q", passed, ran, removed, out.String())
	}
}

// 落ちたところごとに、落ちた理由を出す。止められていれば理由の行でなく止められたことを出し、
// 手順の中で Report が出した行は残す
func TestFailedOrCanceled(t *testing.T) {
	t.Parallel()
	fail := reply{Err: commandtest.ErrExit}
	tests := []struct {
		name     string
		sub      string
		failAt   string
		canceled bool
		wantOut  string
		wantErr  string
	}{
		{name: "go の版の確かめで落ちる", sub: "all", failAt: goVersion, wantErr: "NG GO: 版を読めない: exit status 1\n"},
		{name: "go の版の確かめで止められる", sub: "all", failAt: goVersion, canceled: true, wantErr: "NG 止められた\n"},
		{
			name: "gomu を入れるところで落ちる", sub: "all", failAt: installKey, wantOut: "[1/5] NG " + installTitle + "\n",
			wantErr: "      exit status 1\nNG gomu を入れられないので止めた\n",
		},
		{
			name: "gomu を入れるところで止められる", sub: "all", failAt: installKey, canceled: true,
			wantOut: "[1/5] NG " + installTitle + "\n", wantErr: "      exit status 1\nNG 止められた\n",
		},
		{
			name: "GOFLAGS を読むところで落ちる", sub: "all", failAt: goFlagsKey,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr: "      GOFLAGS を読めない: exit status 1\nNG テストが落ちたので gomu は流さない\n",
		},
		{
			name: "テストで落ちる", sub: "all", failAt: testToolsKey,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr: "      tools: exit status 1\nNG テストが落ちたので gomu は流さない\n",
		},
		{
			name: "テストで止められる", sub: "all", failAt: testToolsKey, canceled: true,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr: "      tools: exit status 1\nNG 止められた\n",
		},
		{
			name: "対象の抜けの確かめで止められる", sub: "all", failAt: scopeKey("tools"), canceled: true,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] OK " + testTitle + "\n[3/5] NG " + scopeTitle + "\n",
			wantErr: "      gomu --dry-run: exit status 1\nNG 止められた\n",
		},
		{
			name: "差分を読むところで落ちる", sub: subDiff, failAt: revParse,
			wantErr: "NG MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main\n",
		},
		{name: "差分を読むところで止められる", sub: subDiff, failAt: revParse, canceled: true, wantErr: "NG 止められた\n"},
		{
			name: "外れるファイルの確かめで落ちる", sub: subDiff, failAt: renKey, wantOut: preparedOut + "[4/5] NG " + ignoreTitle + "\n",
			wantErr: "      MUTATION_BASE から HEAD への移動を読めない: exit status 1\n" +
				"NG 門から外れるファイルが増えたので gomu は流さない\n",
		},
		{
			name: "外れるファイルの確かめで止められる", sub: subDiff, failAt: renKey, canceled: true,
			wantOut: preparedOut + "[4/5] NG " + ignoreTitle + "\n",
			wantErr: "      MUTATION_BASE から HEAD への移動を読めない: exit status 1\nNG 止められた\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			replies := map[string]reply{revParse: {Out: "abc\n"}, diffKey: {Out: "packages/core/x.go\x00"}, tt.failAt: fail}
			f := newFixture(t, replies, map[string]effect{installKey: installEffect})
			f.env["MUTATION_BASE"] = "main"
			writeFile(t, filepath.Join(f.root, ".git"), "", 0o600)
			if tt.canceled {
				f.cancelAt = tt.failAt
			}
			got := f.run(tt.sub)
			if got.code != 1 || got.out != tt.wantOut || got.errOut != tt.wantErr {
				t.Errorf("run(%s) = %d, 標準出力 %q, 標準エラー %q\nwant 1, %q, %q",
					tt.sub, got.code, got.out, got.errOut, tt.wantOut, tt.wantErr)
			}
			if got.calls[len(got.calls)-1] != tt.failAt {
				t.Errorf("最後に呼んだもの = %q, want %q", got.calls[len(got.calls)-1], tt.failAt)
			}
		})
	}
}

// 止められたら、手順が通っても落ちたことにする
func TestCanceled(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, map[string]effect{installKey: installEffect})
	ctx, cancel := context.WithCancel(t.Context())
	d := f.deps()
	d.command = func(c context.Context, call command.Call) (string, error) {
		out, err := f.command(c, call)
		if strings.HasSuffix(call.String(), "go test ./...") {
			cancel()
		}

		return out, err
	}
	var out bytes.Buffer
	code := run(ctx, []string{"all"}, d, ui.New(&out, &out, false), &out, &out)
	if code != 1 || !strings.HasSuffix(out.String(), "NG 止められた\n") {
		t.Errorf("run() = %d, %q", code, out.String())
	}
}

// 止められるのは手順の途中か、手順のあとの後片付けの間
func TestRunSteps(t *testing.T) {
	t.Parallel()
	const cannotRemove = "NG 一時の場所を消せない: not found\n"
	tests := []struct {
		name string
		// 手順が通ったか
		passed bool
		// 手順の途中で止められたか・後片付けの間に止められたか
		canceledInStep, canceledInCleanup bool
		// 一時の場所を消せないか
		removeFails bool
		wantCode    int
		wantOut     string
	}{
		{name: "通った", passed: true},
		{name: "落ちた", wantCode: 1},
		{name: "手順の途中で止められた", canceledInStep: true, wantCode: 1, wantOut: "NG 止められた\n"},
		{
			name: "門を通ったあと後片付けの間に止められた", passed: true, canceledInCleanup: true, wantCode: 1,
			wantOut: "NG 後片付けの間に止められた\n",
		},
		{name: "落ちたあと後片付けの間に止められた", canceledInCleanup: true, wantCode: 1, wantOut: "NG 止められた\n"},
		{
			name: "手順の最後で止められても門を通ったなら後片付けの間に止められたとみなす", passed: true, canceledInStep: true,
			wantCode: 1, wantOut: "NG 後片付けの間に止められた\n",
		},
		{name: "通ったが消せない", passed: true, removeFails: true, wantCode: 1, wantOut: cannotRemove},
		{name: "落ちて消せない", removeFails: true, wantCode: 1, wantOut: cannotRemove},
		{
			name: "手順の途中で止められて消せない", canceledInStep: true, removeFails: true, wantCode: 1,
			wantOut: cannotRemove + "NG 止められた\n",
		},
		{
			name: "門を通ったあと後片付けの間に止められて消せない", passed: true, canceledInCleanup: true, removeFails: true,
			wantCode: 1, wantOut: cannotRemove + "NG 後片付けの間に止められた\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, out := newFixture(t, nil, nil).runner()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tmp := filepath.Join(t.TempDir(), "tmp")
			r.mkdir = func(string, string) (string, error) { return tmp, os.Mkdir(tmp, 0o700) }
			r.removeAll = func(p string) error {
				if tt.canceledInCleanup {
					cancel()
				}
				if err := os.RemoveAll(p); err != nil {
					t.Error(err)
				}
				if tt.removeFails {
					return commandtest.ErrNotFound
				}

				return nil
			}
			code := r.runSteps(ctx, func(*runner, context.Context) bool {
				if tt.canceledInStep {
					cancel()
				}

				return tt.passed
			})
			if code != tt.wantCode || out.String() != tt.wantOut {
				t.Errorf("runSteps() = %d, %q, want %d, %q", code, out.String(), tt.wantCode, tt.wantOut)
			}
		})
	}
}

// /dev/null は文字デバイスなので端末として扱われる。端末でないほうの一時ファイルに書かれたものを見る
func TestCLI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		args           []string
		terminalStdout bool
		noColor        string
		wantCode       int
		want           string
	}{
		{name: "標準出力だけが端末なら飾らない", args: []string{"prog", "all", "-go", ""}, terminalStdout: true,
			wantCode: 1, want: "NG GO: 空\n"},
		{name: "最初の引数はプログラムの名前", args: []string{"prog", "-h"}, terminalStdout: true, wantCode: 2,
			want: "知らない処理: -h\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			terminal, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = terminal.Close() })
			plain, err := os.CreateTemp(t.TempDir(), "out")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = plain.Close() })
			stdout, stderr := plain, terminal
			if tt.terminalStdout {
				stdout, stderr = terminal, plain
			}
			code := cli(t.Context(), tt.args, stdout, stderr, newFixture(t, nil, nil).deps())
			if _, err = plain.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(plain)
			if err != nil {
				t.Fatal(err)
			}
			if code != tt.wantCode || !strings.HasPrefix(string(got), tt.want) {
				t.Errorf("cli(%q) = %d, %q, want %d で %q で始まる", tt.args, code, got, tt.wantCode, tt.want)
			}
		})
	}
}

// 分けて流すときと merge では、結果の置き場所と記録を受け取る
func TestNewRunnerResultFiles(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ sub, shard string }{
		{sub: "all", shard: "1/2"}, {sub: subDiff, shard: "2/2"}, {sub: subMerge},
	} {
		t.Run(tt.sub, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			f.env["MUTATION_SHARD"], f.env["MUTATION_OUT"], f.env["MUTATION_RECORDS"] = tt.shard, "/out", "/r.json"
			var out bytes.Buffer
			r, err := newRunner(t.Context(), f.deps(), ui.New(&out, &out, false), &out, tt.sub, "go")
			if err != nil {
				t.Fatal(err)
			}
			if want := (resultFiles{outDir: "/out", recordsFile: "/r.json"}); r.resultFiles != want {
				t.Errorf("resultFiles = %+v, want %+v", r.resultFiles, want)
			}
		})
	}
}
