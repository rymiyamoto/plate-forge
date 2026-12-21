package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// tool-pin.sh で mise.toml の版を読むときの最初の引数
const pinSeries = "series"

const lefthookConfig = "lefthook.yml"

var (
	golangciMinorLine = regexp.MustCompile(`^override GOLANGCI_LINT_MINOR := ([0-9.]*)$`)
	goLine            = regexp.MustCompile(`^go ([0-9][0-9.]*)$`)
	// 引用符なしの数字の版だけを読む（ほかの書き方を読み違えて通さない）
	lefthookMinLine = regexp.MustCompile(`^min_version[ \t]*:`)
	lefthookMinHead = regexp.MustCompile(`^min_version[ \t]*:[ \t]*`)
	trailCommentWS  = regexp.MustCompile(`[ \t]+#.*$`)
	numericVersion  = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
)

// mise.toml の版を書き写したほかのファイルとの整合
func checkConsistency(r *repo) []string {
	var problems []string
	problems = append(problems, checkGolangciMinor(r)...)
	problems = append(problems, checkGoLines(r)...)

	return append(problems, checkLefthookMinVersion(r)...)
}

func matchLines(re *regexp.Regexp, content string) []string {
	var values []string
	for l := range strings.SplitSeq(content, "\n") {
		if m := re.FindStringSubmatch(l); m != nil {
			values = append(values, m[1])
		}
	}

	return values
}

func checkGolangciMinor(r *repo) []string {
	series, err := r.pin(pinSeries, "golangci-lint")
	if err != nil {
		return []string{err.Error()}
	}
	series = strings.TrimSuffix(series, "\n")
	makefile, err := r.read("Makefile")
	if err != nil {
		return []string{err.Error()}
	}
	minors := matchLines(golangciMinorLine, makefile)
	if len(minors) != 1 || !strings.HasPrefix(series, minors[0]+".") {
		return []string{fmt.Sprintf("mise.toml の golangci-lint %s が Makefile の GOLANGCI_LINT_MINOR %s の系列でない",
			series, strings.Join(minors, " "))}
	}

	return nil
}

// go.mod は 1.26 とも 1.26.0 とも書けるので、上 2 つの数で比べる
func checkGoLines(r *repo) []string {
	series, err := r.pin(pinSeries, "go")
	if err != nil {
		return []string{err.Error()}
	}
	series = strings.TrimSuffix(series, "\n")
	var problems []string
	for _, mod := range goModules() {
		content, err := r.read(mod)
		if err != nil {
			problems = append(problems, err.Error())

			continue
		}
		versions := matchLines(goLine, content)
		if len(versions) != 1 || !notNewer(versions[0], series) {
			problems = append(problems, fmt.Sprintf("mise.toml の go %s が %s の go（%s）より古いか、go 行が読めない",
				series, mod, strings.Join(versions, " ")))
		}
	}

	return problems
}

// a の上 2 つの数が b のもの以下か。読めない数があれば false にして落とす
func notNewer(a, b string) bool {
	x, okA := majorMinor(a)
	y, okB := majorMinor(b)
	if !okA || !okB {
		return false
	}

	return x[0] < y[0] || x[0] == y[0] && x[1] <= y[1]
}

func majorMinor(v string) ([2]int, bool) {
	var mm [2]int
	parts := strings.Split(v, ".")
	for i := range min(len(parts), len(mm)) {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return mm, false
		}
		mm[i] = n
	}

	return mm, true
}

// lefthook.yml の min_version は PATH の古い lefthook を止めるためのもので、
// 版の出どころを mise.toml に揃える
func checkLefthookMinVersion(r *repo) []string {
	series, err := r.pin(pinSeries, "lefthook")
	if err != nil {
		return []string{err.Error()}
	}
	series = strings.TrimSuffix(series, "\n")
	if !r.exists(lefthookConfig) {
		return []string{"lefthook.yml が無い"}
	}
	content, err := r.read(lefthookConfig)
	if err != nil {
		return []string{err.Error()}
	}
	minVersion, ok := lefthookMinVersion(content)
	switch {
	case !ok:
		return []string{"lefthook.yml の min_version を 1 つの数字の版として読めない" +
			"（最上位に引用符なしの min_version: <版> を 1 行で書く）: " + minVersion}
	case minVersion != series:
		return []string{fmt.Sprintf("lefthook.yml の min_version %s が mise.toml の lefthook %s と違う", minVersion, series)}
	}

	return nil
}

// min_version の行が 1 つだけで、値が数字の版のときだけ ok にする。
// 読めないときは見えた値を並べて返す
func lefthookMinVersion(content string) (string, bool) {
	var values []string
	for l := range strings.SplitSeq(content, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if !lefthookMinLine.MatchString(l) {
			continue
		}
		v := lefthookMinHead.ReplaceAllString(l, "")
		v = trailCommentWS.ReplaceAllString(v, "")
		values = append(values, strings.TrimRight(v, " \t"))
	}
	if len(values) != 1 || !numericVersion.MatchString(values[0]) {
		return strings.Join(values, "\n"), false
	}

	return values[0], true
}
