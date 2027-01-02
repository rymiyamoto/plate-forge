package main

import (
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/repo/repotest"
)

const (
	listShell = ": git ls-files -s -z -- *.sh"
	listMD    = ": git ls-files -s -z -- *.md"
	// 通常のファイル・実行できるファイル・シンボリックリンク
	shellIndex = "100644 0a 0\ta.sh\x00100755 0b 0\tb c/d.sh\x00120000 0c 0\tlink.sh\x00"

	actionlintVersion = ": /p/actionlint --version"
	shellcheckVersion = ": /p/shellcheck --version"
	shfmtVersion      = ": /p/shfmt --version"
	zizmorVersion     = ": /p/zizmor --version"
	lycheeVersion     = ": /p/lychee --version"

	runActionlint = "> : /p/actionlint -shellcheck=/p/shellcheck -pyflakes="
	runShellcheck = "> : /p/shellcheck --norc -- a.sh b c/d.sh"
	runShfmt      = "> : /p/shfmt -i 0 -d -- a.sh b c/d.sh"
	runZizmor     = "> : /p/zizmor --offline --no-progress --strict-collection --collect=all --no-config .github"
	runLychee     = "> : /p/lychee --offline --include-fragments --no-progress --root-dir {root} --config /dev/null " +
		"--include ^file: -- README.md .claude/a b.md"
)

func scriptReplies(changed map[string]reply) map[string]reply {
	all := map[string]reply{
		actionlintVersion: {Out: "1.7.12\ninstalled by downloading from release page\n"},
		shellcheckVersion: {Out: "ShellCheck - shell script analysis tool\nversion: 0.12.0\nlicense: x\n"},
		shfmtVersion:      {Out: "v3.15.0\n"},
		zizmorVersion:     {Out: "zizmor 1.33.1\n"},
		lycheeVersion:     {Out: "lychee 0.24.2\n"},
		listShell:         {Out: shellIndex},
		listMD:            {Out: "100644 0a 0\tREADME.md\x00120000 0b 0\tlink.md\x00100644 0c 0\t.claude/a b.md\x00"},
	}
	maps.Copy(all, changed)

	return all
}

func TestScripts(t *testing.T) {
	t.Parallel()
	actionlintReady := []string{
		goVersion, actionlintVersion, shellcheckVersion,
	}
	shellcheckReady := []string{goVersion, shellcheckVersion}
	shfmtReady := []string{goVersion, shfmtVersion}
	zizmorCalls := []string{goVersion, zizmorVersion, runZizmor}
	lycheeReady := []string{goVersion, lycheeVersion, listMD}
	failed := reply{Err: commandtest.ErrExit}
	runCases(t, []runCase{
		{
			name: "actionlint", args: []string{subActionlint}, replies: scriptReplies(nil),
			wantCalls: append(actionlintReady, runActionlint),
			wantOut:   "[1/1] OK actionlint（run: は shellcheck）\nOK actionlint は通った\n",
		},
		{
			name: "actionlint が落ちる", args: []string{subActionlint},
			replies:   scriptReplies(map[string]reply{runActionlint: failed}),
			wantCalls: append(actionlintReady, runActionlint),
			wantOut:   "[1/1] NG actionlint（run: は shellcheck）\n",
			wantErr:   "      exit status 1\nNG 1 個の検査で落ちた\n", wantCode: 1,
		},
		{
			name: "actionlint を動かせない", args: []string{subActionlint},
			replies:   scriptReplies(map[string]reply{actionlintVersion: failed}),
			wantCalls: actionlintReady[:2],
			wantErr:   "NG /p/actionlint を動かせない: exit status 1\n", wantCode: 1,
		},
		{
			name: "actionlint から使う shellcheck のバージョンが違う", args: []string{subActionlint},
			replies:   scriptReplies(map[string]reply{shellcheckVersion: {Out: "version: 0.11.0\n"}}),
			wantCalls: actionlintReady,
			wantErr: "NG mise.toml のバージョンと違う（mise install で入れ、mise exec -- を付けて実行する）: 0.12.0 を使う: " +
				"/p/shellcheck は \"version: 0.11.0\"\n",
			wantCode: 1,
		},
		{
			name: "shellcheck はリンクを除く", args: []string{subShellcheck}, replies: scriptReplies(nil),
			wantCalls: append(shellcheckReady, listShell, runShellcheck),
			wantOut:   "[1/1] OK shellcheck（2 個）\nOK shellcheck は通った\n",
		},
		{
			name: "mise.toml にツールが無い", args: []string{subShellcheck}, replies: scriptReplies(nil),
			miseTOML:  strings.Replace(pinnedTOML, "shellcheck", "x", 1),
			wantCalls: shellcheckReady[:1],
			wantErr:   "NG shellcheck のバージョンが決まらない: mise.toml の [tools] からバージョンを読めない: shellcheck\n", wantCode: 1,
		},
		{
			name: "シェルが無い", args: []string{subShellcheck}, replies: scriptReplies(map[string]reply{listShell: {}}),
			wantCalls: append(shellcheckReady, listShell),
			wantErr:   "NG git が追っているファイルが無い: *.sh\n", wantCode: 1,
		},
		{
			name: "リンクだけ", args: []string{subShfmt},
			replies:   scriptReplies(map[string]reply{listShell: {Out: "120000 0c 0\tlink.sh\x00"}}),
			wantCalls: append(shfmtReady, listShell),
			wantErr:   "NG git が追っているファイルが無い: *.sh\n", wantCode: 1,
		},
		{
			name: "git が落ちる", args: []string{subShfmt}, replies: scriptReplies(map[string]reply{listShell: failed}),
			wantCalls: append(shfmtReady, listShell),
			wantErr:   "NG git ls-files を実行できない: exit status 1\n", wantCode: 1,
		},
		{
			name: "shfmt は差分を出して落ちる", args: []string{subShfmt}, replies: scriptReplies(map[string]reply{runShfmt: failed}),
			wantCalls: append(shfmtReady, listShell, runShfmt),
			wantOut:   "[1/1] NG shfmt（2 個）\n",
			wantErr:   "      exit status 1\nNG 1 個の検査で落ちた\n", wantCode: 1,
		},
		{
			name: "shfmt-write は書き直す", args: []string{subShfmtWrite}, replies: scriptReplies(nil),
			wantCalls: append(shfmtReady, listShell, "> : /p/shfmt -i 0 -w -- a.sh b c/d.sh"),
			wantOut:   "[1/1] OK shfmt（2 個）\nOK shfmt にかけた\n",
		},
		{
			name: "zizmor", args: []string{subZizmor}, replies: scriptReplies(nil),
			wantCalls: zizmorCalls,
			wantOut:   "[1/1] OK zizmor\nOK zizmor は通った\n",
		},
		{
			name: "lychee はリンクを除く", args: []string{subLychee}, replies: scriptReplies(nil),
			wantCalls: append(lycheeReady, runLychee),
			wantOut:   "[1/1] OK lychee（2 個）\nOK リンクは切れていない\n",
		},
		{
			name: "リンクが切れている", args: []string{subLychee}, replies: scriptReplies(map[string]reply{runLychee: failed}),
			wantCalls: append(lycheeReady, runLychee),
			wantOut:   "[1/1] NG lychee（2 個）\n",
			wantErr:   "      exit status 1\nNG 1 個の検査で落ちた\n", wantCode: 1,
		},
		{
			name: "Markdown が無い", args: []string{subLychee}, replies: scriptReplies(map[string]reply{listMD: {}}),
			wantCalls: lycheeReady,
			wantErr:   "NG git が追っているファイルが無い: *.md\n", wantCode: 1,
		},
		{
			name: "zizmor のバージョンを読むところで止められる", args: []string{subZizmor}, cancelAt: zizmorVersion,
			replies:   scriptReplies(map[string]reply{zizmorVersion: failed}),
			wantCalls: zizmorCalls[:2],
			wantErr:   "NG 止められた\n", wantCode: 1,
		},
	})
}

