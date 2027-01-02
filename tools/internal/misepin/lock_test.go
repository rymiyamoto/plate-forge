package misepin_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/misepin"
)

const (
	goVersion   = `version = "1.27.5"`
	goBackend   = `backend = "core:go"`
	goSpecifier = `specifiers = ["1.27"]`
	goX64       = `[tools.go."platforms.linux-x64"]`
	goURL       = "https://dl.google.com/go/go1.27.5."
	goX64URL    = `url = "` + goURL + `linux-amd64.tar.gz"`
	goX64Sum    = `checksum = "sha256:174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91"`
	evilURL     = `url = "https://example.com/go/go1.27.5.linux-amd64.tar.gz"`

	tinygoURL = "https://github.com/tinygo-org/tinygo/releases/download/v0.42.0/tinygo0.42.0."

	assetsAPI = "https://api.github.com/repos/tinygo-org/tinygo/releases/assets/"

	badShape = "が決まった形でない: "
	noEntry  = "が 1 つでない"
)

// 本物の mise.toml と mise.lock をある時点でコピーしたもの
func readValid(t *testing.T) (string, map[string]string) {
	t.Helper()
	lock, err := os.ReadFile("testdata/valid.lock")
	if err != nil {
		t.Fatal(err)
	}
	miseTOML, err := os.ReadFile("testdata/valid.toml")
	if err != nil {
		t.Fatal(err)
	}
	series, problems := misepin.ReadTOML(string(miseTOML))
	if len(problems) > 0 {
		t.Fatal(problems)
	}

	return string(lock), series
}

func replaceOnce(t *testing.T, s, old, replacement string) string {
	t.Helper()
	if n := strings.Count(s, old); n != 1 {
		t.Fatalf("書き換える所が %d 個ある: %q", n, old)
	}

	return strings.Replace(s, old, replacement, 1)
}

