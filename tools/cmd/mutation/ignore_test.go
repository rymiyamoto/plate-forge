package main

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
	"github.com/rymiyamoto/plate-forge/tools/internal/commandtest"
)

func TestBaseIgnores(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, out string
		want      []string
		wantErr   string
	}{
		{name: "無い", out: "100644 blob aa\ta.go\x00"},
		{
			name: "通常のファイルと実行できるファイル",
			out:  "100644 blob aa\t.gomuignore\x00100755 blob bb\tx/.gomuignore\x00100644 blob cc\tx/a.gomuignore\x00",
			want: []string{".gomuignore", "x/.gomuignore"},
		},
		{
			name: "シンボリックリンク", out: "120000 blob aa\tx/.gomuignore\x00",
			wantErr: "base の x/.gomuignore が通常のファイルでない（mode 120000）",
		},
		{name: "サブモジュール", out: "160000 commit aa\t.gomuignore\x00", wantErr: "base の .gomuignore が通常のファイルでない（mode 160000）"},
		{name: "形が違う", out: "100644 blob aa .gomuignore\x00", wantErr: "base の木を読めない: \"100644 blob aa .gomuignore\""},
		{name: "名前にタブ", out: "100644 blob aa\tx\t/.gomuignore\x00", want: []string{"x\t/.gomuignore"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := baseIgnores(tt.out)
			if errString(err) != tt.wantErr {
				t.Errorf("baseIgnores() = %v, want %q", err, tt.wantErr)
			}
			checkList(t, "baseIgnores", got, tt.want)
		})
	}
}

