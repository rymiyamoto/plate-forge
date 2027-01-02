package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/ui"
)

// 分けて実行するときの手順（シャードに分ける・担当を実行する）の数
const shardSteps = 2

const splitTitle = "対象のファイルをシャードに分ける"

// total シャードに分けたうちの index 番目（1 始まり）。1/1 は分けない
type shard struct {
	index, total int
}

func (s shard) String() string { return strconv.Itoa(s.index) + "/" + strconv.Itoa(s.total) }

func (s shard) split() bool { return s.total > 1 }

var (
	errShard     = errors.New("MUTATION_SHARD は <番号>/<シャード数>（1/4 など、1 始まり）で渡す")
	shardPattern = regexp.MustCompile(`^([1-9][0-9]*)/([1-9][0-9]*)$`)
)

func parseShard(v string) (shard, error) {
	if v == "" {
		return shard{index: 1, total: 1}, nil
	}
	if m := shardPattern.FindStringSubmatch(v); m != nil {
		index, indexErr := strconv.Atoi(m[1])
		total, totalErr := strconv.Atoi(m[2])
		if errors.Join(indexErr, totalErr) == nil && index <= total {
			return shard{index: index, total: total}, nil
		}
	}

	return shard{}, fmt.Errorf("%w（渡された値は %q）", errShard, v)
}

type target struct {
	// リポジトリの最上位からのパス
	name    string
	mutants int
}

func sumMutants(targets []target) int {
	sum := 0
	for _, t := range targets {
		sum += t.mutants
	}

	return sum
}

// gomu の時間は変異の数にほぼ比例するので、数の多いファイルから順に、いちばん軽いシャードへ割り当てる。
// シャードどうしは割り当てを伝え合わないので、同じ対象からはどのシャードでも同じ割り当てになるようにする
func assign(counts map[string]int, total int) [][]target {
	targets := make([]target, 0, len(counts))
	for name, n := range counts {
		targets = append(targets, target{name: name, mutants: n})
	}
	slices.SortFunc(targets, func(a, b target) int {
		return cmp.Or(cmp.Compare(b.mutants, a.mutants), cmp.Compare(a.name, b.name))
	})
	parts, loads := make([][]target, total), make([]int, total)
	for _, t := range targets {
		i := slices.Index(loads, slices.Min(loads))
		parts[i] = append(parts[i], t)
		loads[i] += t.mutants
	}

	return parts
}

// runs の対象のうち、このシャードの担当だけを 1 回で実行し、落ちた手順の数を返す
func (r *runner) gomuShard(ctx context.Context, progress *ui.Steps, runs []gomuRun) int {
	d, err := r.divide(ctx, runs)
	var problems []string
	if err != nil {
		problems = []string{err.Error()}
	}
	if !progress.Report(splitTitle, problems) {
		return 1
	}
	if ctx.Err() != nil {
		return 0
	}
	records, problems := r.runMine(ctx, d.mine)
	if err := r.writeShard(d, records); err != nil {
		problems = append(problems, err.Error())
	}
	if !progress.Report("gomu（シャード "+r.shard.String()+" の担当）", problems) {
		return 1
	}

	return 0
}

// 担当のうち記録で済まないものを変異の対象にし、次回に使える記録と、落ちた理由を返す
func (r *runner) runMine(ctx context.Context, mine []target) (map[string]record, []string) {
	rest, records, keys := r.fromRecords(ctx, mine)
	if len(rest) == 0 && len(mine) > 0 {
		_, _ = fmt.Fprintln(r.out, "このシャードの担当はすべて前の記録で済んだので実行しない")

		return records, nil
	}
	ran, problems := r.gomuTargets(ctx, rest)
	// 止められたときは、巻き込まれて落ちたテストを killed と数えていることがある
	if ctx.Err() != nil {
		return records, problems
	}
	for name, rec := range ran {
		if rec.Key = keys[name]; rec.Key != "" {
			records[name] = rec
		}
	}

	return records, problems
}

type division struct {
	// 分ける前の対象のすべてと、その変異の数
	counts map[string]int
	mine   []target
}

func (r *runner) divide(ctx context.Context, runs []gomuRun) (division, error) {
	counts := map[string]int{}
	for _, g := range runs {
		found, err := r.mutantCounts(ctx, g)
		if err != nil {
			return division{}, err
		}
		maps.Copy(counts, found)
	}
	parts := assign(counts, r.shard.total)
	loads := make([]string, len(parts))
	for i, p := range parts {
		loads[i] = strconv.Itoa(sumMutants(p))
	}
	mine := parts[r.shard.index-1]
	_, _ = fmt.Fprintf(r.out, "対象は %d ファイル。シャードごとの変異の数: %s\nシャード %s の担当は %d ファイル\n",
		len(counts), strings.Join(loads, "・"), r.shard, len(mine))
	for _, t := range mine {
		_, _ = fmt.Fprintf(r.out, "  %s (%d)\n", t.name, t.mutants)
	}

	return division{counts: counts, mine: mine}, nil
}

var (
	errUncounted = errors.New("gomu が変異を数えられないファイルがある")
	errTotal     = errors.New("gomu --dry-run から読んだ数が、gomu の出した合計と合わない")
	errNoTargets = errors.New("対象のファイルを読めない")

	dryRunBroken = regexp.MustCompile(`(?m)^\S.* \(error: .*$`)
	dryRunTotal  = regexp.MustCompile(`(?m)^Total: ([0-9]+) mutant\(s\) across ([0-9]+) file\(s\)$`)
)