// go・tinygo の節の一部を書き換える
func TestCheckLock(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, old, replacement string
		want                   []string
	}{
		{name: "今の形"},
		{name: "コメント・空白・節の中の順番の違い", old: goVersion + "\n" + goBackend, replacement: goBackend + " # c\n  version='1.27.5'"},
		{name: "TOML でない", old: goVersion, replacement: `version = "1.27.5`, want: []string{"mise.lock を TOML として読めない: "}},
		{name: "キーが 2 つ", old: goVersion, replacement: goVersion + "\n" + goVersion, want: []string{"TOML として読めない: "}},
		{name: "platform が 2 つ", old: goX64, replacement: goX64 + "\n" + goX64, want: []string{"TOML として読めない: "}},
		{
			name: "lockfile_version が違う", old: "lockfile_version = 5", replacement: "lockfile_version = 6",
			want: []string{"lockfile_version が 5 でない: 6"},
		},
		{
			name: "lockfile_version が無い", old: "lockfile_version = 5",
			want: []string{"lockfile_version が 5 でない: "},
		},
		{
			name: "最上位の知らないキー", old: "lockfile_version = 5", replacement: "lockfile_version = 5\nx = 1",
			want: []string{`mise.lock に知らないキーがある: "x"`},
		},
		{
			name: "[[tools.go]] が 2 つ", old: goX64, replacement: "[[tools.go]]\n" + goVersion + "\n" + goBackend + "\n" + goX64,
			want: []string{"[[tools.go]] " + noEntry},
		},
		{name: "[tools.go] がテーブル", old: "[[tools.go]]", replacement: "[tools.go]", want: []string{"[[tools.go]] " + noEntry}},
		{
			name: "mise.toml に無いツール", old: "[[tools.go]]", replacement: "[[tools.jq]]\nversion = \"1\"\n\n[[tools.go]]",
			want: []string{`mise.toml に無いツールが mise.lock にある: "jq"`},
		},
		{
			name: "知らないキー", old: goVersion, replacement: goVersion + "\noptions = { exe = \"x\" }",
			want: []string{`mise.lock の go に知らないキーがある: "options"`},
		},
		{
			name: "大文字のキーは別のキー", old: goBackend, replacement: `Backend = "core:go"`,
			want: []string{`知らないキーがある: "Backend"`, "backend が core:go でない: "},
		},
		{
			name: "知らない platform", old: goX64, replacement: "[tools.go.\"platforms.linux-x64-musl\"]\n" + evilURL + "\n" + goX64,
			want: []string{`知らないキーがある: "platforms.linux-x64-musl"`},
		},
		{
			name: "platform の名前を引用符なしで書く", old: goX64, replacement: "[tools.go.platforms.linux-x64]",
			want: []string{`知らないキーがある: "platforms"`, "platforms.linux-x64 が無い"},
		},
		{name: "backend が無い", old: goBackend, want: []string{"backend が core:go でない: "}},
		{name: "backend が空", old: goBackend, replacement: `backend = ""`, want: []string{"backend が core:go でない: "}},
		{
			name: "backend が違う", old: goBackend, replacement: `backend = "core:node"`,
			want: []string{"backend が core:go でない: "},
		},
		{
			name: "backend の持ち主が違う", old: "aqua:tinygo-org/tinygo", replacement: "aqua:evil/tinygo",
			want: []string{"backend が aqua:tinygo-org/tinygo でない: "},
		},
		{name: "specifiers が無い", old: goSpecifier, want: []string{"specifiers が mise.toml の 1.27 だけでない"}},
		{name: "specifiers が空", old: goSpecifier, replacement: "specifiers = []", want: []string{"specifiers が"}},
		{name: "specifiers が違う", old: goSpecifier, replacement: `specifiers = ["1.26"]`, want: []string{"specifiers が"}},
		{
			name: "specifiers が 2 つ", old: goSpecifier, replacement: `specifiers = ["1.27", "1.26"]`,
			want: []string{"specifiers が"},
		},
		{name: "version が無い", old: goVersion, want: []string{"version が mise.toml の 1.27 と合わない"}},
		{
			name: "version が数", old: goVersion, replacement: "version = 1.27",
			want: []string{"version が mise.toml の 1.27 と合わない"},
		},
		{name: "url が無い", old: goX64URL, want: []string{"platforms.linux-x64 に url が無い"}},
		{name: "url が文字列でない", old: goX64URL, replacement: "url = 1", want: []string{`"url" ` + badShape}},
		{name: "checksum が無い", old: goX64Sum, want: []string{"platforms.linux-x64 に checksum が無い"}},
		{
			name: "platform の知らないキー", old: goX64, replacement: goX64 + "\nmirror = \"https://example.com/\"",
			want: []string{`platforms.linux-x64 の "mirror" ` + badShape},
		},
		{
			name: "platform の知らないキーが空", old: goX64, replacement: goX64 + "\nmirror = \"\"",
			want: []string{`platforms.linux-x64 の "mirror" ` + badShape},
		},
		{
			name: "checksum_source が違う", old: goX64, replacement: goX64 + "\nchecksum_source = \"x\"",
			want: []string{`"checksum_source" ` + badShape},
		},
		{
			name: "checksum_source と provenance は決めた値なら付いてよい", old: goX64,
			replacement: goX64 + "\nchecksum_source = \"mise-versions\"\nprovenance = \"github-attestations\"",
		},
		{
			name: "provenance が違う", old: goX64, replacement: goX64 + "\nprovenance = \"x\"",
			want: []string{`"provenance" ` + badShape},
		},
		{
			name: "GitHub から取らないツールの url_api", old: goX64, replacement: goX64 + "\nurl_api = \"" + assetsAPI + "1\"",
			want: []string{`"url_api" ` + badShape},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lock, series := readValid(t)
			if tt.old != "" {
				lock = replaceOnce(t, lock, tt.old, tt.replacement)
			}
			checkProblems(t, misepin.CheckLock(lock, series), tt.want)
		})
	}
}

