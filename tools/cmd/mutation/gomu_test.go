package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

// 1 ファイルのレポート
func fileJSON(path string, total, killed, notViable int) string {
	return `{"filePath":"` + path + `","totalMutants":` + strconv.Itoa(total) +
		`,"killedMutants":` + strconv.Itoa(killed) + `,"notViable":` + strconv.Itoa(notViable) + `}`
}

func reportJSON(files ...string) string {
	entries := make([]string, len(files))
	for i, f := range files {
		entries[i] = `"k` + strconv.Itoa(i) + `":` + f
	}

	return `{"totalMutants":1,"files":{` + strings.Join(entries, ",") + `}}`
}

// しきい値は killed×100 < 85×viable（viable = 全体 − not viable）で落とす
func TestLowFiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		report string
		want   []string
	}{
		{name: "ちょうど 85%", report: reportJSON(fileJSON("a.go", 20, 17, 0))},
		{name: "85% を 1 つ下回る", report: reportJSON(fileJSON("a.go", 20, 16, 0)), want: []string{"  a.go: 16/20"}},
		{name: "100%", report: reportJSON(fileJSON("a.go", 3, 3, 0))},
		{name: "0%", report: reportJSON(fileJSON("a.go", 3, 0, 0)), want: []string{"  a.go: 0/3"}},
		{name: "not viable を除くと 85%", report: reportJSON(fileJSON("a.go", 25, 17, 5))},
		{name: "not viable を除くと下回る", report: reportJSON(fileJSON("a.go", 25, 16, 5)), want: []string{"  a.go: 16/20"}},
		{name: "not viable を除くと 0 件", report: reportJSON(fileJSON("a.go", 4, 0, 4))},
		{name: "not viable を除くと 1 件で落ちる", report: reportJSON(fileJSON("a.go", 4, 0, 3)), want: []string{"  a.go: 0/1"}},
		{name: "not viable を除くと 1 件で通る", report: reportJSON(fileJSON("a.go", 4, 1, 3))},
		{
			name:   "落ちたファイルだけを名前の順に出す",
			report: reportJSON(fileJSON("b.go", 10, 1, 0), fileJSON("ok.go", 10, 9, 0), fileJSON("a.go", 10, 8, 0)),
			want:   []string{"  b.go: 1/10", "  a.go: 8/10"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files, err := parseReport([]byte(tt.report))
			if err != nil {
				t.Fatal(err)
			}
			checkList(t, "lowFiles", lowFiles(files), tt.want)
		})
	}
}

func TestParseReport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, report string
		wantFiles    int
		// 理由の始まり（json の文言は Go の版で変わるので後ろは見ない）。空なら成功を求める
		wantErr string
	}{
		{name: "files が 0 件", report: `{"files":{}}`},
		{name: "files が 2 件", report: reportJSON(fileJSON("a.go", 1, 1, 0), fileJSON("b.go", 1, 1, 0)), wantFiles: 2},
		{name: "前後に空白", report: " \n{\"files\": \n {}}\n"},
		{name: "空", report: "", wantErr: "JSON でない: "},
		{name: "JSON でない", report: "x", wantErr: "JSON でない: "},
		{name: "後ろに続きがある", report: `{"files":{}}{}`, wantErr: "JSON でない: "},
		{name: "files が無い", report: `{}`, wantErr: "files が無い"},
		{name: "null", report: `null`, wantErr: "files が無い"},
		{name: "files が null", report: `{"files":null}`, wantErr: "files が無い"},
		{name: "files が配列", report: `{"files":[]}`, wantErr: "files が無い"},
		{name: "最上位が配列", report: `[]`, wantErr: "JSON でない: json: cannot unmarshal array"},
		{
			name: "ファイルが数でない", report: `{"files":{"a":{"totalMutants":"1"}}}`,
			wantErr: "files を読めない: json: cannot unmarshal string",
		},
		{
			name: "全体が無い", report: `{"files":{"a":{"killedMutants":1,"notViable":0}}}`,
			wantErr: "totalMutants・killedMutants・notViable が無い: a",
		},
		{
			name: "killed が無い", report: `{"files":{"a":{"totalMutants":1,"notViable":0}}}`,
			wantErr: "totalMutants・killedMutants・notViable が無い: a",
		},
		{
			name: "not viable が無い", report: `{"files":{"a":{"totalMutants":1,"killedMutants":0}}}`,
			wantErr: "totalMutants・killedMutants・notViable が無い: a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files, err := parseReport([]byte(tt.report))
			gotErr := errString(err)
			if (err == nil) != (tt.wantErr == "") || !strings.HasPrefix(gotErr, tt.wantErr) || len(files) != tt.wantFiles {
				t.Errorf("parseReport(%q) = %d 件, %v, want %d 件, %q", tt.report, len(files), err, tt.wantFiles, tt.wantErr)
			}
		})
	}
}

