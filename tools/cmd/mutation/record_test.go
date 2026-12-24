package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestUsable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		rec     record
		key     string
		mutants int
		want    bool
	}{
		{name: "84", rec: record{"k", 100, 84, 0}, key: "k", mutants: 100},
		{name: "ちょうど 85", rec: record{"k", 100, 85, 0}, key: "k", mutants: 100, want: true},
		{name: "86", rec: record{"k", 100, 86, 0}, key: "k", mutants: 100, want: true},
		{name: "ビルドできないものを除いて 85", rec: record{"k", 110, 85, 10}, key: "k", mutants: 110, want: true},
		{name: "ビルドできないものを除いて 84", rec: record{"k", 110, 84, 10}, key: "k", mutants: 110},
		{name: "1 件を殺した", rec: record{"k", 1, 1, 0}, key: "k", mutants: 1, want: true},
		{name: "すべてビルドできない", rec: record{"k", 2, 0, 2}, key: "k", mutants: 2},
		{name: "鍵が違う", rec: record{"k", 1, 1, 0}, key: "l", mutants: 1},
		{name: "鍵を作れなかった", rec: record{"", 1, 1, 0}, mutants: 1},
		{name: "変異が増えた", rec: record{"k", 1, 1, 0}, key: "k", mutants: 2},
		{name: "変異が減った", rec: record{"k", 2, 2, 0}, key: "k", mutants: 1},
		{name: "殺した数が多すぎる", rec: record{"k", 2, 2, 1}, key: "k", mutants: 2},
		{name: "ビルドできない数が負", rec: record{"k", 1, 2, -1}, key: "k", mutants: 1},
		{name: "記録が無い", key: "k", mutants: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.rec.usable(tt.key, tt.mutants); got != tt.want {
				t.Errorf("%+v.usable(%q, %d) = %v, want %v", tt.rec, tt.key, tt.mutants, got, tt.want)
			}
		})
	}
}

// go list の代わりに、流した場所の package だけを使うと答える。本物を何度も起こすと、
// このテストを変異ごとに流すときの上限（testTimeout）に近づく
func (g *fakeGomu) withList(f *fixture) command.Func {
	mixed := g.mixed(f)

	return func(ctx context.Context, c command.Call) (string, error) {
		if c.Name != pathGo || c.Args[0] != "list" {
			return mixed(ctx, c)
		}
		module := "tools"
		if strings.HasPrefix(c.Dir, filepath.Join(f.root, "packages")) {
			module = "packages/core"
		}

		return fmt.Sprintf(`{"Dir":%q,"Module":{"Main":true,"Dir":%q}}`, c.Dir, filepath.Join(f.root, module)), nil
	}
}

const keyTarget = "tools/a/a.go"

// 鍵を確かめるモジュール。a は dep を、a のテストは testdep を使い、other はどちらからも使わない
func keyModule() map[string]string {
	return map[string]string{
		"tools/go.mod":      "module m\n\ngo 1.26\n",
		keyTarget:           "package a\n\nimport _ \"m/dep\"\n",
		"tools/a/same.go":   "package a\n",
		"tools/a/tagged.go": "//go:build never\n\npackage a\n",
		"tools/a/a_test.go": "package a\n\nimport (\n\t_ \"embed\"\n\t_ \"m/testdep\"\n)\n\n" +
			"//go:embed asset/e.txt\nvar _ string\n",
		"tools/a/x_test.go":     "package a_test\n\nimport _ \"embed\"\n\n//go:embed asset/x.txt\nvar _ string\n",
		"tools/a/asset/x.txt":   "x\n",
		"tools/a/asset/e.txt":   "e\n",
		"tools/a/asset/not.txt": "n\n",
		"tools/a/testdata/d/in": "in\n",
		"tools/dep/dep.go":      "package dep\n\nimport _ \"m/dep/deep\"\n",
		"tools/dep/embed.go":    "package dep\n\nimport _ \"embed\"\n\n//go:embed asset/d.txt\nvar _ string\n",
		"tools/dep/asset/d.txt": "d\n",
		"tools/dep/deep/d.go":   "package deep\n",
		"tools/testdep/t.go":    "package testdep\n",
		"tools/other/o.go":      "package other\n",
		"packages/core/c.go":    "package c\n",
		"scripts/x.sh":          "x\n",
	}
}

