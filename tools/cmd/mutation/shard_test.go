package main

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// シャードの結果を書けないと突き合わせで足りないシャードになるので、書けなかったシャードも落とす
func TestShardCannotWrite(t *testing.T) {
	t.Parallel()
	f, g, _ := shardFixture(t, nil)
	r, out := f.runner()
	r.command, r.shard = g.mixed(f), shard{index: 1, total: 2}
	r.outDir = filepath.Join(f.root, "Makefile")
	if failed := r.gomuShard(t.Context(), r.p.Steps(shardSteps), moduleRuns()); failed != 1 ||
		!strings.Contains(out.String(), "シャードの結果を書けない: ") {
		t.Errorf("gomuShard() = %d\n%s", failed, out)
	}
}

func TestParseShard(t *testing.T) {
	t.Parallel()
	tests := []struct {
		value     string
		want      shard
		wantSplit bool
		wantErr   bool
	}{
		{value: "", want: shard{index: 1, total: 1}},
		{value: "1/1", want: shard{index: 1, total: 1}},
		{value: "1/2", want: shard{index: 1, total: 2}, wantSplit: true},
		{value: "2/4", want: shard{index: 2, total: 4}, wantSplit: true},
		{value: "4/4", want: shard{index: 4, total: 4}, wantSplit: true},
		{value: "10/12", want: shard{index: 10, total: 12}, wantSplit: true},
		{value: "0/4", wantErr: true},
		{value: "5/4", wantErr: true},
		{value: "2/1", wantErr: true},
		{value: "0/0", wantErr: true},
		{value: "1/0", wantErr: true},
		{value: "-1/4", wantErr: true},
		{value: "+1/4", wantErr: true},
		{value: "01/4", wantErr: true},
		{value: "1", wantErr: true},
		{value: "1/", wantErr: true},
		{value: "/4", wantErr: true},
		{value: "1/4/8", wantErr: true},
		{value: " 1/4", wantErr: true},
		{value: "1/4\n", wantErr: true},
		{value: "a/b", wantErr: true},
		{value: "99999999999999999999/4", wantErr: true},
		{value: "1/99999999999999999999", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()
			got, err := parseShard(tt.value)
			wantErr := ""
			if tt.wantErr {
				wantErr = fmt.Sprintf("MUTATION_SHARD は <番号>/<シャード数>（1/4 など、1 始まり）で渡す（渡された値は %q）", tt.value)
			}
			if got != tt.want || got.split() != tt.wantSplit || errString(err) != wantErr {
				t.Errorf("parseShard(%q) = %v（分ける %v）, %v, want %v（%v）, %q",
					tt.value, got, got.split(), err, tt.want, tt.wantSplit, wantErr)
			}
		})
	}
}

func TestAssign(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		counts map[string]int
		total  int
		want   [][]target
	}{
		{name: "対象が無い", total: 2, want: [][]target{nil, nil}},
		{name: "1 シャード", counts: map[string]int{"a": 1, "b": 2}, total: 1, want: [][]target{{{"b", 2}, {"a", 1}}}},
		{
			name: "シャードの数よりファイルが少ない", counts: map[string]int{"a": 1, "b": 2}, total: 3,
			want: [][]target{{{"b", 2}}, {{"a", 1}}, nil},
		},
		{
			name: "数の多い順にいちばん軽いシャードへ", counts: map[string]int{"a": 1, "b": 5, "c": 4, "d": 3, "e": 2}, total: 2,
			want: [][]target{{{"b", 5}, {"e", 2}, {"a", 1}}, {{"c", 4}, {"d", 3}}},
		},
		{
			name: "同じ数はパスの順、同じ重さは前のシャード", counts: map[string]int{"d": 1, "b": 1, "a": 1, "c": 1}, total: 2,
			want: [][]target{{{"a", 1}, {"c", 1}}, {{"b", 1}, {"d", 1}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := assign(tt.counts, tt.total); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("assign() = %v, want %v", got, tt.want)
			}
		})
	}
}