func symlink(t *testing.T, target, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

func TestNoLinkUnder(t *testing.T) {
	t.Parallel()
	tree := t.TempDir()
	writeFile(t, filepath.Join(tree, "a", "b", "c"), "", 0o600)
	symlink(t, "a", filepath.Join(tree, "l"))
	symlink(t, "b", filepath.Join(tree, "a", "m"))
	symlink(t, "gone", filepath.Join(tree, "a", "broken"))
	tests := []struct {
		rel, wantErr string
	}{
		{rel: "."},
		{rel: "a"},
		{rel: "a/b/c"},
		{rel: "a/missing/x"},
		{rel: "l", wantErr: "{tree}/l がシンボリックリンクなので比べられない"},
		{rel: "l/b", wantErr: "{tree}/l がシンボリックリンクなので比べられない"},
		{rel: "a/m", wantErr: "{tree}/a/m がシンボリックリンクなので比べられない"},
		{rel: "a/broken/x", wantErr: "{tree}/a/broken がシンボリックリンクなので比べられない"},
	}
	for _, tt := range tests {
		t.Run(tt.rel, func(t *testing.T) {
			t.Parallel()
			got := strings.ReplaceAll(errString(noLinkUnder(tree, tt.rel)), tree, "{tree}")
			if got != tt.wantErr {
				t.Errorf("noLinkUnder(%q) = %q, want %q", tt.rel, got, tt.wantErr)
			}
		})
	}
}

func TestIgnoreFilesOnDisk(t *testing.T) {
	t.Parallel()
	tree := t.TempDir()
	writeFile(t, filepath.Join(tree, ignoreFile), "", 0o600)
	writeFile(t, filepath.Join(tree, "a", ignoreFile), "", 0o600)
	writeFile(t, filepath.Join(tree, "a", "x"+ignoreFile), "", 0o600)
	writeFile(t, filepath.Join(tree, "d", ignoreFile, "x"), "", 0o600)
	symlink(t, "../.gomuignore", filepath.Join(tree, "b", ignoreFile))
	symlink(t, "a", filepath.Join(tree, "link"))
	odd, err := walkIgnores(tree, func(d os.DirEntry) bool { return !d.Type().IsRegular() })
	if err != nil {
		t.Fatal(err)
	}
	checkList(t, "通常のファイルでないもの", odd, []string{"b/.gomuignore", "d/.gomuignore"})
	if rmErr := removeIgnores(tree); rmErr != nil {
		t.Fatal(rmErr)
	}
	left, err := walkIgnores(tree, func(os.DirEntry) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	checkList(t, "消したあと", left, []string{"b/.gomuignore", "d/.gomuignore"})
	if _, err := os.Stat(filepath.Join(tree, "a", "x"+ignoreFile)); err != nil {
		t.Errorf("名前の違うファイルまで消した: %v", err)
	}
	if _, err := walkIgnores(filepath.Join(tree, "missing"), func(os.DirEntry) bool { return true }); err == nil {
		t.Error("無い木を探せた")
	}
}

func TestPathHelpers(t *testing.T) {
	t.Parallel()
	t.Run("compareDirs", func(t *testing.T) {
		t.Parallel()
		checkList(t, "変えた .gomuignore が無い", compareDirs(nil), []string{".", "packages/core", "tools"})
		checkList(t, "重なりは 1 度だけ", compareDirs([]string{"packages/core/a", "tools", "packages/core/a"}),
			[]string{".", "packages/core", "tools", "packages/core/a"})
	})
	t.Run("relTo", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct{ d, p, want string }{
			{d: ".", p: "a/b", want: "a/b"},
			{d: "a", p: "a/b", want: "b"},
			{d: "a", p: "ab/c"},
			{d: "a", p: "a"},
			{d: "a/b", p: "a/b/c/d", want: "c/d"},
		} {
			if got := relTo(tt.d, tt.p); got != tt.want {
				t.Errorf("relTo(%q, %q) = %q, want %q", tt.d, tt.p, got, tt.want)
			}
		}
	})
	t.Run("moduleRoot", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			d    string
			want runDir
			ok   bool
		}{
			{d: ".", want: runDir{root: "."}, ok: true},
			{d: "packages/core", want: runDir{root: "packages/core"}, ok: true},
			{d: "tools", want: runDir{root: "tools"}, ok: true},
			{d: "packages/core/a/b", want: runDir{root: "packages/core", sub: "a/b"}, ok: true},
			{d: "tools/cmd", want: runDir{root: "tools", sub: "cmd"}, ok: true},
			{d: "apps"},
			{d: "packages/coreX/a"},
		} {
			if got, ok := moduleRoot(tt.d); got != tt.want || ok != tt.ok {
				t.Errorf("moduleRoot(%q) = %+v, %v, want %+v, %v", tt.d, got, ok, tt.want, tt.ok)
			}
		}
	})
	t.Run("baseModuleRoot", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			db, u, want string
			ok          bool
		}{
			{db: "old", want: "old", ok: true},
			{db: ".", want: ".", ok: true},
			{db: "cmd", u: "cmd", want: ".", ok: true},
			{db: "old/cmd/x", u: "cmd/x", want: "old", ok: true},
			{db: "old/xcmd", u: "cmd"},
			{db: "old", u: "cmd"},
		} {
			if got, ok := baseModuleRoot(tt.db, tt.u); ok != tt.ok || ok && got != tt.want {
				t.Errorf("baseModuleRoot(%q, %q) = %q, %v, want %q, %v", tt.db, tt.u, got, ok, tt.want, tt.ok)
			}
		}
	})
}

// 木の下に go.mod を置くかシンボリックリンクにする
type goMods struct {
	// 木（h か g）からの go.mod のあるディレクトリ
	files, links []string
}

func treeChecker(t *testing.T, r *runner, mods map[string]goMods) *ignoreChecker {
	t.Helper()
	tr := trees{
		h: filepath.Join(r.tmp, "h"), b: filepath.Join(r.tmp, "b"),
		g: filepath.Join(r.tmp, "g"), g0: filepath.Join(r.tmp, "g0"),
	}
	for tree, m := range mods {
		for _, d := range m.files {
			writeFile(t, filepath.Join(r.tmp, tree, d, "go.mod"), "", 0o600)
		}
		for _, d := range m.links {
			writeFile(t, filepath.Join(r.tmp, tree, d, "real.mod"), "", 0o600)
			symlink(t, "real.mod", filepath.Join(r.tmp, tree, d, "go.mod"))
		}
	}

	return &ignoreChecker{r: r, t: tr, moved: map[string]string{}, baseLists: map[string]baseList{}}
}

