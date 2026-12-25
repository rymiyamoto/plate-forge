// 本物の sh で .github/scripts/tool-pin.sh を起こす。1 回に十数のプロセスを起こし、gomu は変異ごとに
// パッケージのテストを流すので、変異の対象になるコードをこのパッケージに置かない
package toolpin_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// go test はモジュールの外のファイルが変わっても前の結果を使い回すので、tools/ の中に置いたリンクを通して読む
const script = "testdata/tool-pin.sh"

const (
	miseTOMLFile    = "mise.toml"
	miseLockFile    = "mise.lock"
	nodeVersionFile = ".node-version"
)

const (
	golangciURL   = "https://github.com/golangci/golangci-lint/releases/download/v2.16.0/golangci-lint-2.16.0-"
	lefthookURL   = "https://github.com/evilmartians/lefthook/releases/download/v2.3.3/lefthook_2.3.3_"
	actionlintURL = "https://github.com/rhysd/actionlint/releases/download/v1.7.12/actionlint_1.7.12_"
	shellcheckURL = "https://github.com/koalaman/shellcheck/releases/download/v0.12.0/shellcheck-v0.12.0."
	shfmtURL      = "https://github.com/mvdan/sh/releases/download/v3.15.0/shfmt_v3.15.0_"
	zizmorURL     = "https://github.com/zizmorcore/zizmor/releases/download/v1.33.1/zizmor-"
	scorecardURL  = "https://github.com/ossf/scorecard/releases/download/v5.7.0/scorecard_5.7.0_"
	lycheeURL     = "https://github.com/lycheeverse/lychee/releases/download/lychee-v0.24.2/lychee-"
	tinygoURL     = "https://github.com/tinygo-org/tinygo/releases/download/v0.42.0/tinygo0.42.0."
	goURL         = "https://dl.google.com/go/go1.27.3."
	nodeURL       = "https://nodejs.org/dist/v26.4.1/node-v26.4.1-"
)

// CI のログの行頭に出るとワークフローコマンドになる。\n は改行でなく 2 文字で、シェルの echo によっては改行に変わる
const injected = `\n::warning::x`

const miseTOML = `min_version = "2026.11.15"

[tools]
go = "1.27"
tinygo = "0.42.0"
golangci-lint = "2.16.0"
lefthook = "2.3.3"
actionlint = "1.7.12"
shellcheck = "0.12.0"
shfmt = "3.15.0"
zizmor = "1.33.1"
scorecard = "5.7.0"
lychee = "0.24.2"
jq = "1.8.2"

[settings]
locked = true
`

type asset struct {
	platform, checksum, url string
}

type tool struct {
	name, version, backend string
	assets                 []asset
}

func newTool(name, version, backend, prefix string, rests map[string]string) tool {
	tl := tool{name: name, version: version, backend: backend}
	for _, p := range []string{"linux-arm64", "linux-x64", "macos-arm64", "macos-x64"} {
		// 別の道具や platform の値を拾ったら分かるよう、どれも違う値にする
		sum := sha256.Sum256([]byte(name + " " + p))
		tl.assets = append(tl.assets, asset{
			platform: p, checksum: "sha256:" + hex.EncodeToString(sum[:]), url: prefix + rests[p],
		})
	}

	return tl
}

