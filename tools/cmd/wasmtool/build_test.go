package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

const (
	tinygoEnv   = ": /p/tinygo env TINYGOROOT"
	tinygoBuild = "> packages/core: GOTOOLCHAIN=local /p/tinygo build -target wasm -opt=2 -no-debug " +
		"-ldflags=-extldflags '--lto-CGO3 -mllvm -opt-disable=inline' " +
		"-o {root}/bin/wasm/core.wasm ./cmd/wasm"
	goEnv   = "packages/core: /p/go env GOROOT"
	goBuild = "> packages/core: GOOS=js GOARCH=wasm /p/go build -o {root}/bin/core-std.wasm ./cmd/wasm"

	stageLinkBin  = "置き場所にシンボリックリンクが無い（bin/wasm）"
	stageFindTG   = "TinyGo の wasm_exec.js を探す"
	stageBuildTG  = "TinyGo でビルドする（bin/wasm/core.wasm）"
	stageCopyTG   = "wasm_exec.js を写す（bin/wasm/wasm_exec.js）"
	stageLinkStd  = "置き場所にシンボリックリンクが無い（bin）"
	stageFindGo   = "Go の wasm_exec.js を探す"
	stageBuildStd = "go build で js/wasm にする（bin/core-std.wasm）"
	stageCopyStd  = "wasm_exec.js を写す（bin/wasm_exec-std.js）"
	stopped       = "NG 途中で止めた\n"
)

func ok(i int, title string) string { return fmt.Sprintf("[%d/4] OK %s\n", i, title) }
func ng(i int, title string) string { return fmt.Sprintf("[%d/4] NG %s\n", i, title) }

// 成果物の置き場所（bin・apps）の下だけを並べる
func outputs(t *testing.T, root string) []string {
	t.Helper()
	var got []string
	for _, e := range listTree(t, root) {
		if strings.HasPrefix(e, "bin") || strings.HasPrefix(e, "apps") {
			got = append(got, e)
		}
	}

	return got
}

