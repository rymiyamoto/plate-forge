package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// CI の TinyGo・golangci-lint・Go・Node は mise の版から読むので、CI のファイル・
// Makefile・tools/ の Go のコードに版・sha256・URL を直書きしたものや、別の入れ方（go install・action・
// GOTOOLCHAIN）、setup-go・setup-node に版を直に渡すものを落とす。変数に分けて
// 書いたものや apt で入れるものまでは追えない（docs/tool-versions.md）。
// tool-pin.sh は版と URL の形を持つので見ない
var (
	ciFile = regexp.MustCompile(
		`(?s)^(\.github/((workflows|actions)/.*\.ya?ml|scripts/.*)|(GNUm|m|M)akefile|tools/.*\.go)$`)

	commentLine     = regexp.MustCompile(`^[ \t]*#`)
	inlineComment   = regexp.MustCompile(`[ \t]#.*$`)
	goCommentLine   = regexp.MustCompile(`^[ \t]*//`)
	goInlineComment = regexp.MustCompile(`[ \t]//.*$`)
	pinVariable     = regexp.MustCompile(`(tinygo|golangci_lint)_(version|sha256)`)
	pinnedTool      = regexp.MustCompile(`(tinygo|golangci)`)
	semver          = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)
	notHex          = regexp.MustCompile(`[^0-9a-f]+`)
	// このファイルも検査に掛かるので、[] で 1 文字を囲んで、式の行そのものには当てはまらないようにする
	releaseURL   = regexp.MustCompile(`tinygo-org[/]tinygo|golangci[/]golangci-lint`)
	otherInstall = regexp.MustCompile(`golangci-lint[@]|golangci-lint[-]action|gotoolchai[n]`)
	// local は go.mod による toolchain の取得を止める側の値なので、今使っている書き方に限って通す。
	// この検査はうっかり書いた直書きを止める網で、関数・変数・括弧を通して組み立てたものは
	// 追えない（意図して抜けるのは防げない）。行末の # や // のコメントは先に取り除いてある
	toolchainLocal = regexp.MustCompile(`gotoolchai[n]=local`)
	// Go は []string{"…"} の要素 1 つだけ（wasmtool の Env）。} の後ろは、カンマと空白で次のフィールドに
	// 続くか、カンマがあってもなくても空白だけで行末
	goLocalBefore = regexp.MustCompile(`\{"$`)
	goLocalAfter  = regexp.MustCompile(`^"\}(,[ \t]|,?[ \t]*\r?$)`)
	// シェルは引用符なしで、前は行頭か空白、後ろは空白と英字で始まるコマンドか、空白だけで行末
	shellLocalBefore = regexp.MustCompile(`(^|[ \t])$`)
	shellLocalAfter  = regexp.MustCompile(`^([ \t]+[a-z]|[ \t]*\r?$)`)
	goVersionKey     = regexp.MustCompile(`go-version["']?[ \t]*:`)
	// setup-go は mise.toml から読んだ steps の出力か go-version-file だけを通す
	goVersionFromStep = regexp.MustCompile(
		`^[ \t]+go-version[:][ \t]*\$\{\{[ \t]*steps\.[a-z0-9_-]+\.outputs\.[a-z0-9_]+[ \t]*\}\}[ \t]*$`)
	nodeVersionKey = regexp.MustCompile(`node-version["']?[ \t]*:`)
)

const sha256HexLen = 64

// 前後の続きの両方が当てはまるときだけ通す
type localForm struct{ before, after *regexp.Regexp }

// GNU make が最上位で探す名前
func makefiles() []string { return []string{"GNUmakefile", "makefile", "Makefile"} }

func ciFiles(files []string) []string {
	var out []string
	for _, f := range files {
		if ciFile.MatchString(f) && f != ".github/scripts/tool-pin.sh" && !strings.HasSuffix(f, "_test.go") {
			out = append(out, f)
		}
	}

	return out
}

// 1 行で 1 つだけ出すよう、当てはまる理由が複数あれば後ろで調べたものを返す
func hardcodeReason(file, line string) string {
	comment, inline, local := commentLine, inlineComment, localForm{shellLocalBefore, shellLocalAfter}
	if strings.HasSuffix(file, ".go") {
		comment, inline, local = goCommentLine, goInlineComment, localForm{goLocalBefore, goLocalAfter}
	}
	if comment.MatchString(line) {
		return ""
	}
	l := inline.ReplaceAllString(strings.ToLower(line), "")
	reason := pinReason(l)
	// Makefile には setup-go・setup-node が無いので、入れ方は CI のファイルと Go のコードだけ見る
	if !slices.Contains(makefiles(), file) {
		if r := installReason(l, local); r != "" {
			reason = r
		}
	}

	return reason
}

func pinReason(l string) string {
	reason := ""
	if pinVariable.MatchString(l) {
		reason = "版を変数に直書きしている"
	}
	near := pinnedTool.MatchString(l)
	if near && semver.MatchString(l) {
		reason = "TinyGo・golangci-lint の近くに版がある"
	}
	if near && hasSHA256(l) {
		reason = "TinyGo・golangci-lint の近くに sha256 がある"
	}
	if releaseURL.MatchString(l) {
		reason = "URL を直書きしている"
	}

	return reason
}

func installReason(l string, local localForm) string {
	reason := ""
	if otherInstall.MatchString(withoutToolchainLocal(l, local)) {
		reason = "tool-pin.sh を通さない入れ方"
	}
	if goVersionKey.MatchString(l) && !goVersionFromStep.MatchString(l) {
		reason = "go-version は mise.toml から読んだ steps の出力か go-version-file で渡す"
	}
	if nodeVersionKey.MatchString(l) {
		reason = "node-version でなく node-version-file: .node-version で渡す"
	}

	return reason
}

func withoutToolchainLocal(l string, local localForm) string {
	var parts []string
	last := 0
	for _, m := range toolchainLocal.FindAllStringIndex(l, -1) {
		if local.before.MatchString(l[:m[0]]) && local.after.MatchString(l[m[1]:]) {
			parts = append(parts, l[last:m[0]])
			last = m[1]
		}
	}

	return strings.Join(append(parts, l[last:]), "")
}

func hasSHA256(l string) bool {
	for _, h := range notHex.Split(l, -1) {
		if len(h) >= sha256HexLen {
			return true
		}
	}

	return false
}

func checkHardcoded(r *repo) []string {
	files := ciFiles(r.files)
	var problems []string
	if len(files) == 0 {
		problems = append(problems, ".github/workflows に workflow が無い")
	}
	for _, f := range files {
		content, err := r.read(f)
		if err != nil {
			problems = append(problems, err.Error())

			continue
		}
		for i, line := range strings.Split(content, "\n") {
			if reason := hardcodeReason(f, line); reason != "" {
				problems = append(problems, fmt.Sprintf("%s:%d: %s", f, i+1, reason))
			}
		}
	}

	return append(problems, checkToolchain(r)...)
}

// Go の版は mise.toml と go 行で決める。toolchain 行があると go コマンドが別の版を取ってきて使う
func checkToolchain(r *repo) []string {
	var problems []string
	for _, mod := range goModules() {
		content, err := r.read(mod)
		if err != nil {
			problems = append(problems, err.Error())

			continue
		}
		for i, line := range strings.Split(content, "\n") {
			if strings.HasPrefix(line, "toolchain") {
				problems = append(problems, fmt.Sprintf("%s:%d: toolchain を書かない（Go の版は mise.toml と go 行で決める）", mod, i+1))
			}
		}
	}

	return problems
}

func goModules() []string { return []string{"packages/core/go.mod", "tools/go.mod"} }