func tools() []tool {
	golang := map[string]string{
		"linux-x64": "linux-amd64.tar.gz", "linux-arm64": "linux-arm64.tar.gz",
		"macos-x64": "darwin-amd64.tar.gz", "macos-arm64": "darwin-arm64.tar.gz",
	}

	return []tool{
		newTool("actionlint", "1.7.12", "aqua:rhysd/actionlint", actionlintURL, map[string]string{
			"linux-x64": "linux_amd64.tar.gz", "linux-arm64": "linux_arm64.tar.gz",
			"macos-x64": "darwin_amd64.tar.gz", "macos-arm64": "darwin_arm64.tar.gz",
		}),
		newTool("go", "1.27.3", "core:go", goURL, golang),
		newTool("golangci-lint", "2.16.0", "aqua:golangci/golangci-lint", golangciURL, golang),
		newTool("jq", "1.8.2", "aqua:jqlang/jq", "https://github.com/jqlang/jq/releases/download/jq-1.8.2/jq-", golang),
		newTool("lefthook", "2.3.3", "aqua:evilmartians/lefthook", lefthookURL, map[string]string{
			"linux-x64": "Linux_x86_64.gz", "linux-arm64": "Linux_aarch64.gz",
			"macos-x64": "MacOS_x86_64.gz", "macos-arm64": "MacOS_arm64.gz",
		}),
		newTool("lychee", "0.24.2", "aqua:lycheeverse/lychee", lycheeURL, map[string]string{
			"linux-x64": "x86_64-unknown-linux-gnu.tar.gz", "linux-arm64": "aarch64-unknown-linux-gnu.tar.gz",
			"macos-x64": "x86_64-apple-darwin.tar.gz", "macos-arm64": "aarch64-apple-darwin.tar.gz",
		}),
		newTool("node", "26.4.1", "core:node", nodeURL, map[string]string{
			"linux-x64": "linux-x64.tar.gz", "linux-arm64": "linux-arm64.tar.gz",
			"macos-x64": "darwin-x64.tar.gz", "macos-arm64": "darwin-arm64.tar.gz",
		}),
		newTool("scorecard", "5.7.0", "aqua:ossf/scorecard", scorecardURL, map[string]string{
			"linux-x64": "linux_amd64.tar.gz", "linux-arm64": "linux_arm64.tar.gz",
			"macos-x64": "darwin_amd64.tar.gz", "macos-arm64": "darwin_arm64.tar.gz",
		}),
		newTool("shellcheck", "0.12.0", "aqua:koalaman/shellcheck", shellcheckURL, map[string]string{
			"linux-x64": "linux.x86_64.tar.xz", "linux-arm64": "linux.aarch64.tar.xz",
			"macos-x64": "darwin.x86_64.tar.xz", "macos-arm64": "darwin.aarch64.tar.xz",
		}),
		newTool("shfmt", "3.15.0", "aqua:mvdan/sh", shfmtURL, map[string]string{
			"linux-x64": "linux_amd64", "linux-arm64": "linux_arm64", "macos-x64": "darwin_amd64", "macos-arm64": "darwin_arm64",
		}),
		newTool("tinygo", "0.42.0", "aqua:tinygo-org/tinygo", tinygoURL, golang),
		newTool("zizmor", "1.33.1", "aqua:zizmorcore/zizmor", zizmorURL, map[string]string{
			"linux-x64": "x86_64-unknown-linux-gnu.tar.gz", "linux-arm64": "aarch64-unknown-linux-gnu.tar.gz",
			"macos-x64": "x86_64-apple-darwin.tar.gz", "macos-arm64": "aarch64-apple-darwin.tar.gz",
		}),
	}
}

func toolNamed(t *testing.T, name string) tool {
	t.Helper()
	i := slices.IndexFunc(tools(), func(tl tool) bool { return tl.name == name })
	if i < 0 {
		t.Fatalf("道具が無い: %s", name)
	}

	return tools()[i]
}

func (tl tool) linuxX64(t *testing.T) *asset {
	t.Helper()
	i := slices.IndexFunc(tl.assets, func(a asset) bool { return a.platform == "linux-x64" })
	if i < 0 {
		t.Fatalf("%s に linux-x64 が無い", tl.name)
	}

	return &tl.assets[i]
}

func (tl tool) withVersion(v string) tool {
	out := tool{name: tl.name, version: v, backend: tl.backend}
	for _, a := range tl.assets {
		a.url = strings.ReplaceAll(a.url, tl.version, v)
		out.assets = append(out.assets, a)
	}

	return out
}

// mise lock が書く形。changed は同じ名前の道具と置き換える
func miseLock(changed ...tool) string {
	var b strings.Builder
	_, _ = b.WriteString("# @generated\n\nlockfile_version = 5\n")
	for _, tl := range tools() {
		for _, c := range changed {
			if c.name == tl.name {
				tl = c
			}
		}
		fmt.Fprintf(&b, "\n[[tools.%s]]\nversion = \"%s\"\nbackend = \"%s\"\nspecifiers = [\"%s\"]\n",
			tl.name, tl.version, tl.backend, tl.version)
		for _, a := range tl.assets {
			fmt.Fprintf(&b, "\n[tools.%s.\"platforms.%s\"]\nchecksum = \"%s\"\nchecksum_source = \"mise-versions\"\n"+
				"url = \"%s\"\nurl_api = \"https://api.github.com/assets/1\"\n", tl.name, a.platform, a.checksum, a.url)
		}
	}

	return b.String()
}

func validFiles(changed ...tool) map[string]string {
	return map[string]string{miseTOMLFile: miseTOML, miseLockFile: miseLock(changed...), nodeVersionFile: "26\n"}
}

type result struct {
	code           int
	stdout, stderr string
}

func pinned(tl tool, a *asset) result {
	return result{stdout: tl.version + " " + strings.TrimPrefix(a.checksum, "sha256:") + " " + a.url + "\n"}
}

// 理由に出るときの値の形。\r を含むケースのために、\r を空白にする
func inReason(value string) string { return strings.ReplaceAll(value, "\r", " ") }

func failure(reason string) result { return result{code: 1, stderr: reason + "\n"} }