func TestBuild(t *testing.T) {
	t.Parallel()
	binWasm := []string{"build", "-dir", "bin/wasm"}
	tests := []struct {
		name string
		args []string
		tree map[string]string
		// {root} は最上位に置き換える
		replies   map[string]reply
		wantCalls []string
		wantOut   string
		// 前に付く「      」を除いた、落ちた理由の始まり
		wantErr   string
		wantCode  int
		wantFiles []string
	}{
		{
			name: "TinyGo で作る", args: binWasm,
			tree: map[string]string{
				"tg/targets/wasm_exec.js": "tinygo-js", "bin/wasm/wasm_exec.js": "old",
				"bin/wasm/wasm_exec.js.tmp": "half",
			},
			replies:   map[string]reply{tinygoEnv: {Out: "{root}/tg\n"}},
			wantCalls: []string{tinygoEnv, tinygoBuild},
			wantOut: ok(1, stageLinkBin) + ok(2, stageFindTG) + ok(3, stageBuildTG) + ok(4, stageCopyTG) +
				"OK bin/wasm に core.wasm と wasm_exec.js を作った\n",
			wantFiles: []string{"bin/", "bin/wasm/", "bin/wasm/wasm_exec.js=tinygo-js"},
		},
		{
			name: "web の置き場所に作る", args: []string{"build", "-dir", "apps/web/public/wasm"},
			tree:    map[string]string{"tg/targets/wasm_exec.js": "link:real.js", "tg/targets/real.js": "tinygo-js"},
			replies: map[string]reply{tinygoEnv: {Out: "{root}/tg\n"}},
			wantCalls: []string{
				tinygoEnv,
				"> packages/core: GOTOOLCHAIN=local /p/tinygo build -target wasm -opt=2 -no-debug " +
					"-ldflags=-extldflags '--lto-CGO3 -mllvm -opt-disable=inline' " +
					"-o {root}/apps/web/public/wasm/core.wasm ./cmd/wasm",
			},
			wantOut: ok(1, "置き場所にシンボリックリンクが無い（apps/web/public/wasm）") + ok(2, stageFindTG) +
				ok(3, "TinyGo でビルドする（apps/web/public/wasm/core.wasm）") +
				ok(4, "wasm_exec.js を写す（apps/web/public/wasm/wasm_exec.js）") +
				"OK apps/web/public/wasm に core.wasm と wasm_exec.js を作った\n",
			wantFiles: []string{
				"apps/", "apps/web/", "apps/web/public/", "apps/web/public/wasm/", "apps/web/public/wasm/wasm_exec.js=tinygo-js",
			},
		},
		{
			name: "bin がリンク", args: binWasm, tree: map[string]string{"bin": "link:elsewhere", "elsewhere": "dir"},
			wantOut: ng(1, stageLinkBin), wantErr: "bin がシンボリックリンクなので止める", wantCode: 1,
			wantFiles: []string{"bin@"},
		},
		{
			name: "bin/wasm がリンク", args: binWasm, tree: map[string]string{"bin/wasm": "link:../elsewhere", "elsewhere": "dir"},
			wantOut: ng(1, stageLinkBin), wantErr: "bin/wasm がシンボリックリンクなので止める", wantCode: 1,
			wantFiles: []string{"bin/", "bin/wasm@"},
		},
		{
			name: "apps/web がリンク", args: []string{"build", "-dir", "apps/web/public/wasm"},
			tree:    map[string]string{"apps/web": "link:../elsewhere", "elsewhere": "dir"},
			wantOut: ng(1, "置き場所にシンボリックリンクが無い（apps/web/public/wasm）"), wantErr: "apps/web がシンボリックリンク",
			wantCode: 1, wantFiles: []string{"apps/", "apps/web@"},
		},
		{
			name: "bin がファイル", args: binWasm, tree: map[string]string{"bin": "x"},
			wantOut: ng(1, stageLinkBin), wantErr: "シンボリックリンクか確かめられない: ", wantCode: 1,
			wantFiles: []string{"bin=x"},
		},
		{
			name: "TINYGOROOT を読めない", args: binWasm, replies: map[string]reply{tinygoEnv: {Err: commandtest.ErrExit}},
			wantCalls: []string{tinygoEnv}, wantOut: ok(1, stageLinkBin) + ng(2, stageFindTG), wantErr: "exit status 1",
			wantCode: 1,
		},
		{
			name: "TINYGOROOT が空", args: binWasm, replies: map[string]reply{tinygoEnv: {Out: "\n"}},
			wantCalls: []string{tinygoEnv}, wantOut: ok(1, stageLinkBin) + ng(2, stageFindTG),
			wantErr: "tinygo env TINYGOROOT が空", wantCode: 1,
		},
		{
			name: "TinyGo の wasm_exec.js が無い", args: binWasm, replies: map[string]reply{tinygoEnv: {Out: "{root}/tg\n"}},
			wantCalls: []string{tinygoEnv}, wantOut: ok(1, stageLinkBin) + ng(2, stageFindTG),
			wantErr: "TinyGo の wasm_exec.js が見つからない: {root}/tg/targets/wasm_exec.js", wantCode: 1,
		},
		{
			name: "TinyGo の wasm_exec.js がディレクトリ", args: binWasm, tree: map[string]string{"tg/targets/wasm_exec.js": "dir"},
			replies:   map[string]reply{tinygoEnv: {Out: "{root}/tg\n"}},
			wantCalls: []string{tinygoEnv}, wantOut: ok(1, stageLinkBin) + ng(2, stageFindTG),
			wantErr: "TinyGo の wasm_exec.js が見つからない", wantCode: 1,
		},
		{
			name: "TinyGo のビルドが落ちたら写さない", args: binWasm, tree: map[string]string{"tg/targets/wasm_exec.js": "tinygo-js"},
			replies:   map[string]reply{tinygoEnv: {Out: "{root}/tg\n"}, tinygoBuild: {Err: commandtest.ErrExit}},
			wantCalls: []string{tinygoEnv, tinygoBuild},
			wantOut:   ok(1, stageLinkBin) + ok(2, stageFindTG) + ng(3, stageBuildTG), wantErr: "exit status 1", wantCode: 1,
			wantFiles: []string{"bin/", "bin/wasm/"},
		},
		{
			name: "写す先がディレクトリ", args: binWasm,
			tree:      map[string]string{"tg/targets/wasm_exec.js": "tinygo-js", "bin/wasm/wasm_exec.js": "dir"},
			replies:   map[string]reply{tinygoEnv: {Out: "{root}/tg\n"}},
			wantCalls: []string{tinygoEnv, tinygoBuild},
			wantOut:   ok(1, stageLinkBin) + ok(2, stageFindTG) + ok(3, stageBuildTG) + ng(4, stageCopyTG),
			wantErr:   "{root}/bin/wasm/wasm_exec.js はファイルでなくディレクトリなので消さない", wantCode: 1,
			wantFiles: []string{"bin/", "bin/wasm/", "bin/wasm/wasm_exec.js/"},
		},
		{
			name: "Go で作る", args: []string{"build-std"},
			tree:      map[string]string{"goroot/lib/wasm/wasm_exec.js": "go-js", "bin/wasm_exec-std.js": "old"},
			replies:   map[string]reply{goEnv: {Out: "{root}/goroot\n"}},
			wantCalls: []string{goEnv, goBuild},
			wantOut: ok(1, stageLinkStd) + ok(2, stageFindGo) + ok(3, stageBuildStd) + ok(4, stageCopyStd) +
				"OK bin に core-std.wasm と wasm_exec-std.js を作った\n",
			wantFiles: []string{"bin/", "bin/wasm_exec-std.js=go-js"},
		},
		{
			name: "Go で bin がリンク", args: []string{"build-std"},
			tree:    map[string]string{"bin": "link:elsewhere", "elsewhere": "dir"},
			wantOut: ng(1, stageLinkStd), wantErr: "bin がシンボリックリンク", wantCode: 1, wantFiles: []string{"bin@"},
		},
		{
			name: "GOROOT を読めない", args: []string{"build-std"}, replies: map[string]reply{goEnv: {Err: commandtest.ErrExit}},
			wantCalls: []string{goEnv}, wantOut: ok(1, stageLinkStd) + ng(2, stageFindGo), wantErr: "exit status 1", wantCode: 1,
		},
		{
			name: "GOROOT が空", args: []string{"build-std"}, replies: map[string]reply{goEnv: {Out: "\n"}},
			wantCalls: []string{goEnv}, wantOut: ok(1, stageLinkStd) + ng(2, stageFindGo), wantErr: "go env GOROOT が空",
			wantCode: 1,
		},
		{
			name: "Go の wasm_exec.js が無い", args: []string{"build-std"},
			replies:   map[string]reply{goEnv: {Out: "{root}/goroot\n"}},
			wantCalls: []string{goEnv}, wantOut: ok(1, stageLinkStd) + ng(2, stageFindGo),
			wantErr: "Go の wasm_exec.js が見つからない: {root}/goroot/lib/wasm/wasm_exec.js", wantCode: 1,
		},
		{
			name: "go build が落ちたら写さない", args: []string{"build-std"},
			tree:      map[string]string{"goroot/lib/wasm/wasm_exec.js": "go-js"},
			replies:   map[string]reply{goEnv: {Out: "{root}/goroot\n"}, goBuild: {Err: commandtest.ErrExit}},
			wantCalls: []string{goEnv, goBuild},
			wantOut:   ok(1, stageLinkStd) + ok(2, stageFindGo) + ng(3, stageBuildStd), wantErr: "exit status 1", wantCode: 1,
			wantFiles: []string{"bin/"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeTree(t, root, tt.tree)
			replies := map[string]reply{}
			for k, r := range tt.replies {
				replies[k] = reply{Out: strings.ReplaceAll(r.Out, "{root}", root), Err: r.Err}
			}
			got := runIn(t, root, tt.args, replies)
			checkStages(t, got, tt.wantCode, tt.wantOut, strings.ReplaceAll(tt.wantErr, "{root}", root))
			checkList(t, "呼んだもの", got.calls, withVersion(tt.args, tt.wantCalls))
			checkList(t, "成果物", outputs(t, root), tt.wantFiles)
		})
	}
}

