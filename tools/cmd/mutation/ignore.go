package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	ignoreFile  = ".gomuignore"
	ignoreTitle = "ゲートの対象から外れるファイル（.gomuignore・生成コード）が増えていない"
)

// .gomuignore で外したファイルと、先頭に「// Code generated ... DO NOT EDIT.」がある生成コードは
// ゲートの対象にならないので、モジュール全体を対象にしても外れたことは見えない。そこで HEAD のツリーを、HEAD の
// .gomuignore のまま gomu --dry-run にかけたもの（h）と、base の .gomuignore にして生成コードも含めて
// （--include-generated）かけたもの（b）とで比べ、HEAD 側でだけ外れるファイルがあれば落とす。
// 生成コードの印は .gomuignore を変えなくても付けられるので、差分版では毎回確かめる。
// 生成コードを足すときも、外れるファイルとして出るのでレビューで認める。
// base の時点ですでに生成コードだったファイルは、認めて入れたものなので比べない
// （base のツリー（g）を、生成コードを含めた dry-run と含めない dry-run にかけ、その差を除く）。
// 比べるのは、最上位（差分だけを対象にする所）・ゲートの対象にするモジュール（全体を対象にする所）・変えた .gomuignore のある
// モジュールの下のディレクトリ（gomu は近いほうの .gomuignore だけを読み、パスも実行した場所からの相対で
// 比べるので、場所ごとに当たり方が変わる）。
// レビューで認めたときは環境変数 MUTATION_ALLOW_IGNORE=true で通す（CI は PR のラベルから渡す）
func (r *runner) ignoreCheck(ctx context.Context, base string, ignoreDirs []string) []string {
	moved, err := r.renames(ctx, base)
	if err != nil {
		return []string{err.Error()}
	}
	t, err := r.checkoutTrees(ctx, base)
	if err != nil {
		return []string{err.Error()}
	}
	c := &ignoreChecker{r: r, t: t, moved: moved, baseLists: map[string]baseList{}}
	var problems []string
	for _, d := range compareDirs(ignoreDirs) {
		gone, err := c.gone(ctx, d)
		if err != nil {
			return []string{err.Error()}
		}
		if len(gone) > 0 {
			problems = append(problems, fmt.Sprintf(
				"HEAD で、%s で実行するときにゲートの対象から外れるファイル（.gomuignore か生成コードの印）が増えた（外すならレビューで認めてから）:\n%s",
				d, strings.Join(gone, "\n")))
		}
	}
	if len(problems) > 0 && r.getenv("MUTATION_ALLOW_IGNORE") == "true" {
		_, _ = fmt.Fprintln(r.out, strings.Join(problems, "\n"))
		_, _ = fmt.Fprintln(r.out, "MUTATION_ALLOW_IGNORE=true なので、レビューで認めたものとして続ける")

		return nil
	}

	return problems
}

func compareDirs(ignoreDirs []string) []string {
	var dirs []string
	for _, d := range slices.Concat([]string{"."}, modules(), ignoreDirs) {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}

	return dirs
}

// 比べる 4 つのツリー: HEAD（h）、HEAD の .gomuignore を base のものに替えたもの（b）、base（g）、
// base から .gomuignore を除いたもの（g0）
type trees struct {
	h, b, g, g0 string
}

func (r *runner) checkoutTrees(ctx context.Context, base string) (trees, error) {
	t := trees{
		h: filepath.Join(r.tmp, "h"), b: filepath.Join(r.tmp, "b"),
		g: filepath.Join(r.tmp, "g"), g0: filepath.Join(r.tmp, "g0"),
	}
	if err := r.checkout(ctx, head, filepath.Join(r.tmp, "index"), t.h, t.b); err != nil {
		return t, err
	}
	if err := r.checkout(ctx, base, filepath.Join(r.tmp, "index.base"), t.g, t.g0); err != nil {
		return t, err
	}
	for _, tree := range []string{t.h, t.b} {
		for _, m := range modules() {
			if !isRegular(os.Stat, filepath.Join(tree, m, goMod)) {
				return t, fmt.Errorf("HEAD のツリーに %s/go.mod が無い", m)
			}
		}
	}
	// .gomuignore がシンボリックリンクだと、h と b で同じものを読むので比べられない
	odd, err := walkIgnores(t.h, func(d fs.DirEntry) bool { return !d.Type().IsRegular() })
	if err != nil {
		return t, err
	}
	if len(odd) > 0 {
		return t, fmt.Errorf("HEAD の .gomuignore に通常のファイルでないものがある:\n%s", strings.Join(odd, "\n"))
	}
	for _, tree := range []string{t.b, t.g0} {
		if err := removeIgnores(tree); err != nil {
			return t, err
		}
	}

	return t, r.copyBaseIgnores(ctx, base, t.b)
}