func runToolPin(t *testing.T, locale string, files map[string]string, args ...string) result {
	t.Helper()
	if _, err := os.ReadFile(script); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	abs, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), "sh", append([]string{abs}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL="+locale)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return result{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

// 呼ぶ側のロケールが違っても、結果と日本語の理由が変わらないことを見る
func locales() []string { return []string{"C.UTF-8", "C"} }

func checkToolPin(t *testing.T, want result, files map[string]string, args ...string) {
	t.Helper()
	for _, locale := range locales() {
		if got := runToolPin(t, locale, files, args...); got != want {
			t.Errorf("LC_ALL=%s tool-pin.sh %q\n got %+v\nwant %+v", locale, args, got, want)
		}
	}
}

func TestArguments(t *testing.T) {
	t.Parallel()
	usage := failure("使い方: tool-pin.sh series|<platform> <道具>")
	const unreadable = "mise.toml（node は .node-version）の %s の版を 1 つの数字の版として読めない: "
	tests := []struct {
		name string
		args []string
		want result
	}{
		{name: "引数なし", want: usage},
		{name: "1 つ", args: []string{"series"}, want: usage},
		{name: "3 つ", args: []string{"series", "go", "node"}, want: usage},
		{name: "知らない platform", args: []string{"windows-x64", "go"}, want: failure("知らない platform: windows-x64")},
		{name: "前だけ合う platform", args: []string{"linux-x64-musl", "go"}, want: failure("知らない platform: linux-x64-musl")},
		{
			name: "platform に文字どおりの \\n", args: []string{"linux-x64" + injected, "go"},
			want: failure("知らない platform: linux-x64" + injected),
		},
		{
			name: "platform に改行と CR", args: []string{"linux-x64\n::warning::x\r::warning::y", "go"},
			want: failure("知らない platform: linux-x64 ::warning::x ::warning::y"),
		},
		{name: "空の platform", args: []string{"", "go"}, want: failure("知らない platform: ")},
		{
			name: "mise.toml と mise.lock にはあるが、形を決めていない道具", args: []string{"linux-x64", "jq"},
			want: failure("知らない道具: jq（tool-pin.sh に backend と URL の形を足す）"),
		},
		{name: "どこにも無い道具", args: []string{"linux-x64", "yq"}, want: failure(fmt.Sprintf(unreadable, "yq"))},
		{
			name: "道具に文字どおりの \\n", args: []string{"series", "go" + injected},
			want: failure(fmt.Sprintf(unreadable, "go"+injected)),
		},
		{
			name: "道具に改行", args: []string{"series", "go\n::warning::x"},
			want: failure(fmt.Sprintf(unreadable, "go ::warning::x")),
		},
		{
			name: "正規表現として読めない道具に改行", args: []string{"series", "go(\n::warning::x"},
			want: failure(fmt.Sprintf(unreadable, "go( ::warning::x")),
		},
		{
			name: "正規表現として読めない道具に CR", args: []string{"series", "go(\r::warning::x"},
			want: failure(fmt.Sprintf(unreadable, "go( ::warning::x")),
		},
		{name: "空の道具", args: []string{"series", ""}, want: failure(fmt.Sprintf(unreadable, ""))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkToolPin(t, tt.want, validFiles(), tt.args...)
		})
	}
}

