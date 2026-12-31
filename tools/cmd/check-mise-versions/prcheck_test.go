package main

import (
	"slices"
	"strings"
	"testing"
)

const (
	prCheckYAML = `name: PR check
on:
  pull_request:
permissions:
  contents: read
jobs:
  changes:
    concurrency:
      group: changes-${{ github.workflow }}-${{ github.ref }}
      cancel-in-progress: true
    outputs:
      go-test: ${{ steps.targets.outputs.go-test }}
      docs-lint: ${{ steps.targets.outputs.docs-lint }}
    steps:
      - uses: actions/checkout@v1
      - id: targets
        env:
          PATHS: |
            [*]
            .github/workflows/pr-check.yml
            .github/scripts/pr-check-targets.sh
            .github/scripts/pr-check-result.sh

            [go-test]
            # 説明
            .github/**
            b

            [docs-lint]
  go-test:
    needs: changes
    if: needs.changes.outputs.go-test == 'true'
    uses: ./.github/workflows/go-test.yml
  docs-lint:
    needs: changes
    if: needs.changes.outputs.docs-lint == 'true'
    uses: ./.github/workflows/docs-lint.yml
  result:
    name: All checks passed
    needs: [changes, go-test, docs-lint]
    if: always()
    runs-on: ubuntu-slim
    timeout-minutes: 5
    steps:
      - uses: actions/checkout@v1
      - name: Check results
        env:
          NEEDS: ${{ toJSON(needs) }}
        run: printf '%s\n' "$NEEDS" | sh .github/scripts/pr-check-result.sh
`
	goTestYAML = `on:
  push:
    paths:
      - 'b'
      # 説明
      - '.github/**'
  workflow_call:
concurrency:
  group: go-test-x
jobs:
  a:
    steps:
      - continue-on-error: true
`
	docsLintYAML = `on:
  push:
    branches: [main]
  workflow_call:
concurrency:
  group: docs-lint-x
`
	goTestFile   = workflowDir + "go-test.yml"
	docsLintFile = workflowDir + "docs-lint.yml"
)

// checkPRCheck が通る最小の workflow
func prCheckFiles() map[string]string {
	files := map[string]string{prCheckFile: prCheckYAML, goTestFile: goTestYAML, docsLintFile: docsLintYAML}
	for _, name := range standaloneWorkflows() {
		files[workflowDir+name] = "on: push\n"
	}

	return files
}

const entry = prCheckFile + " の "

type prCheckCase struct {
	name string
	file string
	// 1 か所だけ置き換える。before が空なら file を after の中身で足し、after も空なら消す
	before, after string
	want          []string
}

