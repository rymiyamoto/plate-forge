package command_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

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

// 取り消したら、子だけでなく子が起こした孫も止める（gomu の中の go test・x.test が残らないように）
func TestNewCancelStopsGroup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := command.New([]string{"PATH=/usr/bin:/bin"}, nil, nil)(ctx, command.Call{
			Name: "sh", Args: []string{"-c", `sleep 60 & echo $! > "$1"; wait`, "sh", filepath.Join(dir, "pid")},
		})
		done <- err
	}()
	pid := waitPID(t, dir)
	cancel()
	select {
	case err := <-done:
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("err = %v, want exec.ExitError", err)
		}
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); !ok || ws.Signal() != syscall.SIGTERM {
			t.Errorf("err = %v, want SIGTERM で止まる", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("取り消しても戻らない")
	}
	if !gone(pid) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("孫 %d が残っている", pid)
	}
}

// SIGTERM を無視する子でも、待つ長さ（10 秒）を過ぎたら止めて戻る
func TestNewCancelGivesUpWaiting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := command.New([]string{"PATH=/usr/bin:/bin"}, nil, nil)(ctx, command.Call{
			Name: "sh", Args: []string{"-c", `trap '' TERM; echo $$ > "$1"; sleep 60`, "sh", filepath.Join(dir, "pid")},
		})
		done <- err
	}()
	pid := waitPID(t, dir)
	// 無視したままの sleep が残るので、グループごと片付ける
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("err = nil, want 止めた理由")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("待つ長さを過ぎても戻らない")
	}
}

