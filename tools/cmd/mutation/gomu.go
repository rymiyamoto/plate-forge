package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rymiyamoto/plate-forge/tools/internal/command"
)

// gomu のバージョンはここだけで決め、Renovate が上げる（renovate.json の customManagers）
const gomuPackage = "github.com/sivchari/gomu/cmd/gomu@v0.3.0"

const threshold = 85

const goMod = "go.mod"

const notIncremental = "--incremental=false"

// ゲートの対象にする Go のモジュール。どちらも gomu を実行する前にテストを実行する
func modules() []string { return []string{"packages/core", "tools"} }

// 取ってくる gomu を sum.golang.org の記録と照合するよう、入れるときだけ照合を外せる設定を
// 環境変数でも go env のファイル（GOENV）でも効かせない。実行するときは手元の環境のままにして、
// gomu が中で実行する go test を、先に実行するテストと同じ環境にする
func (r *runner) installGomu(ctx context.Context) []string {
	bin := filepath.Join(r.tmp, "bin")
	_, err := r.command(ctx, command.Call{
		Dir: r.root,
		Env: []string{
			"GOENV=off", "GOSUMDB=sum.golang.org", "GONOSUMDB=", "GOPRIVATE=", "GOINSECURE=", "GOFLAGS=",
			"GOBIN=" + bin, r.tmpEnv(),
		},
		Name: r.goBin, Args: []string{"install", gomuPackage}, Stream: true,
	})
	if err != nil {
		return []string{err.Error()}
	}
	gomu := filepath.Join(bin, "gomu")
	if st, err := os.Stat(gomu); err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o111 == 0 {
		return []string{"入れた gomu を動かせない: " + gomu}
	}
	r.gomu = gomu

	return nil
}

// テストが落ちたままだと、gomu はどの変異も killed と数えてゲートを通すので、先に実行して止める。
// ここは GO で渡した go で実行するが、gomu の中の go は PATH のものになる（gomuEnv）
func (r *runner) testModules(ctx context.Context) []string {
	if err := r.limitTests(ctx); err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, m := range modules() {
		_, err := r.command(ctx, command.Call{
			Dir: r.abs(m), Env: r.goEnv(r.goFlags), Name: r.goBin, Args: []string{"test", "./..."}, Stream: true,
		})
		if err != nil {
			problems = append(problems, m+": "+err.Error())
		}
	}

	return problems
}

// 変異で終わらなくなったテストを止める。gomu は --timeout（既定の 30 秒）で go だけを止め、test バイナリは
// 親を失って go test の既定の 10 分まで動き続ける。止まるまでの間に、増え続ける変異は CI のマシンのメモリを
// 使い切って runner ごと落とす。gomu には go test のフラグを渡す方法が無いので GOFLAGS に足す
const (
	// ビルドの時間を足しても gomu の --timeout より先に来る長さ
	testTimeout = "20s"
	// 同時に実行する 4 つが 16 GB のマシンに収まる大きさ（KiB）。Go は使わなくてもアドレスを 1 GB ほど取る。
	// macOS は ulimit -v を受けないので、上限なしで実行する
	limitScript = "ulimit -v 3145728 2>/dev/null\nexec \"$@\"\n"
)

// 変異は 1 つのテストが落ちれば killed に決まるので、残りを待たない。
// 先に実行するテストは、落ちたものをすべて見せるので付けない
const stopAtFirst = "-failfast"