func TestCheckPRCheck(t *testing.T) {
	t.Parallel()
	const allPaths = `".github/scripts/pr-check-result.sh" ".github/scripts/pr-check-targets.sh" ` +
		`".github/workflows/pr-check.yml"`
	const trigger = entry + "on は pull_request だけにし、types や paths を付けない"
	const goTestCall = goTestFile + " は " + prCheckFile + " から呼ぶので、on に workflow_call を書き、pull_request は書かない"
	const uncalled = " を " + prCheckFile + " から呼んでいない。" +
		"PR で流さないものなら、tools/cmd/check-mise-versions/prcheck.go の standaloneWorkflows に理由を付けて足す"
	runPRCheckCases(t, []prCheckCase{
		{name: "そろっている", file: ".github/workflows/sub/a.yml", after: "x"},
		{
			name: "一覧の並びは問わない", file: prCheckFile, before: "            .github/**\n            b\n",
			after: "            b\n            .github/**\n",
		},
		{
			name: "types を付けた", file: prCheckFile, before: "pull_request:\n",
			after: "pull_request:\n    types: [edited]\n",
			want:  []string{trigger},
		},
		{
			name: "push でも動く", file: prCheckFile, before: "pull_request:\n", after: "pull_request:\n  push:\n",
			want: []string{trigger},
		},
		{name: "PR で動かない", file: prCheckFile, before: "pull_request:\n", after: "push:\n", want: []string{trigger}},
		{
			name: "呼ぶファイルの取り違え", file: prCheckFile, before: "uses: ./.github/workflows/go-test.yml",
			after: "uses: ./.github/workflows/docs-lint.yml",
			want: []string{
				entry + `go-test の uses が "./.github/workflows/go-test.yml" でなく "./.github/workflows/docs-lint.yml"`,
			},
		},
		{
			name: "if の取り違え", file: prCheckFile, before: "outputs.go-test == 'true'", after: "outputs.docs-lint == 'true'",
			want: []string{
				entry + `go-test の if が "needs.changes.outputs.go-test == 'true'" でなく ` +
					`"needs.changes.outputs.docs-lint == 'true'"`,
			},
		},
		{
			name: "changes を待たない", file: prCheckFile, before: "    needs: changes\n    if: needs.changes.outputs.go-test",
			after: "    if: needs.changes.outputs.go-test",
			want:  []string{entry + `go-test の needs が "changes" でなく ""`},
		},
		{
			name: "outputs に無い", file: prCheckFile, before: "      go-test: ${{ steps.targets.outputs.go-test }}\n",
			want: []string{
				entry + `changes の outputs が ["docs-lint"] で、["docs-lint" "go-test"] とそろっていない`,
				entry + `changes の outputs の go-test が "${{ steps.targets.outputs.go-test }}" でなく ""`,
			},
		},
		{
			name: "outputs の取り違え", file: prCheckFile,
			before: "steps.targets.outputs.go-test", after: "steps.targets.outputs.docs-lint",
			want: []string{
				entry + `changes の outputs の go-test が "${{ steps.targets.outputs.go-test }}" でなく ` +
					`"${{ steps.targets.outputs.docs-lint }}"`,
			},
		},
		{
			name: "一覧に無い", file: prCheckFile, before: "            [docs-lint]\n",
			want: []string{entry + `PATHS の [名前] が ["*" "go-test"] で、["*" "docs-lint" "go-test"] とそろっていない`},
		},
		{
			name: "一覧に 2 つある", file: prCheckFile, before: "[docs-lint]\n", after: "[docs-lint]\n            [docs-lint]\n",
			want: []string{
				entry + `PATHS の [名前] が ["*" "docs-lint" "docs-lint" "go-test"] で、["*" "docs-lint" "go-test"] とそろっていない`,
			},
		},
		{
			name: "一覧を渡す step が無い", file: prCheckFile, before: "id: targets", after: "id: other",
			want: []string{
				entry + `PATHS の [名前] が [] で、["*" "docs-lint" "go-test"] とそろっていない`,
				entry + `PATHS の [*] が [] で、[` + allPaths + `] とそろっていない`,
				goTestFile + ` の push の paths が [".github/**" "b"] で、[] とそろっていない`,
			},
		},
		{
			name: "呼ぶ検査の job が落ちても通る", file: goTestFile,
			before: "  a:\n", after: "  a:\n    continue-on-error: true\n",
			want: []string{goTestFile + " の a に continue-on-error を付けると、落ちても通ったことになる"},
		},
		{
			name: "最上位の defaults", file: prCheckFile,
			before: "jobs:\n", after: "defaults:\n  run:\n    shell: \"true {0}\"\njobs:\n",
			want: []string{prCheckFile + ` の最上位のキー が ["defaults" "jobs" "name" "on" "permissions"] で、` +
				`["jobs" "name" "on" "permissions"] とそろっていない`},
		},
		{
			name: "changes の concurrency が無い", file: prCheckFile,
			before: "    concurrency:\n      group: changes-${{ github.workflow }}-${{ github.ref }}\n" +
				"      cancel-in-progress: true\n",
			want: []string{
				entry + `changes の concurrency の cancel-in-progress が "true" でなく ""`,
				entry + `changes の concurrency の group が "changes-${{ github.workflow }}-${{ github.ref }}" でなく ""`,
			},
		},
		{
			name: "[*] から抜けた", file: prCheckFile, before: "            .github/scripts/pr-check-result.sh\n",
			want: []string{
				entry + `PATHS の [*] が [".github/scripts/pr-check-targets.sh" ".github/workflows/pr-check.yml"] で、[` +
					allPaths + `] とそろっていない`,
			},
		},
		{
			name: "自分のファイルが一覧に無い", file: prCheckFile, before: "            .github/**\n",
			want: []string{
				goTestFile + ` の push の paths が [".github/**" "b"] で、["b"] とそろっていない`,
				entry + "PATHS の [go-test] に " + goTestFile + " が無い",
			},
		},
		{
			name: "自分のファイルを名前で書く", file: prCheckFile, before: "            .github/**\n",
			after: "            .github/workflows/go-test.yml\n",
			want: []string{
				goTestFile + ` の push の paths が [".github/**" "b"] で、[".github/workflows/go-test.yml" "b"] とそろっていない`,
			},
		},
		{
			name: "自分のファイルを * で書く", file: prCheckFile, before: "            .github/**\n",
			after: "            .github/workflows/*.yml\n",
			want: []string{
				goTestFile + ` の push の paths が [".github/**" "b"] で、[".github/workflows/*.yml" "b"] とそろっていない`,
			},
		},
		{name: "一覧のパスの行だけ減った", file: prCheckFile, before: "            b\n", want: []string{
			goTestFile + ` の push の paths が [".github/**" "b"] で、[".github/**"] とそろっていない`,
		}},
		{
			name: "push の paths だけ書き換えた", file: goTestFile, before: "- 'b'", after: "- 'c'",
			want: []string{goTestFile + ` の push の paths が [".github/**" "c"] で、[".github/**" "b"] とそろっていない`},
		},
		{
			name: "push の paths だけ増えた", file: docsLintFile, before: "    branches: [main]\n",
			after: "    paths: [c]\n",
			want: []string{
				docsLintFile + ` の push の paths が ["c"] で、[] とそろっていない`,
			},
		},
		{
			name: "push で動かないものは paths を比べない", file: goTestFile,
			before: "  push:\n    paths:\n      - 'b'\n      # 説明\n      - '.github/**'\n",
		},
		{name: "workflow_call が無い", file: goTestFile, before: "  workflow_call:\n", want: []string{goTestCall}},
		{
			name: "PR で二重に動く", file: goTestFile, before: "  workflow_call:\n",
			after: "  workflow_call:\n  pull_request:\n",
			want:  []string{goTestCall},
		},
		{
			name: "group の先頭が違う", file: goTestFile, before: "group: go-test-x", after: "group: go-x",
			want: []string{
				goTestFile + " の concurrency の group を go-test- で始める",
			},
		},
		{
			name: "呼び忘れ", file: workflowDir + "new-lint.yml", after: "on: push\n",
			want: []string{workflowDir + "new-lint.yml" + uncalled},
		},
		{
			name: "呼び忘れ（.yaml）", file: workflowDir + "go-test.yaml", after: "on: push\n",
			want: []string{workflowDir + "go-test.yaml" + uncalled},
		},
		{name: "例外のファイルが無い", file: workflowDir + "pr-label.yml", want: []string{
			workflowDir + "pr-label.yml が無いので、standaloneWorkflows から外す",
		}},
		{name: "入口を読めない", file: prCheckFile, before: prCheckYAML, after: "[]", want: []string{
			prCheckFile + " を YAML として読めない: 最上位が写像（キー: 値）でない",
		}},
		{name: "呼ぶものを読めない", file: goTestFile, before: goTestYAML, after: "[]", want: []string{
			goTestFile + " を YAML として読めない: 最上位が写像（キー: 値）でない",
		}},
	})
}