func waitPID(t *testing.T, dir string) int {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for range 500 {
		b, err := root.ReadFile("pid")
		if pid, convErr := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && convErr == nil {
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("孫の PID を読めない")

	return 0
}

// 親が先に終わった孫は init が引き取って刈るまで少し残るので、しばらく待つ
func gone(pid int) bool {
	for range 300 {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}

	return false
}

func TestKillGroup(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit 0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := command.StopGroup(cmd.Process.Pid); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("終わったグループ = %v, want os.ErrProcessDone", err)
	}
}

var errLook = errors.New("not found")

func TestResolve(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		// 探すはずの名前と、見つかったことにする場所。空なら探さないことを求める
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

func TestCheckVersion(t *testing.T) {
	t.Parallel()
	const (
		goOut     = "go version go1.27.5 darwin/arm64"
		tinygoOut = "tinygo version 0.42.0 darwin/arm64 (using go version go1.27.5 and LLVM version 22.1.4)"
	)
	tests := []struct {
		name  string
		probe command.Probe
		out   string
		err   error
		// 空なら通ることを求める
		wantErr string
	}{
		{name: "go", probe: command.GoVersion(), out: goOut + "\n"},
		{
			name: "go の手元で作った版", probe: command.GoVersion(),
			out: "go version devel go1.28-abc Mon Jan 1 2027 +0000 linux/amd64\n",
		},
		{name: "go の出力が空（GO=true）", probe: command.GoVersion(), wantErr: `版の出力の形が違う: /x version: ""`},
		{name: "go の前に何かある", probe: command.GoVersion(), out: "x" + goOut, wantErr: "版の出力の形が違う"},
		{name: "go の後ろに別の行", probe: command.GoVersion(), out: goOut + "\nx\n", wantErr: "版の出力の形が違う"},
		{name: "go の版が数字でない", probe: command.GoVersion(), out: "go version gox darwin/arm64", wantErr: "版の出力の形が違う"},
		{name: "go の向けが無い", probe: command.GoVersion(), out: "go version go1.27.5", wantErr: "版の出力の形が違う"},
		{name: "go の向けの後ろに何かある", probe: command.GoVersion(), out: goOut + " x", wantErr: "版の出力の形が違う"},
		{name: "go の向けに / が 2 つ", probe: command.GoVersion(), out: "go version go1.27.5 a/b/c", wantErr: "版の出力の形が違う"},
		{name: "go が落ちる", probe: command.GoVersion(), err: errLook, wantErr: "版を読めない: not found"},
		{name: "tinygo", probe: command.TinyGoVersion(), out: tinygoOut + "\n"},
		{name: "tinygo に go の出力", probe: command.TinyGoVersion(), out: goOut, wantErr: "版の出力の形が違う"},
		{
			name: "tinygo の版が数字でない", probe: command.TinyGoVersion(),
			out: "tinygo version x" + tinygoOut[len("tinygo version 0"):], wantErr: "版の出力の形が違う",
		},
		{name: "tinygo の向けが無い", probe: command.TinyGoVersion(), out: "tinygo version 0.42.0 (using go version go1.27.5)",
			wantErr: "版の出力の形が違う"},
		{name: "tinygo の括弧が閉じない", probe: command.TinyGoVersion(), out: tinygoOut[:len(tinygoOut)-1], wantErr: "版の出力の形が違う"},
		{name: "tinygo の後ろに何かある", probe: command.TinyGoVersion(), out: tinygoOut + "x", wantErr: "版の出力の形が違う"},
		{name: "node", probe: command.NodeVersion(), out: "v26.15.1\n"},
		{name: "node の v が無い", probe: command.NodeVersion(), out: "26.15.1", wantErr: "版の出力の形が違う"},
		{name: "node の数が 2 つ", probe: command.NodeVersion(), out: "v26.15", wantErr: "版の出力の形が違う"},
		{name: "node の前に何かある", probe: command.NodeVersion(), out: "xv26.15.1", wantErr: "版の出力の形が違う"},
		{name: "node の rc", probe: command.NodeVersion(), out: "v26.0.0-rc.1\n"},
		{name: "node の pre", probe: command.NodeVersion(), out: "v26.0.0-pre"},
		{name: "node の nightly", probe: command.NodeVersion(), out: "v26.0.0-nightly20260101a1b2c3d4e5"},
		{name: "node の後ろの印が 1 文字", probe: command.NodeVersion(), out: "v26.0.0-a"},
		{name: "node の - の後ろが空", probe: command.NodeVersion(), out: "v26.15.1-", wantErr: "版の出力の形が違う"},
		{name: "node の - が無く後ろに何かある", probe: command.NodeVersion(), out: "v26.15.1pre", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印に使えない文字", probe: command.NodeVersion(), out: "v26.0.0-a_b", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印の後ろに空白", probe: command.NodeVersion(), out: "v26.0.0-pre x", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印の後ろに別の行", probe: command.NodeVersion(), out: "v26.0.0-pre\nx", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印の中に -", probe: command.NodeVersion(), out: "v26.0.0-rc.1-x"},
		{name: "node の v8-canary", probe: command.NodeVersion(), out: "v24.0.0-v8-canary20250101abcdef"},
		{name: "node の後ろの印が - で終わる", probe: command.NodeVersion(), out: "v26.0.0-rc-", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印が - だけ", probe: command.NodeVersion(), out: "v26.0.0--", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印が - で始まる", probe: command.NodeVersion(), out: "v26.0.0--x", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印が . だけ", probe: command.NodeVersion(), out: "v26.0.0-.", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印が . で終わる", probe: command.NodeVersion(), out: "v26.0.0-rc.", wantErr: "版の出力の形が違う"},
		{name: "node の後ろの印の後ろに改行だけ", probe: command.NodeVersion(), out: "v26.0.0-pre\n"},
		{name: "node の後ろの印の中に空白", probe: command.NodeVersion(), out: "v26.0.0-rc x-y", wantErr: "版の出力の形が違う"},
		{name: "node の数が空", probe: command.NodeVersion(), out: "v26..1", wantErr: "版の出力の形が違う"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got command.Call
			run := func(_ context.Context, c command.Call) (string, error) {
				got = c

				return tt.out, tt.err
			}
			err := command.CheckVersion(t.Context(), run, "/r", "/x", tt.probe)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if !strings.HasPrefix(gotErr, tt.wantErr) || (gotErr == "") != (tt.wantErr == "") {
				t.Errorf("CheckVersion(%q) = %q, want %q で始まる", tt.out, gotErr, tt.wantErr)
			}
			want := command.Call{Dir: "/r", Name: "/x", Args: tt.probe.Args}
			if got.Dir != want.Dir || got.String() != want.String() || got.Stream || got.Env != nil {
				t.Errorf("呼んだもの = %+v, want %+v", got, want)
			}
		})
	}
}

func TestProbeArgs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		probe command.Probe
		want  string
	}{
		{name: "go", probe: command.GoVersion(), want: "version"},
		{name: "tinygo", probe: command.TinyGoVersion(), want: "version"},
		{name: "node", probe: command.NodeVersion(), want: "--version"},
	}
	for _, tt := range tests {
		if got := strings.Join(tt.probe.Args, " "); got != tt.want {
			t.Errorf("%s の引数 = %q, want %q", tt.name, got, tt.want)
		}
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
			got := command.WithoutGitEnv(tt.environ)
			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("WithoutGitEnv(%q) = %#v, want %q", tt.environ, got, tt.want)
			}
		})
	}
}