func (r *runner) limitTests(ctx context.Context) error {
	script := filepath.Join(r.tmp, "limit")
	if err := os.WriteFile(script, []byte(limitScript), filePerm); err != nil {
		return fmt.Errorf("テストの上限を決めるスクリプトを置けない: %w", err)
	}
	// 環境変数で渡すと go env -w の値が効かなくなるので、どちらで決めたものも前に置いて引き継ぐ。
	// 同じフラグは後ろが勝つので、-timeout と -exec（gomu では stopAtFirst も）だけは手元の値でなくここの値になる
	out, err := r.command(ctx, command.Call{Dir: r.root, Name: r.goBin, Args: []string{"env", "GOFLAGS"}})
	if err != nil {
		return fmt.Errorf("GOFLAGS を読めない: %w", err)
	}
	r.userGoFlags = strings.TrimSpace(out)
	r.goFlags = strings.TrimSpace(r.userGoFlags + " -timeout=" + testTimeout + ` "-exec=sh '` + script + `'"`)

	return nil
}

func (r *runner) abs(rel string) string { return filepath.Join(r.root, filepath.FromSlash(rel)) }

// gomu はこの環境のまま中の go test を実行するので、先に実行する go test と --dry-run にも同じものを渡して
// 通り方と対象を揃える。先に実行する go test にだけは stopAtFirst を付けない。
//
// 揃うのは環境だけで、gomu は中の go build・go test を PATH の go で起動するので、GO に PATH と違う go を
// 渡すと先に実行するテストと go が揃わない。そのときビルドできない変異は not viable と数えられ、
// ゲートを誤って通すことはない。
//
// gomu の中の git が ASCII 以外のファイル名を引用符で囲むと、gomu が Go のファイルと見なさずに
// 黙って飛ばすので core.quotePath を切る（GIT_ で始まるものは外して渡すので、ここで決めたものだけが効く）
func (r *runner) gomuEnv() []string { return r.goEnv(r.goFlags + " " + stopAtFirst) }

func (r *runner) goEnv(goFlags string) []string {
	return []string{
		r.tmpEnv(), "GOFLAGS=" + goFlags,
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.quotePath", "GIT_CONFIG_VALUE_0=false",
	}
}

// gomu の結果のファイル。.gomu_history.json が残っていると前回から変わっていないファイルを飛ばし、
// 前のレポートが残っていると今回のものと取り違えるので、実行する前に消す
const (
	historyFile    = ".gomu_history.json"
	textReportFile = "mutation-report.txt"
	jsonReportFile = "mutation-report.json"
)

func clearResults(dir string) error {
	for _, f := range []string{historyFile, textReportFile, jsonReportFile} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("前の結果を消せない: %w", err)
		}
	}

	return nil
}

func gomuArgs() []string {
	return []string{"run", ".", "--ci-mode", "--threshold", strconv.Itoa(threshold), "--workers", "4", "--output", "text"}
}

// rel で gomu を実行し、レポートを書いたかと落ちた理由を返す。
// --ci-mode を付けないと --threshold を見ずに 0 で終わる。console の出力は数だけなので、
// 生き残った変異の場所が載る text のレポートも書かせ、ゲートで落ちても見えるよう先に出す。
// 対象が無いと gomu はレポートを書かずに 0 で終わるので、そのときは何も確かめない
func (r *runner) gomuIn(ctx context.Context, rel string, flags ...string) (bool, []string) {
	dir := r.abs(rel)
	if err := clearResults(dir); err != nil {
		return false, []string{err.Error()}
	}
	args := append(gomuArgs(), flags...)
	var problems []string
	_, err := r.command(ctx, command.Call{Dir: dir, Env: r.gomuEnv(), Name: r.gomu, Args: args, Stream: true})
	if err != nil {
		problems = append(problems, err.Error())
	}
	reports := os.DirFS(dir)
	text, textErr := fs.ReadFile(reports, textReportFile)
	wrote := textErr == nil
	if wrote {
		_, _ = r.out.Write(text)
	}
	report, err := fs.ReadFile(reports, jsonReportFile)
	switch {
	case err == nil:
		problems = append(problems, r.checkFiles(report)...)
	case wrote:
		problems = append(problems, jsonReportFile+" が無く、ファイルごとのスコアを確かめられない")
	default:
	}

	return wrote, problems
}