// 行ごとに読むと正しい節が見えるが、TOML では文字列の中身やコメントで、mise は別の値を使うもの
func TestCheckLockHiddenBlock(t *testing.T) {
	t.Parallel()
	good := "\n" + goX64 + "\n" + goX64Sum + "\n" + goX64URL + "\n"
	evilSum := `checksum = "sha256:` + strings.Repeat("0", 64) + `"`
	evil := goX64 + "\n" + evilSum + "\n" + evilURL + "\n"
	evilKeys := "[[tools.go]]\n" + goVersion + "\n" + goBackend + "\n" + goSpecifier + "\n"
	const lastGood = "\n[[tools.golangci-lint]]"
	tests := []struct {
		name, old, replacement string
		want                   []string
	}{
		{
			name: "前の節の文字列に platform を隠す", old: good,
			replacement: "note = \"\"\"" + good + "\"\"\"\n" + evil,
			want:        []string{`"note" ` + badShape, `"url" ` + badShape},
		},
		{
			name: "単一引用符の文字列に隠す", old: good,
			replacement: "note = '''" + good + "'''\n" + evil,
			want:        []string{`"note" ` + badShape, `"url" ` + badShape},
		},
		{
			name: "決まったキーの文字列に隠す", old: goBackend + "\n" + goSpecifier + "\n" + goodBefore() + good,
			replacement: "backend = \"\"\"" + goBackend + good + "\"\"\"\n" + goSpecifier + "\n" + goodBefore() + "\n" + evil,
			want:        []string{"backend が core:go でない: ", `"url" ` + badShape},
		},
		{
			name: "最上位の文字列に [[tools.go]] を隠す", old: "lockfile_version = 5",
			replacement: "note = '''\n" + evilKeys + good + "'''\nlockfile_version = 5",
			want:        []string{`mise.lock に知らないキーがある: "note"`},
		},
		{
			name: "platform の文字列に url を隠す", old: goX64URL,
			replacement: "provenance = '''\n" + goX64URL + "\n'''\n" + evilURL,
			want:        []string{`"provenance" ` + badShape, `"url" ` + badShape},
		},
		{
			name: "キーをエスケープで書く", old: goX64URL, replacement: `"\u0075rl" = "https://example.com/x"`,
			want: []string{`"url" ` + badShape},
		},
		{
			name: "値をエスケープで書く", old: goX64URL, replacement: `url = "` + goURL + `x\u002f..\u002fy"`,
			want: []string{`"url" ` + badShape},
		},
		{
			name: "節の名前を引用符で囲んでもう 1 つ", old: lastGood, replacement: "\n[[\"tools\".'go']]\nversion = \"1\"\n" + lastGood,
			want: []string{"[[tools.go]] " + noEntry},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lock, series := readValid(t)
			checkProblems(t, misepin.CheckLock(replaceOnce(t, lock, tt.old, tt.replacement), series), tt.want)
		})
	}
}

// mise.lock で go の linux-x64 の前にある、linux-arm64 の節
func goodBefore() string {
	return "\n[tools.go.\"platforms.linux-arm64\"]\n" +
		"checksum = \"sha256:6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb\"\n" +
		"url = \"" + goURL + "linux-arm64.tar.gz\"\n"
}

func TestCheckLockEmpty(t *testing.T) {
	t.Parallel()
	_, series := readValid(t)
	tests := []struct {
		name, content string
	}{
		{name: "空"},
		{name: "コメントだけ", content: "# x\n"},
		{name: "tools がテーブルでない", content: "tools = 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkProblems(t, misepin.CheckLock(tt.content, series), []string{
				"lockfile_version が 5 でない: ", "mise.lock に [[tools.<名前>]] が無い",
			})
		})
	}
}

// どのツールも、platform が 1 つでも欠けたり、別の配布元・別のバージョンを指したりすれば失敗する
func TestCheckLockEveryTool(t *testing.T) {
	t.Parallel()
	lock, series := readValid(t)
	if len(series) != 11 {
		t.Fatalf("ツールが %d 個", len(series))
	}
	for name := range series {
		for _, p := range []string{"linux-arm64", "linux-x64", "macos-arm64", "macos-x64"} {
			head := "[tools." + name + ".\"platforms." + p + "\"]\n"
			_, rest, ok := strings.Cut(lock, head)
			block, _, _ := strings.Cut(rest, "\n[")
			if !ok || !strings.Contains(block, "\nurl = \"https://") {
				t.Fatalf("%s の %s の節が無い", name, p)
			}
			where := "mise.lock の " + name + " の platforms." + p
			host := strings.Replace(block, "\nurl = \"https://", "\nurl = \"https://example.com/", 1)
			tests := []struct {
				name, replacement, want string
			}{
				{name: "欠けている", want: where + " が無い"},
				{name: "空", replacement: head, want: where + " に checksum が無い"},
				{name: "別のホスト", replacement: head + host, want: where + ` の "url" ` + badShape},
				{
					name: "http", replacement: head + strings.Replace(block, "\nurl = \"https", "\nurl = \"http", 1),
					want: where + ` の "url" ` + badShape,
				},
			}
			for _, tt := range tests {
				t.Run(name+" "+p+" "+tt.name, func(t *testing.T) {
					t.Parallel()
					got := misepin.CheckLock(replaceOnce(t, lock, head+block, tt.replacement), series)
					if len(got) == 0 || !strings.Contains(got[0], tt.want) {
						t.Errorf("CheckLock() = %q, want %q を含む", got, tt.want)
					}
				})
			}
		}
	}
}

