package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	workflowDir = ".github/workflows/"
	prCheckFile = workflowDir + "pr-check.yml"
	changesJob  = "changes"
	resultJob   = "result"
	webFiles    = "apps/web/**"
	coreFiles   = "packages/core/**"
	// 一覧の中の、変わったら全部を実行するパスの区画
	allSection = "*"

	prCheckScripts = ".github/scripts/pr-check-"

	pullRequestEvent = "pull_request"
	stepsKey         = "steps"
	jobsKey          = "jobs"
	usesKey          = "uses"
	needsKey         = "needs"
	nameKey          = "name"
	envKey           = "env"
	concurrencyKey   = "concurrency"
	groupKey         = "group"
)

var workflowFile = regexp.MustCompile(`^\.github/workflows/[^/]+\.ya?ml$`)

// pr-check.yml から呼ばない workflow。ここにも pr-check.yml にも無いものは、呼び忘れとして落とす。足すときは理由を書く
func standaloneWorkflows() []string {
	return []string{
		// job の名前がそのまま ruleset の必須のチェックになっている
		"pins-verify.yml",
		// 上と同じ。タイトルを直したときも再実行される
		"pr-lint.yml",
		// 検査ではない
		"pr-label.yml",
		"web-deploy.yml",
		// 見るためだけのもので、Cloudflare の不調などでマージを止めない
		"web-preview.yml",
		"web-preview-cleanup.yml",
	}
}

// main への push で動かない検査は、一覧からパスが抜けても push の paths とのずれで気づけないので、主なパスを決めておく
func mainPaths(name string) []string {
	return map[string][]string{
		"go-mutation":  {coreFiles, "tools/**"},
		"go-vuln":      {"**/*.go", "**/go.mod", "**/go.sum"},
		"web-e2e":      {webFiles, coreFiles},
		"web-mutation": {webFiles},
		"web-test":     {webFiles, coreFiles + "/*.go", ".github/ISSUE_TEMPLATE/bug_report.yml"},
	}[name]
}

// PR の検査はどれも pr-check.yml から呼ぶ。書き漏らすと、動いていない検査があっても必須のチェックが通るので、
// 呼ぶもの・パスの一覧・結果を見る job がそろっているかを見る。pr-check.yml から呼ぶ Go test でなく、必ず動くここで見る
func checkPRCheck(r *repo) []string {
	top, err := readWorkflow(r, prCheckFile)
	if err != nil {
		return []string{err.Error()}
	}
	jobs := yamlChild(top, jobsKey)
	called := slices.DeleteFunc(yamlKeys(jobs), func(name string) bool {
		return name == changesJob || name == resultJob
	})
	changes := yamlChild(jobs, changesJob)
	names, paths := pathSections(targetPaths(changes))

	problems := slices.Concat(
		// defaults・env・concurrency は、どの job の結果や待ち方も変えうる
		sameNames(prCheckFile+" の最上位のキー", yamlKeys(top), []string{nameKey, "on", "permissions", jobsKey}),
		entryTriggerProblems(top),
		fieldProblems(prCheckFile+" の changes の concurrency", yamlChild(changes, concurrencyKey), map[string]string{
			groupKey:             "changes-${{ github.workflow }}-${{ github.ref }}",
			"cancel-in-progress": "true",
		}),
		calledJobProblems(jobs, called),
		outputProblems(yamlChild(changes, "outputs"), called),
		sameNames(prCheckFile+" の PATHS の [名前]", names, append([]string{allSection}, called...)),
		sameNames(prCheckFile+" の PATHS の [*]", paths[allSection],
			[]string{prCheckFile, prCheckScripts + "targets.sh", prCheckScripts + "result.sh"}),
		resultJobProblems(yamlChild(jobs, resultJob), called),
	)
	for _, name := range called {
		problems = append(problems, calledFileProblems(r, name, paths[name])...)
	}

	return append(problems, uncalledProblems(r.files, called)...)
}

func readWorkflow(r *repo, file string) (*yaml.Node, error) {
	content, err := r.read(file)
	if err != nil {
		return nil, err
	}
	top, err := yamlTopLevel(content)
	if err != nil {
		return nil, fmt.Errorf("%s を YAML として読めない: %w", oneLine(file), err)
	}

	return top, nil
}

func yamlKeys(n *yaml.Node) []string {
	var keys []string
	for key := range yamlPairs(n) {
		keys = append(keys, key.Value)
	}

	return keys
}

func yamlValues(n *yaml.Node) []string {
	values := make([]string, 0, len(n.Content))
	for _, v := range n.Content {
		values = append(values, resolveAlias(v).Value)
	}

	return values
}

// 並びの違いは問わず、重なりは違いとして数える
func sameNames(what string, got, want []string) []string {
	got, want = slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if slices.Equal(got, want) {
		return nil
	}

	return []string{fmt.Sprintf("%s が %q で、%q とそろっていない", what, got, want)}
}

func fieldProblems(what string, n *yaml.Node, want map[string]string) []string {
	var problems []string
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if got := yamlChild(n, key).Value; got != want[key] {
			problems = append(problems, fmt.Sprintf("%s の %s が %q でなく %q", what, key, want[key], got))
		}
	}

	return problems
}

func entryTriggerProblems(top *yaml.Node) []string {
	on := yamlChild(top, "on")
	if slices.Equal(yamlKeys(on), []string{pullRequestEvent}) && yamlChild(on, pullRequestEvent).Tag == "!!null" {
		return nil
	}

	return []string{prCheckFile + " の on は pull_request だけにし、types や paths を付けない"}
}

