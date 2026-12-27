package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// CI の道具（pins.go の ciTools）は mise の版から読むので、CI のファイル・
// Makefile・tools/ の Go のコードに版・sha256・URL を直書きしたものや、別の入れ方（go install・action・
// GOTOOLCHAIN）、setup-go・setup-node に版を直に渡すものを落とす。行ごとに見る網なので、変数に分けて
// 書いたものや apt で入れるものまでは追えない。Go のコードの GOTOOLCHAIN だけは
// 構文木で見る（gotoolchain.go）。misepin の lock.go は URL の形を持つので見ない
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
	// 行で見る網なので、変数・$( ) を通して組み立てたものは追えない（意図して抜けるのは防げない）。
	// 行末の # のコメントは先に取り除いてある
	toolchainLocal = regexp.MustCompile(`gotoolchai[n]=local`)
	// 引用符なしで、前は行頭か空白、後ろは空白と英字で始まるコマンドか、空白だけで行末
	shellLocalBefore = regexp.MustCompile(`(^|[ \t])$`)
	shellLocalAfter  = regexp.MustCompile(`^([ \t]+[a-z]|[ \t]*\r?$)`)
	goVersionKey     = regexp.MustCompile(`go-version["']?[ \t]*:`)
	// setup-go は、サポートする最古の Go で動かす job だけが使う
	setupGo          = regexp.MustCompile(`setup-g[o]\b`)
	goVersionFileKey = regexp.MustCompile(`go-version-file["']?[ \t]*:`)
	goVersionFile    = regexp.MustCompile(`^[ \t]+go-version-file[:][ \t]+tools/go\.mod[ \t]*\r?$`)
	setupNode        = regexp.MustCompile(`setup-nod[e]\b|node-version(-file)?["']?[ \t]*:`)
)

const (
	sha256HexLen       = 64
	reasonOtherInstall = "mise-install.sh を通さない入れ方"
	misepinSources     = "tools/internal/misepin/lock.go"
)

// GNU make が最上位で探す名前
func makefiles() []string { return []string{"GNUmakefile", "makefile", "Makefile"} }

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
	// Makefile では setup-go・setup-node を使わないので、そのキーは CI のファイルと Go のコードだけ見る
	if !slices.Contains(makefiles(), file) {
		if r := setupReason(l); r != "" {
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
		reason = "mise で入れる道具の近くに版がある"
	}
	if near && hasSHA256(l) {
		reason = "mise で入れる道具の近くに sha256 がある"
	}
	if releaseURL.MatchString(l) {
		reason = "URL を直書きしている"
	}

	return reason
}

func setupReason(l string) string {
	reason := ""
	if goVersionKey.MatchString(l) || goVersionFileKey.MatchString(l) && !goVersionFile.MatchString(l) {
		reason = "Go のバージョンは go-version-file で tools/go.mod を渡す"
	}
	if setupNode.MatchString(l) {
		reason = "Node.js は mise-install.sh で入れる"
	}

	return reason
}

// go-version-file を書き忘れると、runner に元からある Go で進む
func setupGoProblems(file, content string) []string {
	uses, versions := 0, 0
	for l := range strings.SplitSeq(content, "\n") {
		if commentLine.MatchString(l) {
			continue
		}
		l = inlineComment.ReplaceAllString(l, "")
		if setupGo.MatchString(l) {
			uses++
		}
		if goVersionFile.MatchString(l) {
			versions++
		}
	}
	if uses != versions {
		return []string{fmt.Sprintf("%s: Go を入れる action が %d 個で、tools/go.mod を渡す go-version-file が %d 個",
			file, uses, versions)}
	}

	return nil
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
				problems = append(problems, fmt.Sprintf("%s:%d: %s", f, i+1, reason))
			}
		}
		if strings.HasSuffix(f, ".go") {
			problems = append(problems, goToolchainProblems(f, content)...)
		} else {
			problems = append(problems, setupGoProblems(f, content)...)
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