// url の中のバージョンもそろえて書き換え、version の確認だけで失敗するようにする
func TestCheckLockVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		tool, series, version string
		ok                    bool
	}{
		{tool: "go", series: "1.27", version: "1.27.0", ok: true},
		{tool: "go", series: "1.27", version: "1.27.10", ok: true},
		{tool: "go", series: "1.27", version: "1.27", ok: true},
		{tool: "go", series: "1.27.3", version: "1.27.3", ok: true},
		{tool: "go", series: "1.27.3", version: "1.27.4"},
		{tool: "go", series: "1.27.3", version: "1.27.30"},
		{tool: "go", series: "1.27.3", version: "1.27"},
		{tool: "go", series: "1.27", version: "1.26.9"},
		{tool: "go", series: "1.27", version: "1.28.0"},
		{tool: "go", series: "1.27", version: "1.270.1"},
		{tool: "go", series: "1.27", version: "11.27.1"},
		{tool: "node", series: "26", version: "26.0.0", ok: true},
		{tool: "node", series: "26", version: "25.9.9"},
		{tool: "node", series: "26", version: "27.0.0"},
		{tool: "node", series: "26", version: "260.1.0"},
		{tool: "tinygo", series: "0.42.0", version: "0.42.0", ok: true},
		{tool: "tinygo", series: "0.42.0", version: "0.41.9"},
		{tool: "tinygo", series: "0.42.0", version: "0.42.1"},
		{tool: "tinygo", series: "0.42.0", version: "0.42.0.1"},
		{tool: "golangci-lint", series: "2.16.0", version: "2.16.0.1"},
		{tool: "lefthook", series: "2.3.3", version: "2.3.3.1"},
		{tool: "actionlint", series: "1.7.12", version: "1.7.12.1"},
		{tool: "shellcheck", series: "0.12.0", version: "0.12.0.1"},
		{tool: "shfmt", series: "3.15.0", version: "3.15.0.1"},
		{tool: "zizmor", series: "1.33.1", version: "1.33.1.1"},
		{tool: "scorecard", series: "5.7.0", version: "5.7.0.1"},
		{tool: "lychee", series: "0.24.2", version: "0.24.2.1"},
		{tool: "go", series: "1.27", version: ""},
		{tool: "go", series: "1.27", version: "1.27.x"},
		{tool: "go", series: "1.27", version: "1.27."},
		{tool: "go", series: "1.27", version: "1.27..3"},
		{tool: "go", series: "1.27", version: "1.27.3-rc1"},
		{tool: "go", series: "1.27", version: "v1.27.3"},
		{tool: "go", series: "1.27", version: "1.27.3 "},
		{tool: "go", series: "1.27", version: `1.27.3\n::warning::x`},
	}
	for _, tt := range tests {
		t.Run(tt.tool+" "+tt.series+" "+tt.version, func(t *testing.T) {
			t.Parallel()
			valid, series := readValid(t)
			_, rest, _ := strings.Cut(valid, "[[tools."+tt.tool+"]]\nversion = \"")
			current, _, _ := strings.Cut(rest, `"`)
			head, entry, _ := strings.Cut(valid, "[[tools."+tt.tool+"]]")
			entry, tail, _ := strings.Cut(entry, "\n[[")
			entry = replaceOnce(t, entry, `specifiers = ["`+series[tt.tool]+`"]`, "specifiers = [\"{s}\"]")
			entry = strings.ReplaceAll(entry, current, tt.version)
			entry = strings.Replace(entry, "{s}", tt.series, 1)
			series[tt.tool] = tt.series
			lock := head + "[[tools." + tt.tool + "]]" + entry
			if tail != "" {
				lock += "\n[[" + tail
			}
			var want []string
			if !tt.ok {
				want = []string{"mise.lock の " + tt.tool + " の version が mise.toml の " + tt.series + " と合わない"}
			}
			checkProblems(t, misepin.CheckLock(lock, series), want)
		})
	}
}

