package command_test

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

func TestNew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		environ    []string
		call       command.Call
		wantOut    string
		wantStdout string
		wantStderr string
		// 空なら成功を求める
		wantErr string
	}{
		{
			name: "標準出力を返す", call: command.Call{Name: "sh", Args: []string{"-c", "echo a; echo b >&2"}},
			wantOut: "a\n",
		},
		{
			name: "流すときは返さずに書く", call: command.Call{Name: "sh", Args: []string{"-c", "echo a; echo b >&2"}, Stream: true},
			wantStdout: "a\n", wantStderr: "b\n",
		},
		{
			name: "落ちたら標準エラーを理由にする", call: command.Call{Name: "sh", Args: []string{"-c", "echo a; echo ' b ' >&2; exit 3"}},
			wantErr: "b",
		},
		{
			name: "標準エラーが無ければコマンドと終了の理由", call: command.Call{Name: "sh", Args: []string{"-c", "exit 3"}},
			wantErr: "sh -c exit 3: exit status 3",
		},
		{
			name:       "流して落ちたら標準エラーは端末にだけ出る",
			call:       command.Call{Name: "sh", Args: []string{"-c", "echo b >&2; exit 1"}, Stream: true},
			wantStderr: "b\n", wantErr: "sh -c echo b >&2; exit 1: exit status 1",
		},
		{
			name: "足した環境が勝つ", environ: []string{"PATH=/usr/bin:/bin", "X=a", "Y=c"},
			call:    command.Call{Name: "/bin/sh", Args: []string{"-c", `echo "$X$Y"`}, Env: []string{"X=b"}},
			wantOut: "bc\n",
		},
		{
			name: "流す場所", environ: []string{"PATH=/usr/bin:/bin"},
			call:    command.Call{Dir: "/", Name: "/bin/sh", Args: []string{"-c", "pwd"}},
			wantOut: "/\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			environ := tt.environ
			if environ == nil {
				environ = []string{"PATH=/usr/bin:/bin"}
			}
			var stdout, stderr bytes.Buffer
			out, err := command.New(environ, &stdout, &stderr)(t.Context(), tt.call)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if out != tt.wantOut || gotErr != tt.wantErr ||
				stdout.String() != tt.wantStdout || stderr.String() != tt.wantStderr {
				t.Errorf("= %q, %q, 標準出力 %q, 標準エラー %q\nwant %q, %q, %q, %q",
					out, gotErr, stdout.String(), stderr.String(), tt.wantOut, tt.wantErr, tt.wantStdout, tt.wantStderr)
			}
		})
	}
}

// t.Setenv を使うので並べて流さない
func TestNewDoesNotInheritParentEnv(t *testing.T) {
	t.Setenv("PLATE_FORGE_PARENT_ONLY", "x")
	out, err := command.New(nil, nil, nil)(t.Context(), command.Call{
		Name: "/bin/sh", Args: []string{"-c", `echo "${PLATE_FORGE_PARENT_ONLY-unset}"`},
	})
	if err != nil || out != "unset\n" {
		t.Errorf("= %q, %v, want 親の環境を引き継がない", out, err)
	}
}

func TestErrorUnwrap(t *testing.T) {
	t.Parallel()
	_, err := command.New([]string{"PATH=/usr/bin:/bin"}, nil, nil)(t.Context(), command.Call{
		Name: "sh", Args: []string{"-c", "exit 1"},
	})
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("err = %v, want exec.ExitError を包む", err)
	}
}

var errLook = errors.New("not found")

func TestResolve(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		// lookPath が受け取る名前と返す場所。空なら呼ばれないことを求める
		lookIn, lookOut string
		lookErr         error
		want            string
		wantErr         string
	}{
		{name: "空", in: "", wantErr: "空"},
		{name: "コマンド名", in: "go", lookIn: "go", lookOut: "/usr/bin/go", want: "/usr/bin/go"},
		{name: "絶対パス", in: "/opt/go/bin/go", lookIn: "/opt/go/bin/go", lookOut: "/opt/go/bin/go", want: "/opt/go/bin/go"},
		{name: "~/ を展開する", in: "~/sdk/go", lookIn: "/home/u/sdk/go", lookOut: "/home/u/sdk/go", want: "/home/u/sdk/go"},
		{name: "~ だけは展開しない", in: "~", lookIn: "~", lookErr: errLook, wantErr: "見つからない: ~: not found"},
		{name: "~user/ は展開しない", in: "~u/go", wantErr: "絶対パスか PATH 上のコマンド名で渡す: ~u/go"},
		{name: "相対パス", in: "bin/go", wantErr: "絶対パスか PATH 上のコマンド名で渡す: bin/go"},
		{name: "./ で始まる相対パス", in: "./go", wantErr: "絶対パスか PATH 上のコマンド名で渡す: ./go"},
		{name: "見つからない", in: "nogo", lookIn: "nogo", lookErr: errLook, wantErr: "見つからない: nogo: not found"},
		{
			name: "PATH の相対の場所で見つけた", in: "go", lookIn: "go", lookOut: "bin/go",
			wantErr: "絶対パスか PATH 上のコマンド名で渡す: bin/go",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			called := ""
			got, err := command.Resolve(tt.in, "/home/u", func(name string) (string, error) {
				called = name

				return tt.lookOut, tt.lookErr
			})
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tt.want || !strings.HasSuffix(gotErr, tt.wantErr) || (gotErr == "") != (tt.wantErr == "") ||
				called != tt.lookIn {
				t.Errorf("Resolve(%q) = %q, %q（lookPath(%q)）, want %q, %q（lookPath(%q)）",
					tt.in, got, gotErr, called, tt.want, tt.wantErr, tt.lookIn)
			}
		})
	}
}

func TestTrimOutput(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{in: "", want: ""},
		{in: "a", want: "a"},
		{in: "a\n", want: "a"},
		{in: "a\n\n", want: "a"},
		{in: "a\nb\n", want: "a\nb"},
		{in: " a \n", want: " a "},
		{in: "\na", want: "\na"},
	}
	for _, tt := range tests {
		if got := command.TrimOutput(tt.in); got != tt.want {
			t.Errorf("TrimOutput(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCallString(t *testing.T) {
	t.Parallel()
	if got := (command.Call{Name: "go", Args: []string{"vet", "./..."}}).String(); got != "go vet ./..." {
		t.Errorf("String() = %q", got)
	}
	if got := (command.Call{Name: "go"}).String(); got != "go" {
		t.Errorf("String() = %q", got)
	}
}