func TestGomuIn(t *testing.T) {
	t.Parallel()
	low := reportJSON(fileJSON("a.go", 10, 1, 0))
	tests := []struct {
		name string
		// gomu が書くレポート。空なら書かない
		text, report string
		// gomu の終了
		gomuErr error
		// 流す前に残っている前の結果
		stale     bool
		wantWrote bool
		wantOut   string
		wantProbs []string
	}{
		{name: "対象が無くレポートを書かない"},
		{
			name: "通る", text: "report\n", report: reportJSON(fileJSON("a.go", 1, 1, 0)),
			wantWrote: true, wantOut: "report\n",
		},
		{
			name: "変異が 0 件", text: "report\n", report: `{"files":{}}`,
			wantWrote: true, wantOut: "report\n変異が 0 件だったので、ファイルごとの点は確かめない\n",
		},
		{
			name: "ファイルごとの点が下回る", text: "report\n", report: low,
			wantWrote: true, wantOut: "report\n",
			wantProbs: []string{"ファイルごとの点がしきい値 85% を下回る（killed/viable）:\n  a.go: 1/10"},
		},
		{
			name: "gomu が落ちてもレポートを出して点も確かめる", text: "report\n", report: low, gomuErr: commandtest.ErrExit,
			wantWrote: true, wantOut: "report\n",
			wantProbs: []string{"exit status 1", "ファイルごとの点がしきい値 85% を下回る（killed/viable）:\n  a.go: 1/10"},
		},
		{
			name: "json が無い", text: "report\n",
			wantWrote: true, wantOut: "report\n",
			wantProbs: []string{"mutation-report.json が無く、ファイルごとの点を確かめられない"},
		},
		{
			name: "json だけ", report: low,
			wantProbs: []string{"ファイルごとの点がしきい値 85% を下回る（killed/viable）:\n  a.go: 1/10"},
		},
		{
			name: "json を読めない", text: "report\n", report: "{}",
			wantWrote: true, wantOut: "report\n",
			wantProbs: []string{"mutation-report.json からファイルごとの点を読めない: files が無い"},
		},
		{name: "gomu が落ちてレポートが無い", gomuErr: commandtest.ErrExit, wantProbs: []string{"exit status 1"}},
		{name: "前の結果は消してから流す", stale: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			key := gomuKey("packages/core", " --base-sha abc")
			f := newFixture(t, map[string]reply{key: {Err: tt.gomuErr}},
				map[string]effect{key: writeReports(tt.text, tt.report)})
			if tt.stale {
				writeReports("x", "x")(t, f.root)
				writeFile(t, filepath.Join(f.root, "packages", "core", historyFile), "x", 0o600)
			}
			r, out := f.runner()
			wrote, problems := r.gomuIn(t.Context(), "packages/core", "--base-sha", "abc")
			if wrote != tt.wantWrote || out.String() != tt.wantOut || !slices.Equal(problems, tt.wantProbs) {
				t.Errorf("gomuIn() = %v, %q, 出力 %q, want %v, %q, %q", wrote, problems, out.String(),
					tt.wantWrote, tt.wantProbs, tt.wantOut)
			}
			checkList(t, "呼んだもの", f.fake.Calls(), []string{goVersion, key})
		})
	}
}

// gomu が packages/core に書くレポート。空なら書かない
func writeReports(text, report string) effect {
	return func(t *testing.T, root string) {
		t.Helper()
		for name, content := range map[string]string{textReportFile: text, jsonReportFile: report} {
			if content != "" {
				writeFile(t, filepath.Join(root, "packages", "core", name), content, 0o600)
			}
		}
	}
}

// 前の結果を消せないと gomu を流さない
func TestGomuInCannotRemove(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	writeFile(t, filepath.Join(f.root, "packages", "core", jsonReportFile, "x"), "", 0o600)
	r, _ := f.runner()
	wrote, problems := r.gomuIn(t.Context(), "packages/core")
	if wrote || len(problems) != 1 || !strings.HasPrefix(problems[0], "前の結果を消せない: ") {
		t.Errorf("gomuIn() = %v, %q", wrote, problems)
	}
	checkList(t, "呼んだもの", f.fake.Calls(), []string{goVersion})
}

func TestInstallGomu(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		err     error
		perm    os.FileMode
		dir     bool
		want    []string
		wantSet bool
	}{
		{name: "入る", perm: 0o700, wantSet: true},
		{name: "所有者だけが動かせる", perm: 0o100, wantSet: true},
		{name: "ほかの人だけが動かせる", perm: 0o601, wantSet: true},
		{name: "go install が落ちる", err: commandtest.ErrExit, want: []string{"exit status 1"}},
		{name: "置かれない", want: []string{"入れた gomu を動かせない: {tmp}/bin/gomu"}},
		{name: "動かせない", perm: 0o600, want: []string{"入れた gomu を動かせない: {tmp}/bin/gomu"}},
		{name: "ディレクトリ", dir: true, want: []string{"入れた gomu を動かせない: {tmp}/bin/gomu"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			effects := map[string]effect{installKey: func(t *testing.T, root string) {
				t.Helper()
				p := filepath.Join(root, "tmp", "bin", "gomu")
				switch {
				case tt.dir:
					if err := os.MkdirAll(p, 0o700); err != nil {
						t.Fatal(err)
					}
				case tt.perm != 0:
					writeFile(t, p, "", tt.perm)
				default:
				}
			}}
			f := newFixture(t, map[string]reply{installKey: {Err: tt.err}}, effects)
			r, _ := f.runner()
			r.gomu = ""
			got := r.installGomu(t.Context())
			for i := range got {
				got[i] = strings.ReplaceAll(got[i], r.tmp, "{tmp}")
			}
			checkList(t, "installGomu", got, tt.want)
			if (r.gomu != "") != tt.wantSet {
				t.Errorf("gomu = %q", r.gomu)
			}
			checkList(t, "呼んだもの", f.fake.Calls(), []string{goVersion, installKey})
		})
	}
}