// 何シャードに分けても、どのファイルもちょうど 1 シャードに入る
func TestAssignCoversAll(t *testing.T) {
	t.Parallel()
	counts := map[string]int{}
	for i := range 20 {
		counts[fmt.Sprintf("f%02d.go", i)] = i * i % 13
	}
	for _, total := range []int{1, 2, 4, 8, 19, 20, 21} {
		got, files := map[string]int{}, 0
		for _, part := range assign(counts, total) {
			for _, f := range part {
				got[f.name] = f.mutants
				files++
			}
		}
		if files != len(counts) || !maps.Equal(got, counts) {
			t.Errorf("%d シャードの和 = %d ファイル %v, want %v", total, files, got, counts)
		}
	}
}

func TestParseCounts(t *testing.T) {
	t.Parallel()
	const mismatch = "gomu --dry-run から読んだ数が、gomu の出した合計と合わない: "
	tests := []struct {
		name, out string
		want      map[string]int
		wantErr   string
	}{
		{name: "対象が無い", out: "Dry run: no files to analyze\n", want: map[string]int{}},
		{
			name: "変異 0 件のファイルだけ", out: "Dry run: analyzing 1 file(s)\n\nTotal: 0 mutant(s) across 0 file(s)\n",
			want: map[string]int{},
		},
		{
			name: "ファイルごとの数",
			out: "Dry run: analyzing 3 file(s)\n\na.go (2 mutants)\n  L1:2  x  y (error: z)\n\n" +
				"b/c d.go (10 mutants)\n  L1:2  x  y\n\nTotal: 12 mutant(s) across 2 file(s)\n",
			want: map[string]int{"a.go": 2, "b/c d.go": 10},
		},
		{
			name:    "変異を数えられないファイル",
			out:     "\na.go (2 mutants)\n\nb.go (error: x)\n\nTotal: 2 mutant(s) across 1 file(s)\n",
			wantErr: "gomu が変異を数えられないファイルがある:\nb.go (error: x)",
		},
		{
			name: "変異の数が合わない", out: "a.go (2 mutants)\nTotal: 3 mutant(s) across 1 file(s)\n",
			wantErr: mismatch + "2 件・1 ファイル（gomu は 3 件・1 ファイル）",
		},
		{
			name: "ファイルの数が合わない", out: "a.go (2 mutants)\nTotal: 2 mutant(s) across 2 file(s)\n",
			wantErr: mismatch + "2 件・1 ファイル（gomu は 2 件・2 ファイル）",
		},
		{name: "合計が無い", out: "a.go (2 mutants)\n", wantErr: mismatch + "2 件・1 ファイル（gomu は 0 件・0 ファイル）"},
		{
			name: "数が大きすぎる", out: "a.go (99999999999999999999 mutants)\n",
			wantErr: mismatch + `strconv.Atoi: parsing "99999999999999999999": value out of range`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseCounts(tt.out)
			if errString(err) != tt.wantErr || !maps.Equal(got, tt.want) {
				t.Errorf("parseCounts() = %v, %v, want %v, %q", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestCheckRan(t *testing.T) {
	t.Parallel()
	mine := []target{{name: "tools/b.go", mutants: 3}, {name: "packages/core/a.go", mutants: 2}}
	const (
		a        = "{root}/packages/core/a.go"
		b        = "{root}/tools/b.go"
		mismatch = "実行した変異が担当と違う（gomu が変異を作れずに飛ばした、最上位から実行したときのパスが .gomuignore の行に当たる、" +
			"git が引用する文字（\" や \\ など）が名前にある、コミットしていない変更がある、のどれか）:\n"
	)
	want := map[string]record{"packages/core/a.go": {Total: 2, NotViable: 1}, "tools/b.go": {Total: 3, Killed: 3}}
	tests := []struct {
		name, report string
		// 理由の始まり。空なら成功を求める
		wantErr string
	}{
		{name: "担当と同じ", report: reportJSON(fileJSON(a, 2, 0, 1), fileJSON(b, 3, 3, 0))},
		{name: "リンクを通したパス", report: reportJSON(fileJSON("{link}/packages/core/a.go", 2, 0, 1), fileJSON(b, 3, 3, 0))},
		{
			name: "対象にならなかったファイル", report: reportJSON(fileJSON(a, 2, 2, 0)),
			wantErr: mismatch + "  tools/b.go: 担当 3 件・実行した 0 件",
		},
		{
			name:    "担当でないファイル",
			report:  reportJSON(fileJSON(a, 2, 2, 0), fileJSON(b, 3, 3, 0), fileJSON("{root}/tools/c.go", 1, 1, 0)),
			wantErr: mismatch + "  tools/c.go: 担当 0 件・実行した 1 件",
		},
		{
			name: "変異の数が違う", report: reportJSON(fileJSON(a, 1, 1, 0), fileJSON(b, 4, 4, 0)),
			wantErr: mismatch + "  packages/core/a.go: 担当 2 件・実行した 1 件\n  tools/b.go: 担当 3 件・実行した 4 件",
		},
		{
			name: "最上位の外のファイル", report: reportJSON(fileJSON(a, 2, 2, 0), fileJSON(b, 3, 3, 0), fileJSON("/gone/x.go", 1, 1, 0)),
			wantErr: mismatch + "  /gone/x.go: 担当 0 件・実行した 1 件",
		},
		{name: "レポートが無い", wantErr: "対象になったファイルを確かめられない: open mutation-report.json: "},
		{name: "レポートを読めない", report: "{}", wantErr: "対象になったファイルを確かめられない: files が無い"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			for _, d := range []string{"packages/core", "tools"} {
				if err := os.MkdirAll(filepath.Join(f.root, filepath.FromSlash(d)), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			link := filepath.Join(t.TempDir(), "link")
			symlink(t, f.root, link)
			if tt.report != "" {
				report := strings.NewReplacer("{root}", f.root, "{link}", link).Replace(tt.report)
				writeFile(t, filepath.Join(f.root, jsonReportFile), report, 0o600)
			}
			r, _ := f.runner()
			ran, err := r.checkRan(mine)
			got := errString(err)
			checkScores(t, err, ran, want)
			if (got == "") != (tt.wantErr == "") || !strings.HasPrefix(got, tt.wantErr) {
				t.Errorf("checkRan() = %q, want %q", got, tt.wantErr)
			}
		})
	}
}

// 照らして違ったものは記録に残さないよう、数を返さない
func checkScores(t *testing.T, err error, got, want map[string]record) {
	t.Helper()
	if err != nil {
		want = nil
	}
	if !maps.Equal(got, want) {
		t.Errorf("実行した数 = %v, want %v", got, want)
	}
}

// すべてのシャードを実行すると、分けないときの対象が、ちょうど 1 度ずつ担当される
func TestShardsCoverAll(t *testing.T) {
	t.Parallel()
	everything := map[string]int{"packages/core/a.go": 1, "packages/core/b/b.go": 1, "tools/c.go": 1, "tools/d/d.go": 1}
	tests := []struct {
		name string
		// 差分版で HEAD が変えるもの。無ければ全体を実行する
		head  map[string]string
		total int
		want  map[string]int
	}{
		{name: "全体を 2 シャード", total: 2, want: everything},
		{name: "全体をファイルと同じシャード数", total: 4, want: everything},
		{name: "全体をファイルより多いシャード数", total: 5, want: everything},
		{
			name: "差分を 2 シャード", total: 2, want: map[string]int{"packages/core/a.go": 1, "tools/c.go": 1},
			head: map[string]string{
				"packages/core/a.go": "package x // 1\n", "packages/core/none.go": "package x // 1\n",
				"tools/c.go": "package y // 1\n", "tools/d/d_test.go": "package d // 1\n",
			},
		},
		{
			name: "消したファイルは対象にしない", total: 2, want: map[string]int{"tools/c.go": 1},
			head: map[string]string{"packages/core/b/b.go": "", "tools/c.go": "package y // 1\n"},
		},
		{name: "差分に Go が無い", total: 2, head: map[string]string{"README.md": "x\n"}, want: map[string]int{}},
		{
			name: ".gomuignore を変えたら全体", total: 4, want: everything,
			head: map[string]string{".gomuignore": "x\n", "tools/c.go": "package y // 1\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, g, base := shardFixture(t, tt.head)
			for name, content := range tt.head {
				if content == "" {
					delete(g.mutants, name)
				}
			}
			r, out := f.runner()
			r.command, r.outDir = g.mixed(f), filepath.Join(t.TempDir(), "out")
			runs := moduleRuns()
			if tt.head != nil {
				f.env["MUTATION_BASE"] = base
				resolved, pl, err := r.diffPlan(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				runs = gomuRuns(pl, resolved)
			}
			for i := range tt.total {
				// 前に手元で実行した履歴
				writeFile(t, filepath.Join(f.root, historyFile), "{}", 0o600)
				r.shard = shard{index: i + 1, total: tt.total}
				if failed := r.gomuShard(t.Context(), r.p.Steps(shardSteps), runs); failed != 0 {
					t.Errorf("%d 番目のシャードが落ちた: %s", i+1, out)
				}
			}
			if !maps.Equal(g.ran, tt.want) {
				t.Errorf("対象にしたもの = %v, want %v", g.ran, tt.want)
			}
			if !r.merge(t.Context()) {
				t.Errorf("突き合わせで落ちた: %s", out)
			}
		})
	}
}

func TestShardOutput(t *testing.T) {
	t.Parallel()
	split := preparedOut + "対象は 4 ファイル。シャードごとの変異の数: 6・7\n" +
		"シャード 2/2 の担当は 2 ファイル\n  tools/c.go (4)\n  packages/core/b/b.go (3)\n[4/5] OK " + splitTitle + "\n"
	const failed = "NG ミューテーションテストのゲートで落ちた\n"
	tests := []struct {
		name, part string
		// 空なら all
		sub string
		// 偽物の gomu の動きを変える
		edit     func(g *fakeGomu, cancel context.CancelFunc)
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{
			name: "担当を実行する", part: "2/2",
			wantOut: split + "report\n[5/5] OK gomu（シャード 2/2 の担当）\nOK ミューテーションテストのゲートを通った（シャード 2/2 の担当だけ）\n",
		},
		{
			name: "差分版", part: "1/2", sub: subDiff,
			wantOut: strings.ReplaceAll(preparedOut, "/5]", "/6]") + "[4/6] OK " + ignoreTitle +
				"\n対象は 1 ファイル。シャードごとの変異の数: 4・0\nシャード 1/2 の担当は 1 ファイル\n  tools/c.go (4)\n[5/6] OK " + splitTitle +
				"\nreport\n[6/6] OK gomu（シャード 1/2 の担当）\nOK ミューテーションテストのゲートを通った（シャード 1/2 の担当だけ）\n",
		},
		{
			name: "担当が無い", part: "5/5",
			wantOut: preparedOut + "対象は 4 ファイル。シャードごとの変異の数: 5・4・3・1・0\nシャード 5/5 の担当は 0 ファイル\n[4/5] OK " + splitTitle +
				"\nこのシャードの担当は無いので実行しない\n[5/5] OK gomu（シャード 5/5 の担当）\nOK ミューテーションテストのゲートを通った（シャード 5/5 の担当だけ）\n",
		},
		{
			name: "gomu が黙って飛ばしたら落とす", part: "2/2", edit: func(g *fakeGomu, _ context.CancelFunc) { g.skip = "tools/c.go" },
			wantCode: 1, wantOut: split + "report\n[5/5] NG gomu（シャード 2/2 の担当）\n",
			wantErr: "      実行した変異が担当と違う（gomu が変異を作れずに飛ばした、最上位から実行したときのパスが .gomuignore の行に当たる、" +
				"git が引用する文字（\" や \\ など）が名前にある、コミットしていない変更がある、のどれか）:\n" +
				"        tools/c.go: 担当 4 件・実行した 0 件\n" + failed,
		},
		{
			name: "gomu が落ちる", part: "2/2", edit: func(g *fakeGomu, _ context.CancelFunc) { g.runErr = commandtest.ErrExit },
			wantCode: 1, wantOut: split + "report\n[5/5] NG gomu（シャード 2/2 の担当）\n", wantErr: "      exit status 1\n" + failed,
		},
		{
			name: "実行している間に止められる", part: "2/2",
			edit:     func(g *fakeGomu, cancel context.CancelFunc) { g.beforeRun = cancel },
			wantCode: 1, wantOut: split + "report\n[5/5] OK gomu（シャード 2/2 の担当）\n", wantErr: "NG 止められた\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f, g, base := shardFixture(t, map[string]string{"tools/c.go": "package y // 1\n"})
			if tt.edit != nil {
				tt.edit(g, cancel)
			}
			f.effects = map[string]effect{installKey: installEffect}
			f.env["MUTATION_SHARD"], f.env["MUTATION_BASE"] = tt.part, base
			d := f.deps()
			d.command = g.mixed(f)
			var out, errOut bytes.Buffer
			sub := cmp.Or(tt.sub, "all")
			code := run(ctx, []string{sub}, d, ui.New(&out, &errOut, false), &out, &errOut)
			if code != tt.wantCode || out.String() != tt.wantOut || errOut.String() != tt.wantErr {
				t.Errorf("run(%s) = %d, 標準出力 %q, 標準エラー %q\nwant %d, %q, %q",
					sub, code, out.String(), errOut.String(), tt.wantCode, tt.wantOut, tt.wantErr)
			}
		})
	}
}

// シャードに分けられなければ gomu は実行しない
func TestShardCannotDivide(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		edit    func(g *fakeGomu)
		wantErr string
	}{
		{
			name: "dry-run が落ちる", edit: func(g *fakeGomu) { g.dryErr = commandtest.ErrExit },
			wantErr: "      gomu --dry-run: exit status 1\n",
		},
		{
			name: "モジュールの対象が 0 件なら読めていないとみなす",
			edit: func(g *fakeGomu) {
				delete(g.mutants, "tools/c.go")
				delete(g.mutants, "tools/d/d.go")
			},
			wantErr: "      tools: 対象のファイルを読めない\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, g, _ := shardFixture(t, nil)
			tt.edit(g)
			r, out := f.runner()
			r.command, r.shard = g.mixed(f), shard{index: 2, total: 2}
			failed := r.gomuShard(t.Context(), r.p.Steps(shardSteps), moduleRuns())
			if want := "[1/2] NG " + splitTitle + "\n" + tt.wantErr; failed != 1 || out.String() != want || len(g.ran) != 0 {
				t.Errorf("gomuShard() = %d, %q（実行した %v）, want 1, %q", failed, out, g.ran, want)
			}
		})
	}
}

// シャードに分けている間に止められたら gomu は実行しない
func TestShardCanceledBeforeRun(t *testing.T) {
	t.Parallel()
	f, g, _ := shardFixture(t, nil)
	r, out := f.runner()
	r.shard = shard{index: 1, total: 2}
	ctx, cancel := context.WithCancel(t.Context())
	r.command = func(ctx context.Context, c command.Call) (string, error) {
		cancel()

		return g.command(ctx, c)
	}
	if failed := r.gomuShard(ctx, r.p.Steps(shardSteps), moduleRuns()); failed != 0 || len(g.ran) != 0 {
		t.Errorf("gomuShard() = %d, 対象にしたもの %v\n%s", failed, g.ran, out)
	}
	if !strings.HasSuffix(out.String(), "[1/2] OK "+splitTitle+"\n") {
		t.Errorf("出力 %q", out)
	}
}

func TestMutantCountsCannotClear(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	writeFile(t, filepath.Join(f.root, historyFile, "x"), "", 0o600)
	r, _ := f.runner()
	if _, err := r.mutantCounts(t.Context(), gomuRun{rel: "."}); !strings.HasPrefix(errString(err), "前の結果を消せない: ") {
		t.Errorf("mutantCounts() = %v", err)
	}
	checkList(t, "呼んだもの", f.fake.Calls(), []string{goVersion})
}