func TestSeries(t *testing.T) {
	t.Parallel()
	const head = "[tools]\n"
	tests := []struct {
		name, toml string
		// 空なら go
		tool string
		want string
		// 落ちるときに理由の後ろに出る、読めた値
		bad string
	}{
		{name: "go", toml: miseTOML, want: "1.27"},
		{name: "tinygo", toml: miseTOML, tool: "tinygo", want: "0.42.0"},
		{name: "golangci-lint", toml: miseTOML, tool: "golangci-lint", want: "2.16.0"},
		{name: "lefthook", toml: miseTOML, tool: "lefthook", want: "2.3.3"},
		{name: "数字 1 つ", toml: head + "go = \"1\"\n", want: "1"},
		{name: "CRLF", toml: strings.ReplaceAll(miseTOML, "\n", "\r\n"), want: "1.27"},
		{name: "最後の行に改行が無い", toml: head + `go = "1.27"`, want: "1.27"},
		{name: "行末のコメント", toml: "[tools] # 道具\ngo = \"1.27\" \t# \"1.26\"\n", want: "1.27"},
		{name: "すぐ後ろのコメント", toml: head + "go = \"1.27\"#x\n", want: "1.27"},
		{name: "コメントにした行は数えない", toml: head + "# go = \"1.26\"\ngo = \"1.27\"\n", want: "1.27"},
		{name: "字下げ", toml: " \t[tools]\n \tgo = \"1.27\"\n", want: "1.27"},
		{name: "= の前後に空白が無い", toml: head + "go=\"1.27\"\n", want: "1.27"},
		{name: "= の前後にタブと空白", toml: head + "go \t= \t\"1.27\"\n", want: "1.27"},
		{
			name: "ほかの節の同じ名前",
			toml: "go = \"1.1\"\n[env]\ngo = \"1.2\"\n[tools]\ngo = \"1.27\"\n" +
				"[settings]\ngo = \"1.3\"\n[tools.x]\ngo = \"1.4\"\n",
			want: "1.27",
		},
		{name: "[tools] が無い", toml: "[env]\ngo = \"1.27\"\n"},
		{name: "前と後ろが同じ別の道具だけ", toml: head + "golangci-lint = \"2.16.0\"\ntinygo = \"0.42.0\"\n"},
		{name: "名前の後ろに空白をはさんで続く", toml: head + "go x = \"1.27\"\n"},
		{name: "ファイルが空"},
		{name: "2 つ", toml: head + "go = \"1.27\"\ngo = \"1.26\"\n", bad: "1.27 1.26 （2 個）"},
		{name: "同じ版が 2 つ", toml: head + "go = \"1.27\"\ngo = \"1.27\"\n", bad: "1.27 1.27 （2 個）"},
		{name: "2 つで後ろが空", toml: head + "go = \"1.27\"\ngo = \"\"\n", bad: "1.27  （2 個）"},
		{name: "2 つで前が空", toml: head + "go = \"\"\ngo = \"1.27\"\n", bad: " 1.27 （2 個）"},
		{
			name: "2 つで後ろがワークフローコマンド", toml: head + "go = \"1.27\"\ngo = \"::warning::x\"\n",
			bad: "1.27 ::warning::x （2 個）",
		},
		{name: "空の版", toml: head + "go = \"\"\n"},
		{name: "latest", toml: head + "go = \"latest\"\n", bad: "latest"},
		{name: "末尾が x", toml: head + "go = \"1.27.x\"\n", bad: "1.27.x"},
		{name: "先頭が v", toml: head + "go = \"v1.27\"\n", bad: "v1.27"},
		{name: "末尾が .", toml: head + "go = \"1.27.\"\n", bad: "1.27."},
		{name: "先頭が .", toml: head + "go = \".27\"\n", bad: ".27"},
		{name: ". が続く", toml: head + "go = \"1..27\"\n", bad: "1..27"},
		{name: ". でない区切り", toml: head + "go = \"1-27\"\n", bad: "1-27"},
		{name: "末尾の空白", toml: head + "go = \"1.27 \"\n", bad: "1.27 "},
		{name: "途中の CR", toml: head + "go = \"1.\r27\"\n", bad: "1. 27"},
		{name: "途中の CR の後ろがワークフローコマンド", toml: head + "go = \"1.27\r::warning::x\"\n", bad: "1.27 ::warning::x"},
		{name: "日本語", toml: head + "go = \"最新\r版、\"\n", bad: "最新 版、"},
		{name: "UTF-8 として読めない", toml: head + "go = \"1.27\xff\r\xe3\x81\"\n", bad: "1.27\xff \xe3\x81"},
		{name: "行末の CR が 2 つ", toml: head + "go = \"1.27\"\r\r\n", bad: "1.27\" "},
		{name: "文字どおりの \\n", toml: head + "go = \"1.27" + injected + "\"\n", bad: "1.27" + injected},
		{name: "引用符が無い", toml: head + "go = 1.27\n", bad: "go = 1.27"},
		{name: "配列", toml: head + "go = [\"1.27\", \"1.26\"]\n", bad: `1.27", "1.26"]`},
		{name: "表", toml: head + "go = { version = \"1.27\" }\n", bad: `1.27" }`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			name := tt.tool
			if name == "" {
				name = "go"
			}
			want := result{stdout: tt.want + "\n"}
			if tt.want == "" {
				want = failure("mise.toml（node は .node-version）の " + name + " の版を 1 つの数字の版として読めない: " + tt.bad)
			}
			// mise.lock と .node-version は置かず、読まないことも確かめる
			checkToolPin(t, want, map[string]string{miseTOMLFile: tt.toml}, "series", name)
		})
	}
}

func TestNodeSeries(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, content, want, bad string
	}{
		{name: "系列", content: "26\n", want: "26"},
		{name: "3 つの数", content: "26.4.1\n", want: "26.4.1"},
		{name: "改行が無い", content: "26", want: "26"},
		{name: "CRLF", content: "26\r\n", want: "26"},
		{name: "1 行目だけを読む", content: "26\n24\n", want: "26"},
		{name: "空のファイル"},
		{name: "1 行目が空", content: "\n26\n"},
		{name: "先頭が v", content: "v26\n", bad: "v26"},
		{name: "名前の版", content: "lts/*\n", bad: "lts/*"},
		{name: "末尾が .", content: "26.\n", bad: "26."},
		{name: "末尾の空白", content: "26 \n", bad: "26 "},
		{name: "途中の CR", content: "2\r6\n", bad: "2 6"},
		{name: "行末の CR が 2 つ", content: "26\r\r\n", bad: "26 "},
		{name: "コメント", content: "26 # x\n", bad: "26 # x"},
		{name: "文字どおりの \\n", content: "26" + injected + "\n", bad: "26" + injected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want := result{stdout: tt.want + "\n"}
			if tt.want == "" {
				want = failure("mise.toml（node は .node-version）の node の版を 1 つの数字の版として読めない: " + tt.bad)
			}
			// mise.toml の node は見ない
			files := map[string]string{nodeVersionFile: tt.content, miseTOMLFile: "[tools]\nnode = \"20\"\n"}
			checkToolPin(t, want, files, "series", "node")
		})
	}
}