func TestCheckLockValues(t *testing.T) {
	t.Parallel()
	hex64 := strings.Repeat("0123456789abcdef", 4)
	tests := []struct {
		name, key, value string
		ok               bool
	}{
		{name: "64 桁", key: "checksum", value: "sha256:" + hex64, ok: true},
		{name: "63 桁", key: "checksum", value: "sha256:" + hex64[1:]},
		{name: "65 桁", key: "checksum", value: "sha256:" + hex64 + "0"},
		{name: "0 桁", key: "checksum", value: "sha256:"},
		{name: "空", key: "checksum"},
		{name: "大文字", key: "checksum", value: "sha256:" + strings.ToUpper(hex64)},
		{name: "g を含む", key: "checksum", value: "sha256:" + hex64[1:] + "g"},
		{name: "sha256: が無い", key: "checksum", value: hex64},
		{name: "別のアルゴリズム", key: "checksum", value: "sha512:" + hex64},
		{name: "前に余計な文字", key: "checksum", value: "xsha256:" + hex64},
		{name: "後ろに改行", key: "checksum", value: "sha256:" + hex64 + `\n`},

		{name: "使える文字すべて", key: "url", value: tinygoURL + "azAZ09._-", ok: true},
		{name: "1 文字", key: "url", value: tinygoURL + "a", ok: true},
		{name: "先頭が _", key: "url", value: tinygoURL + "_a", ok: true},
		{name: "空", key: "url"},
		{name: "ファイル名の残りが空", key: "url", value: tinygoURL},
		{name: "ファイル名だけ", key: "url", value: "linux-amd64.tar.gz"},
		{name: "残りの先頭が .", key: "url", value: tinygoURL + ".tar.gz"},
		{name: "残りの先頭が -", key: "url", value: tinygoURL + "-linux.tar.gz"},
		{name: "/", key: "url", value: tinygoURL + "linux/amd64.tar.gz"},
		{name: "..", key: "url", value: tinygoURL + "linux..tar.gz"},
		{name: "/../", key: "url", value: tinygoURL + "x/../../evil.tar.gz"},
		{name: "%2e", key: "url", value: tinygoURL + "linux%2etar.gz"},
		{name: "?", key: "url", value: tinygoURL + "tar.gz?x"},
		{name: "#", key: "url", value: tinygoURL + "tar.gz#x"},
		{name: "@", key: "url", value: tinygoURL + "tar.gz@x"},
		{name: "空白", key: "url", value: tinygoURL + "linux amd64.tar.gz"},
		{name: "末尾の改行", key: "url", value: tinygoURL + `linux-amd64.tar.gz\n`},
		{name: "CR の後ろに続く", key: "url", value: tinygoURL + `linux-amd64.tar.gz\r::warning::x`},
		{name: "前に余計な文字", key: "url", value: "x" + tinygoURL + "linux-amd64.tar.gz"},
		{name: "利用者名で別のホスト", key: "url", value: strings.Replace(tinygoURL, "github.com", "github.com@example.com", 1) + "x"},
		{name: "ホストの後ろが続く", key: "url", value: strings.Replace(tinygoURL, "github.com", "github.com.example.com", 1) + "x"},
		{name: "GitHub の別の持ち主", key: "url", value: strings.Replace(tinygoURL, "tinygo-org", "evil", 1) + "x"},
		{name: "タグだけバージョンが違う", key: "url", value: strings.Replace(tinygoURL, "v0.42.0", "v0.42.1", 1) + "x"},
		{name: "ファイル名だけバージョンが違う", key: "url", value: strings.Replace(tinygoURL, "tinygo0.42.0", "tinygo0.42.1", 1) + "x"},

		{name: "番号", key: "url_api", value: assetsAPI + "0123456789", ok: true},
		{name: "番号が空", key: "url_api", value: assetsAPI},
		{name: "番号だけ", key: "url_api", value: "1"},
		{name: "番号の後ろに続く", key: "url_api", value: assetsAPI + "1/x"},
		{name: "番号の前に続く", key: "url_api", value: assetsAPI + "x1"},
		{name: "別のリポジトリ", key: "url_api", value: strings.Replace(assetsAPI, "tinygo-org", "evil", 1) + "1"},
		{name: "別のホスト", key: "url_api", value: strings.Replace(assetsAPI, "api.github.com", "example.com", 1) + "1"},
	}
	for _, tt := range tests {
		t.Run(tt.key+" "+tt.name, func(t *testing.T) {
			t.Parallel()
			lock, series := readValid(t)
			head, entry, _ := strings.Cut(lock, "[tools.tinygo.\"platforms.linux-x64\"]\n")
			lines := strings.Split(entry, "\n")
			i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, tt.key+" = ") })
			lines[i] = tt.key + ` = "` + tt.value + `"`
			lock = head + "[tools.tinygo.\"platforms.linux-x64\"]\n" + strings.Join(lines, "\n")
			var want []string
			if !tt.ok {
				want = []string{"mise.lock の tinygo の platforms.linux-x64 の \"" + tt.key + "\" " + badShape}
			}
			checkProblems(t, misepin.CheckLock(lock, series), want)
		})
	}
}

func TestCheckLockUnknownTool(t *testing.T) {
	t.Parallel()
	lock, series := readValid(t)
	series["jq"] = "1.8.2"
	lock += "\n[[tools.jq]]\nversion = \"1.8.2\"\nbackend = \"aqua:jqlang/jq\"\nspecifiers = [\"1.8.2\"]\n"
	checkProblems(t, misepin.CheckLock(lock, series), []string{"配布元を決めていないツール: jq"})
}
