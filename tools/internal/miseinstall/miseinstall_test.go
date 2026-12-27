// 本物の sh で .github/scripts/mise-install.sh を実行する。gomu は変異ごとにパッケージのテストを実行するので、
// 時間がかからないよう、変異の対象になるコードは置かない
package miseinstall_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// go test はモジュールの外のファイルが変わっても前の結果を使い回すので、tools/ の中に置いたリンクを通して読む
const script = "testdata/mise-install.sh"

const fakeMise = `#!/bin/sh
echo "$*" >>"$FAKE_DIR/mise.log"
echo "$MISE_NO_ENV $MISE_NO_HOOKS ${PWD%/*}" $(ls -A) $(cat mise.toml mise.lock) >>"$FAKE_DIR/mise-env.log"
[ "$1" != "$FAKE_MISE_FAIL" ] || exit 1
[ "$1" = bin-paths ] || exit 0
shift
# 本物と同じく、入っていないツールは黙って飛ばして 0 で終わる
for tool in "$@"; do
	[ "$tool" = "$FAKE_MISE_MISSING" ] || echo "/installs/$tool/bin"
done
`

var (
	versionLine = regexp.MustCompile(`(?m)^version=.*$`)
	sha256Line  = regexp.MustCompile(`(?m)^sha256=.*$`)
)

func archive(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	header := &tar.Header{Name: "mise/bin/mise", Mode: 0o755, Size: int64(len(fakeMise))}
	if err := tw.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(fakeMise)); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// 実行ビットは付けない。書き込みで開いている間にほかのテストが fork すると、その子が fd を引き継ぎ、