// 理由は awk・sed が書くので OS で違う。終了コードも決まっていないので、落ちて何も返さないことだけを見る
func TestMissingFiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		missing string
		args    []string
	}{
		{missing: miseTOMLFile, args: []string{"series", "go"}},
		{missing: nodeVersionFile, args: []string{"series", "node"}},
		{missing: miseLockFile, args: []string{"linux-x64", "go"}},
	}
	for _, tt := range tests {
		t.Run(tt.missing, func(t *testing.T) {
			t.Parallel()
			files := validFiles()
			delete(files, tt.missing)
			for _, locale := range locales() {
				got := runToolPin(t, locale, files, tt.args...)
				if got.code == 0 || got.stdout != "" || !strings.Contains(got.stderr, tt.missing) {
					t.Errorf("LC_ALL=%s tool-pin.sh %q = %+v, want 0 でない終了コードと %s を含む理由",
						locale, tt.args, got, tt.missing)
				}
			}
		})
	}
}

func TestPins(t *testing.T) {
	t.Parallel()
	for _, tl := range tools() {
		// 形を決めていない道具
		if tl.name == "jq" {
			continue
		}
		for _, a := range tl.assets {
			t.Run(tl.name+" "+a.platform, func(t *testing.T) {
				t.Parallel()
				checkToolPin(t, pinned(tl, &a), validFiles(), a.platform, tl.name)
			})
		}
	}
}

// go の linux-x64 を読む mise.lock の一部を書き換える
func TestLockShape(t *testing.T) {
	t.Parallel()
	golang := toolNamed(t, "go")
	x64 := golang.linuxX64(t)
	const (
		entry    = "[[tools.go]]\n"
		platform = "[tools.go.\"platforms.linux-x64\"]\n"
		version  = "version = \"1.27.3\"\n"
		backend  = "backend = \"core:go\"\n"
	)
	url := "url = \"" + x64.url + "\"\n"
	checksum := "checksum = \"" + x64.checksum + "\"\n"
	entries := "mise.lock の [[tools.go]] が 1 つでない（mise lock で作り直す）"
	notOne := func(key string) string { return "mise.lock の go（linux-x64）の " + key + " が 1 つでない" }
	tests := []struct {
		name, old, replacement string
		// 空なら通る
		want string
	}{
		{name: "[[tools.go]] が無い", old: entry, replacement: "[[tools.go2]]\n", want: entries},
		{name: "[[tools.go]] が 2 つ", old: entry, replacement: entry + version + backend + "\n" + entry, want: entries},
		{name: "空の [[tools.go]] が前にもう 1 つ", old: entry, replacement: entry + entry, want: entries},
		{
			name: "platform の節が無い", old: platform,
			replacement: "[tools.go.\"platforms.linux-x64-musl\"]\n", want: notOne("url"),
		},
		{name: "version が無い", old: version, want: notOne("version")},
		{name: "backend が無い", old: backend, want: notOne("backend")},
		{name: "url が無い", old: url, want: notOne("url")},
		{name: "checksum が無い", old: checksum, want: notOne("checksum")},
		{name: "version が 2 つ", old: version, replacement: version + version, want: notOne("version")},
		{name: "backend が 2 つ", old: backend, replacement: backend + backend, want: notOne("backend")},
		{name: "url が 2 つ", old: url, replacement: url + url, want: notOne("url")},
		{name: "checksum が 2 つ", old: checksum, replacement: checksum + checksum, want: notOne("checksum")},
		{name: "引用符が無い", old: version, replacement: "version = 1.27.3\n", want: notOne("version")},
		{name: "閉じる引用符が無い", old: version, replacement: "version = \"1.27.3\n", want: notOne("version")},
		{name: "値の後ろにコメント", old: version, replacement: "version = \"1.27.3\" # x\n", want: notOne("version")},
		{name: "行末の CR が 2 つ", old: version, replacement: "version = \"1.27.3\"\r\r\n", want: notOne("version")},
		{name: "字下げ", old: url, replacement: " " + url, want: notOne("url")},
		{name: "[ を含む行を節と読まない", old: version, replacement: "specifiers = [\"1.27\"]\n" + version},
		{name: "= の前後と行末に空白", old: url, replacement: "url \t= \t\"" + x64.url + "\" \t\n"},
		{name: "= の後ろに空白が無い", old: url, replacement: "url =\"" + x64.url + "\"\n"},
		{name: "platform の節の version と backend は見ない", old: platform, replacement: platform + version + backend},
		{name: "[[tools.go]] の url と checksum は見ない", old: entry, replacement: entry + url + checksum},
		{name: "ほかの節の値は見ない", old: entry, replacement: "[x]\n" + version + backend + url + checksum + entry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := validFiles()
			if n := strings.Count(files[miseLockFile], tt.old); n != 1 {
				t.Fatalf("書き換える所が %d 個ある: %q", n, tt.old)
			}
			files[miseLockFile] = strings.Replace(files[miseLockFile], tt.old, tt.replacement, 1)
			want := pinned(golang, x64)
			if tt.want != "" {
				want = failure(tt.want)
			}
			checkToolPin(t, want, files, "linux-x64", "go")
		})
	}
}