// 写した wasm_exec.js は元のモードを写さず、umask に任せたモードで作る
func TestPutJSMode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "src.js")
	dst := filepath.Join(dir, "dst.js")
	if err := os.WriteFile(src, []byte("js"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := putJS(src, dst); err != nil {
		t.Fatal(err)
	}
	// umask を読む方法が無いので、同じ場所に os.Create（0666 を umask で削る）で作ったものと比べる
	f, err := os.Create(filepath.Clean(filepath.Join(dir, "ref")))
	if err != nil {
		t.Fatal(err)
	}
	want, err := f.Stat()
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	st, err := os.Stat(dst)
	if err != nil || st.Mode().Perm() != want.Mode().Perm() {
		t.Errorf("モード = %v, %v, want %v", st.Mode(), err, want.Mode())
	}
}

func TestPutJSFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tree map[string]string
		src  string
		want string
		// 終わったあとに残るもの
		wantTree []string
	}{
		{
			name: "元が無ければ一時ファイルも写す先も残さない", tree: map[string]string{"dst.js": "old", "dst.js.tmp": "half"},
			src: "gone.js", want: "写す元を読めない: ", wantTree: nil,
		},
		{
			name: "元がディレクトリなら一時ファイルを消す", tree: map[string]string{"src.js": "dir"},
			src: "src.js", want: "写せない: ", wantTree: []string{"src.js/"},
		},
		{
			name: "一時ファイルの場所がディレクトリ", tree: map[string]string{"src.js": "js", "dst.js.tmp": "dir"},
			src: "src.js", want: "{dir}/dst.js.tmp はファイルでなくディレクトリなので消さない",
			wantTree: []string{"dst.js.tmp/", "src.js=js"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTree(t, dir, tt.tree)
			err := putJS(filepath.Join(dir, tt.src), filepath.Join(dir, "dst.js"))
			if err == nil || !strings.HasPrefix(err.Error(), strings.ReplaceAll(tt.want, "{dir}", dir)) {
				t.Errorf("putJS() = %v, want %q で始まる", err, tt.want)
			}
			if got := listTree(t, dir); !slices.Equal(got, tt.wantTree) {
				t.Errorf("残ったもの = %q, want %q", got, tt.wantTree)
			}
		})
	}
}