func calledJobProblems(jobs *yaml.Node, called []string) []string {
	problems := make([]string, 0, len(called))
	for _, name := range called {
		problems = append(problems, fieldProblems(prCheckFile+" の "+name, yamlChild(jobs, name), map[string]string{
			needsKey: changesJob,
			"if":     "needs.changes.outputs." + name + " == 'true'",
			usesKey:  "./" + workflowDir + name + ".yml",
		})...)
	}

	return problems
}

func outputProblems(outputs *yaml.Node, called []string) []string {
	want := map[string]string{}
	for _, name := range called {
		want[name] = "${{ steps.targets.outputs." + name + " }}"
	}

	return append(sameNames(prCheckFile+" の changes の outputs", yamlKeys(outputs), called),
		fieldProblems(prCheckFile+" の changes の outputs", outputs, want)...)
}

func resultJobProblems(result *yaml.Node, called []string) []string {
	const what = prCheckFile + " の result"
	const stepWhat = what + " の Check results"
	step := childStep(result, nameKey, "Check results")
	list := yamlChild(result, stepsKey).Content
	steps := make([]string, 0, len(list))
	for _, s := range list {
		action, _, _ := strings.Cut(yamlChild(s, usesKey).Value, "@")
		steps = append(steps, action+yamlChild(s, nameKey).Value)
	}

	// continue-on-error や step の if など、落ちるはずのときに通る書き方が入らないよう、キーごと決めておく
	return slices.Concat(
		sameNames(what+" のキー", yamlKeys(result),
			[]string{nameKey, needsKey, "if", "runs-on", "timeout-minutes", stepsKey}),
		sameNames(what+" の needs", yamlValues(yamlChild(result, needsKey)), append([]string{changesJob}, called...)),
		fieldProblems(what, result, map[string]string{nameKey: "All checks passed", "if": "always()"}),
		sameNames(what+" の step", steps, []string{"actions/checkout", "Check results"}),
		sameNames(stepWhat+" のキー", yamlKeys(step), []string{nameKey, envKey, "run"}),
		fieldProblems(stepWhat, step, map[string]string{
			"run": `printf '%s\n' "$NEEDS" | sh ` + prCheckScripts + "result.sh",
		}),
		fieldProblems(stepWhat+" の env", yamlChild(step, envKey), map[string]string{"NEEDS": "${{ toJSON(needs) }}"}),
	)
}

func childStep(job *yaml.Node, key, value string) *yaml.Node {
	for _, step := range yamlChild(job, stepsKey).Content {
		if yamlChild(step, key).Value == value {
			return step
		}
	}

	return &yaml.Node{}
}

func targetPaths(changes *yaml.Node) string {
	return yamlChild(yamlChild(childStep(changes, "id", "targets"), envKey), "PATHS").Value
}

// 書き方は .github/scripts/pr-check-targets.sh にある
func pathSections(list string) ([]string, map[string][]string) {
	var names []string
	paths := map[string][]string{}
	name := ""
	for line := range strings.Lines(list) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			name = strings.Trim(line, "[]")
			names = append(names, name)
		default:
			paths[name] = append(paths[name], line)
		}
	}

	return names, paths
}

func calledFileProblems(r *repo, name string, paths []string) []string {
	file := workflowDir + name + ".yml"
	top, err := readWorkflow(r, file)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	on := yamlChild(top, "on")
	events := yamlKeys(on)
	if !slices.Contains(events, "workflow_call") || slices.Contains(events, pullRequestEvent) {
		problems = append(problems, file+" は "+prCheckFile+" から呼ぶので、on に workflow_call を書き、pull_request は書かない")
	}
	if slices.Contains(events, "push") {
		problems = append(problems, sameNames(file+" の push の paths",
			yamlValues(yamlChild(yamlChild(on, "push"), "paths")), paths)...)
	}
	for id, job := range yamlPairs(yamlChild(top, jobsKey)) {
		if slices.Contains(yamlKeys(job), "continue-on-error") {
			problems = append(problems, file+" の "+id.Value+" に continue-on-error を付けると、落ちても通ったことになる")
		}
	}
	problems = append(problems, missingPathProblems(name, file, paths)...)
	// 呼ばれたときの github.workflow は呼んだ側の名前なので、先頭が同じだと、一緒に呼ばれたものどうしで取り消し合う
	if !strings.HasPrefix(yamlChild(yamlChild(top, concurrencyKey), groupKey).Value, name+"-") {
		problems = append(problems, file+" の concurrency の group を "+name+"- で始める")
	}

	return problems
}

// パスを絞らないものはいつも実行されるので見ない
func missingPathProblems(name, file string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	var problems []string
	own := []string{file, workflowDir + "*.yml", ".github/**"}
	if !slices.ContainsFunc(paths, func(p string) bool { return slices.Contains(own, p) }) {
		problems = append(problems, prCheckFile+" の PATHS の ["+name+"] に "+file+" が無い")
	}
	for _, p := range mainPaths(name) {
		if !slices.Contains(paths, p) {
			problems = append(problems, prCheckFile+" の PATHS の ["+name+"] に "+p+" が無い")
		}
	}

	return problems
}

func uncalledProblems(files, called []string) []string {
	known := map[string]bool{prCheckFile: true}
	for _, name := range called {
		known[workflowDir+name+".yml"] = true
	}
	var problems []string
	for _, name := range standaloneWorkflows() {
		known[workflowDir+name] = true
		if !slices.Contains(files, workflowDir+name) {
			problems = append(problems, workflowDir+name+" が無いので、standaloneWorkflows から外す")
		}
	}
	for _, f := range files {
		if workflowFile.MatchString(f) && !known[f] {
			problems = append(problems, oneLine(f)+" を "+prCheckFile+" から呼んでいない。"+
				"PR で実行しないものなら、tools/cmd/check-mise-versions/prcheck.go の standaloneWorkflows に理由を付けて足す")
		}
	}

	return problems
}
