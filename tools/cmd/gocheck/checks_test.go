package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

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
			name: "vet は落ちても残りを実行する", args: []string{"vet"},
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
			name: "vet で手元の OS・CPU を読めない", args: []string{"vet"},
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
			name: "build で手元の OS・CPU の出力が 1 行", args: []string{"build"},
			replies:   map[string]reply{hostEnv: {Out: "darwin\n"}},
			wantCalls: []string{goVersion, hostEnv},
			wantErr:   "NG go env GOHOSTOS GOHOSTARCH を読めない: \"darwin\\n\"\n",
			wantCode:  1,
		},
		{
			name: "build で手元の OS・CPU の出力が 3 行", args: []string{"build"},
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
			name: "test は -- の後ろが空でも実行する", args: []string{"test", "--"},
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
			wantErr:   "NG GO: バージョンの出力の形式が違う: /p/true version: \"\"\n", wantCode: 1,
		},
		{
			name: "GO が動かない", args: []string{"fmt"}, replies: map[string]reply{goVersion: {Err: commandtest.ErrExit}},
			wantCalls: []string{goVersion}, wantErr: "NG GO: バージョンを読めない: exit status 1\n", wantCode: 1,
		},
		{
			name: "空の go", args: []string{"vet", "-go", ""},
			wantErr: "NG GO: 空\n", wantCode: 1,
		},
		{
			name: "相対パスの go", args: []string{"test", "-go", "bin/go"},
			wantErr:  "NG GO: 実行する場所がリポジトリの最上位と違うので、絶対パスか PATH 上のコマンド名で渡す: bin/go\n",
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
			name: "golangci で run が 1 つ落ちても残りを実行する", args: append([]string{"golangci", "-golangci-lint", "/gl"}, minor...),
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
			name: "golangci で config verify が落ちたら run は実行しない", args: append([]string{"golangci"}, minor...),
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
			wantErr:  "      exit status 1\nNG 設定を確かめられないので、検査は実行しない\n",
			wantCode: 1,
		},
		{
			name: "golangci で手元の OS・CPU を読めない", args: append([]string{"golangci"}, minor...),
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

// バージョンは golangci-lint version --short の出力を末尾の改行だけ落として比べる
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
			want := "golangci-lint のバージョンが違う: 2.16.x を使う（いまは " + command.TrimOutput(tt.version) + "）: /p/golangci-lint"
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

// go を本物で実行するのはここだけにする（ミューテーションテストでは変異ごとに実行される）。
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
