package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	colorReset = "\x1b[0m"
	colorRed   = "\x1b[31m"
	colorGreen = "\x1b[32m"
	colorDim   = "\x1b[2m"
)

// CI のログやファイルへの出力では色と絵文字が化けるので、端末のときだけ付ける。
// NO_COLOR は https://no-color.org/ に合わせ、空でない値のときだけ効かせる
func Decorated(isTerminal bool, getenv func(string) string) bool {
	return isTerminal && getenv("NO_COLOR") == ""
}

// golang.org/x/term に頼らず、文字デバイスかどうかでパイプやファイルと見分ける
func IsTerminal(f *os.File) bool {
	st, err := f.Stat()

	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// 結果の行は out に、落ちた理由は errOut に書く（シェルの版と同じく、理由は標準エラーに出す）
type Printer struct {
	out, errOut io.Writer
	decorated   bool
}

func New(out, errOut io.Writer, decorated bool) *Printer {
	return &Printer{out: out, errOut: errOut, decorated: decorated}
}

func (p *Printer) Steps(total int) *Steps {
	return &Steps{p: p, total: total}
}

type Steps struct {
	p     *Printer
	total int
	done  int
}

// 理由が複数行でも手順の見出しと見分けが付くよう、行ごとに字下げする。problems が無ければ true を返す
func (s *Steps) Report(title string, problems []string) bool {
	s.done++
	counter := fmt.Sprintf("[%d/%d]", s.done, s.total)
	if len(problems) == 0 {
		line(s.p.out, counter, s.p.mark(true), title)

		return true
	}
	line(s.p.out, counter, s.p.mark(false), title)
	for _, problem := range problems {
		for l := range strings.SplitSeq(problem, "\n") {
			writef(s.p.errOut, "      %s\n", s.p.paint(colorDim, l))
		}
	}

	return false
}

func (p *Printer) Succeed(msg string) {
	line(p.out, p.mark(true), msg)
}

func (p *Printer) Fail(msg string) {
	line(p.errOut, p.mark(false), msg)
}

func (p *Printer) mark(ok bool) string {
	switch {
	case !p.decorated && ok:
		return "OK"
	case !p.decorated:
		return "NG"
	case ok:
		return p.paint(colorGreen, "✅")
	default:
		return p.paint(colorRed, "❌")
	}
}

func (p *Printer) paint(color, s string) string {
	if !p.decorated {
		return s
	}

	return color + s + colorReset
}

func line(w io.Writer, parts ...string) {
	writef(w, "%s\n", strings.Join(parts, " "))
}

// 書き出しに失敗しても伝える先が無いので捨てる（結果は終了コードで伝わる）
func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
