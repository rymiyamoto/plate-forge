package commandtest_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestFake(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		call    command.Call
		wantKey string
	}{
		{name: "最上位で呼ぶ", call: command.Call{Dir: "/r", Name: "/p/go", Args: []string{"version"}}, wantKey: ": /p/go version"},
		{
			name: "下の場所で環境を付けて流す",
			call: command.Call{
				Dir: "/r/packages/core", Env: []string{"GOOS=js", "GOARCH=wasm"}, Name: "/p/go", Args: []string{"vet"},
				Stream: true,
			},
			wantKey: "> packages/core: GOOS=js GOARCH=wasm /p/go vet",
		},
		{
			name:    "引数の中の最上位を置き換える",
			call:    command.Call{Dir: "/r", Name: "/p/go", Args: []string{"build", "-o", "/r/bin/x"}},
			wantKey: ": /p/go build -o {root}/bin/x",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := &commandtest.Fake{
				Root:    "/r",
				Replies: map[string]commandtest.Reply{tt.wantKey: {Out: "out", Err: commandtest.ErrExit}},
			}
			out, err := f.Command(t.Context(), tt.call)
			if out != "out" || !errors.Is(err, commandtest.ErrExit) {
				t.Errorf("Command() = %q, %v, want out, exit status 1", out, err)
			}
			if got := f.Calls(); !slices.Equal(got, []string{tt.wantKey}) {
				t.Errorf("Calls() = %q, want %q", got, tt.wantKey)
			}
		})
	}
}

// 答えを決めていないものは空の出力で成功にし、呼んだ順に覚える
func TestFakeDefault(t *testing.T) {
	t.Parallel()
	f := &commandtest.Fake{Root: "/r"}
	for _, name := range []string{"a", "b"} {
		out, err := f.Command(t.Context(), command.Call{Dir: "/r", Name: name})
		if out != "" || err != nil {
			t.Errorf("Command(%s) = %q, %v, want 空で成功", name, out, err)
		}
	}
	calls := f.Calls()
	if !slices.Equal(calls, []string{": a", ": b"}) {
		t.Errorf("Calls() = %q", calls)
	}
	// 返したものを変えても、覚えているものは変わらない
	calls[0] = "x"
	if got := f.Calls(); got[0] != ": a" {
		t.Errorf("Calls() = %q, want 最初は : a のまま", got)
	}
}

// Replies にあるものはそちらが勝つ
func TestFakeFallback(t *testing.T) {
	t.Parallel()
	f := &commandtest.Fake{
		Root:    "/r",
		Replies: map[string]commandtest.Reply{": a": {Out: "reply"}},
		Fallback: func(c command.Call) commandtest.Reply {
			return commandtest.Reply{Out: "fallback " + c.Name, Err: commandtest.ErrExit}
		},
	}
	tests := []struct{ name, wantOut string }{{name: "a", wantOut: "reply"}, {name: "b", wantOut: "fallback b"}}
	for _, tt := range tests {
		out, err := f.Command(t.Context(), command.Call{Dir: "/r", Name: tt.name})
		if out != tt.wantOut || (err == nil) != (tt.name == "a") {
			t.Errorf("Command(%s) = %q, %v, want %q", tt.name, out, err, tt.wantOut)
		}
	}
}

func TestLookPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, arg, want string
		wantErr         error
	}{
		{name: "絶対パスはそのまま", arg: "/opt/go", want: "/opt/go"},
		{name: "名前は /p/ の下", arg: "go", want: "/p/go"},
		{name: "missing は見つからない", arg: "missing", wantErr: commandtest.ErrNotFound},
		{name: "missing より後ろの名前", arg: "node", want: "/p/node"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := commandtest.LookPath(tt.arg)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("LookPath(%q) = %q, %v, want %q, %v", tt.arg, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

// 道具のテストは、落ちた理由をこの文言で比べる
func TestErrors(t *testing.T) {
	t.Parallel()
	if got := commandtest.ErrNotFound.Error(); got != "not found" {
		t.Errorf("ErrNotFound = %q", got)
	}
	if got := commandtest.ErrExit.Error(); got != "exit status 1" {
		t.Errorf("ErrExit = %q", got)
	}
}