func TestRecordKeys(t *testing.T) {
	t.Parallel()
	keys := func(t *testing.T, files map[string]string, env, flags string) map[string]string {
		t.Helper()
		f := newFixture(t, nil, nil)
		put(t, f.root, keyModule())
		symlink(t, filepath.Join("..", "..", "..", "scripts"), filepath.Join(f.root, "tools", "a", "testdata", "link"))
		put(t, f.root, files)
		r, out := f.runner()
		list := command.New(gitEnv(), nil, nil)
		r.command = func(ctx context.Context, c command.Call) (string, error) {
			if c.Args[0] == "env" {
				return "go1.26.0\n" + env, nil
			}

			return list(ctx, c)
		}
		r.userGoFlags = flags
		got := r.recordKeys(t.Context(), []target{{name: keyTarget}, {name: "tools/a/same.go"}})
		if len(got) != 2 {
			t.Fatalf("鍵 = %v\n%s", got, out)
		}

		return got
	}
	// 鍵にはモジュールからの相対パスを入れるので、別の場所に作ったものと比べられる
	before := keys(t, nil, "", "")
	if before[keyTarget] == before["tools/a/same.go"] {
		t.Errorf("同じ package のファイルの鍵が同じ: %v", before)
	}
	tests := []struct {
		name string
		// 変えるファイル。空の中身は消す
		files map[string]string
		env   string
		flags string
		same  bool
	}{
		{name: "何も変えない", same: true},
		{name: "対象のファイル", files: map[string]string{keyTarget: "package a\n\nimport _ \"m/dep\"\n\n// 1\n"}},
		{name: "同じ package のファイル", files: map[string]string{"tools/a/same.go": "package a // 1\n"}},
		{name: "ビルドタグで外れるファイル", files: map[string]string{"tools/a/tagged.go": "//go:build never\n\npackage a // 1\n"}},
		{name: "テスト", files: map[string]string{"tools/a/x_test.go": "package a_test // 1\n"}},
		{name: "テストを足す", files: map[string]string{"tools/a/y_test.go": "package a\n"}},
		{name: "テストを消す", files: map[string]string{"tools/a/x_test.go": ""}},
		{name: "testdata", files: map[string]string{"tools/a/testdata/d/in": "out\n"}},
		{name: "testdata のリンクの先", files: map[string]string{"scripts/x.sh": "y\n"}},
		{name: "testdata を足す", files: map[string]string{"tools/a/testdata/new": "x\n"}},
		{name: "テストに埋め込むファイル", files: map[string]string{"tools/a/asset/e.txt": "f\n"}},
		{name: "外からのテストに埋め込むファイル", files: map[string]string{"tools/a/asset/x.txt": "f\n"}},
		{name: "使う package に埋め込むファイル", files: map[string]string{"tools/dep/asset/d.txt": "f\n"}},
		{name: "使う package", files: map[string]string{"tools/dep/dep.go": "package dep // 1\n\nimport _ \"m/dep/deep\"\n"}},
		{name: "使う package が使う package", files: map[string]string{"tools/dep/deep/d.go": "package deep // 1\n"}},
		{name: "テストだけが使う package", files: map[string]string{"tools/testdep/t.go": "package testdep // 1\n"}},
		{name: "go.mod", files: map[string]string{"tools/go.mod": "module m\n\ngo 1.26 // 1\n"}},
		{name: "go.sum を足す", files: map[string]string{"tools/go.sum": "\n"}},
		{name: "go の版", env: "go1.26.1\n"},
		{name: "手元の GOFLAGS", flags: "-race"},
		{name: "使わない package", files: map[string]string{"tools/other/o.go": "package other // 1\n"}, same: true},
		{name: "埋め込まないファイル", files: map[string]string{"tools/a/asset/not.txt": "m\n"}, same: true},
		{name: "別のモジュール", files: map[string]string{"packages/core/c.go": "package c // 1\n"}, same: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			after := keys(t, tt.files, tt.env, tt.flags)
			if (after[keyTarget] == before[keyTarget]) != tt.same {
				t.Errorf("鍵 = %q（前は %q）, want 同じ %v", after[keyTarget], before[keyTarget], tt.same)
			}
		})
	}
}

func put(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if content != "" {
			writeFile(t, p, content, 0o600)
		} else if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}