// linux では実行が ETXTBSY で失敗する（golang/go#22315）
func write(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// 偽の curl が動かないとき、sh は PATH の続きにある本物へ進むので、要るコマンドだけを並べる
func linkCommands(t *testing.T, bin string) {
	t.Helper()
	commands := map[string]string{"curl": "testdata/curl.sh"}
	// gzip は GNU tar が呼ぶ
	for _, name := range []string{"cat", "cp", "gzip", "ls", "mktemp", "sha256sum", "tar"} {
		commands[name] = name
	}
	for name, command := range commands {
		found, err := exec.LookPath(command)
		if err != nil {
			t.Fatal(err)
		}
		target, err := filepath.Abs(found)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func readOrEmpty(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS(dir), name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	return string(b)
}

// 本物の sha256 に合うアーカイブは作れないので、書いてある値だけを偽のアーカイブのものに替える
func scriptFor(t *testing.T, content []byte) []byte {
	t.Helper()
	src, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if len(versionLine.FindAll(src, -1)) != 1 || len(sha256Line.FindAll(src, -1)) != 1 {
		t.Fatal("version= か sha256= の行が 1 つでない")
	}
	sum := sha256.Sum256(content)
	src = versionLine.ReplaceAll(src, []byte("version=v1.2.3"))

	return sha256Line.ReplaceAll(src, []byte("sha256="+hex.EncodeToString(sum[:])))
}

// 書き込みに失敗したときの終了コードは sh の実装で違うので、0 でないことだけを見る
const anyFailure = -1

const pathBefore, envBefore = "/before\n", "BEFORE=1\n"

// 記録と GITHUB_PATH・GITHUB_ENV は、dir の下の
// curl.log・mise.log・mise-env.log・path・env に残る
func runScript(t *testing.T, dir, extra, missing string, env, args []string) (int, string) {
	t.Helper()
	content := archive(t)
	src := scriptFor(t, content)
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	for _, d := range []string{filepath.Join(dir, "temp"), repo, filepath.Join(repo, ".mise")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// mise.toml と mise.lock のほかは、mise に見せてはいけない設定
	for _, f := range []string{
		"mise.toml", "mise.lock", ".tool-versions", ".miserc.toml", "mise.ci.toml", ".mise/config.toml",
	} {
		if f != missing {
			write(t, filepath.Join(repo, f), []byte("content:"+f+"\n"))
		}
	}
	linkCommands(t, bin)
	write(t, filepath.Join(dir, "script.sh"), src)
	write(t, filepath.Join(dir, "archive"), append(content, extra...))
	write(t, filepath.Join(dir, "path"), []byte(pathBefore))
	write(t, filepath.Join(dir, "env"), []byte(envBefore))

	cmd := exec.CommandContext(t.Context(), "sh", append([]string{filepath.Join(dir, "script.sh")}, args...)...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "PATH="+bin,
		"RUNNER_TEMP="+filepath.Join(dir, "temp"),
		"GITHUB_PATH="+filepath.Join(dir, "path"), "GITHUB_ENV="+filepath.Join(dir, "env"),
		"FAKE_DIR="+dir, "FAKE_CURL_FAIL=", "FAKE_MISE_FAIL=", "FAKE_MISE_MISSING=",
		// 呼ぶ側に別の値があっても、スクリプトの値が勝つことを見る
		"MISE_NO_ENV=0", "MISE_NO_HOOKS=0")
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return cmd.ProcessState.ExitCode(), string(out)
}

func TestMiseInstall(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		// 取ってきたアーカイブの後ろに足す分。足すと sha256 が合わなくなる
		extra string
		// リポジトリに置かないファイル
		missing  string
		env      []string
		wantCode int
		// 出力に含む文字
		wantOut string
		// curl を呼んだか
		wantCurl bool
		wantMise string
		// GITHUB_PATH に足した行
		wantPath string
	}{
		{
			name: "渡したツールだけを入れて PATH に通す", args: []string{"go", "node", "tinygo"}, wantCurl: true,
			wantMise: "install go node tinygo\nbin-paths go\nbin-paths node\nbin-paths tinygo\n",
			wantPath: "/installs/go/bin\n/installs/node/bin\n/installs/tinygo/bin\n",
		},
		{
			name: "1 つだけ", args: []string{"go"}, wantCurl: true,
			wantMise: "install go\nbin-paths go\n", wantPath: "/installs/go/bin\n",
		},
		{name: "ツールを渡さないと何も取りに行かない", wantCode: 2},
		{name: "sha256 が合わなければ mise を動かさない", args: []string{"go"}, extra: "x", wantCode: 1, wantCurl: true},
		{name: "mise.toml が無い", args: []string{"go"}, missing: "mise.toml", wantCode: anyFailure, wantCurl: true},
		{name: "mise.lock が無い", args: []string{"go"}, missing: "mise.lock", wantCode: anyFailure, wantCurl: true},
		{name: "curl の失敗", args: []string{"go"}, env: []string{"FAKE_CURL_FAIL=1"}, wantCode: 22, wantCurl: true},
		{
			name: "mise install の失敗", args: []string{"go"}, env: []string{"FAKE_MISE_FAIL=install"},
			wantCode: 1, wantCurl: true, wantMise: "install go\n",
		},
		{
			name: "mise bin-paths の失敗", args: []string{"go"}, env: []string{"FAKE_MISE_FAIL=bin-paths"},
			wantCode: 1, wantCurl: true, wantMise: "install go\nbin-paths go\n",
		},
		{
			name: "bin-paths が空", args: []string{"go"}, env: []string{"FAKE_MISE_MISSING=go"},
			wantCode: 1, wantOut: "go の PATH を", wantCurl: true, wantMise: "install go\nbin-paths go\n",
		},
		{
			name: "bin-paths が一部のツールだけ空", args: []string{"go", "node", "tinygo"},
			env: []string{"FAKE_MISE_MISSING=node"}, wantCode: 1, wantOut: "node の PATH を", wantCurl: true,
			wantMise: "install go node tinygo\nbin-paths go\nbin-paths node\n", wantPath: "/installs/go/bin\n",
		},
		{
			name: "GITHUB_PATH に書けない", args: []string{"go"}, env: []string{"GITHUB_PATH=/dev/null/path"},
			wantCode: anyFailure, wantCurl: true, wantMise: "install go\nbin-paths go\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			code, out := runScript(t, dir, tt.extra, tt.missing, tt.env, tt.args)
			if code != tt.wantCode && (tt.wantCode != anyFailure || code == 0) {
				t.Errorf("終了コード: got %d, want %d\n%s", code, tt.wantCode, out)
			}
			if !strings.Contains(out, tt.wantOut) {
				t.Errorf("出力に %q が無い:\n%s", tt.wantOut, out)
			}
			wantCurl, wantEnv := "", envBefore
			if tt.wantCurl {
				wantCurl = "-fsSL --retry 3 -o " + dir + "/temp/mise.tar.gz " +
					"https://github.com/jdx/mise/releases/download/v1.2.3/mise-v1.2.3-linux-x64.tar.gz\n"
			}
			if tt.wantCode == 0 {
				wantEnv += "GOTOOLCHAIN=local\n"
			}
			for _, f := range []struct{ name, want string }{
				{"curl.log", wantCurl},
				{"mise.log", tt.wantMise},
				// どの呼び出しも、RUNNER_TEMP の下の mise.toml と mise.lock だけがある場所で、[env]・[hooks] を止めて動く
				{"mise-env.log", strings.Repeat("1 1 "+dir+"/temp mise.lock mise.toml content:mise.toml content:mise.lock\n",
					strings.Count(tt.wantMise, "\n"))},
				{"path", pathBefore + tt.wantPath},
				{"env", wantEnv},
			} {
				if got := readOrEmpty(t, dir, f.name); got != f.want {
					t.Errorf("%s:\n got %q\nwant %q", f.name, got, f.want)
				}
			}
		})
	}
}
