package main

import (
	"regexp"
	"slices"
	"strings"
)

// TOML のライブラリで読むと、照合を緩める書き方（backend 付き・表の形・版の範囲など）も同じ値として読めてしまうので、
// 行の形で縛る。値は数字の版だけなので、# から後ろをコメントとして落としても値は削らない
var (
	toolLine     = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)[ \t]*=[ \t]*"[0-9.]+"$`)
	toolName     = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)[ \t]*=`)
	trailComment = regexp.MustCompile(`[ \t]*#.*$`)
)

const (
	sectionTools    = "[tools]"
	sectionSettings = "[settings]"
	// mise.lock の lockfile_version 5 を読めて、locked が checksum を求める最初の版
	topMinVersion = `min_version="2026.11.15"`
)

// [settings] は照合を緩めたり、node 以外の版のファイルを読ませたりしないよう値まで決める
func wantSettings() []string {
	return []string{`idiomatic_version_file_enable_tools=["node"]`, "locked=true", "lockfile=true"}
}

type miseLine struct {
	section string
	// 行末の CR とコメント、先頭の空白を除いたもの
	text string
}

func miseLines(content string) []miseLine {
	var lines []miseLine
	section := ""
	for l := range strings.SplitSeq(content, "\n") {
		l = strings.TrimSuffix(l, "\r")
		l = trailComment.ReplaceAllString(l, "")
		l = strings.TrimLeft(l, " \t")
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "[") {
			section = l
		}
		lines = append(lines, miseLine{section: section, text: l})
	}

	return lines
}

func checkMiseTOML(content string) []string {
	var problems []string
	seen := map[string]int{}
	other := false
	for _, l := range miseLines(content) {
		squeezed := strings.NewReplacer(" ", "", "\t", "").Replace(l.text)
		if l.section == sectionSettings && !strings.HasPrefix(l.text, "[") {
			if slices.Contains(wantSettings(), squeezed) {
				seen[squeezed]++
			} else {
				problems = append(problems, "mise.toml の [settings] は決めた 3 つだけ: "+l.text)
				other = true
			}

			continue
		}
		if p := miseLineProblem(l, squeezed); p != "" {
			problems = append(problems, p)
		}
	}
	if !other {
		for _, s := range wantSettings() {
			if seen[s] != 1 {
				problems = append(problems, "mise.toml の [settings] に "+s+" が 1 つでない")
			}
		}
	}

	return problems
}

func miseLineProblem(l miseLine, squeezed string) string {
	switch {
	case strings.HasPrefix(l.text, "["):
		if l.text != sectionTools && l.text != sectionSettings {
			return "mise.toml に [tools]・[settings] 以外の節がある: " + l.text
		}
	case l.section == "":
		if squeezed != topMinVersion {
			return `mise.toml の節の前は min_version = "2026.11.15" だけ: ` + l.text
		}
	case l.section == sectionTools:
		if m := toolLine.FindStringSubmatch(l.text); m == nil || m[1] == "node" {
			return `mise.toml の [tools] は 名前 = "数字の版" で書く（node は .node-version）: ` + l.text
		}
	default:
		// 知らない節の中の行は、節の見出しで落としている
	}

	return ""
}

// 形が崩れた行も道具として拾い、tool-pin.sh に通して落とす
func miseTools(content string) []string {
	var tools []string
	for _, l := range miseLines(content) {
		if l.section != sectionTools {
			continue
		}
		if m := toolName.FindStringSubmatch(l.text); m != nil {
			tools = append(tools, m[1])
		}
	}

	return tools
}
