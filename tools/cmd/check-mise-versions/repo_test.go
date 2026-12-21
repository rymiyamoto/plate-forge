package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		environ []string
		script  string
		wantOut string
		// 空なら成功する
		wantErr string
	}{
		{name: "成功は標準出力を返す", script: "echo out; echo err >&2", wantOut: "out\n"},
		{name: "落ちたら標準エラーの中身を理由にする", script: "echo out; printf ' 理由 \\n\\n' >&2; exit 1", wantErr: "理由"},
		{name: "標準エラーが空ならコマンドと終了コード", script: "exit 3", wantErr: "sh -c exit 3: exit status 3"},
		{
			name: "GIT_ で始まるものは渡さない", environ: []string{"GIT_DIR=/x", "A=1"},
			script: `echo "${GIT_DIR-なし} ${A-なし}"`, wantOut: "なし 1\n",
		},
		{
			name: "渡すものが無くても親の環境を引き継がない", environ: []string{"GIT_DIR=/x"},
			script: `echo "${HOME-なし}"`, wantOut: "なし\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, err := newCommander(tt.environ)(t.Context(), t.TempDir(), "sh", "-c", tt.script)
			if tt.wantErr == "" {
				if err != nil || out != tt.wantOut {
					t.Errorf("command() = (%q, %v), want (%q, nil)", out, err, tt.wantOut)
				}

				return
			}
			if err == nil || err.Error() != tt.wantErr || out != "" {
				t.Errorf("command() = (%q, %v), want (\"\", %q)", out, err, tt.wantErr)
			}
		})
	}
}

func TestWithoutGitEnv(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		environ []string
		want    []string
	}{
		{name: "nil", environ: nil, want: []string{}},
		{name: "GIT_ だけ", environ: []string{"GIT_DIR=/x", "GIT_=y"}, want: []string{}},
		{
			name:    "GIT_ で始まらないものは残す",
			environ: []string{"PATH=/bin", "GIT_INDEX_FILE=/i", "GIT=1", "XGIT_DIR=1", "git_dir=1", "GIT_PREFIX=a/"},
			want:    []string{"PATH=/bin", "GIT=1", "XGIT_DIR=1", "git_dir=1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := withoutGitEnv(tt.environ)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("withoutGitEnv(%q) = %#v, want %q", tt.environ, got, tt.want)
			}
		})
	}
}

func TestOpenRepo(t *testing.T) {
	t.Parallel()
	const dir, root = "/start/tools", "/start"
	tests := []struct {
		name string
		// git ls-files -z の出力
		lsFiles   string
		wantFiles []string
	}{
		{name: "NUL で区切り、空の名前は数えない", lsFiles: "a\x00b c\nd\x00\x00", wantFiles: []string{"a", "b c\nd"}},
		{name: "ファイルが無い", lsFiles: "\x00", wantFiles: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, err := openRepo(t.Context(), dir, lsFilesAnswers(dir, root, tt.lsFiles, nil))
			if err != nil || r.root != root || !slices.Equal(r.files, tt.wantFiles) {
				t.Errorf("openRepo() = (%+v, %v), want root %q と %q", r, err, root, tt.wantFiles)
			}
		})
	}
}

// git ls-files にだけ out と err で答え、ほかは fakeCommander に回す
func lsFilesAnswers(dir, root, out string, err error) commander {
	return func(ctx context.Context, d, name string, args ...string) (string, error) {
		if d == root && slices.Contains(args, "ls-files") {
			return out, err
		}

		return fakeCommander(dir, root, nil, nil)(ctx, d, name, args...)
	}
}

// tool-pin.sh は最上位で、platform と道具を引数にして流す
func TestOpenRepoPin(t *testing.T) {
	t.Parallel()
	const dir, root = "/start/tools", "/start"
	var got []string
	pin := func(args ...string) (string, error) {
		got = args

		return "pinned", nil
	}
	r, err := openRepo(t.Context(), dir, fakeCommander(dir, root, nil, pin))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.pin("linux-x64", "go")
	if out != "pinned" || err != nil || !slices.Equal(got, []string{"linux-x64", "go"}) {
		t.Errorf("pin() = (%q, %v) を %q で流した", out, err, got)
	}
}

func TestOpenRepoLsFilesFails(t *testing.T) {
	t.Parallel()
	const dir = "/start"
	errLsFiles := errors.New("ls-files が落ちた")
	_, err := openRepo(t.Context(), dir, lsFilesAnswers(dir, dir, "", errLsFiles))
	if !errors.Is(err, errLsFiles) || err.Error() != "git ls-files を流せない: ls-files が落ちた" {
		t.Errorf("openRepo() = %v, want ls-files を流せないこと", err)
	}
}

func TestRepoRead(t *testing.T) {
	t.Parallel()
	r := fakeRepo(t, map[string]string{"a/b": "中身", "d/x": ""}, nil)
	tests := []struct {
		name       string
		file       string
		want       string
		wantErr    string
		wantExists bool
	}{
		{name: "ある", file: "a/b", want: "中身", wantExists: true},
		{name: "無い", file: "none", wantErr: "none を読めない: "},
		{name: "ディレクトリ", file: "d", wantErr: "d を読めない: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := r.read(tt.file)
			errOK := (err == nil) == (tt.wantErr == "") && (err == nil || strings.HasPrefix(err.Error(), tt.wantErr))
			if got != tt.want || !errOK {
				t.Errorf("read(%q) = (%q, %v), want (%q, %q)", tt.file, got, err, tt.want, tt.wantErr)
			}
			if e := r.exists(tt.file); e != tt.wantExists {
				t.Errorf("exists(%q) = %v, want %v", tt.file, e, tt.wantExists)
			}
		})
	}
}