func TestCheckPRCheckResult(t *testing.T) {
	t.Parallel()
	const resultStep = entry + "result の Check results"
	runPRCheckCases(t, []prCheckCase{
		{
			name: "result が待たない", file: prCheckFile,
			before: "needs: [changes, go-test, docs-lint]", after: "needs: [changes, docs-lint]",
			want: []string{entry + `result の needs が ["changes" "docs-lint"] で、["changes" "docs-lint" "go-test"] とそろっていない`},
		},
		{
			name: "result の名前と if", file: prCheckFile, before: "    name: All checks passed\n", after: "    name: Passed\n",
			want: []string{entry + `result の name が "All checks passed" でなく "Passed"`},
		},
		{
			name: "result が飛ばされうる", file: prCheckFile, before: "    if: always()\n", after: "    if: success()\n",
			want: []string{entry + `result の if が "always()" でなく "success()"`},
		},
		{
			name: "result が落ちても通る", file: prCheckFile,
			before: "    if: always()\n", after: "    if: always()\n    continue-on-error: true\n",
			want: []string{
				entry + `result のキー が ["continue-on-error" "if" "name" "needs" "runs-on" "steps" "timeout-minutes"] で、` +
					`["if" "name" "needs" "runs-on" "steps" "timeout-minutes"] とそろっていない`,
			},
		},
		{
			name: "判定の前に step を足す", file: prCheckFile,
			before: "      - name: Check results\n", after: "      - run: \"true\"\n      - name: Check results\n",
			want: []string{entry + `result の step が ["" "Check results" "actions/checkout"] で、` +
				`["Check results" "actions/checkout"] とそろっていない`},
		},
		{
			name: "判定の step が落ちても通る", file: prCheckFile,
			before: "      - name: Check results\n", after: "      - name: Check results\n        continue-on-error: true\n",
			want: []string{resultStep + ` のキー が ["continue-on-error" "env" "name" "run"] で、["env" "name" "run"] とそろっていない`},
		},
		{
			name: "判定の step が飛ばされうる", file: prCheckFile,
			before: "      - name: Check results\n", after: "      - name: Check results\n        if: success()\n",
			want: []string{resultStep + ` のキー が ["env" "if" "name" "run"] で、["env" "name" "run"] とそろっていない`},
		},
		{
			name: "判定に渡すもの", file: prCheckFile, before: "toJSON(needs)", after: "toJSON(needs.changes)",
			want: []string{resultStep + ` の env の NEEDS が "${{ toJSON(needs) }}" でなく "${{ toJSON(needs.changes) }}"`},
		},
		{
			name: "判定の結果を捨てる", file: prCheckFile,
			before: `"$NEEDS" | sh .github/scripts/pr-check-result.sh`,
			after:  `"$NEEDS" | sh .github/scripts/pr-check-result.sh || true`,
			want: []string{
				resultStep + ` の run が "printf '%s\\n' \"$NEEDS\" | sh .github/scripts/pr-check-result.sh" でなく ` +
					`"printf '%s\\n' \"$NEEDS\" | sh .github/scripts/pr-check-result.sh || true"`,
			},
		},
	})
}