func TestCRLF(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"go", "node"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := validFiles()
			for f, content := range files {
				files[f] = strings.ReplaceAll(content, "\n", "\r\n")
			}
			tl := toolNamed(t, name)
			checkToolPin(t, pinned(tl, tl.linuxX64(t)), files, "linux-x64", name)
		})
	}
}

// URL の中の版も揃えて書き換え、版の確かめだけで落ちるようにする
func TestLockVersion(t *testing.T) {
	t.Parallel()
	const (
		ok = iota
		mismatch
		malformed
	)
	defaults := map[string]string{
		"go": "1.27", "node": "26", "tinygo": "0.42.0", "golangci-lint": "2.16.0", "lefthook": "2.3.3",
		"actionlint": "1.7.12", "shellcheck": "0.12.0", "shfmt": "3.15.0", "zizmor": "1.33.1",
		"scorecard": "5.7.0", "lychee": "0.24.2",
	}
	tests := []struct {
		tool, version string
		// mise.toml（node は .node-version）の版。空なら上の defaults
		series string
		want   int
	}{
		{tool: "go", version: "1.27.0", want: ok},
		{tool: "go", version: "1.27.10", want: ok},
		{tool: "go", version: "1.27", want: ok},
		{tool: "go", series: "1.27.3", version: "1.27.3", want: ok},
		{tool: "go", series: "1.27.3", version: "1.27.4", want: mismatch},
		{tool: "go", series: "1.27.3", version: "1.27.30", want: mismatch},
		{tool: "go", series: "1.27.3", version: "1.27", want: mismatch},
		{tool: "go", version: "1.26.9", want: mismatch},
		{tool: "go", version: "1.28.0", want: mismatch},
		{tool: "go", version: "1.270.1", want: mismatch},
		{tool: "go", version: "11.27.1", want: mismatch},
		{tool: "go", version: "1.2.7", want: mismatch},
		{tool: "node", version: "26.0.0", want: ok},
		{tool: "node", version: "26", want: ok},
		{tool: "node", series: "26.15.1", version: "26.15.1", want: ok},
		{tool: "node", series: "26.15.1", version: "26.15.2", want: mismatch},
		{tool: "node", series: "26.15.1", version: "26.15.10", want: mismatch},
		{tool: "node", series: "26.15.1", version: "26", want: mismatch},
		{tool: "node", version: "25.9.9", want: mismatch},
		{tool: "node", version: "27.0.0", want: mismatch},
		{tool: "node", version: "260.1.0", want: mismatch},
		{tool: "node", version: "126.0.0", want: mismatch},
		{tool: "tinygo", version: "0.42", want: mismatch},
		{tool: "tinygo", version: "0.41.9", want: mismatch},
		{tool: "tinygo", version: "0.42.1", want: mismatch},
		{tool: "tinygo", version: "0.42.0.1", want: mismatch},
		{tool: "tinygo", version: "10.42.0", want: mismatch},
		{tool: "golangci-lint", version: "2.16.1", want: mismatch},
		{tool: "golangci-lint", version: "2.16.0.1", want: mismatch},
		{tool: "lefthook", version: "2.3.4", want: mismatch},
		{tool: "lefthook", version: "2.3.3.1", want: mismatch},
		{tool: "actionlint", version: "1.7.13", want: mismatch},
		{tool: "shellcheck", version: "0.12.1", want: mismatch},
		{tool: "shfmt", version: "3.15.1", want: mismatch},
		{tool: "zizmor", version: "1.33.2", want: mismatch},
		{tool: "scorecard", version: "5.7.1", want: mismatch},
		{tool: "lychee", version: "0.24.3", want: mismatch},
		{tool: "go", version: "", want: malformed},
		{tool: "go", version: "1.27.x", want: malformed},
		{tool: "go", version: "1.27.", want: malformed},
		{tool: "go", version: "1.27..3", want: malformed},
		{tool: "go", version: "1.27.3-rc1", want: malformed},
		{tool: "go", version: "1.27.3-1", want: malformed},
		{tool: "go", version: "v1.27.3", want: malformed},
		{tool: "go", version: "1.27.3 ", want: malformed},
		{tool: "go", version: " 1.27.3", want: malformed},
		{tool: "go", version: `1.27.3" "`, want: malformed},
		{tool: "go", version: "1.27.3\tx", want: malformed},
		{tool: "go", version: "1.27.\r3", want: malformed},
		{tool: "go", version: "1.27.3" + injected, want: malformed},
	}
	for _, tt := range tests {
		pin := tt.series
		if pin == "" {
			pin = defaults[tt.tool]
		}
		t.Run(tt.tool+" "+pin+" "+tt.version, func(t *testing.T) {
			t.Parallel()
			tl := toolNamed(t, tt.tool).withVersion(tt.version)
			want := pinned(tl, tl.linuxX64(t))
			switch tt.want {
			case mismatch:
				want = failure(fmt.Sprintf("mise.lock の %s %s が mise.toml の %s と合わない（mise lock を流す）",
					tt.tool, tt.version, pin))
			case malformed:
				want = failure("mise.lock の " + tt.tool + " の version が数字の版でない: " + inReason(tt.version))
			default:
			}
			files := validFiles(tl)
			files[miseTOMLFile] = "[tools]\n" + tt.tool + " = \"" + pin + "\"\n"
			files[nodeVersionFile] = pin + "\n"
			checkToolPin(t, want, files, "linux-x64", tt.tool)
		})
	}
}