// 流し方は定数で、変えて試せないので、鍵の元に入っているかを見る
func TestRecordIngredients(t *testing.T) {
	t.Parallel()
	r, _ := newFixture(t, nil, nil).runner()
	r.userGoFlags = "-user"
	checkList(t, "鍵の元", r.recordIngredients("env"), []string{
		recordVersion, "env", gomuPackage, "run . --ci-mode --threshold 85 --workers 4 --output text", "-user",
		testTimeout, limitScript, "-failfast",
	})
}

// 鍵を作れないときは、落とさずに記録を使わない
func TestRecordKeysFail(t *testing.T) {
	t.Parallel()
	const envKey = ": " + gomuEnvKey + " go env GOVERSION GOOS GOARCH CGO_ENABLED GOEXPERIMENT"
	const listKey = "tools: " + gomuEnvKey +
		" go list -deps -test -json=Dir,EmbedFiles,Module ."
	const cannot = "tools の鍵を作れないので、前の記録を使わない: "
	tests := []struct {
		name    string
		replies map[string]reply
		// go list の答え。{root} は最上位にする
		list, wantOut string
	}{
		{
			name: "go の版を読めない", replies: map[string]reply{envKey: {Err: commandtest.ErrExit}},
			wantOut: "go の版を読めないので、前の記録を使わない: exit status 1\n",
		},
		{
			name: "go list が落ちる", replies: map[string]reply{listKey: {Err: commandtest.ErrExit}},
			wantOut: cannot + "go list: exit status 1\n",
		},
		{name: "モジュールの中の package が無い", list: `{"Dir":"/x"}`, wantOut: cannot + "go list がモジュールの中の package を返さない\n"},
		{name: "読めない出力", list: "{", wantOut: cannot + "go list の出力を読めない: unexpected EOF\n"},
		{
			name: "package のディレクトリが無い", list: `{"Dir":"{root}/gone","Module":{"Main":true,"Dir":"{root}/tools"}}`,
			wantOut: cannot + "package のファイルを読めない: open {root}/gone: no such file or directory\n",
		},
		{
			name: "先の無いリンク", list: `{"Dir":"{root}/broken","Module":{"Main":true,"Dir":"{root}/tools"}}`,
			wantOut: cannot + "package のファイルの種類が分からない: stat {root}/broken/link: no such file or directory\n",
		},
		{
			name: "testdata の中の先の無いリンク", list: `{"Dir":"{root}/deep","Module":{"Main":true,"Dir":"{root}/tools"}}`,
			wantOut: cannot + "package のファイルの種類が分からない: stat {root}/deep/testdata/link: no such file or directory\n",
		},
		{
			name: "モジュールの外の package", list: `{"Dir":"{root}/packages/core","Module":{"Main":true,"Dir":"{root}/tools"}}`,
			wantOut: cannot + "package のファイルを読めない: readfile ../packages/core/go.mod: invalid argument\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, nil)
			if tt.list != "" {
				f.fake.Replies[listKey] = reply{Out: strings.ReplaceAll(tt.list, "{root}", f.root)}
			}
			for _, dir := range []string{"broken", "deep/testdata"} {
				if err := os.MkdirAll(filepath.Join(f.root, filepath.FromSlash(dir)), 0o750); err != nil {
					t.Fatal(err)
				}
				symlink(t, "gone", filepath.Join(f.root, filepath.FromSlash(dir), "link"))
			}
			r, out := f.runner()
			keys := r.recordKeys(t.Context(), []target{{name: "tools/a.go"}, {name: "tools/b.go"}})
			if got := strings.ReplaceAll(out.String(), f.root, "{root}"); len(keys) != 0 || got != tt.wantOut {
				t.Errorf("recordKeys() = %v, %q, want %q", keys, got, tt.wantOut)
			}
		})
	}
}

func TestLoadRecords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, content, wantOut string
		want                   map[string]record
	}{
		{name: "無い"},
		{
			name: "ある", content: `{"a.go":{"key":"k","total":3,"killed":2,"notViable":1}}`,
			want: map[string]record{"a.go": {"k", 3, 2, 1}},
		},
		{name: "空の一覧", content: "{}"},
		{name: "null", content: "null"},
		{name: "途中で切れている", content: `{"a.go":`, wantOut: "unexpected end of JSON input"},
		{name: "形が違う", content: `{"a.go":{"key":"k"},"b.go":1}`, wantOut: "cannot unmarshal number"},
		{name: "配列", content: "[]", wantOut: "cannot unmarshal array"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, out := newFixture(t, nil, nil).runner()
			r.recordsFile = filepath.Join(t.TempDir(), "records.json")
			if tt.content != "" {
				writeFile(t, r.recordsFile, tt.content, 0o600)
			}
			got := r.loadRecords()
			if got == nil || !maps.Equal(got, tt.want) || (out.Len() == 0) != (tt.wantOut == "") ||
				!strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("loadRecords() = %v, %q, want %v, %q", got, out, tt.want, tt.wantOut)
			}
		})
	}
}