// モジュールの根を移したときだけ、移る前の根の下の同じ場所で base を流す
func TestMovedRootDir(t *testing.T) {
	t.Parallel()
	moved := map[string]goMods{"g": {files: []string{"old"}}, "h": {files: []string{"packages/core"}}}
	tests := []struct {
		name    string
		d, x, o string
		mods    map[string]goMods
		want    string
	}{
		{name: "根を移した", d: "packages/core", x: "a/b.go", o: "old/a/b.go", mods: moved, want: "old"},
		{name: "根の下の場所", d: "packages/core/a", x: "b.go", o: "old/a/b.go", mods: moved, want: "old/a"},
		{
			name: "最上位から根へ", d: "packages/core", x: "b.go", o: "b.go",
			mods: map[string]goMods{"g": {files: []string{"."}}, "h": {files: []string{"packages/core"}}}, want: ".",
		},
		{name: "相対パスが違う", d: "packages/core", x: "a/b.go", o: "old/c/b.go", mods: moved},
		{name: "相対パスの前が同じだけ", d: "packages/core", x: "b.go", o: "old/ab.go", mods: moved},
		{name: "根の下の場所が違う", d: "packages/core/a", x: "b.go", o: "old/c/b.go", mods: moved},
		{name: "門に掛けるモジュールの外", d: "apps", x: "b.go", o: "old/b.go", mods: moved},
		{
			name: "移る前の根が HEAD にもある", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{"g": {files: []string{"old"}}, "h": {files: []string{"packages/core", "old"}}},
		},
		{
			name: "移る前の根が HEAD ではリンク", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{
				"g": {files: []string{"old"}}, "h": {files: []string{"packages/core"}, links: []string{"old"}},
			},
		},
		{
			name: "移る前の根の go.mod が base でリンク", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{"g": {links: []string{"old"}}, "h": {files: []string{"packages/core"}}},
		},
		{
			name: "移った先の根が base にもある", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{"g": {files: []string{"old", "packages/core"}}, "h": {files: []string{"packages/core"}}},
		},
		{
			name: "移った先の根が base ではリンク", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{
				"g": {files: []string{"old"}, links: []string{"packages/core"}}, "h": {files: []string{"packages/core"}},
			},
		},
		{
			name: "移った先の根の go.mod が HEAD でリンク", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{"g": {files: []string{"old"}}, "h": {links: []string{"packages/core"}}},
		},
		{name: "移る前の根が base に無い", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{"h": {files: []string{"packages/core"}}}},
		{name: "移った先の根が HEAD に無い", d: "packages/core", x: "b.go", o: "old/b.go",
			mods: map[string]goMods{"g": {files: []string{"old"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, _ := newFixture(t, nil, nil).runner()
			c := treeChecker(t, r, tt.mods)
			if got := c.movedRootDir(tt.d, tt.x, tt.o); got != tt.want {
				t.Errorf("movedRootDir(%q, %q, %q) = %q, want %q", tt.d, tt.x, tt.o, got, tt.want)
			}
		})
	}
}

// tree の d で流す dry-run の呼び出しと、その答え
// flag は gomu に足すフラグ（空か --include-generated）
func dry(tree, d, flag string, files ...string) (string, reply) {
	dir := "tmp/" + tree
	if d != "." {
		dir += "/" + d
	}
	key := strings.TrimSuffix(dir+": "+tmpEnv+" "+gomuBin+" run . --dry-run --incremental=false "+flag, " ")
	out := make([]string, 0, 1+3*len(files))
	out = append(out, "Dry run: analyzing")
	for _, f := range files {
		out = append(out, "", f+" (1 mutants)", "  L1:1  x  y")
	}

	return key, reply{Out: strings.Join(out, "\n") + "\n"}
}

func replies(pairs ...func() (string, reply)) map[string]reply {
	m := map[string]reply{}
	for _, p := range pairs {
		k, v := p()
		m[k] = v
	}

	return m
}

func dr(tree, d, flag string, files ...string) func() (string, reply) {
	return func() (string, reply) { return dry(tree, d, flag, files...) }
}

// 比べる 4 つの dry-run（h・b・gi・gn）
func lists(d string, h, b, gi, gn []string) []func() (string, reply) {
	return []func() (string, reply){
		dr("h", d, "", h...), dr("b", d, includeGenerated, b...), dr("g", d, includeGenerated, gi...), dr("g", d, "", gn...),
	}
}

func TestGone(t *testing.T) {
	t.Parallel()
	a := []string{"a.go"}
	tests := []struct {
		name string
		d    string
		// 木の下に作るディレクトリ（h・b・g・g0 からのパス）
		dirs    []string
		moved   map[string]string
		replies map[string]reply
		// 呼ばれる dry-run の数
		wantCalls int
		want      []string
		wantOut   string
		wantErr   string
	}{
		{
			name: "外れたものが無い", d: ".", dirs: []string{"h", "b", "g"},
			replies: replies(lists(".", a, a, a, a)...), wantCalls: 4,
		},
		{
			name: "HEAD で外れた", d: ".", dirs: []string{"h", "b", "g"},
			replies: replies(lists(".", []string{"b.go"}, []string{"a.go", "b.go", "c.go"}, nil, nil)...), wantCalls: 4,
			want: []string{"a.go", "c.go"},
		},
		{
			name: "base で生成コードだった", d: ".", dirs: []string{"h", "b", "g"},
			replies: replies(lists(".", nil, a, a, nil)...), wantCalls: 4,
		},
		{
			name: "base で生成コードでなく門に掛かっていた", d: ".", dirs: []string{"h", "b", "g"},
			replies: replies(lists(".", nil, a, a, a)...), wantCalls: 4, want: a,
		},
		{
			name: "base で .gomuignore で外れていた（生成コードでない）", d: ".", dirs: []string{"h", "b", "g"},
			replies: replies(lists(".", nil, a, nil, nil)...), wantCalls: 4, want: a,
		},
		{
			name: "base に無い場所", d: "tools", dirs: []string{"h/tools", "b/tools"},
			replies: replies(dr("h", "tools", ""), dr("b", "tools", includeGenerated, "a.go")), wantCalls: 2, want: a,
		},
		{name: "HEAD に無い場所は比べない", d: "packages/core/x", dirs: []string{"g/packages/core/x"}},
		{
			name: "最上位で対象を読めない", d: ".", dirs: []string{"h", "b", "g"},
			replies: replies(lists(".", nil, nil, nil, nil)...), wantCalls: 4,
			wantErr: "gomu --dry-run から . の対象を読めない",
		},
		{
			name: "モジュールで対象を読めない", d: "tools", dirs: []string{"h/tools", "b/tools"},
			replies: replies(dr("h", "tools", ""), dr("b", "tools", includeGenerated)), wantCalls: 2,
			wantErr: "gomu --dry-run から tools の対象を読めない",
		},
		{
			name: "変えた .gomuignore の場所は対象が無くてよい", d: "tools/x", dirs: []string{"h/tools/x", "b/tools/x"},
			replies: replies(dr("h", "tools/x", ""), dr("b", "tools/x", includeGenerated)), wantCalls: 2,
		},
		{
			name: "dry-run が落ちる", d: ".", dirs: []string{"h", "b", "g"},
			replies:   map[string]reply{func() string { k, _ := dry("h", ".", ""); return k }(): {Err: commandtest.ErrExit}},
			wantCalls: 1, wantErr: "gomu --dry-run: exit status 1",
		},
		{
			name: "移す前から外れていた", d: "tools", dirs: []string{"h/tools", "b/tools", "g/tools", "g0/tools"},
			moved: map[string]string{"tools/b.go": "tools/old/b.go"},
			replies: replies(append(lists("tools", nil, []string{"b.go"}, nil, nil),
				dr("g0", "tools", includeGenerated, "old/b.go"), dr("g", "tools", ""))...),
			wantCalls: 6, wantOut: "tools/b.go は base の tools/old/b.go から移ったもので、base でも外れていたので数えない\n",
		},
		{
			name: "移す前は門に掛かっていた", d: "tools", dirs: []string{"h/tools", "b/tools", "g/tools", "g0/tools"},
			moved: map[string]string{"tools/b.go": "tools/old/b.go"},
			replies: replies(append(lists("tools", nil, []string{"b.go"}, nil, nil),
				dr("g0", "tools", includeGenerated, "old/b.go"), dr("g", "tools", "", "old/b.go"))...),
			wantCalls: 6, want: []string{"b.go"},
		},
		{
			name: "移す前は流す場所の外", d: "tools", dirs: []string{"h/tools", "b/tools", "g/tools"},
			moved:   map[string]string{"tools/b.go": "apps/b.go"},
			replies: replies(lists("tools", nil, []string{"b.go"}, nil, nil)...), wantCalls: 4, want: []string{"b.go"},
		},
		{
			name: "移す前の dry-run が落ちる", d: "tools", dirs: []string{"h/tools", "b/tools", "g/tools", "g0/tools"},
			moved:     map[string]string{"tools/b.go": "tools/old/b.go"},
			replies:   replies(lists("tools", nil, []string{"b.go"}, nil, nil)...),
			wantCalls: 5, wantErr: "gomu --dry-run: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, tt.replies, nil)
			r, out := f.runner()
			for _, d := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(r.tmp, filepath.FromSlash(d)), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			if strings.HasPrefix(tt.name, "移す前の dry-run が落ちる") {
				k, _ := dry("g0", "tools", includeGenerated)
				f.fake.Replies[k] = reply{Err: commandtest.ErrExit}
			}
			c := treeChecker(t, r, nil)
			if tt.moved != nil {
				c.moved = tt.moved
			}
			got, err := c.gone(t.Context(), tt.d)
			if !strings.HasPrefix(errString(err), tt.wantErr) || (err == nil) != (tt.wantErr == "") {
				t.Errorf("gone() = %v, want %q", err, tt.wantErr)
			}
			checkList(t, "gone", got, tt.want)
			if out.String() != tt.wantOut {
				t.Errorf("出力 %q, want %q", out.String(), tt.wantOut)
			}
			if n := len(f.fake.Calls()) - 1; n != tt.wantCalls {
				t.Errorf("dry-run を %d 回呼んだ, want %d:\n%s", n, tt.wantCalls, strings.Join(f.fake.Calls(), "\n"))
			}
		})
	}
}

// base の場所ごとの dry-run は 1 度だけ流す
func TestBaseList(t *testing.T) {
	t.Parallel()
	f := newFixture(t, replies(dr("g0", "a", includeGenerated, "x.go"), dr("g", "a", "")), nil)
	r, _ := f.runner()
	c := treeChecker(t, r, nil)
	for range 2 {
		l, err := c.baseList(t.Context(), "a")
		if err != nil || !l.all["x.go"] || len(l.all) != 1 || len(l.in) != 0 {
			t.Errorf("baseList() = %+v, %v", l, err)
		}
	}
	if n := len(f.fake.Calls()) - 1; n != 2 {
		t.Errorf("dry-run を %d 回呼んだ", n)
	}
}

// 途中にリンクがあれば、dry-run を流さずに止める
func TestBaseListLink(t *testing.T) {
	t.Parallel()
	for _, tree := range []string{"g", "g0"} {
		t.Run(tree, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, nil, nil)
			r, _ := f.runner()
			c := treeChecker(t, r, nil)
			writeFile(t, filepath.Join(r.tmp, tree, "real", "x"), "", 0o600)
			symlink(t, "real", filepath.Join(r.tmp, tree, "l"))
			_, err := c.baseList(t.Context(), "l")
			if !strings.HasSuffix(errString(err), "がシンボリックリンクなので比べられない") || len(f.fake.Calls()) != 1 {
				t.Errorf("baseList() = %v, %q", err, f.fake.Calls())
			}
		})
	}
}

