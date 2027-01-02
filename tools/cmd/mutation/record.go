package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

// 前に実行したときの数。Key が今と同じなら、再実行しても同じ数になるとみなす
type record struct {
	Key       string `json:"key"`
	Total     int    `json:"total"`
	Killed    int    `json:"killed"`
	NotViable int    `json:"notViable"`
}

// キーに入れるものか記録の形を変えたら上げる
const recordVersion = "1"

// しきい値を下回る記録は、生き残った変異がログに出るよう使わずに実行する。
// ビルドできた変異が 1 つも無い記録は、実行環境の都合でビルドが落ちただけのことがあるので使わない
func (rec record) usable(key string, mutants int) bool {
	viable := rec.Total - rec.NotViable

	return key != "" && rec.Key == key && rec.Total == mutants && rec.NotViable >= 0 && rec.Killed <= viable &&
		viable > 0 && reaches(rec.Killed, viable)
}

// 読めない記録は無いものとみなす
func (r *runner) loadRecords() map[string]record {
	data, err := fs.ReadFile(os.DirFS(filepath.Dir(r.recordsFile)), filepath.Base(r.recordsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]record{}
	}
	records := map[string]record{}
	if err = cmp.Or(err, json.Unmarshal(data, &records)); err != nil {
		_, _ = fmt.Fprintf(r.out, "前の記録を読めないので使わない: %v\n", err)

		return map[string]record{}
	}
	if records == nil {
		return map[string]record{}
	}

	return records
}

// 担当のうち変異の対象にするものと、記録で済ませるものの記録、担当のキーを返す
func (r *runner) fromRecords(ctx context.Context, mine []target) ([]target, map[string]record, map[string]string) {
	if r.recordsFile == "" {
		return mine, nil, nil
	}
	keys, records := r.recordKeys(ctx, mine), r.loadRecords()
	done := map[string]record{}
	var rest []target
	for _, t := range mine {
		rec := records[t.name]
		if !rec.usable(keys[t.name], t.mutants) {
			rest = append(rest, t)

			continue
		}
		done[t.name] = rec
		_, _ = fmt.Fprintf(r.out, "前の記録で済ませる: %s（killed/viable %d/%d）\n", t.name, rec.Killed, rec.Total-rec.NotViable)
	}

	return rest, done, keys
}

// gomu は PATH の go で変異をビルドして実行するので、キーも同じ go に聞く
const pathGo = "go"

// キーを作れないファイルは載せない（記録を使わず、残しもしない）
func (r *runner) recordKeys(ctx context.Context, mine []target) map[string]string {
	keys := map[string]string{}
	env, err := r.command(ctx, command.Call{
		Dir: r.root, Env: r.gomuEnv(), Name: pathGo,
		Args: []string{"env", "GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOEXPERIMENT"},
	})
	if err != nil {
		_, _ = fmt.Fprintf(r.out, "go のバージョンを読めないので、前の記録を使わない: %v\n", err)

		return keys
	}
	common := r.recordIngredients(env)
	digests := map[string]string{}
	for _, t := range mine {
		dir := path.Dir(t.name)
		if _, ok := digests[dir]; !ok {
			digests[dir], err = r.packageDigest(ctx, dir)
			if err != nil {
				_, _ = fmt.Fprintf(r.out, "%s のキーを作れないので、前の記録を使わない: %v\n", dir, err)
			}
		}
		if digests[dir] != "" {
			keys[t.name] = digest(append([]string{t.name, digests[dir]}, common...))
		}
	}

	return keys
}

// キーの材料のうち、どのファイルでも同じもの。
// GOFLAGS には一時ディレクトリのパスが入り毎回変わるので、組み立てる前のものを入れる
func (r *runner) recordIngredients(goEnv string) []string {
	return []string{
		recordVersion, goEnv, gomuPackage, strings.Join(gomuArgs(), " "), r.userGoFlags, testTimeout, limitScript,
		stopAtFirst,
	}
}

func digest(parts []string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q", parts))

	return hex.EncodeToString(sum[:])
}

// go list の JSON の名前は大文字で始まるが、読むときは大文字と小文字を区別しない
type goPackage struct {
	Dir string `json:"dir"`
	// -test を付けると、テストに埋め込むものはテスト込みの package のここに入る
	EmbedFiles []string `json:"embedFiles"`
	Module     goModule `json:"module"`
}

