package misepin

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

const (
	lockFile        = "mise.lock"
	lockfileVersion = int64(5)

	keyLockfileVersion = "lockfile_version"
	keyVersion         = "version"
	keyBackend         = "backend"
	keySpecifiers      = "specifiers"
	keyChecksum        = "checksum"
	keyURL             = "url"
	keyURLAPI          = "url_api"

	backendAqua = "aqua:"
	// source の urlPrefix の中の、mise.lock のバージョンに置き換えるところ
	versionMark = "{v}"
)

var (
	sha256Sum = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	assetID   = regexp.MustCompile(`^[0-9]+$`)
	// 配布元のパスの後ろに続くファイル名。別の場所を指せる /・%・?・# などを含めない
	fileName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
)

type source struct {
	backend, urlPrefix string
	// mise.toml に系列（1.27 など）で書き、mise.lock がその中のパッチを決めるツール
	series bool
}

// mise で入れるツールの配布元。mise.toml に足すツールはここにも足す
func sources() map[string]source {
	const github = "https://github.com/"

	return map[string]source{
		"go":   {backend: "core:go", urlPrefix: "https://dl.google.com/go/go{v}.", series: true},
		"node": {backend: "core:node", urlPrefix: "https://nodejs.org/dist/v{v}/node-v{v}-", series: true},
		"tinygo": {
			backend: "aqua:tinygo-org/tinygo", urlPrefix: github + "tinygo-org/tinygo/releases/download/v{v}/tinygo{v}.",
		},
		"golangci-lint": {
			backend:   "aqua:golangci/golangci-lint",
			urlPrefix: github + "golangci/golangci-lint/releases/download/v{v}/golangci-lint-{v}-",
		},
		"lefthook": {
			backend:   "aqua:evilmartians/lefthook",
			urlPrefix: github + "evilmartians/lefthook/releases/download/v{v}/lefthook_{v}_",
		},
		"actionlint": {
			backend: "aqua:rhysd/actionlint", urlPrefix: github + "rhysd/actionlint/releases/download/v{v}/actionlint_{v}_",
		},
		"shellcheck": {
			backend:   "aqua:koalaman/shellcheck",
			urlPrefix: github + "koalaman/shellcheck/releases/download/v{v}/shellcheck-v{v}.",
		},
		"shfmt": {backend: "aqua:mvdan/sh", urlPrefix: github + "mvdan/sh/releases/download/v{v}/shfmt_v{v}_"},
		"zizmor": {
			backend: "aqua:zizmorcore/zizmor", urlPrefix: github + "zizmorcore/zizmor/releases/download/v{v}/zizmor-",
		},
		"scorecard": {
			backend: "aqua:ossf/scorecard", urlPrefix: github + "ossf/scorecard/releases/download/v{v}/scorecard_{v}_",
		},
		"lychee": {
			backend: "aqua:lycheeverse/lychee", urlPrefix: github + "lycheeverse/lychee/releases/download/lychee-v{v}/lychee-",
		},
	}
}

// 開発と CI で使う platform。mise.lock の節の名前は "platforms.linux-x64" の形
func platformKeys() []string {
	return []string{"platforms.linux-arm64", "platforms.linux-x64", "platforms.macos-arm64", "platforms.macos-x64"}
}