// git を本物で、gomu は偽物で起こす
func mixedCommand(gitCommand command.Func, f *fixture) command.Func {
	return func(ctx context.Context, c command.Call) (string, error) {
		if c.Name == "git" {
			return gitCommand(ctx, c)
		}

		return f.command(ctx, c)
	}
}

func repoFixture(t *testing.T, replies map[string]reply) (*fixture, *runner) {
	t.Helper()
	f := newFixture(t, replies, nil)
	git(t, f.root, "init", "-q")
	r, _ := f.runner()
	r.command = mixedCommand(command.New(gitEnv(), nil, nil), f)

	return f, r
}

// 2 つの go.mod に files を足したもの
func withMods(files map[string]string) map[string]string {
	m := map[string]string{"packages/core/go.mod": "module x\n", "tools/go.mod": "module y\n"}
	maps.Copy(m, files)

	return m
}

// 木を取り出し、b の .gomuignore を base のものに替え、g0 からは除く
func TestCheckoutTrees(t *testing.T) {
	t.Parallel()
	_, r := repoFixture(t, nil)
	root := filepath.Dir(r.tmp)
	base := commit(t, root, withMods(map[string]string{
		".gomuignore": "base-root\n", "tools/.gomuignore": "base-tools\n", "gone/.gomuignore": "base-gone\n",
		"packages/core/a.go": "package x\n",
	}))
	commit(t, root, map[string]string{
		".gomuignore": "head-root\n", "tools/.gomuignore": "", "gone/.gomuignore": "",
		"packages/core/.gomuignore": "head-core\n",
	})
	tr, err := r.checkoutTrees(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{
		"h/.gomuignore": "head-root\n", "h/packages/core/.gomuignore": "head-core\n", "h/tools/.gomuignore": "",
		"b/.gomuignore": "base-root\n", "b/packages/core/.gomuignore": "", "b/tools/.gomuignore": "base-tools\n",
		"b/gone/.gomuignore": "", "b/packages/core/a.go": "package x\n",
		"g/.gomuignore": "base-root\n", "g/tools/.gomuignore": "base-tools\n", "g/gone/.gomuignore": "base-gone\n",
		"g0/.gomuignore": "", "g0/tools/.gomuignore": "", "g0/packages/core/a.go": "package x\n",
	} {
		got, err := os.ReadFile(filepath.Join(r.tmp, filepath.FromSlash(p)))
		if want == "" && err == nil || want != "" && string(got) != want {
			t.Errorf("%s = %q, %v, want %q", p, got, err, want)
		}
	}
	if tr.h != filepath.Join(r.tmp, "h") || tr.g0 != filepath.Join(r.tmp, "g0") {
		t.Errorf("trees = %+v", tr)
	}
}

func TestCheckoutTreesFail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		base, head map[string]string
		// HEAD に置くシンボリックリンク（名前と先）
		link    [2]string
		wantErr string
	}{
		{
			name: "HEAD に packages/core/go.mod が無い", base: withMods(nil), head: map[string]string{"packages/core/go.mod": ""},
			wantErr: "HEAD の木に packages/core/go.mod が無い",
		},
		{
			name: "HEAD に tools/go.mod が無い", base: withMods(nil), head: map[string]string{"tools/go.mod": ""},
			wantErr: "HEAD の木に tools/go.mod が無い",
		},
		{
			name: "HEAD の .gomuignore がリンク", base: withMods(nil), head: map[string]string{"x": "a\n"},
			link: [2]string{"tools/.gomuignore", "../x"}, wantErr: "HEAD の .gomuignore に通常のファイルでないものがある:\ntools/.gomuignore",
		},
		{
			name: "base の .gomuignore の場所が HEAD でリンク", base: withMods(map[string]string{"d/.gomuignore": "a\n"}),
			head: map[string]string{"e/x": "x\n"}, link: [2]string{"d", "e"},
			wantErr: "がシンボリックリンクなので比べられない",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, r := repoFixture(t, nil)
			root := filepath.Dir(r.tmp)
			base := commit(t, root, tt.base)
			if tt.link[0] != "" {
				p := filepath.Join(root, filepath.FromSlash(tt.link[0]))
				if err := os.RemoveAll(p); err != nil {
					t.Fatal(err)
				}
				symlink(t, tt.link[1], p)
			}
			commit(t, root, tt.head)
			_, err := r.checkoutTrees(t.Context(), base)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("checkoutTrees() = %v, want %q", err, tt.wantErr)
			}
		})
	}
	t.Run("base を読めない", func(t *testing.T) {
		t.Parallel()
		_, r := repoFixture(t, nil)
		commit(t, filepath.Dir(r.tmp), withMods(nil))
		if _, err := r.checkoutTrees(t.Context(), "0000000000000000000000000000000000000000"); err == nil ||
			!strings.HasPrefix(err.Error(), "0000000000000000000000000000000000000000 の木を読めない: ") {
			t.Errorf("checkoutTrees() = %v", err)
		}
	})
}

