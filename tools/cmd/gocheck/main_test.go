package main

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

const (
	hostEnv   = "packages/core: /p/go env GOHOSTOS GOHOSTARCH"
	goVersion = ": /p/go version"
	darwin    = "darwin\narm64\n"
)

type runCase struct {
	name    string
	args    []string
	replies map[string]reply
	// 呼ばれるものの並び
	wantCalls []string
	wantOut   string
	wantErr   string
	wantCode  int
	// この呼び出しの最中に止められたことにする（空なら止めない）
	cancelAt string
	// 空なら版のそろった pinnedTOML を置く
	miseTOML string
}

func runCases(t *testing.T, tests []runCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeMiseTOML(t, root, cmp.Or(tt.miseTOML, pinnedTOML))
			f := newFake(root, tt.replies)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d := testDeps(root, f)
			d.command = func(c context.Context, call command.Call) (string, error) {
				// 答えは偽物が覚えた呼び出しから引く（偽物の答えと同じもの）
				_, _ = f.Command(c, call)
				calls := f.Calls()
				key := calls[len(calls)-1]
				if key == tt.cancelAt {
					cancel()
				}
				r := f.Replies[key]

				return r.Out, r.Err
			}
			var out, errOut bytes.Buffer
			code := run(ctx, tt.args, d, ui.New(&out, &errOut, false), &errOut)
			if code != tt.wantCode || out.String() != tt.wantOut || errOut.String() != tt.wantErr {
				t.Errorf("run(%q) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					tt.args, code, out.String(), errOut.String(), tt.wantCode, tt.wantOut, tt.wantErr)
			}
			if !slices.Equal(f.Calls(), tt.wantCalls) {
				t.Errorf("呼んだもの:\n%s\nwant:\n%s", strings.Join(f.Calls(), "\n"), strings.Join(tt.wantCalls, "\n"))
			}
		})
	}
}

func TestFmt(t *testing.T) {
	t.Parallel()
	runCases(t, []runCase{
		{
			name: "fmt が通る", args: []string{"fmt"},
			replies: map[string]reply{
				"packages/core: /p/go env GOROOT": {Out: "/goroot\n"},
				"tools: /p/go env GOROOT":         {Out: "/goroot2\n"},
			},
			wantCalls: []string{
				goVersion,
				"packages/core: /p/go env GOROOT", "packages/core: /goroot/bin/gofmt -l .",
				"tools: /p/go env GOROOT", "tools: /goroot2/bin/gofmt -l .",
			},
			wantOut: "[1/2] OK gofmt（packages/core）\n[2/2] OK gofmt（tools）\nOK gofmt にかけてある\n",
		},
		{
			name: "fmt で整形していないファイルがある", args: []string{"fmt"},
			replies: map[string]reply{
				"packages/core: /p/go env GOROOT":       {Out: "/goroot\n"},
				"packages/core: /goroot/bin/gofmt -l .": {Out: "a.go\nb/c.go\n"},
				"tools: /p/go env GOROOT":               {Out: "/goroot\n"},
			},
			wantCalls: []string{
				goVersion,
				"packages/core: /p/go env GOROOT", "packages/core: /goroot/bin/gofmt -l .",
				"tools: /p/go env GOROOT", "tools: /goroot/bin/gofmt -l .",
			},
			wantOut:  "[1/2] NG gofmt（packages/core）\n[2/2] OK gofmt（tools）\n",
			wantErr:  "      gofmt にかけていないファイルがある:\n      a.go\n      b/c.go\nNG 1 個の検査で落ちた\n",
			wantCode: 1,
		},
		{
			name: "fmt で GOROOT を読めない・空・gofmt が落ちる", args: []string{"fmt"},
			replies: map[string]reply{
				"packages/core: /p/go env GOROOT": {Err: commandtest.ErrExit},
				"tools: /p/go env GOROOT":         {Out: "\n"},
			},
			wantCalls: []string{goVersion, "packages/core: /p/go env GOROOT", "tools: /p/go env GOROOT"},
			wantOut:   "[1/2] NG gofmt（packages/core）\n[2/2] NG gofmt（tools）\n",
			wantErr:   "      exit status 1\n      go env GOROOT が空\nNG 2 個の検査で落ちた\n",
			wantCode:  1,
		},
		{
			name: "fmt で gofmt が落ちる", args: []string{"fmt"},
			replies: map[string]reply{
				"packages/core: /p/go env GOROOT":       {Out: "/goroot\n"},
				"packages/core: /goroot/bin/gofmt -l .": {Err: commandtest.ErrExit},
				"tools: /p/go env GOROOT":               {Out: "/goroot\n"},
			},
			wantCalls: []string{
				goVersion,
				"packages/core: /p/go env GOROOT", "packages/core: /goroot/bin/gofmt -l .",
				"tools: /p/go env GOROOT", "tools: /goroot/bin/gofmt -l .",
			},
			wantOut:  "[1/2] NG gofmt（packages/core）\n[2/2] OK gofmt（tools）\n",
			wantErr:  "      exit status 1\nNG 1 個の検査で落ちた\n",
			wantCode: 1,
		},
	})
}

