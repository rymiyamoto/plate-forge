package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	reasonVariable = "版を変数に直書きしている"
	reasonVersion  = "mise で入れる道具の近くに版がある"
	reasonSHA      = "mise で入れる道具の近くに sha256 がある"
	reasonURL      = "URL を直書きしている"
	reasonInstall  = "mise-install.sh を通さない入れ方"
)

// 一時ディレクトリに files を書き、その名前を git ls-files の一覧として持つ repo を作る
func fakeRepo(t *testing.T, files map[string]string) *repo {
	t.Helper()

	return &repo{root: writeTree(t, files), files: slices.Sorted(maps.Keys(files))}
}

// 一時ディレクトリに files を書いて、その場所を返す
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

// git の偽物。dir で git rev-parse に root を答え、root で git ls-files に files を答える。
// ほかの呼び出しは落とし、引数や流す場所の誤りを見つける
func fakeCommander(dir, root string, files []string) commander {
	return func(_ context.Context, d, name string, args ...string) (string, error) {
		call := strings.Join(append([]string{d, name}, args...), " ")
		switch call {
		case dir + " git rev-parse --show-toplevel":
			return root + "\n", nil
		case root + " git -c core.quotePath=false ls-files -z":
			return strings.Join(files, "\x00") + "\x00", nil
		}

		return "", fmt.Errorf("%w: %s で %s %q", errFakeCommand, d, name, args)
	}
}

var errFakeCommand = errors.New("偽物が知らない呼び出し")

func consistentFiles() map[string]string {
	return map[string]string{
		"Makefile":             "# c\noverride GOLANGCI_LINT_MINOR := 2.16\n",
		"packages/core/go.mod": "module m\n\ngo 1.26\n",
		"tools/go.mod":         "module t\n\ngo 1.27.0\n",
		"lefthook.yml":         "min_version: 2.3.3\n",
	}
}

// このパッケージから見たリポジトリの最上位
const repoRoot = "../../.."

const goLockBackend = "backend = \"core:go\"\n"

// misepin のテストと同じ mise.toml と mise.lock
func validPins(t *testing.T) map[string]string {
	t.Helper()
	testdata := os.DirFS("../../internal/misepin/testdata")
	pins := map[string]string{}
	for name, file := range map[string]string{miseTOMLFile: "valid.toml", miseLockFile: "valid.lock"} {
		b, err := fs.ReadFile(testdata, file)
		if err != nil {
			t.Fatal(err)
		}
		pins[name] = string(b)
	}

	return pins
}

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