func TestChecksum(t *testing.T) {
	t.Parallel()
	hex64 := strings.Repeat("0123456789abcdef", 4)
	tests := []struct {
		name, checksum string
		ok             bool
	}{
		{name: "64 桁", checksum: "sha256:" + hex64, ok: true},
		{name: "63 桁", checksum: "sha256:" + hex64[1:]},
		{name: "65 桁", checksum: "sha256:" + hex64 + "0"},
		{name: "0 桁", checksum: "sha256:"},
		{name: "空"},
		{name: "大文字", checksum: "sha256:" + strings.ToUpper(hex64)},
		{name: "g を含む", checksum: "sha256:" + hex64[1:] + "g"},
		{name: "sha256: が無い", checksum: hex64},
		{name: "sha256: が 2 つ", checksum: "sha256:sha256:" + hex64},
		{name: "別のアルゴリズム", checksum: "sha512:" + hex64},
		{name: "前に余計な文字", checksum: "xsha256:" + hex64},
		{name: "前に空白", checksum: " sha256:" + hex64},
		{name: "後ろに空白", checksum: "sha256:" + hex64 + " "},
		{name: "後ろに引用符", checksum: "sha256:" + hex64 + `"`},
		{name: "タブの後ろに続く", checksum: "sha256:" + hex64 + "\tx"},
		{name: "文字どおりの \\n", checksum: "sha256:" + hex64 + injected},
		{name: "CR の後ろに続く", checksum: "sha256:" + hex64 + "\r::warning::x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tl := toolNamed(t, "go")
			a := tl.linuxX64(t)
			a.checksum = tt.checksum
			want := failure("mise.lock の go（linux-x64）の checksum が sha256:<64 桁> でない: " + inReason(tt.checksum))
			if tt.ok {
				want = pinned(tl, a)
			}
			checkToolPin(t, want, validFiles(tl), "linux-x64", "go")
		})
	}
}

func TestBackend(t *testing.T) {
	t.Parallel()
	tests := []struct {
		tool, backend string
	}{
		{tool: "go", backend: "core:node"},
		{tool: "go", backend: ""},
		{tool: "go", backend: "core:go "},
		{tool: "go", backend: `core:go"x`},
		{tool: "go", backend: "core:go\tx"},
		{tool: "go", backend: "core:go" + injected},
		{tool: "go", backend: "core:go\r::warning::x"},
		{tool: "node", backend: "core:go"},
		{tool: "tinygo", backend: "aqua:evil/tinygo"},
		{tool: "tinygo", backend: "ubi:tinygo-org/tinygo"},
		{tool: "golangci-lint", backend: "aqua:evil/golangci-lint"},
		{tool: "lefthook", backend: "aqua:evil/lefthook"},
		{tool: "actionlint", backend: "aqua:evil/actionlint"},
		{tool: "shellcheck", backend: "aqua:evil/shellcheck"},
		{tool: "shfmt", backend: "aqua:evil/sh"},
		{tool: "zizmor", backend: "aqua:evil/zizmor"},
		{tool: "scorecard", backend: "aqua:evil/scorecard"},
		{tool: "lychee", backend: "aqua:evil/lychee"},
	}
	for _, tt := range tests {
		t.Run(tt.tool+" "+tt.backend, func(t *testing.T) {
			t.Parallel()
			tl := toolNamed(t, tt.tool)
			want := failure("mise.lock の " + tt.tool + " の backend が " + tl.backend + " でない: " + inReason(tt.backend))
			tl.backend = tt.backend
			checkToolPin(t, want, validFiles(tl), "linux-x64", tt.tool)
		})
	}
}

func TestURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, tool, url string
		ok              bool
	}{
		{name: "使える文字すべて", tool: "go", url: goURL + "azAZ09._-", ok: true},
		{name: "1 文字", tool: "go", url: goURL + "a", ok: true},
		{name: "先頭が _", tool: "go", url: goURL + "_a", ok: true},
		{name: "先頭が数字", tool: "go", url: goURL + "9a", ok: true},
		{name: "目印の entries を含む", tool: "go", url: goURL + "entries", ok: true},
		{name: "空", tool: "go"},
		{name: "ファイル名の残りが空", tool: "go", url: goURL},
		{name: "ファイル名に使える文字だけ", tool: "go", url: "example.com"},
		{name: "残りの先頭が .", tool: "node", url: nodeURL + ".tar.gz"},
		{name: "残りの先頭が -", tool: "go", url: goURL + "-linux.tar.gz"},
		{name: "/", tool: "go", url: goURL + "linux/amd64.tar.gz"},
		{name: "//", tool: "go", url: goURL + "linux//amd64.tar.gz"},
		{name: "..", tool: "go", url: goURL + "linux..tar.gz"},
		{name: "/../", tool: "go", url: goURL + "x/../../evil.tar.gz"},
		{name: "%2e", tool: "go", url: goURL + "linux%2etar.gz"},
		{name: "?", tool: "go", url: goURL + "tar.gz?x"},
		{name: "#", tool: "go", url: goURL + "tar.gz#x"},
		{name: "@", tool: "go", url: goURL + "tar.gz@x"},
		{name: "途中の空白", tool: "go", url: goURL + "linux amd64.tar.gz"},
		{name: "末尾の空白", tool: "go", url: goURL + "linux-amd64.tar.gz "},
		{name: "タブの後ろに続く", tool: "go", url: goURL + "linux-amd64.tar.gz\tx"},
		{name: "文字どおりの \\n", tool: "go", url: goURL + "linux-amd64.tar.gz" + injected},
		{name: "CR の後ろに続く", tool: "go", url: goURL + "linux-amd64.tar.gz\r::warning::x"},
		{name: "引用符", tool: "go", url: goURL + `linux" "amd64.tar.gz`},
		{name: "前に余計な文字", tool: "go", url: "x" + goURL + "linux-amd64.tar.gz"},
		{name: "正しい形の前に = と引用符", tool: "go", url: `x = "` + goURL + "linux-amd64.tar.gz"},
		{name: "版の後ろの区切りが無い", tool: "lefthook", url: strings.TrimSuffix(lefthookURL, "_") + "Linux_x86_64.gz"},
		{name: "利用者名で別のホスト", tool: "go", url: "https://dl.google.com@example.com/go/go1.27.3.linux-amd64.tar.gz"},
		{name: "ホストの後ろが続く", tool: "go", url: "https://dl.google.com.example.com/go/go1.27.3.linux-amd64.tar.gz"},
		{name: "GitHub の別の持ち主", tool: "tinygo", url: strings.Replace(tinygoURL, "tinygo-org", "evil", 1) + "x"},
		{name: "タグだけ版が違う", tool: "tinygo", url: strings.Replace(tinygoURL, "v0.42.0", "v0.42.1", 1) + "x"},
		{name: "ファイル名だけ版が違う", tool: "tinygo", url: strings.Replace(tinygoURL, "tinygo0.42.0", "tinygo0.42.1", 1) + "x"},
	}
	for _, tl := range tools() {
		if tl.name == "jq" {
			continue
		}
		url := tl.linuxX64(t).url
		_, rest, _ := strings.Cut(url, "://")
		_, path, _ := strings.Cut(rest, "/")
		for name, changed := range map[string]string{
			"http":  "http://" + rest,
			"別のホスト": "https://example.com/" + path,
			"別の版":   strings.ReplaceAll(url, tl.version, "9.9.9"),
		} {
			tests = append(tests, struct {
				name, tool, url string
				ok              bool
			}{name: tl.name + " " + name, tool: tl.name, url: changed})
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tl := toolNamed(t, tt.tool)
			a := tl.linuxX64(t)
			a.url = tt.url
			want := failure("mise.lock の " + tt.tool + "（linux-x64）の URL が決まった形でない: " + inReason(tt.url))
			if tt.ok {
				want = pinned(tl, a)
			}
			checkToolPin(t, want, validFiles(tl), "linux-x64", tt.tool)
		})
	}
}

// 正規表現として読めない道具の理由は awk が書き、実装ごとに違うので、ワークフローコマンドが行頭に出ないことだけを見る
func TestUnreadableToolName(t *testing.T) {
	t.Parallel()
	for _, locale := range locales() {
		t.Run(locale, func(t *testing.T) {
			t.Parallel()
			got := runToolPin(t, locale, validFiles(), "series", "go("+injected)
			if got.code == 0 || got.stdout != "" || strings.Contains(got.stderr, "\n::") {
				t.Errorf("tool-pin.sh = %+v, want 0 でない終了コードと、行頭に :: の無い理由", got)
			}
		})
	}
}