func (r *runner) checkFiles(report []byte) []string {
	files, err := parseReport(report)
	if err != nil {
		return []string{jsonReportFile + " からファイルごとのスコアを読めない: " + err.Error()}
	}
	// 型や定数だけのファイルのように変異が 1 件も作られなかったときで、確かめるものが無いので通す
	if len(files) == 0 {
		_, _ = fmt.Fprintln(r.out, "変異が 0 件だったので、ファイルごとのスコアは確かめない")

		return nil
	}
	if low := lowFiles(files); len(low) > 0 {
		return []string{fmt.Sprintf("ファイルごとのスコアがしきい値 %d%% を下回る（killed/viable）:\n%s",
			threshold, strings.Join(low, "\n"))}
	}

	return nil
}

type fileScore struct {
	FilePath      string `json:"filePath"`
	TotalMutants  *int   `json:"totalMutants"`
	KilledMutants *int   `json:"killedMutants"`
	NotViable     *int   `json:"notViable"`
}

var (
	errNoFiles   = errors.New("files が無い")
	errNoNumbers = errors.New("totalMutants・killedMutants・notViable が無い")
)

// gomu のゲートは 1 回に実行したファイルの合計のスコアだけを見て、ファイルごとには見ないので、
// --ci-mode で書く mutation-report.json の files からファイルごとのスコアを読む
func parseReport(report []byte) ([]fileScore, error) {
	var top struct {
		Files json.RawMessage `json:"files"`
	}
	if err := json.Unmarshal(report, &top); err != nil {
		return nil, fmt.Errorf("JSON でない: %w", err)
	}
	if !bytes.HasPrefix(bytes.TrimSpace(top.Files), []byte("{")) {
		return nil, errNoFiles
	}
	var byName map[string]fileScore
	if err := json.Unmarshal(top.Files, &byName); err != nil {
		return nil, fmt.Errorf("files を読めない: %w", err)
	}
	files := make([]fileScore, 0, len(byName))
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		f := byName[name]
		if f.TotalMutants == nil || f.KilledMutants == nil || f.NotViable == nil {
			return nil, fmt.Errorf("%w: %s", errNoNumbers, name)
		}
		files = append(files, f)
	}

	return files, nil
}

func reaches(killed, viable int) bool { return killed*100 >= threshold*viable }

// スコアは killed ÷ (全体 − not viable) で、not viable を除くと 0 になるファイルは見ない
func lowFiles(files []fileScore) []string {
	var low []string
	for _, f := range files {
		viable := *f.TotalMutants - *f.NotViable
		if viable > 0 && !reaches(*f.KilledMutants, viable) {
			low = append(low, fmt.Sprintf("  %s: %d/%d", f.FilePath, *f.KilledMutants, viable))
		}
	}

	return low
}

// gomu --dry-run の出力の「<パス> (<数> mutants)」の行
var dryRunFile = regexp.MustCompile(`(?m)^(.*) \(([0-9]+) mutants\)$`)

// 生成コードの印を見ずに数える
const includeGenerated = "--include-generated"

// dir で gomu --dry-run を実行し、ゲートの対象になるファイル（実行した場所からの相対パス）を返す
func (r *runner) dryRun(ctx context.Context, dir string, flags ...string) (map[string]bool, error) {
	out, err := r.dryRunOutput(ctx, dir, append([]string{notIncremental}, flags...)...)
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, m := range dryRunFile.FindAllStringSubmatch(out, -1) {
		files[m[1]] = true
	}

	return files, nil
}

func (r *runner) dryRunOutput(ctx context.Context, dir string, flags ...string) (string, error) {
	args := append([]string{"run", ".", "--dry-run"}, flags...)
	out, err := r.command(ctx, command.Call{Dir: dir, Env: r.gomuEnv(), Name: r.gomu, Args: args})
	if err != nil {
		return "", fmt.Errorf("gomu --dry-run: %w", err)
	}

	return out, nil
}
