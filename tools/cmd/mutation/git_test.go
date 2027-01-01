package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestSplitNUL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, out string
		want      []string
	}{
		{name: "空"},
		{name: "1 つ", out: "a\x00", want: []string{"a"}},
		{name: "2 つ", out: "a\x00b c\x00", want: []string{"a", "b c"}},
		{name: "改行を含む", out: "a\nb\x00", want: []string{"a\nb"}},
		{name: "最後に NUL が無い", out: "a\x00b", want: []string{"a", "b"}},
		{name: "空の名前", out: "\x00", want: []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkList(t, "splitNUL", splitNUL(tt.out), tt.want)
		})
	}
}

const meta = ":100644 100644 0123456789abcdef 0123456789abcdef R095"

func TestParseRenames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, out string
		want      map[string]string
		wantErr   string
	}{
		{name: "移動が無い", want: map[string]string{}},
		{name: "1 つ", out: meta + "\x00a.go\x00b/a.go\x00", want: map[string]string{"b/a.go": "a.go"}},
		{
			name: "2 つ", out: meta + "\x00a.go\x00b/a.go\x00" + ":100755 100644 aa bb R100\x00c d\x00e f\x00",
			want: map[string]string{"b/a.go": "a.go", "e f": "c d"},
		},
		{name: "対が揃わない", out: meta + "\x00a.go\x00", wantErr: "MUTATION_BASE から HEAD への移動を読めない: 移動の対が揃わない"},
		{name: "4 つ", out: meta + "\x00a\x00b\x00c\x00", wantErr: "MUTATION_BASE から HEAD への移動を読めない: 移動の対が揃わない"},
		{
			name: "移動でない", out: ":100644 100644 aa bb M\x00a\x00b\x00",
			wantErr: "MUTATION_BASE から HEAD への移動を読めない: \":100644 100644 aa bb M\"",
		},
		{
			name: "点が無い", out: ":100644 100644 aa bb R\x00a\x00b\x00",
			wantErr: "MUTATION_BASE から HEAD への移動を読めない: \":100644 100644 aa bb R\"",
		},
		{
			name: "先頭に : が無い", out: "100644 100644 aa bb R090\x00a\x00b\x00",
			wantErr: "MUTATION_BASE から HEAD への移動を読めない: \"100644 100644 aa bb R090\"",
		},
		{
			name: "後ろに続く", out: meta + " x\x00a\x00b\x00",
			wantErr: "MUTATION_BASE から HEAD への移動を読めない: \"" + meta + " x\"",
		},
		{
			name: "前に続く", out: "x" + meta + "\x00a\x00b\x00",
			wantErr: "MUTATION_BASE から HEAD への移動を読めない: \"x" + meta + "\"",
		},
		{
			name: "名前が先", out: "a\x00" + meta + "\x00b\x00",
			wantErr: "MUTATION_BASE から HEAD への移動を読めない: \"a\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseRenames(tt.out)
			if errString(err) != tt.wantErr || !maps.Equal(got, tt.want) {
				t.Errorf("parseRenames(%q) = %v, %v, want %v, %q", tt.out, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

const (
	revParse = ": git rev-parse --verify --quiet --end-of-options main^{commit}"
	lsBase   = ": git ls-tree -r -z --name-only abc"
	lsHead   = ": git ls-tree -r -z --name-only HEAD"
	lsTree   = ": git ls-tree -r -z HEAD"
	diffKey  = ": git diff -z --no-renames --name-only abc HEAD"
	renKey   = ": git diff -z --raw --no-abbrev -M90% --diff-filter=R abc HEAD"
)

func TestResolveBase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		r       reply
		want    string
		wantErr string
	}{
		{name: "コミット", r: reply{Out: "abc\n"}, want: "abc"},
		{name: "無い", r: reply{Err: commandtest.ErrExit}, wantErr: "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main"},
		{name: "空", r: reply{Out: "\n"}, wantErr: "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, map[string]reply{revParse: tt.r}, nil)
			r, _ := f.runner()
			got, err := r.resolveBase(t.Context(), "main")
			if got != tt.want || errString(err) != tt.wantErr {
				t.Errorf("resolveBase() = %q, %v, want %q, %q", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestNoNewlineNamesFake(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		replies   map[string]reply
		wantCalls []string
		wantErr   string
	}{
		{name: "どちらにも無い", replies: map[string]reply{lsBase: {Out: "a\x00b c\x00"}, lsHead: {Out: "a\x00"}},
			wantCalls: []string{lsBase, lsHead}},
		{
			name: "base にある", replies: map[string]reply{lsBase: {Out: "a\x00b\nc\x00"}},
			wantCalls: []string{lsBase},
			wantErr:   "abc の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない: \"b\\nc\"",
		},
		{
			name: "HEAD にある", replies: map[string]reply{lsHead: {Out: "\n\x00"}},
			wantCalls: []string{lsBase, lsHead},
			wantErr:   "HEAD の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない: \"\\n\"",
		},
		{
			name: "base を読めない", replies: map[string]reply{lsBase: {Err: commandtest.ErrExit}},
			wantCalls: []string{lsBase}, wantErr: "abc の木のファイル名を読めない: exit status 1",
		},
		{
			name: "HEAD を読めない", replies: map[string]reply{lsHead: {Err: commandtest.ErrExit}},
			wantCalls: []string{lsBase, lsHead}, wantErr: "HEAD の木のファイル名を読めない: exit status 1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, nil)
			r, _ := f.runner()
			err := r.noNewlineNames(t.Context(), "abc")
			if errString(err) != tt.wantErr {
				t.Errorf("noNewlineNames() = %v, want %q", err, tt.wantErr)
			}
			checkList(t, "呼んだもの", f.fake.Calls()[1:], tt.wantCalls)
		})
	}
}

func TestDiffNamesAndRenamesFail(t *testing.T) {
	t.Parallel()
	f := newFixture(t, map[string]reply{diffKey: {Err: commandtest.ErrExit}, renKey: {Err: commandtest.ErrExit}}, nil)
	r, _ := f.runner()
	if _, err := r.diffNames(t.Context(), "abc"); errString(err) != "MUTATION_BASE からの差分のファイルを読めない: exit status 1" {
		t.Errorf("diffNames() = %v", err)
	}
	if _, err := r.renames(t.Context(), "abc"); errString(err) != "MUTATION_BASE から HEAD への移動を読めない: exit status 1" {
		t.Errorf("renames() = %v", err)
	}
}

// git を本物で流す。手元の設定（diff.renames など）が効かないようにする
func gitEnv() []string {
	return append(command.WithoutGitEnv(os.Environ()),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.com", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.com")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

// files を書いて（空の中身は消して）コミットし、そのコミットを返す
func commit(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if files[name] == "" {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}

			continue
		}
		writeFile(t, p, files[name], 0o600)
	}
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "x")

	return git(t, root, "rev-parse", "HEAD")
}

// 最上位に本物の git のリポジトリを作り、runner は git だけを本物で起こす
func gitRunner(t *testing.T) (*runner, string) {
	t.Helper()
	f := newFixture(t, nil, nil)
	git(t, f.root, "init", "-q")
	r, _ := f.runner()
	r.command = command.New(gitEnv(), nil, nil)

	return r, f.root
}

// 100 行のうち changed 行だけを変える前と後の中身。行の長さを揃え、似ている割合を行の数で決める
func lines(changed int) [2]string {
	const n = 100
	before, after := make([]string, 0, n), make([]string, 0, n)
	for i := range n {
		id := string(rune('A'+i/26)) + string(rune('a'+i%26))
		before = append(before, "line xxxxxxxxxx"+id)
		if i < changed {
			after = append(after, "LINE yyyyyyyyyy"+id)
		} else {
			after = append(after, "line xxxxxxxxxx"+id)
		}
	}

	return [2]string{strings.Join(before, "\n") + "\n", strings.Join(after, "\n") + "\n"}
}

// 中身の 9 割以上が同じものだけを移動と見る
func TestRenamesWithGit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		changed int
		want    map[string]string
	}{
		{name: "同じ中身", changed: 0, want: map[string]string{"b/new.go": "a/old.go"}},
		{name: "9 割が同じ", changed: 10, want: map[string]string{"b/new.go": "a/old.go"}},
		{name: "9 割に 1 行足りない", changed: 11, want: map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, root := gitRunner(t)
			content := lines(tt.changed)
			base := commit(t, root, map[string]string{"a/old.go": content[0]})
			commit(t, root, map[string]string{"a/old.go": "", "b/new.go": content[1]})
			got, err := r.renames(t.Context(), base)
			if err != nil || !maps.Equal(got, tt.want) {
				t.Errorf("renames() = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

// 改行を含む名前は base か HEAD の木のどちらにあっても止める。改行でない制御文字は通す
func TestNoNewlineNamesWithGit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		base, head map[string]string
		wantErr    string
	}{
		{name: "無い", base: map[string]string{"a.go": "x"}, head: map[string]string{"b.go": "x"}},
		{name: "復帰とタブは通す", base: map[string]string{"a\r.go": "x"}, head: map[string]string{"b\t.go": "x"}},
		{
			name: "base にだけある", base: map[string]string{"a\n.go": "x"}, head: map[string]string{"a\n.go": ""},
			wantErr: "{base} の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない: \"a\\n.go\"",
		},
		{
			name: "HEAD にだけある", base: map[string]string{"a.go": "x"}, head: map[string]string{"d\n/a.go": "x"},
			wantErr: "HEAD の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない: \"d\\n/a.go\"",
		},
		{
			name: "末尾が改行", base: map[string]string{"a.go": "x"}, head: map[string]string{"a.go\n": "x"},
			wantErr: "HEAD の木に改行を含むファイル名があり、移動や門から外れたファイルを名前で突き合わせられない: \"a.go\\n\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, root := gitRunner(t)
			base := commit(t, root, tt.base)
			commit(t, root, tt.head)
			err := r.noNewlineNames(t.Context(), base)
			if got := strings.ReplaceAll(errString(err), base, "{base}"); got != tt.wantErr {
				t.Errorf("noNewlineNames() = %q, want %q", got, tt.wantErr)
			}
		})
	}
}

// 手元の index と作業ツリーを変えずに、HEAD との差がちょうど渡したファイルになる木を作る
func TestTreeWithout(t *testing.T) {
	t.Parallel()
	r, root := gitRunner(t)
	commit(t, root, map[string]string{"a.go": "x", "b/c.go": "x", "b/日本 語.go": "x", ":d.go": "x"})
	writeFile(t, filepath.Join(root, "staged.go"), "x", 0o600)
	git(t, root, "add", "staged.go")
	before := git(t, root, "status", "--porcelain", "--untracked-files=no")
	tree, err := r.treeWithout(t.Context(), []target{{name: "b/日本 語.go"}, {name: ":d.go"}, {name: "missing.go"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "A\x00:d.go\x00A\x00b/日本 語.go\x00"
	if got := git(t, root, "diff", "-z", "--name-status", tree, "HEAD"); got != want {
		t.Errorf("HEAD との差 = %q, want %q", got, want)
	}
	if after := git(t, root, "status", "--porcelain", "--untracked-files=no"); after != before {
		t.Errorf("手元の index が変わった: %q, want %q", after, before)
	}
}

func TestTreeWithoutFail(t *testing.T) {
	t.Parallel()
	r, _ := gitRunner(t)
	if tree, err := r.treeWithout(t.Context(), []target{{name: "a.go"}}); tree != "" ||
		!strings.HasPrefix(errString(err), "HEAD から担当のファイルを除いた木を作れない: ") {
		t.Errorf("コミットが無いときの treeWithout() = %q, %v", tree, err)
	}
}
