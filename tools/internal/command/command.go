package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

type Call struct {
	Dir string
	// 引き継いだ環境の後ろに足す。同じ名前があればこちらが勝つ（[exec.Cmd] の Env は後ろの値を使う）
	Env  []string
	Name string
	Args []string
	// true なら出力を受け取らず、その場で端末へ流す（go vet や TinyGo の長い出力を見せるため）
	Stream bool
	// true なら、終了コードが 0 でも標準エラーに何か出ていれば失敗にする。Stream とは一緒に使えない
	FailOnStderr bool
	// true なら別のセッションで起動し、端末の Ctrl-C や、呼び出し元がプロセスグループを止めるシグナルを届かせない
	Detach bool
}

func (c Call) String() string {
	return strings.Join(append([]string{c.Name}, c.Args...), " ")
}

// go・golangci-lint・tinygo・node を起動するところ。テストではフェイクに差し替えて、変異ごとに
// 数十のプロセスを起動しないようにする。Stream でないときは標準出力を返す
type Func func(ctx context.Context, c Call) (string, error)

// 落ちた理由は標準エラーに出るので、受け取っていればそれを「exit status 1」より先に見せる
type Error struct {
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}

	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// 取り消してから、子が後片付けを終えるのを待つ長さ。過ぎたら子を SIGKILL で止めて戻る
const waitDelay = 10 * time.Second

// make から受け継いだ環境はそのまま渡す（GOFLAGS・GOPATH などは手元の go の設定として効かせる）。
// Detach でない子はツールと同じプロセスグループで起動し、端末の Ctrl-C などはこれまでどおり子にも届かせる。
// ツールだけにシグナルが来て ctx が取り消されたときは、子に SIGINT を送る。go は SIGINT なら
// 作業場所（$TMPDIR/go-build*）を消してから終わるが、SIGTERM では消さずに終わるため。
// ただし go は SIGINT を test バイナリや compile に伝えず終わるのを待つので、それらが waitDelay の
// うちに終わらなければ go は SIGKILL され、作業場所（go-build*・test バイナリ）は残る。
// gomu はシグナルを扱わず自分の子へ伝えないので、SIGINT で gomu が終わると、
// gomu の中の go test は孤児になって走り切るまで残りうる。孤児は一時ディレクトリの下の TMPDIR を使い続けるので、
// 後片付けが「一時ディレクトリを消せない」で落ちたり、消したあとにファイルが残ったりしうる
func New(environ []string, stdout, stderr io.Writer) Func {
	return newFunc(environ, stdout, stderr, waitDelay)
}

func newFunc(environ []string, stdout, stderr io.Writer, delay time.Duration) Func {
	return func(ctx context.Context, c Call) (string, error) {
		cmd := exec.CommandContext(ctx, c.Name, c.Args...)
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
		cmd.WaitDelay = delay
		cmd.Dir = c.Dir
		// nil のままだと親の環境をそのまま使うので、空でも空のまま渡す
		cmd.Env = append([]string{}, slices.Concat(environ, c.Env)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: c.Detach}
		var out, errOut bytes.Buffer
		if c.Stream {
			cmd.Stdout, cmd.Stderr = stdout, stderr
		} else {
			cmd.Stdout, cmd.Stderr = &out, &errOut
		}
		if err := cmd.Run(); err != nil {
			return "", &Error{Stderr: strings.TrimSpace(errOut.String()), Err: fmt.Errorf("%s: %w", c, err)}
		}
		if c.FailOnStderr && errOut.Len() > 0 {
			return "", &Error{Stderr: strings.TrimSpace(errOut.String()), Err: errWarned}
		}

		return out.String(), nil
	}
}

var errWarned = errors.New("標準エラーに出力がある")

var (
	errEmpty    = errors.New("空")
	errRelative = errors.New("実行する場所がリポジトリの最上位と違うので、絶対パスか PATH 上のコマンド名で渡す")
	errNotFound = errors.New("見つからない")
)

// make の変数で渡したツールを絶対パスに決める。make のシェルは引用符なしの先頭の ~/ を展開していたので、
// それだけはここで展開する。ツールは packages/core などに移ってから実行するので、相対パスは受けない
func Resolve(name, home string, lookPath func(string) (string, error)) (string, error) {
	if name == "" {
		return "", errEmpty
	}
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		name = filepath.Join(home, rest)
	}
	if strings.Contains(name, "/") && !filepath.IsAbs(name) {
		return "", fmt.Errorf("%w: %s", errRelative, name)
	}
	p, err := lookPath(name)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", errNotFound, name, err)
	}
	// PATH に相対の場所があると、そこから見つけたものは相対パスのまま返る
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%w: %s", errRelative, p)
	}

	return p, nil
}

// GO=true のように、何もせずに 0 で終わるものを渡すと何も確かめずに通るので、バージョンの出力の形式で見分ける
type Probe struct {
	Args []string
	// 末尾の改行を落とした出力の全体に合わせる（後ろに別の行が続くものは通さない）
	Want *regexp.Regexp
}

var (
	// 「go version go1.26.0 linux/amd64」か、手元で作った
	// 「go version devel go1.27-abc … linux/amd64」
	goVersionOut = regexp.MustCompile(`^go version (go[0-9]|devel )[^\n]* [^\s/]+/[^\s/]+$`)
	// 「tinygo version 0.42.0 darwin/arm64
	// (using go version go1.27.5 and LLVM version 22.1.4)」
	tinygoVersionOut = regexp.MustCompile(`^tinygo version [0-9][^\n]* [^\s/]+/[^\s/]+ \(using go version [^\n]*\)$`)
	// 「v26.15.1」か、リリース前の「v26.0.0-rc.1」「v26.0.0-nightly2026…」
	// 「v24.0.0-v8-canary2025…」（プレリリース部分には -・. も使えるが、その先頭と末尾は英数字に限る）
	nodeVersionOut = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]([0-9A-Za-z.-]*[0-9A-Za-z])?)?$`)

	errVersion = errors.New("バージョンの出力の形式が違う")
)

func GoVersion() Probe     { return Probe{Args: []string{"version"}, Want: goVersionOut} }
func TinyGoVersion() Probe { return Probe{Args: []string{"version"}, Want: tinygoVersionOut} }
func NodeVersion() Probe   { return Probe{Args: []string{"--version"}, Want: nodeVersionOut} }

func CheckVersion(ctx context.Context, run Func, dir, bin string, p Probe) error {
	c := Call{Dir: dir, Name: bin, Args: p.Args}
	out, err := run(ctx, c)
	if err != nil {
		return fmt.Errorf("バージョンを読めない: %w", err)
	}
	if v := TrimOutput(out); !p.Want.MatchString(v) {
		return fmt.Errorf("%w: %s: %q", errVersion, c, v)
	}

	return nil
}

// 「a\nb\n」のような出力の末尾の改行だけを落とす（シェルの $(...) と同じ）
func TrimOutput(s string) string {
	return strings.TrimRight(s, "\n")
}

// git は hook に GIT_DIR・GIT_INDEX_FILE などを渡す。引き継ぐと実行する場所でなくそのリポジトリを読み書きし、
// GIT_DIR だけがあると今いるディレクトリを最上位と取り違えるので外す。どれが効くかは git のバージョンで増えるので
// GIT_ で始まるものはすべて外す。親の環境をそのまま渡さないよう、空でも nil にしない
// （[exec.Cmd] の Env は nil なら親の環境を使う）
func WithoutGitEnv(environ []string) []string {
	env := []string{}
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}

	return env
}