// 置き場所の名前のファイルがあると作れない
func TestMkdirFailure(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	writeTree(t, root, map[string]string{"tg/targets/wasm_exec.js": "js", "bin/wasm": "x"})
	f := newFake(root, map[string]reply{tinygoEnv: {Out: root + "/tg\n"}})
	var out, errOut bytes.Buffer
	args := []string{"build", "-dir", "bin/wasm"}
	code := run(t.Context(), args, testDeps(root, f), ui.New(&out, &errOut, false), &errOut)
	if code != 1 || !strings.HasPrefix(errOut.String(), "      置き場所を作れない: ") || slices.Contains(f.Calls(), tinygoBuild) {
		t.Errorf("run() = %d, %q, %q, want 1 で置き場所を作れない", code, errOut.String(), f.Calls())
	}
}

// 止められたら残りの手順を流さず、手順が通っていても止められたことを出す
func TestStagesCanceled(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// この番号（0 始まり）の手順の最中に止められたことにする。-1 なら止めない
		cancelAt int
		failAt   int
		wantRan  int
		wantOut  string
		wantErr  string
		wantCode int
	}{
		{
			name: "止めない", cancelAt: -1, failAt: -1, wantRan: 3,
			wantOut: "[1/3] OK a\n[2/3] OK b\n[3/3] OK c\nOK 通った\n",
		},
		{
			name: "最初の手順で止められる", cancelAt: 0, failAt: -1, wantRan: 1,
			wantOut: "[1/3] OK a\n", wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "最後の手順で止められる", cancelAt: 2, failAt: -1, wantRan: 3,
			wantOut: "[1/3] OK a\n[2/3] OK b\n[3/3] OK c\n", wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "止められた手順が落ちる", cancelAt: 1, failAt: 1, wantRan: 2,
			wantOut: "[1/3] OK a\n[2/3] NG b\n", wantErr: "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
		{
			name: "止められずに落ちる", cancelAt: -1, failAt: 1, wantRan: 2,
			wantOut: "[1/3] OK a\n[2/3] NG b\n", wantErr: "      exit status 1\n" + stopped, wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var out, errOut bytes.Buffer
			b := &builder{p: ui.New(&out, &errOut, false)}
			ran := 0
			all := make([]stage, 3)
			for i, title := range []string{"a", "b", "c"} {
				all[i] = stage{title: title, do: func() error {
					ran++
					if i == tt.cancelAt {
						cancel()
					}
					if i == tt.failAt {
						return commandtest.ErrExit
					}

					return nil
				}}
			}
			code := b.stages(ctx, all, "通った")
			if code != tt.wantCode || ran != tt.wantRan || out.String() != tt.wantOut || errOut.String() != tt.wantErr {
				t.Errorf("stages() = %d, %d 個流した, 標準出力 %q, 標準エラー %q\nwant %d, %d, %q, %q",
					code, ran, out.String(), errOut.String(), tt.wantCode, tt.wantRan, tt.wantOut, tt.wantErr)
			}
		})
	}
}
