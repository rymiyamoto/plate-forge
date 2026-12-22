package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var errFakePin = errors.New("tool-pin.sh が落ちた")

// 一時ディレクトリに files を書き、その名前を git ls-files の一覧として持つ repo を作る
func fakeRepo(t *testing.T, files map[string]string, pin func(args ...string) (string, error)) *repo {
	t.Helper()

	return &repo{root: writeTree(t, files), files: slices.Sorted(maps.Keys(files)), pin: pin}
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

// git と tool-pin.sh の偽物。dir で git rev-parse に root を答え、
// root で git ls-files に files を答え、tool-pin.sh は pin に回す。
// ほかの呼び出しは落とし、引数や流す場所の誤りを見つける
func fakeCommander(dir, root string, files []string, pin func(args ...string) (string, error)) commander {
	return func(_ context.Context, d, name string, args ...string) (string, error) {
		call := strings.Join(append([]string{d, name}, args...), " ")
		switch {
		case call == dir+" git rev-parse --show-toplevel":
			return root + "\n", nil
		case call == root+" git -c core.quotePath=false ls-files -z":
			return strings.Join(files, "\x00") + "\x00", nil
		case strings.HasPrefix(call, root+" sh .github/scripts/tool-pin.sh "):
			return pin(args[1:]...)
		}

		return "", fmt.Errorf("%w: %s で %s %q", errFakeCommand, d, name, args)
	}
}

var errFakeCommand = errors.New("偽物が知らない呼び出し")

// series だけを決まった値で返し、ほかは通す tool-pin.sh の代わり
func fakeSeries(series map[string]string) func(args ...string) (string, error) {
	return func(args ...string) (string, error) {
		if len(args) == 2 && args[0] == "series" {
			v, ok := series[args[1]]
			if !ok {
				return "", errFakePin
			}

			return v + "\n", nil
		}

		return "", nil
	}
}