// ツリーは一時的な index から checkout-index で取り出す。git archive は .gitattributes の
// export-ignore で .gomuignore を落とせてしまい、比べる前に外れ方が変わるため
func (r *runner) checkout(ctx context.Context, commit, index string, dirs ...string) error {
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := r.git(ctx, env, "read-tree", commit); err != nil {
		return fmt.Errorf("%s のツリーを読めない: %w", commit, err)
	}
	for _, dir := range dirs {
		if err := os.Mkdir(dir, dirPerm); err != nil {
			return fmt.Errorf("ツリーを置く場所を作れない: %w", err)
		}
		if _, err := r.git(ctx, env, "checkout-index", "-a", "-f", "--prefix="+dir+"/"); err != nil {
			return fmt.Errorf("%s のツリーを取り出せない: %w", commit, err)
		}
	}

	return nil
}

// base の .gomuignore を、HEAD のツリーの同じ場所に置く（その場所が HEAD に無ければ置かない）
func (r *runner) copyBaseIgnores(ctx context.Context, base, tree string) error {
	out, err := r.git(ctx, nil, lsTreeCmd, "-r", "-z", base)
	if err != nil {
		return fmt.Errorf("base のツリーを読めない: %w", err)
	}
	ignores, err := baseIgnores(out)
	if err != nil {
		return err
	}
	for _, p := range ignores {
		d := path.Dir(p)
		if err := noLinkUnder(tree, d); err != nil {
			return err
		}
		if !isDir(filepath.Join(tree, filepath.FromSlash(d))) {
			continue
		}
		content, err := r.git(ctx, nil, "cat-file", "blob", base+":"+p)
		if err != nil {
			return fmt.Errorf("base の %s を読めない: %w", p, err)
		}
		if err := os.WriteFile(filepath.Join(tree, filepath.FromSlash(p)), []byte(content), filePerm); err != nil {
			return fmt.Errorf("base の %s を置けない: %w", p, err)
		}
	}

	return nil
}

var errBaseTree = errors.New("base のツリーを読めない")

// git ls-tree -r -z の「<mode> <type> <sha>\t<パス>」から .gomuignore を選ぶ。
// 通常のファイルでないもの（シンボリックリンクなど）は、中身を写しても同じものにならないので止める
func baseIgnores(lsTree string) ([]string, error) {
	var ignores []string
	for _, e := range splitNUL(lsTree) {
		meta, p, ok := strings.Cut(e, "\t")
		if !ok {
			return nil, fmt.Errorf("%w: %q", errBaseTree, e)
		}
		if path.Base(p) != ignoreFile {
			continue
		}
		mode, _, _ := strings.Cut(meta, " ")
		if mode != "100644" && mode != "100755" {
			return nil, fmt.Errorf("base の %s が通常のファイルでない（mode %s）", p, mode)
		}
		ignores = append(ignores, p)
	}

	return ignores, nil
}

const filePerm = 0o600

// find -name .gomuignore と同じく、リンクの先のディレクトリには入らない
func walkIgnores(tree string, match func(fs.DirEntry) bool) ([]string, error) {
	var found []string
	err := filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ignoreFile && match(d) {
			rel, _ := filepath.Rel(tree, p)
			found = append(found, filepath.ToSlash(rel))
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("ツリーの .gomuignore を探せない: %w", err)
	}

	return found, nil
}