// 標準ライブラリの package では空になる
type goModule struct {
	Main bool   `json:"main"`
	Dir  string `json:"dir"`
}

var errNoPackages = errors.New("go list がモジュールの中の package を返さない")

// rel の package とそのテストが使う package のうち、モジュールの中のもの
func (r *runner) modulePackages(ctx context.Context, rel string) ([]goPackage, error) {
	out, err := r.command(ctx, command.Call{
		Dir: r.abs(rel), Env: r.gomuEnv(), Name: pathGo,
		Args: []string{"list", "-deps", "-test", "-json=Dir,EmbedFiles,Module", "."},
	})
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var packages []goPackage
	for dec := json.NewDecoder(strings.NewReader(out)); ; {
		var p goPackage
		err := dec.Decode(&p)
		switch {
		case errors.Is(err, io.EOF) && len(packages) == 0:
			return nil, errNoPackages
		case errors.Is(err, io.EOF):
			return packages, nil
		case err != nil:
			return nil, fmt.Errorf("go list の出力を読めない: %w", err)
		case p.Module.Main:
			packages = append(packages, p)
		default:
		}
	}
}

// rel の package のテストが読みうるファイル（モジュール内の依存の package と、go.mod・go.sum）の中身をまとめる。
// 標準ライブラリとほかのモジュールの中身は、go のバージョンと go.mod・go.sum で決まる
func (r *runner) packageDigest(ctx context.Context, rel string) (string, error) {
	packages, err := r.modulePackages(ctx, rel)
	if err != nil {
		return "", err
	}
	files := map[string]bool{}
	for _, p := range packages {
		if err := p.addFiles(files); err != nil {
			return "", err
		}
	}

	return digestFiles(packages[0].Module.Dir, files)
}

// ビルドタグで外れるファイルもまとめて、ディレクトリのファイルをすべて入れる
func (p goPackage) addFiles(files map[string]bool) error {
	dirs, err := addDir(files, p.Dir)
	if err != nil {
		return err
	}
	for _, name := range p.EmbedFiles {
		files[filepath.Join(p.Dir, filepath.FromSlash(name))] = true
	}
	// 下の package は、使っていれば go list が別に返す。testdata だけは下まで入れる
	testdata := filepath.Join(p.Dir, testdataDir)
	if !slices.Contains(dirs, testdata) {
		return nil
	}
	for rest := []string{testdata}; len(rest) > 0; {
		dirs, err := addDir(files, rest[0])
		if err != nil {
			return err
		}
		rest = append(rest[1:], dirs...)
	}

	return nil
}

// dir の直下のファイルを足し、直下のディレクトリを返す。
// testdata にはほかの場所へのリンクも置くので（tools/internal/shellvar）、リンクの先で見分ける
func addDir(files map[string]bool, dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("package のファイルを読めない: %w", err)
	}
	var dirs []string
	for _, e := range entries {
		name := filepath.Join(dir, e.Name())
		st, err := os.Stat(name)
		switch {
		case err != nil:
			return nil, fmt.Errorf("package のファイルの種類が分からない: %w", err)
		case st.IsDir():
			dirs = append(dirs, name)
		default:
			files[name] = true
		}
	}

	return dirs, nil
}

func digestFiles(module string, files map[string]bool) (string, error) {
	for _, name := range []string{goMod, "go.sum"} {
		// 依存の無いモジュールに go.sum は無い
		if _, err := os.Stat(filepath.Join(module, name)); !errors.Is(err, fs.ErrNotExist) {
			files[filepath.Join(module, name)] = true
		}
	}
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		rel, err := filepath.Rel(module, name)
		if err != nil {
			return "", fmt.Errorf("モジュールの中のパスにできない: %w", err)
		}
		data, err := fs.ReadFile(os.DirFS(module), filepath.ToSlash(rel))
		if err != nil {
			return "", fmt.Errorf("package のファイルを読めない: %w", err)
		}
		sum := sha256.Sum256(data)
		parts = append(parts, filepath.ToSlash(rel), hex.EncodeToString(sum[:]))
	}

	return digest(parts), nil
}
