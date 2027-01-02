package main

import (
	"bytes"
	"context"
	"io"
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
	const notSplit = "NG MUTATION_OUT と MUTATION_RECORDS は、MUTATION_SHARD で 2 シャード以上に分けたときだけ使える\n"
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
		{name: "シャードの指定の形が違う", args: []string{"all"}, shard: "0/4", wantCode: 1,
			wantOut: "NG MUTATION_SHARD は <番号>/<シャード数>（1/4 など、1 始まり）で渡す（渡された値は \"0/4\"）\n"},
		{name: "相対パスの結果の置き場所", args: []string{"merge"}, outDir: "out", wantCode: 1,
			wantOut: "NG MUTATION_OUT と MUTATION_RECORDS は、ツールが tools/ で動くので絶対パスで渡す（渡された値は \"out\"）\n"},
		{name: "相対パスの記録", args: []string{"all"}, outDir: "/out", records: "r.json", wantCode: 1,
			wantOut: "NG MUTATION_OUT と MUTATION_RECORDS は、ツールが tools/ で動くので絶対パスで渡す（渡された値は \"r.json\"）\n"},
		{name: "分けないのに結果の置き場所", args: []string{"all"}, outDir: "/out", wantCode: 1, wantOut: notSplit},
		{name: "分けないのに記録", args: []string{"diff"}, records: "/r.json", wantCode: 1, wantOut: notSplit},
		{name: "1 シャードなのに結果の置き場所", args: []string{"all"}, shard: "1/1", outDir: "/out", wantCode: 1, wantOut: notSplit},
		{name: "空の go", args: []string{"all", "-go", ""}, wantCode: 1, wantOut: "NG GO: 空\n"},
		{name: "相対パスの go", args: []string{"diff", "-go", "bin/go"}, wantCode: 1,
			wantOut: "NG GO: 実行する場所がリポジトリの最上位と違うので、絶対パスか PATH 上のコマンド名で渡す: bin/go\n"},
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
			wantErr: "NG GO: バージョンの出力の形式が違う: /p/true version: \"\"\n",
		},
		{name: "GO が動かない", args: []string{"all"}, replies: map[string]reply{goVersion: {Err: commandtest.ErrExit}},
			wantErr: "NG GO: バージョンを読めない: exit status 1\n"},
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

// 止められていれば、作れない理由でなく止められたことだけを出す
func TestWithTempCannotCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// 一時ディレクトリの下の t を作れないようにするか（でなければ一時ディレクトリそのものを作れない）
		under    bool
		canceled bool
		want     string
	}{
		{name: "作れない", want: "NG 一時ディレクトリを作れない: not found\n"},
		{name: "作れずに止められた", canceled: true, want: "NG 止められた\n"},
		{name: "下に作れない", under: true, want: "NG 一時ディレクトリを作れない: "},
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
				t.Error("一時ディレクトリが残っている")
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
	if passed || !ran || removed != tmp || out.String() != "NG 一時ディレクトリを消せない: not found\n" {
		t.Errorf("withTemp() = %v, 手順で一時ディレクトリを使えた %v, %q を消した, %q", passed, ran, removed, out.String())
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
		{name: "go のバージョンの確認で落ちる", sub: "all", failAt: goVersion, wantErr: "NG GO: バージョンを読めない: exit status 1\n"},
		{name: "go のバージョンの確認で止められる", sub: "all", failAt: goVersion, canceled: true, wantErr: "NG 止められた\n"},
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
			wantErr: "      GOFLAGS を読めない: exit status 1\nNG テストが落ちたので gomu は実行しない\n",
		},
		{
			name: "テストで落ちる", sub: "all", failAt: testToolsKey,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr: "      tools: exit status 1\nNG テストが落ちたので gomu は実行しない\n",
		},
		{
			name: "テストで止められる", sub: "all", failAt: testToolsKey, canceled: true,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] NG " + testTitle + "\n",
			wantErr: "      tools: exit status 1\nNG 止められた\n",
		},
		{
			name: "対象の抜けの確認で止められる", sub: "all", failAt: scopeKey("tools"), canceled: true,
			wantOut: "[1/5] OK " + installTitle + "\n[2/5] OK " + testTitle + "\n[3/5] NG " + scopeTitle + "\n",
			wantErr: "      gomu --dry-run: exit status 1\nNG 止められた\n",
		},
		{
			name: "差分を読むところで落ちる", sub: subDiff, failAt: revParse,
			wantErr: "NG MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main\n",
		},
		{name: "差分を読むところで止められる", sub: subDiff, failAt: revParse, canceled: true, wantErr: "NG 止められた\n"},
		{
			name: "外れるファイルの確認で落ちる", sub: subDiff, failAt: renKey, wantOut: preparedOut + "[4/5] NG " + ignoreTitle + "\n",
			wantErr: "      MUTATION_BASE から HEAD への移動を読めない: exit status 1\n" +
				"NG ゲートの対象から外れるファイルが増えたので gomu は実行しない\n",
		},
		{
			name: "外れるファイルの確認で止められる", sub: subDiff, failAt: renKey, canceled: true,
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
	const cannotRemove = "NG 一時ディレクトリを消せない: not found\n"
	tests := []struct {
		name string
		// 手順が通ったか
		passed bool
		// 手順の途中で止められたか・後片付けの間に止められたか
		canceledInStep, canceledInCleanup bool
		// 一時ディレクトリを消せないか
		removeFails bool
		wantCode    int
		wantOut     string
	}{
		{name: "通った", passed: true},
		{name: "落ちた", wantCode: 1},
		{name: "手順の途中で止められた", canceledInStep: true, wantCode: 1, wantOut: "NG 止められた\n"},
		{
			name: "ゲートを通ったあと後片付けの間に止められた", passed: true, canceledInCleanup: true, wantCode: 1,
			wantOut: "NG 後片付けの間に止められた\n",
		},
		{name: "落ちたあと後片付けの間に止められた", canceledInCleanup: true, wantCode: 1, wantOut: "NG 止められた\n"},
		{
			name: "手順の最後で止められてもゲートを通ったなら後片付けの間に止められたとみなす", passed: true, canceledInStep: true,
			wantCode: 1, wantOut: "NG 後片付けの間に止められた\n",
		},
		{name: "通ったが消せない", passed: true, removeFails: true, wantCode: 1, wantOut: cannotRemove},
		{name: "落ちて消せない", removeFails: true, wantCode: 1, wantOut: cannotRemove},
		{
			name: "手順の途中で止められて消せない", canceledInStep: true, removeFails: true, wantCode: 1,
			wantOut: cannotRemove + "NG 止められた\n",
		},
		{
			name: "ゲートを通ったあと後片付けの間に止められて消せない", passed: true, canceledInCleanup: true, removeFails: true,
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

// 分けて実行するときと merge では、結果の置き場所と記録を受け取る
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
