package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// このパッケージから見たリポジトリの最上位
const repoRoot = "../../.."

// 検査が読むファイルを、本物のリポジトリから一時ディレクトリへ写して git に載せる
func copyRepo(t *testing.T, env []string) string {
	t.Helper()
	src, err := os.OpenRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	names := checkedFiles(t, src.FS())
	dir := t.TempDir()
	dst, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dst.Close() })
	for _, n := range names {
		b, err := src.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dst, n, string(b))
	}
	git(t, env, dir, "init", "-q")
	git(t, env, dir, "add", "-A")

	return dir
}

// 検査が読む本物のファイル。直書きの検査は tools/ の Go のコードも読むので、
// 検査そのものが自分の行に当たらないかもここで見る
func checkedFiles(t *testing.T, src fs.FS) []string {
	t.Helper()
	workflows, err := fs.Glob(src, ".github/workflows/*.yml")
	if err != nil || len(workflows) == 0 {
		t.Fatalf("workflow を探せない: %v", err)
	}
	var goFiles []string
	err = fs.WalkDir(src, "tools", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") {
			goFiles = append(goFiles, p)
		}

		return err
	})
	if err != nil || len(goFiles) == 0 {
		t.Fatalf("tools/ の Go のコードを探せない: %v", err)
	}

	return slices.Concat([]string{
		"mise.toml", "mise.lock", ".node-version", "Makefile", "lefthook.yml",
		"packages/core/go.mod", "tools/go.mod", ".github/scripts/tool-pin.sh",
	}, workflows, goFiles)
}

