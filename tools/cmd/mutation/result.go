package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// MUTATION_OUT に 1 シャードにつき 1 つ書く。どのシャードも自分の担当しか実行せず、担当は自分で数えた対象から決めるので、
// 数えた対象がシャードによって違うと、どのシャードも担当しないファイルが出る。merge が全シャード分を突き合わせて見つける
type shardResult struct {
	Index int `json:"index"`
	Total int `json:"total"`
	// 分ける前の対象のすべてと、その変異の数
	Targets map[string]int `json:"targets"`
	Mine    []string       `json:"mine"`
	// 担当のうち、記録で済ませたものと変異の対象にしたもの。MUTATION_RECORDS を渡したときだけ書く
	Records map[string]record `json:"records,omitempty"`
}

func (s shardResult) String() string { return shard{index: s.Index, total: s.Total}.String() }

const shardFiles = "shard-*.json"

func (r *runner) writeShard(d division, records map[string]record) error {
	if r.outDir == "" {
		return nil
	}
	mine := make([]string, len(d.mine))
	for i, t := range d.mine {
		mine[i] = t.name
	}
	name := strings.ReplaceAll(shardFiles, "*", strconv.Itoa(r.shard.index))
	err := writeJSON(filepath.Join(r.outDir, name), shardResult{
		Index: r.shard.index, Total: r.shard.total, Targets: d.counts, Mine: mine, Records: records,
	})
	if err != nil {
		return fmt.Errorf("シャードの結果を書けない: %w", err)
	}

	return nil
}

func writeJSON(p string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("JSON にできない: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(p), dirPerm); err != nil {
		return fmt.Errorf("置き場所を作れない: %w", err)
	}
	if err := os.WriteFile(p, data, filePerm); err != nil {
		return fmt.Errorf("書けない: %w", err)
	}

	return nil
}

var errNoOut = errors.New("MUTATION_OUT が空（make mutation-merge MUTATION_OUT=<シャードの結果を集めたディレクトリ>）")

const (
	mergeSteps = 2
	readTitle  = "シャードの結果を読む"
	crossTitle = "シャードどうしの対象と担当を突き合わせる"
	keepTitle  = "次回のために記録をまとめる"
)

// 全シャードの結果から、対象の各ファイルを、ちょうど 1 つのシャードが担当したかを確かめる。担当が通ったかは各シャードが決める
func (r *runner) merge(ctx context.Context) bool {
	if r.outDir == "" {
		return r.stop(ctx, errNoOut.Error())
	}
	steps := mergeSteps
	if r.recordsFile != "" {
		steps++
	}
	progress := r.p.Steps(steps)
	shards, problems := readShards(r.outDir)
	read := progress.Report(readTitle, problems)
	crossed := progress.Report(crossTitle, checkShards(shards))
	// 落ちたシャードがあっても、ほかのシャードの記録は次回に使えるので残す
	kept := r.recordsFile == "" || progress.Report(keepTitle, r.keepRecords(shards))
	if !read || !crossed {
		return r.stop(ctx, "どのシャードも担当していないファイルがありうる")
	}
	if !kept {
		return r.stop(ctx, "記録を残せない")
	}
	r.p.Succeed(fmt.Sprintf("%d シャードの担当を合わせると、対象の %d ファイルになる", len(shards), len(shards[0].Targets)))

	return true
}

// 結果を出せなかったシャードの担当は、前の記録のまま残す
func (r *runner) keepRecords(shards []shardResult) []string {
	records := r.loadRecords()
	for _, s := range shards {
		maps.Copy(records, s.Records)
	}
	if err := writeJSON(r.recordsFile, records); err != nil {
		return []string{err.Error()}
	}

	return nil
}

// 読めないシャードがあっても残りは返す
func readShards(dir string) ([]shardResult, []string) {
	files := os.DirFS(dir)
	names, err := fs.Glob(files, shardFiles)
	if err != nil {
		return nil, []string{err.Error()}
	}
	var shards []shardResult
	var problems []string
	for _, name := range names {
		data, readErr := fs.ReadFile(files, name)
		var s shardResult
		if err := cmp.Or(readErr, json.Unmarshal(data, &s)); err != nil {
			problems = append(problems, name+" を読めない: "+err.Error())

			continue
		}
		shards = append(shards, s)
	}
	slices.SortFunc(shards, func(a, b shardResult) int { return cmp.Compare(a.Index, b.Index) })

	return shards, problems
}

func checkShards(shards []shardResult) []string {
	if len(shards) == 0 {
		return []string{"シャードの結果が 1 つも無い"}
	}
	first := shards[0]
	var problems []string
	seen := map[int]int{}
	for _, s := range shards {
		if s.Index < 1 || s.Index > s.Total || s.Total != first.Total {
			problems = append(problems, fmt.Sprintf("シャードの番号か総数が合わない: %s（1 つ目は %s）", s, first))
		}
		seen[s.Index]++
		if wrong := differing(first.Targets, s.Targets); len(wrong) > 0 {
			problems = append(problems, fmt.Sprintf("シャード %s の対象がシャード %s と違う: %s", s, first, strings.Join(wrong, "・")))
		}
	}
	for i := range first.Total {
		if n := seen[i+1]; n != 1 {
			problems = append(problems, fmt.Sprintf("シャード %d/%d の結果が %d 個ある", i+1, first.Total, n))
		}
	}
	// シャードが足りないなど、上で落ちたときの担当の過不足はその結果なので出さない
	if len(problems) > 0 {
		return problems
	}

	return checkCover(first.Targets, shards)
}

func checkCover(targets map[string]int, shards []shardResult) []string {
	want, got := map[string]int{}, map[string]int{}
	for name := range targets {
		want[name] = 1
	}
	for _, s := range shards {
		for _, name := range s.Mine {
			got[name]++
		}
	}
	wrong := differing(want, got)
	for i, name := range wrong {
		wrong[i] = fmt.Sprintf("%s: %d シャードが担当した（%d シャードのはず）", name, got[name], want[name])
	}

	return wrong
}

// 数の違う名前。片方に無いものは 0 とみなす
func differing(a, b map[string]int) []string {
	names := maps.Clone(b)
	if names == nil {
		names = map[string]int{}
	}
	maps.Copy(names, a)

	return slices.DeleteFunc(slices.Sorted(maps.Keys(names)), func(name string) bool { return a[name] == b[name] })
}