// PR の 1 回分: すべての台を流して、記録をまとめる
func (f *fixture) runShards(t *testing.T, g *fakeGomu, records string) (string, bool) {
	t.Helper()
	const total = 2
	r, out := f.runner()
	r.recordsFile, r.outDir = records, t.TempDir()
	r.command = g.withList(f)
	passed := true
	for i := range total {
		r.shard = shard{index: i + 1, total: total}
		passed = r.gomuShard(t.Context(), r.p.Steps(shardSteps), moduleRuns()) == 0 && passed
	}

	return out.String(), r.merge(t.Context()) && passed
}

// 1 回目のあとに edit してから 2 回目を流し、2 回目に流したファイルを見る
func TestRecordsReuse(t *testing.T) {
	t.Parallel()
	const c, d = "tools/c.go", "tools/d/d.go"
	everything := []string{"packages/core/a.go", "packages/core/b/b.go", c, d}
	keep := func(*testing.T, *fixture, *fakeGomu, string) {}
	setRecords := func(change func(records map[string]record)) func(t *testing.T, f *fixture, g *fakeGomu, p string) {
		return func(t *testing.T, _ *fixture, _ *fakeGomu, p string) {
			t.Helper()
			records := readRecords(t, p)
			change(records)
			data, err := json.Marshal(records)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, p, string(data), 0o600)
		}
	}
	killed := func(n int) func(map[string]record) {
		return func(records map[string]record) {
			rec := records[c]
			rec.Killed = n
			records[c] = rec
		}
	}
	tests := []struct {
		name string
		// 1 回目に tools/c.go で生き残る変異の数
		survived int
		edit     func(t *testing.T, f *fixture, g *fakeGomu, records string)
		want     []string
		wantFail bool
	}{
		{name: "変えなければ流さない", edit: keep},
		{
			name: "テストを変えた package だけを流す", want: []string{d},
			edit: func(t *testing.T, f *fixture, _ *fakeGomu, _ string) {
				t.Helper()
				commit(t, f.root, map[string]string{"tools/d/d_test.go": "package d // 1\n"})
			},
		},
		{
			name: "記録が消えていれば全部流す", want: everything,
			edit: func(t *testing.T, _ *fixture, _ *fakeGomu, records string) {
				t.Helper()
				if err := os.Remove(records); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "記録が壊れていれば全部流す", want: everything,
			edit: func(t *testing.T, _ *fixture, _ *fakeGomu, records string) {
				t.Helper()
				writeFile(t, records, "{", 0o600)
			},
		},
		{name: "記録の点がちょうど 85", edit: setRecords(killed(85))},
		{name: "記録の点が 84 なら流し直す", edit: setRecords(killed(84)), want: []string{c}},
		{name: "生き残りが減らなければ、流し直してまた落ちる", survived: 16, edit: keep, want: []string{c}, wantFail: true},
		{
			name: "生き残りが減れば、流し直して通る", survived: 16, want: []string{c},
			edit: func(_ *testing.T, _ *fixture, g *fakeGomu, _ string) { g.survived = nil },
		},
		{
			name: "変異の数が変わったら流す", want: []string{c},
			edit: func(_ *testing.T, _ *fixture, g *fakeGomu, _ string) { g.mutants[c]++ },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, g, _ := shardFixture(t, nil)
			g.mutants[c], g.survived = 100, map[string]int{c: tt.survived}
			records := filepath.Join(t.TempDir(), "records.json")
			if out, passed := f.runShards(t, g, records); passed != (tt.survived == 0) || len(g.ran) != len(everything) {
				t.Fatalf("1 回目 = %v, 流したもの %v\n%s", passed, g.ran, out)
			}
			tt.edit(t, f, g, records)
			clear(g.ran)
			out, passed := f.runShards(t, g, records)
			if passed == tt.wantFail {
				t.Errorf("2 回目 = %v\n%s", passed, out)
			}
			checkList(t, "2 回目に流したもの", slices.Sorted(maps.Keys(g.ran)), tt.want)
			if got := strings.Count(out, "前の記録で済ませる: "); got != len(everything)-len(tt.want) {
				t.Errorf("記録で済ませたとログに出した数 = %d\n%s", got, out)
			}
			if got := slices.Sorted(maps.Keys(readRecords(t, records))); !slices.Equal(got, everything) {
				t.Errorf("残した記録 = %v", got)
			}
		})
	}
}