func removeIgnores(tree string) error {
	found, err := walkIgnores(tree, func(d fs.DirEntry) bool { return d.Type().IsRegular() })
	if err != nil {
		return err
	}
	for _, f := range found {
		if err := os.Remove(filepath.Join(tree, filepath.FromSlash(f))); err != nil {
			return fmt.Errorf(".gomuignore を消せない: %w", err)
		}
	}

	return nil
}

// tree の下の rel までの途中にシンボリックリンクがあれば止める。リンクの先に書いたり読んだりすると、
// 比べる 2 つのツリーが同じものを見てしまうため
func noLinkUnder(tree, rel string) error {
	p := tree
	for part := range strings.SplitSeq(rel, "/") {
		p = filepath.Join(p, part)
		if st, err := os.Lstat(p); err == nil && st.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s がシンボリックリンクなので比べられない", p)
		}
	}

	return nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.IsDir()
}

// [os.Stat] ならリンクの先を見る（[ -f ]）。[os.Lstat] ならリンクは通さない（[ -f ] && [ ! -L ]）
func isRegular(stat func(string) (os.FileInfo, error), p string) bool {
	st, err := stat(p)

	return err == nil && st.Mode().IsRegular()
}

// リンクが切れていても有るものとみなす（[ -e ] || [ -L ]）
func exists(p string) bool {
	_, err := os.Lstat(p)

	return !errors.Is(err, fs.ErrNotExist)
}

// base のツリーのある場所で実行したときに、ゲートの対象になるファイル（in）と、.gomuignore も生成コードの印も
// 効かせないときのファイル（all）
type baseList struct {
	all, in map[string]bool
}

type ignoreChecker struct {
	r     *runner
	t     trees
	moved map[string]string
	// base のツリーの場所ごとの dry-run の結果。移したファイルごとに再実行しないよう覚えておく
	baseLists map[string]baseList
}

// HEAD のツリーの d で実行するときに、base の .gomuignore ならゲートの対象になるのに HEAD では外れるファイル
func (c *ignoreChecker) gone(ctx context.Context, d string) ([]string, error) {
	if err := noLinkUnder(c.t.h, d); err != nil {
		return nil, err
	}
	if !isDir(filepath.Join(c.t.h, filepath.FromSlash(d))) {
		return nil, nil
	}
	if err := noLinkUnder(c.t.g, d); err != nil {
		return nil, err
	}
	candidates, err := c.candidates(ctx, d)
	if err != nil {
		return nil, err
	}
	var gone []string
	for _, x := range candidates {
		ok, err := c.excludedBeforeMove(ctx, d, x)
		if err != nil {
			return nil, err
		}
		if !ok {
			gone = append(gone, x)
		}
	}

	return gone, nil
}

// b にあって h に無いファイルのうち、base の時点ですでに生成コードだったものを除いたもの
func (c *ignoreChecker) candidates(ctx context.Context, d string) ([]string, error) {
	var h, b, gi, gn map[string]bool
	for _, l := range []struct {
		files *map[string]bool
		tree  string
		flags []string
	}{
		{files: &h, tree: c.t.h}, {files: &b, tree: c.t.b, flags: []string{includeGenerated}},
		{files: &gi, tree: c.t.g, flags: []string{includeGenerated}}, {files: &gn, tree: c.t.g},
	} {
		files, err := c.r.listIn(ctx, l.tree, d, l.flags...)
		if err != nil {
			return nil, err
		}
		*l.files = files
	}
	if (d == "." || slices.Contains(modules(), d)) && len(b) == 0 {
		return nil, fmt.Errorf("gomu --dry-run から %s の対象を読めない", d)
	}
	var out []string
	for _, x := range slices.Sorted(maps.Keys(b)) {
		if !h[x] && (!gi[x] || gn[x]) {
			out = append(out, x)
		}
	}

	return out, nil
}

func (r *runner) listIn(ctx context.Context, tree, d string, flags ...string) (map[string]bool, error) {
	dir := filepath.Join(tree, filepath.FromSlash(d))
	if !isDir(dir) {
		return map[string]bool{}, nil
	}

	return r.dryRun(ctx, dir, flags...)
}