// バージョンは、空白で区切った語の頭の v を 1 つ落として、全体が同じかを見る
func TestPinnedVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, version string
		ok            bool
	}{
		{name: "バージョンだけ", version: "3.15.0\n", ok: true},
		{name: "前に v", version: "v3.15.0\n", ok: true},
		{name: "前と後ろに語", version: "shfmt 3.15.0 x\n", ok: true},
		{name: "1 つ前のパッチ", version: "3.14.9\n"},
		{name: "1 つ後のパッチ", version: "3.15.1\n"},
		{name: "後ろに数が続く", version: "3.15.01\n"},
		{name: "前に数が続く", version: "13.15.0\n"},
		{name: "後ろにプレリリース識別子", version: "3.15.0-rc1\n"},
		{name: "v が 2 つ", version: "vv3.15.0\n"},
		{name: "空", version: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := repotest.NewRoot(t)
			writeMiseTOML(t, root, pinnedTOML)
			d := testDeps(root, newFake(root, scriptReplies(map[string]reply{shfmtVersion: {Out: tt.version}})))
			c := &checker{root: root, lookPath: d.lookPath, command: d.command}
			bin, err := c.pinned(t.Context(), subShfmt)
			if tt.ok != (err == nil) || tt.ok != (bin == "/p/shfmt") {
				t.Errorf("pinned(%q) = %q, %v, want ok=%v", tt.version, bin, err, tt.ok)
			}
		})
	}
}

func TestPinnedMissingMiseTOML(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	d := testDeps(root, newFake(root, scriptReplies(nil)))
	c := &checker{root: root, lookPath: d.lookPath, command: d.command}
	_, err := c.pinned(t.Context(), subShfmt)
	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), "mise.toml を読めない: ") {
		t.Errorf("pinned() = %v, want mise.toml を読めないこと", err)
	}
}

func TestPinnedNotFound(t *testing.T) {
	t.Parallel()
	root := repotest.NewRoot(t)
	d := testDeps(root, newFake(root, nil))
	c := &checker{root: root, lookPath: d.lookPath, command: d.command}
	_, err := c.pinned(t.Context(), "missing")
	if got, want := errString(err), "mise で入れるツールを使えない: 見つからない: missing: not found"; got != want {
		t.Errorf("pinned() = %q, want %q", got, want)
	}
}