// 門から外れるファイルが増えたかを、本物の git と偽物の gomu で確かめる
func TestIgnoreCheck(t *testing.T) {
	t.Parallel()
	ok := func(d string) []func() (string, reply) { return lists(d, []string{"a.go"}, []string{"a.go"}, nil, nil) }
	all := slices.Concat(ok("."), ok("packages/core"), ok("tools"))
	tests := []struct {
		name    string
		replies map[string]reply
		allow   string
		want    []string
		wantOut string
	}{
		{name: "増えていない", replies: replies(all...)},
		{
			name:    "増えた",
			replies: replies(slices.Concat(ok("."), lists("packages/core", nil, []string{"a.go"}, nil, nil), ok("tools"))...),
			want: []string{"HEAD で、packages/core で流すときに門から外れるファイル（.gomuignore か生成コードの印）が増えた" +
				"（外すならレビューで認めてから）:\na.go"},
		},
		{
			name: "増えたがレビューで認めた", allow: "true",
			replies: replies(slices.Concat(ok("."), lists("packages/core", nil, []string{"a.go"}, nil, nil), ok("tools"))...),
			wantOut: "HEAD で、packages/core で流すときに門から外れるファイル（.gomuignore か生成コードの印）が増えた" +
				"（外すならレビューで認めてから）:\na.go\nMUTATION_ALLOW_IGNORE=true なので、レビューで認めたものとして続ける\n",
		},
		{
			name: "true でなければ認めない", allow: "1",
			replies: replies(slices.Concat(ok("."), lists("packages/core", nil, []string{"a.go"}, nil, nil), ok("tools"))...),
			want: []string{"HEAD で、packages/core で流すときに門から外れるファイル（.gomuignore か生成コードの印）が増えた" +
				"（外すならレビューで認めてから）:\na.go"},
		},
		{
			name: "dry-run が落ちる", replies: replies(ok(".")...),
			want: []string{"gomu --dry-run: "},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, r := repoFixture(t, tt.replies)
			if strings.HasPrefix(tt.name, "dry-run が落ちる") {
				k, _ := dry("h", "packages/core", "")
				f.fake.Replies[k] = reply{Err: commandtest.ErrExit}
			}
			f.env["MUTATION_ALLOW_IGNORE"] = tt.allow
			var out strings.Builder
			r.out = &out
			root := filepath.Dir(r.tmp)
			base := commit(t, root, withMods(nil))
			commit(t, root, map[string]string{"packages/core/a.go": "package x\n"})
			got := r.ignoreCheck(t.Context(), base, nil)
			if len(got) != len(tt.want) || len(got) == 1 && !strings.HasPrefix(got[0], tt.want[0]) {
				t.Errorf("ignoreCheck() = %q, want %q", got, tt.want)
			}
			if out.String() != tt.wantOut {
				t.Errorf("出力 %q, want %q", out.String(), tt.wantOut)
			}
		})
	}
	t.Run("移動を読めない", func(t *testing.T) {
		t.Parallel()
		_, r := repoFixture(t, nil)
		commit(t, filepath.Dir(r.tmp), withMods(nil))
		got := r.ignoreCheck(t.Context(), "0000000000000000000000000000000000000000", nil)
		if len(got) != 1 || !strings.HasPrefix(got[0], "MUTATION_BASE から HEAD への移動を読めない: ") {
			t.Errorf("ignoreCheck() = %q", got)
		}
	})
	t.Run("木を取り出せない", func(t *testing.T) {
		t.Parallel()
		_, r := repoFixture(t, nil)
		root := filepath.Dir(r.tmp)
		base := commit(t, root, withMods(nil))
		commit(t, root, map[string]string{"tools/go.mod": ""})
		got := r.ignoreCheck(t.Context(), base, nil)
		checkList(t, "ignoreCheck", got, []string{"HEAD の木に tools/go.mod が無い"})
	})
}