func runPRCheckCases(t *testing.T, tests []prCheckCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := prCheckFiles()
			switch {
			case tt.before != "":
				if !strings.Contains(files[tt.file], tt.before) {
					t.Fatalf("%s に %q が無い", tt.file, tt.before)
				}
				files[tt.file] = strings.Replace(files[tt.file], tt.before, tt.after, 1)
			case tt.after != "":
				files[tt.file] = tt.after
			default:
				delete(files, tt.file)
			}
			if got := checkPRCheck(fakeRepo(t, files)); !slices.Equal(got, tt.want) {
				t.Errorf("checkPRCheck() = %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestCheckPRCheckMissingFile(t *testing.T) {
	t.Parallel()
	for _, file := range []string{prCheckFile, goTestFile} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			files := prCheckFiles()
			delete(files, file)
			got := checkPRCheck(fakeRepo(t, files))
			if len(got) != 1 || !strings.HasPrefix(got[0], file+" を読めない: ") {
				t.Errorf("checkPRCheck() = %q, want %s を読めないこと", got, file)
			}
		})
	}
}

func TestMissingPathProblems(t *testing.T) {
	t.Parallel()
	const file = workflowDir + "go-vuln.yml"
	const missing = prCheckFile + " の PATHS の [go-vuln] に "
	tests := []struct {
		name  string
		paths []string
		want  []string
	}{
		{name: "そろっている", paths: []string{"**/*.go", "**/go.mod", "**/go.sum", file}},
		{name: "絞らない"},
		{name: "主なパスが抜けた", paths: []string{"**/go.mod", "**/go.sum", file}, want: []string{missing + "**/*.go が無い"}},
		{name: "自分のファイルが抜けた", paths: []string{"**/*.go", "**/go.mod", "**/go.sum"}, want: []string{missing + file + " が無い"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := missingPathProblems("go-vuln", file, tt.paths); !slices.Equal(got, tt.want) {
				t.Errorf("missingPathProblems() = %q\nwant %q", got, tt.want)
			}
		})
	}
}