// hook から GIT_DIR などが渡っても、そのリポジトリでなく dir で流すよう、GIT_ で始まるものは外す
func git(t *testing.T, env []string, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	// 手元の除外の設定（core.excludesFile など）で写したファイルが載らないことの無いようにする
	cmd.Env = append(command.WithoutGitEnv(env), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, dir *os.Root, name, content string) {
	t.Helper()
	if err := dir.MkdirAll(path.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// git・tool-pin.sh を本物で流すのはここだけにする（tool-pin.sh は 1 回ごとに十数のプロセスを起こし、
// ミューテーションテストでは変異ごとに流れる）。壊し方ごとの確かめは偽物を差し込んだテストに任せる。
// linked worktree の hook は GIT_DIR などを渡してくるので、別のリポジトリを指させたまま流す
func TestRunWithRealGit(t *testing.T) {
	t.Parallel()
	decoy := t.TempDir()
	git(t, os.Environ(), decoy, "init", "-q")
	if err := os.WriteFile(filepath.Join(decoy, "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, os.Environ(), decoy, "add", "a")
	decoyRoot, err := os.OpenRoot(decoy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = decoyRoot.Close() })
	before, err := decoyRoot.ReadFile(".git/index")
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(decoy, ".git", "index")
	env := append(os.Environ(),
		"GIT_DIR="+filepath.Join(decoy, ".git"), "GIT_WORK_TREE="+decoy, "GIT_INDEX_FILE="+index)

	dir := copyRepo(t, env)
	var out bytes.Buffer
	code := run(t.Context(), nil, filepath.Join(dir, "tools"), ui.New(&out, &out, false), &out, newCommander(env))
	const want = "[6/6] OK lefthook の設定ファイル\nOK mise.toml・mise.lock と CI の道具の入れ方は揃っている\n"
	if code != 0 || !strings.HasSuffix(out.String(), want) {
		t.Errorf("run() = %d, want 0 で %q で終わる\n%s", code, want, out.String())
	}
	if after, err := decoyRoot.ReadFile(".git/index"); err != nil || !bytes.Equal(before, after) {
		t.Errorf("GIT_INDEX_FILE の index が変わった（err = %v）", err)
	}
}

// 検査をすべて通る最小のファイル
func passingFiles() map[string]string {
	files := consistentFiles()
	files["mise.toml"] = "[tools]\ngo = \"1.27\"\n" + validSettings
	files["mise.lock"] = ""
	files[".node-version"] = "24\n"
	files[".github/workflows/a.yml"] = "x\n"

	return files
}

const passingOut = "[1/6] OK mise.toml の形\n" +
	"[2/6] OK mise.lock の中身（tool-pin.sh）\n" +
	"[3/6] OK mise が読むほかの設定ファイル\n" +
	"[4/6] OK workflow・Makefile・tools/ の Go・go.mod での版の直書きと入れ方\n" +
	"[5/6] OK mise.toml の版とほかのファイルの整合\n" +
	"[6/6] OK lefthook の設定ファイル\n" +
	"OK mise.toml・mise.lock と CI の道具の入れ方は揃っている\n"

func TestRun(t *testing.T) {
	t.Parallel()
	const dir = "/start"
	const missing = "NG mise.toml・mise.lock・.node-version が無い: {root}\n"
	tests := []struct {
		name  string
		files map[string]string
		// 一覧には載るが作業ツリーに書かないファイル
		gone []string
		// tool-pin.sh を落とす「platform 道具」と、そのときの理由
		pinFail map[string]string
		wantOut string
		// {root} は一時ディレクトリに置き換える
		wantErr  string
		wantCode int
	}{
		{name: "通る", wantOut: passingOut},
		{
			name:    "2 つの検査で落ちる",
			files:   map[string]string{"lefthook-local.yml": "min_version: 0.1.0\n"},
			pinFail: map[string]string{"linux-arm64 go": "mise.lock の go の checksum"},
			wantOut: "[1/6] OK mise.toml の形\n" +
				"[2/6] NG mise.lock の中身（tool-pin.sh）\n" +
				"[3/6] OK mise が読むほかの設定ファイル\n" +
				"[4/6] OK workflow・Makefile・tools/ の Go・go.mod での版の直書きと入れ方\n" +
				"[5/6] OK mise.toml の版とほかのファイルの整合\n" +
				"[6/6] NG lefthook の設定ファイル\n",
			wantErr: "      mise.lock の go の checksum\n" +
				"      lefthook.yml のほかに lefthook が読む設定ファイルがある:\n      lefthook-local.yml\n" +
				"NG 2 個の検査で落ちた\n",
			wantCode: 1,
		},
		{
			name:    "1 つの検査で落ちる",
			pinFail: map[string]string{"linux-arm64 go": "mise.lock の go の checksum"},
			wantOut: strings.Replace(strings.TrimSuffix(passingOut, "OK mise.toml・mise.lock と CI の道具の入れ方は揃っている\n"),
				"[2/6] OK", "[2/6] NG", 1),
			wantErr:  "      mise.lock の go の checksum\nNG 1 個の検査で落ちた\n",
			wantCode: 1,
		},
		{name: "mise.toml が無い", gone: []string{"mise.toml"}, wantErr: missing, wantCode: 1},
		{name: "mise.lock が無い", gone: []string{"mise.lock"}, wantErr: missing, wantCode: 1},
		{name: ".node-version が無い", gone: []string{".node-version"}, wantErr: missing, wantCode: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := passingFiles()
			maps.Copy(files, tt.files)
			names := slices.Sorted(maps.Keys(files))
			for _, g := range tt.gone {
				delete(files, g)
			}
			root := writeTree(t, files)
			pin := func(args ...string) (string, error) {
				if reason, ok := tt.pinFail[strings.Join(args, " ")]; ok {
					return "", errors.New(reason)
				}

				return fakeSeries(consistentSeries())(args...)
			}
			var out, errOut bytes.Buffer
			code := run(t.Context(), nil, dir, ui.New(&out, &errOut, false), &errOut, fakeCommander(dir, root, names, pin))
			wantErr := strings.ReplaceAll(tt.wantErr, "{root}", root)
			if code != tt.wantCode || out.String() != tt.wantOut || errOut.String() != wantErr {
				t.Errorf("run() = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					code, out.String(), errOut.String(), tt.wantCode, tt.wantOut, wantErr)
			}
		})
	}
}

func TestRunUnreadableMiseTOML(t *testing.T) {
	t.Parallel()
	files := passingFiles()
	root := writeTree(t, files)
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	if err := dir.Chmod("mise.toml", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.ReadFile("mise.toml"); err == nil {
		t.Skip("権限を外しても読める（root で流している）")
	}
	var out bytes.Buffer
	code := run(t.Context(), nil, root, ui.New(&out, &out, false), &out,
		fakeCommander(root, root, slices.Sorted(maps.Keys(files)), fakeSeries(consistentSeries())))
	if code != 1 || !strings.HasPrefix(out.String(), "NG mise.toml を読めない: ") {
		t.Errorf("run() = %d, %q, want 1 で読めないことを返す", code, out.String())
	}
}

func TestRunArgs(t *testing.T) {
	t.Parallel()
	notRepo := func(context.Context, string, string, ...string) (string, error) {
		return "", errors.New("not a git repository")
	}
	const usage = "使い方: go -C tools run ./cmd/check-mise-versions（引数なし。リポジトリの中のどこからでも流せる）\n"
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{name: "使い方", args: []string{"-h"}, wantCode: 0, wantOut: usage},
		{name: "知らないフラグ", args: []string{"-x"}, wantCode: 2, wantOut: "flag provided but not defined: -x\n" + usage},
		{name: "引数は取らない", args: []string{"a"}, wantCode: 2, wantOut: usage},
		{name: "空の引数も取らない", args: []string{""}, wantCode: 2, wantOut: usage},
		{name: "git の作業ツリーの外", wantCode: 1, wantOut: "NG git の作業ツリーの中で動かす: not a git repository\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			code := run(t.Context(), tt.args, t.TempDir(), ui.New(&out, &out, false), &out, notRepo)
			if code != tt.wantCode || out.String() != tt.wantOut {
				t.Errorf("run(%q) = %d, %q, want %d, %q", tt.args, code, out.String(), tt.wantCode, tt.wantOut)
			}
		})
	}
}

// /dev/null は文字デバイスなので端末として扱われる。端末でないほうの一時ファイルに書かれたものを見る
func TestCLI(t *testing.T) {
	t.Parallel()
	files := passingFiles()
	tests := []struct {
		name           string
		args           []string
		terminalStdout bool
		// git rev-parse に答える場所。cli は今いるディレクトリ（空）で流す
		gitDir   string
		wantCode int
		want     string
	}{
		{name: "標準エラーだけが端末なら飾らない", args: []string{"prog"}, want: passingOut},
		{
			name: "標準出力だけが端末なら飾らない", args: []string{"prog"}, terminalStdout: true, gitDir: "/elsewhere",
			wantCode: 1, want: "NG git の作業ツリーの中で動かす: ",
		},
		{name: "最初の引数はプログラムの名前", args: []string{"prog", "-h"}, terminalStdout: true, want: "使い方:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := writeTree(t, files)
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
			command := fakeCommander(tt.gitDir, root, slices.Sorted(maps.Keys(files)), fakeSeries(consistentSeries()))
			code := cli(t.Context(), tt.args, stdout, stderr, func(string) string { return "" }, command)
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