// vet・build・test と、GO の受け方
func TestVetBuildTest(t *testing.T) {
	t.Parallel()
	runCases(t, []runCase{
		{
			name: "vet は手元向けと js/wasm 向け", args: []string{"vet", "-go", "/opt/go"},
			replies: map[string]reply{
				": /opt/go version": {Out: goVersionOut}, "packages/core: /opt/go env GOHOSTOS GOHOSTARCH": {Out: "linux\namd64\n"},
			},
			wantCalls: []string{
				": /opt/go version",
				"packages/core: /opt/go env GOHOSTOS GOHOSTARCH",
				"> packages/core: GOOS=linux GOARCH=amd64 /opt/go vet ./...",
				"> packages/core: GOOS=js GOARCH=wasm /opt/go vet ./...",
				"> tools: GOOS=linux GOARCH=amd64 /opt/go vet ./...",
			},
			wantOut: "[1/3] OK go vet（packages/core、linux/amd64）\n[2/3] OK go vet（packages/core、js/wasm）\n" +
				"[3/3] OK go vet（tools、linux/amd64）\nOK go vet は通った\n",
		},
		{
			name: "vet は落ちても残りを流す", args: []string{"vet"},
			replies: map[string]reply{
				hostEnv: {Out: darwin},
				"> packages/core: GOOS=darwin GOARCH=arm64 /p/go vet ./...": {Err: commandtest.ErrExit},
				"> tools: GOOS=darwin GOARCH=arm64 /p/go vet ./...":         {Err: commandtest.ErrExit},
			},
			wantCalls: []string{
				goVersion,
				hostEnv,
				"> packages/core: GOOS=darwin GOARCH=arm64 /p/go vet ./...",
				"> packages/core: GOOS=js GOARCH=wasm /p/go vet ./...",
				"> tools: GOOS=darwin GOARCH=arm64 /p/go vet ./...",
			},
			wantOut: "[1/3] NG go vet（packages/core、darwin/arm64）\n[2/3] OK go vet（packages/core、js/wasm）\n" +
				"[3/3] NG go vet（tools、darwin/arm64）\n",
			wantErr:  "      exit status 1\n      exit status 1\nNG 2 個の検査で落ちた\n",
			wantCode: 1,
		},
		{
			name: "vet で手元の向けを読めない", args: []string{"vet"},
			replies:   map[string]reply{hostEnv: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: exit status 1\n",
			wantCode:  1,
		},
		{
			name: "build は手元向け", args: []string{"build"},
			replies:   map[string]reply{hostEnv: {Out: darwin}},
			wantCalls: []string{goVersion, hostEnv, "> packages/core: GOOS=darwin GOARCH=arm64 /p/go build ./..."},
			wantOut:   "[1/1] OK go build（packages/core、darwin/arm64）\nOK go build は通った\n",
		},
		{
			name: "build で手元の向けが 1 行", args: []string{"build"},
			replies:   map[string]reply{hostEnv: {Out: "darwin\n"}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: \"darwin\\n\"\n",
			wantCode:  1,
		},
		{
			name: "build で手元の向けが 3 行", args: []string{"build"},
			replies:   map[string]reply{hostEnv: {Out: "darwin\narm64\nx\n"}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: \"darwin\\narm64\\nx\\n\"\n",
			wantCode:  1,
		},
		{
			name: "build で OS が空", args: []string{"build"},
			replies:   map[string]reply{hostEnv: {Out: "\narm64\n"}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: \"\\narm64\\n\"\n",
			wantCode:  1,
		},
		{
			name: "build で CPU が空", args: []string{"build"},
			replies:   map[string]reply{hostEnv: {Out: "darwin\n\n"}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: \"darwin\\n\\n\"\n",
			wantCode:  1,
		},
		{
			name: "build が落ちる", args: []string{"build"},
			replies: map[string]reply{
				hostEnv: {Out: darwin}, "> packages/core: GOOS=darwin GOARCH=arm64 /p/go build ./...": {Err: commandtest.ErrExit},
			},
			wantCalls: []string{goVersion, hostEnv, "> packages/core: GOOS=darwin GOARCH=arm64 /p/go build ./..."},
			wantOut:   "[1/1] NG go build（packages/core、darwin/arm64）\n",
			wantErr:   "      exit status 1\nNG 1 個の検査で落ちた\n",
			wantCode:  1,
		},
		{
			name: "test は -- の後ろを 1 つずつそのまま go test に渡す", args: []string{"test", "--", "-run", "A|B", "-count=1"},
			wantCalls: []string{
				goVersion,
				"> packages/core: /p/go test -run A|B -count=1 ./...",
				"> tools: /p/go test -count=1 -run A|B -count=1 ./cmd/check-mise-versions",
				"> tools: /p/go test -run A|B -count=1 ./...",
			},
			wantOut: "[1/3] OK go test（packages/core）\n" +
				"[2/3] OK go test（tools の check-mise-versions、キャッシュなし）\n[3/3] OK go test（tools）\n" +
				"OK go test は通った\n",
		},
		{
			name: "test は -- の後ろが空でも流す", args: []string{"test", "--"},
			replies: map[string]reply{"> packages/core: /p/go test ./...": {Err: commandtest.ErrExit}},
			wantCalls: []string{
				goVersion, "> packages/core: /p/go test ./...",
				"> tools: /p/go test -count=1 ./cmd/check-mise-versions", "> tools: /p/go test ./...",
			},
			wantOut: "[1/3] NG go test（packages/core）\n" +
				"[2/3] OK go test（tools の check-mise-versions、キャッシュなし）\n[3/3] OK go test（tools）\n",
			wantErr:  "      exit status 1\nNG 1 個の検査で落ちた\n",
			wantCode: 1,
		},
		{
			name: "GO が go でない（GO=true）", args: []string{"test", "-go", "true"},
			replies:   map[string]reply{": /p/true version": {}},
			wantCalls: []string{": /p/true version"},
			wantErr:   "NG GO: 版の出力の形が違う: /p/true version: \"\"\n", wantCode: 1,
		},
		{
			name: "GO が動かない", args: []string{"fmt"}, replies: map[string]reply{goVersion: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion}, wantErr: "NG GO: 版を読めない: exit status 1\n", wantCode: 1,
		},
		{
			name: "空の go", args: []string{"vet", "-go", ""},
			wantErr: "NG GO: 空\n", wantCode: 1,
		},
		{
			name: "相対パスの go", args: []string{"test", "-go", "bin/go"},
			wantErr:  "NG GO: 流す場所がリポジトリの最上位と違うので、絶対パスか PATH 上のコマンド名で渡す: bin/go\n",
			wantCode: 1,
		},
	})
}

func TestGolangci(t *testing.T) {
	t.Parallel()
	minor := []string{"-golangci-minor", "2.16"}
	runCases(t, []runCase{
		{
			name: "golangci が通る", args: append([]string{"golangci"}, minor...),
			replies: map[string]reply{
				"packages/core: /p/golangci-lint version --short": {Out: "2.16.0\n"}, hostEnv: {Out: darwin},
			},
			wantCalls: []string{
				goVersion,
				"packages/core: /p/golangci-lint version --short",
				hostEnv,
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
				"> packages/core: GOOS=darwin GOARCH=arm64 /p/golangci-lint run --config ../../.golangci.yml ./...",
				"> packages/core: GOOS=js GOARCH=wasm /p/golangci-lint run --config ../../.golangci.yml ./...",
				"> tools: GOOS=darwin GOARCH=arm64 /p/golangci-lint run --config ../.golangci.yml ./...",
			},
			wantOut: "[1/4] OK golangci-lint の設定（config verify）\n" +
				"[2/4] OK golangci-lint（packages/core、darwin/arm64）\n" +
				"[3/4] OK golangci-lint（packages/core、js/wasm）\n" +
				"[4/4] OK golangci-lint（tools、darwin/arm64）\nOK golangci-lint は通った\n",
		},
		{
			name: "golangci で run が 1 つ落ちても残りを流す", args: append([]string{"golangci", "-golangci-lint", "/gl"}, minor...),
			replies: map[string]reply{
				"packages/core: /gl version --short": {Out: "2.16.10\n"}, hostEnv: {Out: darwin},
				"> packages/core: GOOS=js GOARCH=wasm /gl run --config ../../.golangci.yml ./...": {Err: commandtest.ErrExit},
			},
			wantCalls: []string{
				goVersion,
				"packages/core: /gl version --short",
				hostEnv,
				"> packages/core: /gl config verify --config ../../.golangci.yml",
				"> packages/core: GOOS=darwin GOARCH=arm64 /gl run --config ../../.golangci.yml ./...",
				"> packages/core: GOOS=js GOARCH=wasm /gl run --config ../../.golangci.yml ./...",
				"> tools: GOOS=darwin GOARCH=arm64 /gl run --config ../.golangci.yml ./...",
			},
			wantOut: "[1/4] OK golangci-lint の設定（config verify）\n" +
				"[2/4] OK golangci-lint（packages/core、darwin/arm64）\n" +
				"[3/4] NG golangci-lint（packages/core、js/wasm）\n" +
				"[4/4] OK golangci-lint（tools、darwin/arm64）\n",
			wantErr:  "      exit status 1\nNG 1 個の検査で落ちた\n",
			wantCode: 1,
		},
		{
			name: "golangci で config verify が落ちたら run は流さない", args: append([]string{"golangci"}, minor...),
			replies: map[string]reply{
				"packages/core: /p/golangci-lint version --short": {Out: "2.16.0\n"},
				hostEnv: {Out: darwin},
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml": {Err: commandtest.ErrExit},
			},
			wantCalls: []string{
				goVersion,
				"packages/core: /p/golangci-lint version --short", hostEnv,
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
			},
			wantOut:  "[1/4] NG golangci-lint の設定（config verify）\n",
			wantErr:  "      exit status 1\nNG 設定を確かめられないので、検査は流さない\n",
			wantCode: 1,
		},
		{
			name: "golangci で手元の向けを読めない", args: append([]string{"golangci"}, minor...),
			replies: map[string]reply{
				"packages/core: /p/golangci-lint version --short": {Out: "2.16.0\n"}, hostEnv: {Err: commandtest.ErrExit},
			},
			wantCalls: []string{goVersion, "packages/core: /p/golangci-lint version --short", hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: exit status 1\n",
			wantCode:  1,
		},
		{
			name: "golangci-lint が見つからない", args: append([]string{"golangci", "-golangci-lint", "missing"}, minor...),
			wantCalls: []string{goVersion},
			wantErr:   "NG GOLANGCI_LINT: 見つからない: missing: not found\n",
			wantCode:  1,
		},
		{
			name: "golangci-lint が動かない", args: append([]string{"golangci"}, minor...),
			replies:   map[string]reply{"packages/core: /p/golangci-lint version --short": {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, "packages/core: /p/golangci-lint version --short"},
			wantErr:   "NG golangci-lint を動かせない: /p/golangci-lint: exit status 1\n",
			wantCode:  1,
		},
		{
			name: "空の golangci-lint", args: append([]string{"golangci", "-golangci-lint", ""}, minor...),
			wantCalls: []string{goVersion}, wantErr: "NG GOLANGCI_LINT: 空\n", wantCode: 1,
		},
	})
}

// 版は golangci-lint version --short の出力を末尾の改行だけ落として比べる
func TestGolangciVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, minor, version string
		ok                   bool
	}{
		{name: "同じ系列", minor: "2.16", version: "2.16.0\n", ok: true},
		{name: "同じ系列のパッチ違い", minor: "2.16", version: "2.16.99", ok: true},
		{name: "1 つ前の系列", minor: "2.16", version: "2.15.9\n"},
		{name: "1 つ後の系列", minor: "2.16", version: "2.17.0\n"},
		{name: "系列の数が前だけ同じ", minor: "2.16", version: "2.160.0\n"},
		{name: "系列だけでパッチが無い", minor: "2.16", version: "2.16\n"},
		{name: "前に v", minor: "2.16", version: "v2.16.0\n"},
		{name: "後ろに別の行", minor: "2.16", version: "2.16.0\nx\n"},
		{name: "後ろに空白", minor: "2.16", version: "2.16.0 \n"},
		{name: "CRLF", minor: "2.16", version: "2.16.0\r\n"},
		{name: "空", minor: "2.16", version: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			f := newFake(root, map[string]reply{
				"packages/core: /p/golangci-lint version --short": {Out: tt.version},
			})
			c, err := newChecker(t.Context(), testDeps(root, f), ui.New(io.Discard, io.Discard, false), "go")
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.golangciReady(t.Context(), options{goName: "go", golangciLint: "golangci-lint", golangciMinor: tt.minor})
			want := "golangci-lint の版が違う: 2.16.x を使う（いまは " + command.TrimOutput(tt.version) + "）: /p/golangci-lint"
			if tt.ok && err != nil || !tt.ok && (err == nil || err.Error() != want) {
				t.Errorf("golangciReady(%q) = %v, want ok=%v", tt.version, err, tt.ok)
			}
		})
	}
}

// PATH の go だけを pathGo に見つける。空なら見つからない
func lookPathWithGo(pathGo string) func(string) (string, error) {
	return func(name string) (string, error) {
		switch {
		case name == "go" && pathGo == "":
			return "", commandtest.ErrNotFound
		case name == "go":
			return pathGo, nil
		}

		return commandtest.LookPath(name)
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

// golangci-lint は PATH の go を呼ぶので、GO を変えたときだけ PATH の go と同じものかを確かめる
func TestGolangciSameGo(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	for _, f := range []string{"go", "other"} {
		if err := os.WriteFile(filepath.Join(bin, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("go", filepath.Join(bin, "link")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		goName string
		// PATH の go の場所。空なら見つからない
		pathGo  string
		wantErr string
	}{
		// 確かめると、リンクの先を読めずに落ちる
		{name: "GO が go なら確かめない", goName: "go", pathGo: filepath.Join(bin, "gone")},
		{name: "同じもの", goName: filepath.Join(bin, "go"), pathGo: filepath.Join(bin, "go")},
		{name: "リンクの先が同じ", goName: filepath.Join(bin, "link"), pathGo: filepath.Join(bin, "go")},
		{
			name: "違うもの", goName: filepath.Join(bin, "other"), pathGo: filepath.Join(bin, "go"),
			wantErr: "golangci-lint は PATH の go を使うので、GO と PATH の go を揃える: GO は " +
				filepath.Join(bin, "other") + "、PATH の go は " + filepath.Join(bin, "go"),
		},
		{
			name: "PATH の go が無いもの", goName: filepath.Join(bin, "go"), pathGo: filepath.Join(bin, "gone"),
			wantErr: "golangci-lint は PATH の go を使うので、GO と PATH の go を揃える: GO は " +
				filepath.Join(bin, "go") + "、PATH の go は " + filepath.Join(bin, "gone"),
		},
		{
			name: "GO が無いもの", goName: filepath.Join(bin, "gone"), pathGo: filepath.Join(bin, "go"),
			wantErr: "golangci-lint は PATH の go を使うので、GO と PATH の go を揃える: GO は " +
				filepath.Join(bin, "gone") + "、PATH の go は " + filepath.Join(bin, "go"),
		},
		{
			name: "PATH に go が無い", goName: filepath.Join(bin, "go"),
			wantErr: "golangci-lint は PATH の go を使うので、GO と PATH の go を揃える: PATH に go が無い: not found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			lookPath := lookPathWithGo(tt.pathGo)
			goBin, _ := lookPath(tt.goName)
			f := newFake(root, map[string]reply{
				": " + goBin + " version":                         {Out: goVersionOut},
				"packages/core: /p/golangci-lint version --short": {Out: "2.16.0\n"},
			})
			d := testDeps(root, f)
			d.lookPath = lookPath
			c, err := newChecker(t.Context(), d, ui.New(io.Discard, io.Discard, false), tt.goName)
			if err != nil {
				t.Fatal(err)
			}
			o := options{goName: tt.goName, golangciLint: "golangci-lint", golangciMinor: "2.16"}
			gl, err := c.golangciReady(t.Context(), o)
			gotErr := errString(err)
			wantGl := "/p/golangci-lint"
			if tt.wantErr != "" {
				wantGl = ""
			}
			if gotErr != tt.wantErr || gl != wantGl {
				t.Errorf("golangciReady() = %q, %q, want %q, %q", gl, gotErr, wantGl, tt.wantErr)
			}
		})
	}
}

func TestRunArgs(t *testing.T) {
	t.Parallel()
	const usage = usageLine
	tests := []struct {
		name     string
		args     []string
		getwdErr bool
		notRoot  bool
		wantCode int
		// 使い方などの出力の始まり
		wantOut string
	}{
		{name: "引数なし", wantCode: 2, wantOut: usage},
		{name: "知らない検査", args: []string{"lint"}, wantCode: 2, wantOut: "知らない検査: lint\n" + usage},
		{name: "フラグが先", args: []string{"-go", "go", "vet"}, wantCode: 2, wantOut: "知らない検査: -go\n" + usage},
		{name: "使い方", args: []string{"vet", "-h"}, wantCode: 0, wantOut: usage + "  -go string\n"},
		{name: "知らないフラグ", args: []string{"vet", "-x"}, wantCode: 2, wantOut: "flag provided but not defined: -x\n" + usage},
		{name: "vet は -- の後ろを取らない", args: []string{"vet", "--", "-run", "x"}, wantCode: 2, wantOut: usage},
		{name: "test は -- が無ければ go test のフラグを取らない", args: []string{"test", "-run", "x"}, wantCode: 2,
			wantOut: "flag provided but not defined: -run\n" + usage},
		{name: "test は -golangci-minor を取らない", args: []string{"test", "-golangci-minor", "2.16"}, wantCode: 2,
			wantOut: "flag provided but not defined: -golangci-minor\n" + usage},
		{name: "golangci は -- の後ろを取らない", args: []string{"golangci", "-golangci-minor", "2.16", "--", "x"}, wantCode: 2,
			wantOut: usage},
		{name: "引数は取らない", args: []string{"fmt", "a"}, wantCode: 2, wantOut: usage},
		{name: "空の引数も取らない", args: []string{"fmt", ""}, wantCode: 2, wantOut: usage},
		{name: "golangci は系列が要る", args: []string{"golangci"}, wantCode: 2, wantOut: usage},
		{name: "golangci の系列が空", args: []string{"golangci", "-golangci-minor", ""}, wantCode: 2, wantOut: usage},
		{name: "今いる場所を読めない", args: []string{"fmt"}, getwdErr: true, wantCode: 1,
			wantOut: "NG 今いるディレクトリを読めない: not found\n"},
		{name: "最上位でない", args: []string{"fmt"}, notRoot: true, wantCode: 1,
			wantOut: "NG 最上位を決められない: リポジトリの最上位で実行する（make -C <repo>）: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			f := newFake(root, nil)
			d := testDeps(root, f)
			if tt.getwdErr {
				d.getwd = func() (string, error) { return "", commandtest.ErrNotFound }
			}
			if tt.notRoot {
				d.getwd = func() (string, error) { return root, nil }
			}
			var out bytes.Buffer
			code := run(t.Context(), tt.args, d, ui.New(&out, &out, false), &out)
			if code != tt.wantCode || !strings.HasPrefix(out.String(), tt.wantOut) || len(f.Calls()) != 0 {
				t.Errorf("run(%q) = %d, %q（%d 回呼んだ）, want %d で %q で始まる", tt.args, code, out.String(),
					len(f.Calls()), tt.wantCode, tt.wantOut)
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
		wantCode       int
		want           string
	}{
		{name: "標準エラーだけが端末なら飾らない", args: []string{"prog", "test"}, want: "[1/3] OK go test（packages/core）\n"},
		{name: "標準出力だけが端末なら飾らない", args: []string{"prog", "test", "-go", ""}, terminalStdout: true,
			wantCode: 1, want: "NG GO: 空\n"},
		{name: "最初の引数はプログラムの名前", args: []string{"prog", "-h"}, terminalStdout: true, wantCode: 2,
			want: "知らない検査: -h\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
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
			code := cli(t.Context(), tt.args, stdout, stderr, func(string) string { return "" },
				testDeps(root, newFake(root, nil)))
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

// go を本物で流すのはここだけにする（ミューテーションテストでは変異ごとに流れる）。
// 手元の go の GOROOT の gofmt で、整形していないファイルを見つけられることを確かめる
func TestFmtWithRealGo(t *testing.T) {
	t.Parallel()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go が無い")
	}
	root := repotest.NewRoot(t)
	for f, content := range map[string]string{
		"packages/core/go.mod": "module x\n\ngo 1.26\n",
		"tools/go.mod":         "module y\n\ngo 1.26\n",
		"packages/core/a.go":   "package x\n",
		"tools/b.go":           "package y\nvar  b = 1\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(f)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	d := testDeps(root, nil)
	d.lookPath = exec.LookPath
	d.command = command.New(append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS="), &out, &out)
	code := run(t.Context(), []string{"fmt", "-go", goBin}, d, ui.New(&out, &out, false), &out)
	const want = "[1/2] OK gofmt（packages/core）\n[2/2] NG gofmt（tools）\n" +
		"      gofmt にかけていないファイルがある:\n      b.go\nNG 1 個の検査で落ちた\n"
	if code != 1 || out.String() != want {
		t.Errorf("run() = %d, %q, want 1, %q", code, out.String(), want)
	}
}

// 止められたら残りの手順を流さず、落ちた数でなく止められたことを出す
func TestCanceled(t *testing.T) {
	t.Parallel()
	const (
		coreTest  = "> packages/core: /p/go test ./..."
		toolsTest = "> tools: /p/go test ./..."
		freshTest = "> tools: /p/go test -count=1 ./cmd/check-mise-versions"
		coreFmt   = "packages/core: /goroot/bin/gofmt -l ."
	)
	runCases(t, []runCase{
		{
			name: "最初の手順で止められる", args: []string{"test"}, cancelAt: coreTest,
			wantCalls: []string{goVersion, coreTest},
			wantOut:   "[1/3] OK go test（packages/core）\n",
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "最後の手順で止められる", args: []string{"test"}, cancelAt: toolsTest,
			wantCalls: []string{goVersion, coreTest, freshTest, toolsTest},
			wantOut: "[1/3] OK go test（packages/core）\n" +
				"[2/3] OK go test（tools の check-mise-versions、キャッシュなし）\n[3/3] OK go test（tools）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "止められた手順が落ちても落ちた数は出さない", args: []string{"test"}, cancelAt: coreTest,
			replies:   map[string]reply{coreTest: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, coreTest},
			wantOut:   "[1/3] NG go test（packages/core）\n",
			wantErr:   "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
		{
			name: "gofmt の途中で止められる", args: []string{"fmt"}, cancelAt: coreFmt,
			replies:   map[string]reply{"packages/core: /p/go env GOROOT": {Out: "/goroot\n"}},
			wantCalls: []string{goVersion, "packages/core: /p/go env GOROOT", coreFmt},
			wantOut:   "[1/2] OK gofmt（packages/core）\n",
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "golangci の途中で止められる", args: []string{"golangci", "-golangci-minor", "2"},
			cancelAt: "> packages/core: GOOS=darwin GOARCH=arm64 /p/golangci-lint run --config ../../.golangci.yml ./...",
			replies: map[string]reply{
				hostEnv: {Out: darwin}, "packages/core: /p/golangci-lint version --short": {Out: "2.1.0\n"},
			},
			wantCalls: []string{
				goVersion, "packages/core: /p/golangci-lint version --short", hostEnv,
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
				"> packages/core: GOOS=darwin GOARCH=arm64 /p/golangci-lint run --config ../../.golangci.yml ./...",
			},
			wantOut: "[1/4] OK golangci-lint の設定（config verify）\n[2/4] OK golangci-lint（packages/core、darwin/arm64）\n",
			wantErr: "NG 止められた\n", wantCode: 1,
		},
		{
			name: "go の版の確かめで止められたら落ちた理由は出さない", args: []string{"test"}, cancelAt: goVersion,
			replies:   map[string]reply{goVersion: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion},
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "手元の向けを調べるところで止められる", args: []string{"vet"}, cancelAt: hostEnv,
			replies:   map[string]reply{hostEnv: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "golangci-lint の版の確かめで止められる", args: []string{"golangci", "-golangci-minor", "2"},
			cancelAt:  "packages/core: /p/golangci-lint version --short",
			replies:   map[string]reply{"packages/core: /p/golangci-lint version --short": {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion, "packages/core: /p/golangci-lint version --short"},
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
		{
			name: "config verify で止められる", args: []string{"golangci", "-golangci-minor", "2"},
			cancelAt: "> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
			replies: map[string]reply{
				hostEnv: {Out: darwin}, "packages/core: /p/golangci-lint version --short": {Out: "2.1.0\n"},
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml": {Err: commandtest.ErrExit},
			},
			wantCalls: []string{
				goVersion, "packages/core: /p/golangci-lint version --short", hostEnv,
				"> packages/core: /p/golangci-lint config verify --config ../../.golangci.yml",
			},
			wantOut: "[1/4] NG golangci-lint の設定（config verify）\n",
			wantErr: "      exit status 1\nNG 止められた\n", wantCode: 1,
		},
	})
}