// g の対象のうち変異のあるファイルと、その数を返す（変異が 0 件のファイルは gomu が出さず、対象にするものも無い）
func (r *runner) mutantCounts(ctx context.Context, g gomuRun) (map[string]int, error) {
	dir := r.abs(g.rel)
	// 前の履歴が残っていると、--base-sha の dry-run が変わっていないファイルを飛ばす
	if err := clearResults(dir); err != nil {
		return nil, err
	}
	out, err := r.dryRunOutput(ctx, dir, g.flags...)
	if err != nil {
		return nil, err
	}
	found, err := parseCounts(out)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", g.rel, err)
	}
	if g.rel != "." && len(found) == 0 {
		return nil, fmt.Errorf("%s: %w", g.rel, errNoTargets)
	}
	counts := map[string]int{}
	for name, n := range found {
		counts[path.Join(g.rel, name)] = n
	}
	if err := checkWanted(g.want, counts); err != nil {
		return nil, err
	}

	return counts, nil
}

// 読み落としたファイルはどのシャードの対象にもならないので、gomu が出す合計と合わなければ止める
func parseCounts(out string) (map[string]int, error) {
	if broken := dryRunBroken.FindAllString(out, -1); len(broken) > 0 {
		return nil, fmt.Errorf("%w:\n%s", errUncounted, strings.Join(broken, "\n"))
	}
	counts, sum := map[string]int{}, 0
	for _, m := range dryRunFile.FindAllStringSubmatch(out, -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errTotal, err)
		}
		counts[m[1]] = n
		sum += n
	}
	// 対象が無いと gomu は合計を出さない
	want := []string{"", "0", "0"}
	if m := dryRunTotal.FindStringSubmatch(out); m != nil {
		want = m
	}
	if strconv.Itoa(sum) != want[1] || strconv.Itoa(len(counts)) != want[2] {
		return nil, fmt.Errorf("%w: %d 件・%d ファイル（gomu は %s 件・%s ファイル）", errTotal, sum, len(counts), want[1], want[2])
	}

	return counts, nil
}

// gomu にはファイルを指定する方法が無いので、HEAD から担当のファイルを除いたツリーを --base-sha に渡し、
// 差分がちょうど担当のファイルになるようにする。担当をちょうど実行できたときだけ、実行した数も返す
func (r *runner) gomuTargets(ctx context.Context, mine []target) (map[string]record, []string) {
	if len(mine) == 0 {
		_, _ = fmt.Fprintln(r.out, "このシャードの担当は無いので実行しない")

		return nil, nil
	}
	base, err := r.treeWithout(ctx, mine)
	if err != nil {
		return nil, []string{err.Error()}
	}
	_, problems := r.gomuIn(ctx, ".", "--base-sha", base)
	ran, err := r.checkRan(mine)
	if err != nil {
		problems = append(problems, err.Error())
	}

	return ran, problems
}

var errRan = errors.New("実行した変異が担当と違う")

// gomu は対象が無いときも、変異を作れないか実行できずにファイルを飛ばしたときも 0 で終わるので、
// レポートに載ったファイルと変異の数が担当と同じかを確かめる
func (r *runner) checkRan(mine []target) (map[string]record, error) {
	report, err := fs.ReadFile(os.DirFS(r.root), jsonReportFile)
	if err != nil {
		return nil, fmt.Errorf("対象になったファイルを確かめられない: %w", err)
	}
	files, err := parseReport(report)
	if err != nil {
		return nil, fmt.Errorf("対象になったファイルを確かめられない: %w", err)
	}
	want, ran, scores := map[string]int{}, map[string]int{}, map[string]record{}
	for _, t := range mine {
		want[t.name] = t.mutants
	}
	for _, f := range files {
		name := r.relToRoot(f.FilePath)
		ran[name] = *f.TotalMutants
		scores[name] = record{Total: *f.TotalMutants, Killed: *f.KilledMutants, NotViable: *f.NotViable}
	}
	wrong := differing(want, ran)
	for i, name := range wrong {
		wrong[i] = fmt.Sprintf("  %s: 担当 %d 件・実行した %d 件", name, want[name], ran[name])
	}
	if len(wrong) > 0 {
		return nil, fmt.Errorf("%w（gomu が変異を作れずに飛ばした、最上位から実行したときのパスが .gomuignore の行に当たる、"+
			`git が引用する文字（" や \ など）が名前にある、`+"コミットしていない変更がある、のどれか）:\n%s", errRan, strings.Join(wrong, "\n"))
	}

	return scores, nil
}

// レポートのパスは絶対パスで、最上位までの途中にシンボリックリンクがあると、その先のパスになりうる。
// 最上位の下のものと決められなければ元のまま返し、担当と違うものとして落とす
func (r *runner) relToRoot(p string) string {
	root, rootErr := filepath.EvalSymlinks(r.root)
	dir, dirErr := filepath.EvalSymlinks(filepath.Dir(p))
	if errors.Join(rootErr, dirErr) != nil {
		return p
	}
	rel, err := filepath.Rel(root, filepath.Join(dir, filepath.Base(p)))
	if err != nil {
		return p
	}

	return filepath.ToSlash(rel)
}