// mise.lock の中身を、mise.toml のツールごとのバージョン（系列）と突き合わせて、問題を返す
func CheckLock(content string, series map[string]string) []string {
	root, err := decode(lockFile, content)
	if err != nil {
		return []string{err.Error()}
	}
	problems := unknownKeys(lockFile, root, keyLockfileVersion, keyTools)
	if v := root[keyLockfileVersion]; v != lockfileVersion {
		problems = append(problems, fmt.Sprintf("mise.lock の lockfile_version が %d でない: %s", lockfileVersion, show(v)))
	}
	tools, ok := root[keyTools].(map[string]any)
	if !ok {
		return append(problems, "mise.lock に [[tools.<名前>]] が無い（mise lock で作り直す）")
	}
	for _, name := range slices.Sorted(maps.Keys(tools)) {
		if _, ok := series[name]; !ok {
			problems = append(problems, fmt.Sprintf("mise.toml に無いツールが mise.lock にある: %q", name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(series)) {
		problems = append(problems, checkTool(name, series[name], tools[name])...)
	}

	return problems
}

func checkTool(name, series string, value any) []string {
	src, ok := sources()[name]
	if !ok {
		return []string{"配布元を決めていないツール: " + name + "（tools/internal/misepin の sources に足す）"}
	}
	where := "mise.lock の " + name
	// 2 つあると、どちらを使うか決まらない
	entries, ok := value.([]map[string]any)
	if !ok || len(entries) != 1 {
		return []string{fmt.Sprintf("%s の [[tools.%s]] が 1 つでない（mise lock で作り直す）", where, name)}
	}
	entry := entries[0]
	problems := unknownKeys(where, entry, append(platformKeys(), keyVersion, keyBackend, keySpecifiers)...)
	if entry[keyBackend] != src.backend {
		problems = append(problems, fmt.Sprintf("%s の backend が %s でない: %s", where, src.backend, show(entry[keyBackend])))
	}
	if !reflect.DeepEqual(entry[keySpecifiers], []any{series}) {
		problems = append(problems, fmt.Sprintf("%s の specifiers が mise.toml の %s だけでない（mise lock で作り直す）: %s",
			where, series, show(entry[keySpecifiers])))
	}
	version, ok := entry[keyVersion].(string)
	if !ok || !numericVersion.MatchString(version) || !src.accepts(version, series) {
		return append(problems, fmt.Sprintf("%s の version が mise.toml の %s と合わない（mise lock で作り直す）: %s",
			where, series, show(entry[keyVersion])))
	}
	for _, p := range platformKeys() {
		problems = append(problems, src.checkPlatform(where+" の "+p, version, entry[p])...)
	}

	return problems
}

func (s source) accepts(version, series string) bool {
	return version == series || s.series && strings.HasPrefix(version, series+".")
}

func (s source) checkPlatform(where, version string, value any) []string {
	platform, ok := value.(map[string]any)
	if !ok {
		return []string{where + " が無い（mise lock で作り直す）"}
	}
	var problems []string
	for _, k := range slices.Sorted(maps.Keys(platform)) {
		if v, ok := platform[k].(string); !ok || !s.validValue(k, v, version) {
			problems = append(problems, fmt.Sprintf("%s の %q が決まった形でない: %s", where, k, show(platform[k])))
		}
	}
	for _, k := range []string{keyChecksum, keyURL} {
		if _, ok := platform[k]; !ok {
			problems = append(problems, where+" に "+k+" が無い（mise lock で作り直す）")
		}
	}

	return problems
}

// 値が 1 つに決まっているキー
func fixedValues() map[string]string {
	return map[string]string{"checksum_source": "mise-versions", "provenance": "github-attestations"}
}

// 知らないキーは、mise がどう使うか分からないので通さない
func (s source) validValue(key, value, version string) bool {
	switch key {
	case keyChecksum:
		return sha256Sum.MatchString(value)
	case keyURL:
		name, ok := strings.CutPrefix(value, strings.ReplaceAll(s.urlPrefix, versionMark, version))

		return ok && fileName.MatchString(name) && !strings.Contains(name, "..")
	case keyURLAPI:
		// url の代わりに使われうるので、同じリポジトリのものに限る
		repo, ok := strings.CutPrefix(s.backend, backendAqua)
		id, found := strings.CutPrefix(value, "https://api.github.com/repos/"+repo+"/releases/assets/")

		return ok && found && assetID.MatchString(id)
	default:
		want, ok := fixedValues()[key]

		return ok && value == want
	}
}
