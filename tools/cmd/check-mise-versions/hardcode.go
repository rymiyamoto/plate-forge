package main

import (
	"fmt"
	"regexp"
	"strings"
)

// CI のツール（pins.go の ciTools）のバージョンは mise から読むので、CI のファイル・Makefile・
// tools/ の Go のコードにバージョン・sha256・URL を直書きしたものと、別の入れ方（go install・action・
// GOTOOLCHAIN）で失敗させる。行ごとに見る検査なので、変数に分けて書いたものや apt で入れるものまでは
// 追えない。Go のコードの GOTOOLCHAIN は構文木（gotoolchain.go）、setup-go・setup-node は YAML
// （setupaction.go）で見る。misepin の lock.go は URL の形を持つので見ない
var (
	ciFile = regexp.MustCompile(
		`(?s)^(\.github/((workflows|actions)/.*\.ya?ml|scripts/.*)|(GNUm|m|M)akefile|tools/.*\.go)$`)

	commentLine     = regexp.MustCompile(`^[ \t]*#`)
	inlineComment   = regexp.MustCompile(`[ \t]#.*$`)
	goCommentLine   = regexp.MustCompile(`^[ \t]*//`)
	goInlineComment = regexp.MustCompile(`[ \t]//.*$`)
	pinVariable     = regexp.MustCompile(
		`(tinygo|golangci_lint|actionlint|shellcheck|shfmt|zizmor|lychee)_(version|sha256)`)
	pinnedTool = regexp.MustCompile(`(tinygo|golangci|actionlint|shellcheck|shfmt|zizmor|lychee)`)
	semver     = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)
	notHex     = regexp.MustCompile(`[^0-9a-f]+`)
	// このファイルも検査に掛かるので、[] で 1 文字を囲んで、式の行そのものには当てはまらないようにする
	releaseURL = regexp.MustCompile(
		`tinygo-org[/]tinygo|golangci[/]golangci-lint|` +
			`rhysd[/]actionlint|koalaman[/]shellcheck|mvdan[/]sh|zizmorcore[/]zizmor|lycheeverse[/]lychee`)
	otherInstall = regexp.MustCompile(`(golangci-lint|actionlint|shellcheck|shfmt|zizmor|lychee)([@]|[-]action)`)
	toolchainEnv = regexp.MustCompile(`gotoolchai[n]`)
	// local は go.mod による toolchain の取得を止める側の値なので、今使っている書き方に限って通す。
	// 行ごとに見る検査なので、変数・$( ) を通して組み立てたものは追えない（意図して抜けるのは防げない）。
	// 行末の # のコメントは先に取り除いてある
	toolchainLocal = regexp.MustCompile(`gotoolchai[n]=local`)
	// 引用符なしで、前は行頭か空白、後ろは空白と英字で始まるコマンドか、空白だけで行末
	shellLocalBefore = regexp.MustCompile(`(^|[ \t])$`)
	shellLocalAfter  = regexp.MustCompile(`^([ \t]+[a-z]|[ \t]*\r?$)`)
)

const (
	sha256HexLen       = 64
	reasonOtherInstall = "mise-install.sh を通さない入れ方"
	misepinSources     = "tools/internal/misepin/lock.go"
)

func ciFiles(files []string) []string {
	var out []string
	for _, f := range files {
		if ciFile.MatchString(f) && f != misepinSources && !strings.HasSuffix(f, "_test.go") {
			out = append(out, f)
		}
	}

	return out
}

// 1 行で 1 つだけ出すよう、当てはまる理由が複数あれば後ろで調べたものを返す
func hardcodeReason(file, line string) string {
	isGo := strings.HasSuffix(file, ".go")
	comment, inline := commentLine, inlineComment
	if isGo {
		comment, inline = goCommentLine, goInlineComment
	}
	if comment.MatchString(line) {
		return ""
	}
	l := inline.ReplaceAllString(strings.ToLower(line), "")
	reason := pinReason(l)
	if otherInstall.MatchString(l) || !isGo && toolchainEnv.MatchString(withoutToolchainLocal(l)) {
		reason = reasonOtherInstall
	}

	return reason
}

func pinReason(l string) string {
	reason := ""
	if pinVariable.MatchString(l) {
		reason = "バージョンを変数に直書きしている"
	}
	near := pinnedTool.MatchString(l)
	if near && semver.MatchString(l) {
		reason = "mise で入れるツールの近くにバージョンがある"
	}
	if near && hasSHA256(l) {
		reason = "mise で入れるツールの近くに sha256 がある"
	}
	if releaseURL.MatchString(l) {
		reason = "URL を直書きしている"
	}

	return reason
}

func withoutToolchainLocal(l string) string {
	var parts []string
	last := 0
	for _, m := range toolchainLocal.FindAllStringIndex(l, -1) {
		if shellLocalBefore.MatchString(l[:m[0]]) && shellLocalAfter.MatchString(l[m[1]:]) {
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
				problems = append(problems, problemAt(f, i+1, reason))
			}
		}
		if strings.HasSuffix(f, ".go") {
			problems = append(problems, goToolchainProblems(f, content)...)
		}
		if stepsFile.MatchString(f) {
			problems = append(problems, checkSetupActions(f, content)...)
		}
	}

	return append(problems, checkToolchain(r)...)
}

// Go のバージョンは mise.toml と go 行で決める。toolchain 行があると go コマンドが別のバージョンを取ってきて使う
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
				problems = append(problems, fmt.Sprintf("%s:%d: toolchain を書かない（Go のバージョンは mise.toml と go 行で決める）", mod, i+1))
			}
		}
	}

	return problems
}

func goModules() []string { return []string{"packages/core/go.mod", "tools/go.mod"} }