func readRecords(t *testing.T, p string) map[string]record {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]record{}
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}

	return records
}

// 流し切れなかった担当は記録せず、流せた台の記録と前の記録は残す
func TestRecordsAfterFailure(t *testing.T) {
	t.Parallel()
	// 1 台目は a.go（5）と d.go（1）、2 台目は c.go（4）と b.go（3）
	const old = `{"packages/core/a.go":{"key":"old"},"tools/c.go":{"key":"old"}}`
	tests := []struct {
		name string
		edit func(g *fakeGomu, cancel context.CancelFunc)
		// 記録し直すファイルと、前の記録のまま残るファイル
		want, wantOld []string
	}{
		{
			name: "どちらも流せた", edit: func(*fakeGomu, context.CancelFunc) {},
			want: []string{"packages/core/a.go", "packages/core/b/b.go", "tools/c.go", "tools/d/d.go"},
		},
		{
			name: "2 台目で黙って飛ばした", edit: func(g *fakeGomu, _ context.CancelFunc) { g.skip = "tools/c.go" },
			want: []string{"packages/core/a.go", "tools/d/d.go"}, wantOld: []string{"tools/c.go"},
		},
		{
			name: "流している間に止められた", edit: func(g *fakeGomu, cancel context.CancelFunc) { g.beforeRun = cancel },
			wantOld: []string{"packages/core/a.go", "tools/c.go"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, g, _ := shardFixture(t, nil)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tt.edit(g, cancel)
			r, _ := f.runner()
			r.outDir, r.recordsFile = t.TempDir(), filepath.Join(t.TempDir(), "records.json")
			writeFile(t, r.recordsFile, old, 0o600)
			r.command = g.withList(f)
			for i := range 2 {
				r.shard = shard{index: i + 1, total: 2}
				_ = r.gomuShard(ctx, r.p.Steps(shardSteps), moduleRuns())
			}
			_ = r.merge(t.Context())
			var got, gotOld []string
			records := readRecords(t, r.recordsFile)
			for _, name := range slices.Sorted(maps.Keys(records)) {
				if records[name].Key == "old" {
					gotOld = append(gotOld, name)
				} else {
					got = append(got, name)
				}
			}
			checkList(t, "記録し直したもの", got, tt.want)
			checkList(t, "前のまま残ったもの", gotOld, tt.wantOld)
		})
	}
}

// 毎晩の全体は MUTATION_RECORDS を渡さず、go の版も鍵も調べずに全部流す
func TestNoRecords(t *testing.T) {
	t.Parallel()
	f, g, _ := shardFixture(t, nil)
	for range 2 {
		out, passed := f.runShards(t, g, "")
		if !passed || strings.Contains(out, "記録") {
			t.Errorf("runShards() = %v\n%s", passed, out)
		}
	}
	for name, n := range g.ran {
		if n != 2 {
			t.Errorf("%s を流した回数 = %d, want 2", name, n)
		}
	}
	if len(g.ran) != 4 {
		t.Errorf("流したもの = %v", g.ran)
	}
}

func TestKeepRecordsFail(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	f.env["MUTATION_OUT"], f.env["MUTATION_RECORDS"] = t.TempDir(), filepath.Join(f.root, "Makefile", "records.json")
	writeFile(t, filepath.Join(f.env["MUTATION_OUT"], "shard-1.json"),
		`{"index":1,"total":1,"targets":{"a.go":1},"mine":["a.go"]}`, 0o600)
	got := f.run("merge")
	if got.code != 1 || !strings.Contains(got.out, "[3/3] NG "+keepTitle+"\n") ||
		!strings.HasSuffix(got.errOut, "NG 記録を残せない\n") {
		t.Errorf("run(merge) = %d, %q, %q", got.code, got.out, got.errOut)
	}
}