// 移したファイルは、base で実行しても外れていたなら数えない。base は同じ場所で実行するか、
// モジュールのルートを移したとき（移る前のルートは HEAD に無く、移った先のルートは HEAD にあり base に無い）だけ、
// ルートからのパスが同じ移る前の場所で実行する。gomu は実行した場所から上へたどって最初の .gomuignore だけを
// 読むので、ほかの場所で実行した結果では判断できない
func (c *ignoreChecker) excludedBeforeMove(ctx context.Context, d, x string) (bool, error) {
	t := x
	if d != "." {
		t = d + "/" + x
	}
	// 移していなければ o は空で、どちらの場所も空になって比べない
	o := c.moved[t]
	for _, pr := range [][2]string{{c.movedRootDir(d, x, o), x}, {d, relTo(d, o)}} {
		if pr[0] == "" || pr[1] == "" {
			continue
		}
		l, err := c.baseList(ctx, pr[0])
		if err != nil {
			return false, err
		}
		if l.all[pr[1]] && !l.in[pr[1]] {
			_, _ = fmt.Fprintf(c.r.out, "%s は base の %s から移ったもので、base でも外れていたので数えない\n", t, o)

			return true, nil
		}
	}

	return false, nil
}

// d で実行したときの p の相対パス。d の外なら空
func relTo(d, p string) string {
	if d == "." {
		return p
	}
	rel, ok := strings.CutPrefix(p, d+"/")
	if !ok {
		return ""
	}

	return rel
}

// モジュールのルートを移したときに、base で同じ相対パス x になる実行する場所。そうでなければ空
func (c *ignoreChecker) movedRootDir(d, x, o string) string {
	db, ok := strings.CutSuffix("/"+o, "/"+x)
	if !ok {
		return ""
	}
	db = strings.TrimPrefix(db, "/")
	if db == "" {
		db = "."
	}
	rd, ok := moduleRoot(d)
	if !ok {
		return ""
	}
	mb, ok := baseModuleRoot(db, rd.sub)
	if !ok || !c.rootMoved(mb, rd.root) {
		return ""
	}

	return db
}

// d で実行するときのモジュールのルートと、ルートから d への相対パス（ルートなら空）
type runDir struct {
	root, sub string
}

func moduleRoot(d string) (runDir, bool) {
	if d == "." || slices.Contains(modules(), d) {
		return runDir{root: d}, true
	}
	for _, m := range modules() {
		if u, ok := strings.CutPrefix(d, m+"/"); ok {
			return runDir{root: m, sub: u}, true
		}
	}

	return runDir{}, false
}

// base で db で実行するときの、移る前のモジュールのルート（db からルートからの相対パス u を除いたもの）
func baseModuleRoot(db, u string) (string, bool) {
	switch {
	case u == "":
		return db, true
	case db == u:
		return ".", true
	default:
		return strings.CutSuffix(db, "/"+u)
	}
}

// 移る前のルート mb は base にだけあり、移った先のルート mh は HEAD にだけある
func (c *ignoreChecker) rootMoved(mb, mh string) bool {
	goMod := func(tree, dir string) string { return filepath.Join(tree, filepath.FromSlash(dir), "go.mod") }

	return isRegular(os.Lstat, goMod(c.t.g, mb)) && !exists(goMod(c.t.h, mb)) &&
		isRegular(os.Lstat, goMod(c.t.h, mh)) && !exists(goMod(c.t.g, mh))
}

func (c *ignoreChecker) baseList(ctx context.Context, d string) (baseList, error) {
	if l, ok := c.baseLists[d]; ok {
		return l, nil
	}
	for _, tree := range []string{c.t.g, c.t.g0} {
		if err := noLinkUnder(tree, d); err != nil {
			return baseList{}, err
		}
	}
	all, err := c.r.dryRun(ctx, filepath.Join(c.t.g0, filepath.FromSlash(d)), includeGenerated)
	if err != nil {
		return baseList{}, err
	}
	in, err := c.r.dryRun(ctx, filepath.Join(c.t.g, filepath.FromSlash(d)))
	if err != nil {
		return baseList{}, err
	}
	l := baseList{all: all, in: in}
	c.baseLists[d] = l

	return l, nil
}