func TestTestModules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		replies map[string]reply
		want    []string
	}{
		{name: "通る"},
		{
			name:    "落ちても両方流す",
			replies: map[string]reply{testCoreKey: {Err: commandtest.ErrExit}, testToolsKey: {Err: commandtest.ErrExit}},
			want:    []string{"packages/core: exit status 1", "tools: exit status 1"},
		},
		{
			name: "tools だけ落ちる", replies: map[string]reply{testToolsKey: {Err: commandtest.ErrExit}},
			want: []string{"tools: exit status 1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, nil)
			r, _ := f.runner()
			checkList(t, "testModules", r.testModules(t.Context()), tt.want)
			checkList(t, "呼んだもの", f.fake.Calls(), []string{goVersion, goFlagsKey, testCoreKey, testToolsKey})
		})
	}
}

func TestLimitTests(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		reply reply
		// limit を置く所にディレクトリがある
		blocked bool
		want    string
		// エラーの始まり。空なら成功を求める
		wantErr string
	}{
		{name: "手元の GOFLAGS が無い", reply: reply{Out: "\n"}, want: testFlags},
		{name: "手元の GOFLAGS に足す", reply: reply{Out: "-mod=mod -v\n"}, want: "-mod=mod -v " + testFlags},
		{name: "GOFLAGS を読めない", reply: reply{Err: commandtest.ErrExit}, wantErr: "GOFLAGS を読めない: exit status 1"},
		{name: "スクリプトを置けない", blocked: true, wantErr: "テストの上限を決めるスクリプトを置けない: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, map[string]reply{goFlagsKey: tt.reply}, nil)
			r, _ := f.runner()
			r.goFlags = ""
			if tt.blocked {
				writeFile(t, filepath.Join(r.tmp, "limit", "x"), "", 0o600)
			}
			err := r.limitTests(t.Context())
			if got := errString(err); (got == "") != (tt.wantErr == "") || !strings.HasPrefix(got, tt.wantErr) {
				t.Fatalf("limitTests() = %v, want %q", err, tt.wantErr)
			}
			if want := strings.ReplaceAll(tt.want, "{root}", f.root); r.goFlags != want {
				t.Errorf("GOFLAGS = %q, want %q", r.goFlags, want)
			}
		})
	}
}

// -exec で渡されたテストを、引数と終わり方を変えずに起こす
func TestLimitScript(t *testing.T) {
	t.Parallel()
	f := newFixture(t, nil, nil)
	r, _ := f.runner()
	if err := r.limitTests(t.Context()); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), "sh", filepath.Join(r.tmp, "limit"),
		"sh", "-c", `echo "$1|$(ulimit -v)"; exit 3`, "x", "a b").Output()
	limit := "3145728"
	if runtime.GOOS == "darwin" {
		limit = "unlimited"
	}
	if got, want := string(out), "a b|"+limit+"\n"; got != want || errString(err) != "exit status 3" {
		t.Errorf("limit = %q, %v, want %q, exit status 3", got, err, want)
	}
}

func TestDryRun(t *testing.T) {
	t.Parallel()
	const key = "packages/core: " + gomuEnvKey + " " + gomuBin + " run . --dry-run --incremental=false --include-generated"
	tests := []struct {
		name    string
		out     string
		err     error
		want    []string
		wantErr string
	}{
		{
			name: "ファイルの行だけを読む",
			out: "Dry run: analyzing 3 file(s)\n\na.go (2 mutants)\n  L1:2  x  y\n\nb/c d.go (10 mutants)\n" +
				"e.go (error: x)\n(3 mutants)\nf.go ( mutants)\ng.go (1 mutants) \nh.go (1 mutant)\nTotal: 3 mutant(s)\n",
			want: []string{"a.go", "b/c d.go", "f.go"},
		},
		{name: "無い", out: "Dry run: no files to analyze\n"},
		{name: "落ちる", err: commandtest.ErrExit, wantErr: "gomu --dry-run: exit status 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, map[string]reply{key: {Out: tt.out, Err: tt.err}}, nil)
			r, _ := f.runner()
			got, err := r.dryRun(t.Context(), filepath.Join(f.root, "packages", "core"), includeGenerated)
			if errString(err) != tt.wantErr {
				t.Errorf("dryRun() = %v, want %q", err, tt.wantErr)
			}
			var names []string
			for k := range got {
				names = append(names, k)
			}
			slices.Sort(names)
			checkList(t, "dryRun", names, tt.want)
		})
	}
}
