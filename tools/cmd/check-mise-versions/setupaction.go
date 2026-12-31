package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	setupGoVersionFile = "tools/go.mod"
	reasonSetupGo      = "setup-go の with には go-version-file: " + setupGoVersionFile + " を書き、go-version は書かない"
	reasonSetupNode    = "setup-node を使わず、Node.js は mise-install.sh で入れる"
)

var stepsFile = regexp.MustCompile(`(?s)^\.github/(workflows|actions)/.*\.ya?ml$`)

func checkSetupActions(file, content string) []string {
	top, err := yamlTopLevel(content)
	if err != nil {
		return []string{fmt.Sprintf("%s を YAML として読めない: %s", oneLine(file), oneLine(err.Error()))}
	}
	var problems []string
	for _, step := range actionSteps(top) {
		if reason := setupReason(step); reason != "" {
			problems = append(problems, problemAt(file, step.Line, reason))
		}
	}

	return problems
}

// workflow は jobs の下の job ごと、composite action は runs の下に steps を持つ
func actionSteps(top *yaml.Node) []*yaml.Node {
	lists := []*yaml.Node{yamlChild(yamlChild(top, "runs"), stepsKey)}
	for _, job := range yamlPairs(yamlChild(top, jobsKey)) {
		lists = append(lists, yamlChild(job, stepsKey))
	}
	var steps []*yaml.Node
	for _, list := range lists {
		for _, step := range list.Content {
			steps = append(steps, resolveAlias(step))
		}
	}

	return steps
}

func setupReason(step *yaml.Node) string {
	// GitHub は owner/repo の大文字小文字を区別しない
	name, _, _ := strings.Cut(strings.ToLower(yamlChild(step, usesKey).Value), "@")
	// fork でも入れ方は同じなので、owner は見ない
	_, name, _ = strings.Cut(name, "/")
	switch name {
	case "setup-go":
		return setupGoReason(yamlChild(step, "with"))
	case "setup-node":
		return reasonSetupNode
	default:
		return ""
	}
}

// go-version-file を書き忘れると runner に元からある Go で進み、go-version も書くとそちらが優先される
func setupGoReason(with *yaml.Node) string {
	found := false
	for key, value := range yamlPairs(with) {
		// runner は入力の名前を大文字の環境変数にして渡すので、大文字小文字を区別しない
		if strings.EqualFold(key.Value, "go-version") {
			return reasonSetupGo
		}
		if strings.EqualFold(key.Value, "go-version-file") {
			found = value.Value == setupGoVersionFile
		}
	}
	if !found {
		return reasonSetupGo
	}

	return ""
}

func problemAt(file string, line int, reason string) string {
	return fmt.Sprintf("%s:%d: %s", oneLine(file), line, reason)
}

// ファイル名などの改行で、別の行の出力に見せかけられないようにする
func oneLine(s string) string {
	quoted := strconv.Quote(s)

	return quoted[1 : len(quoted)-1]
}
