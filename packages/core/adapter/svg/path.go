package svg

import (
	"math"
	"strings"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/curve"
	"github.com/rymiyamoto/plate-forge/packages/core/domain/outline"
)

const maxPathArguments = len("nnnffnn") // A

type pathReader struct {
	scanner

	b *builder
	// 直前の曲線の最後の制御点。S は C・S の、T は Q・T の後だけ折り返して使う
	control outline.Point
	// 直前のコマンド。S は C、T は Q にしてある
	previous byte
}

func drawPath(b *builder, d string) error {
	if strings.Trim(d, spaces) == "none" {
		return nil
	}
	p := pathReader{scanner: scanner{s: d}, b: b}
	p.skipSpace()
	if !p.atEnd() && upper(p.s[p.pos]) != 'M' {
		return p.errorf("path must start with M")
	}
	for !p.atEnd() {
		if err := p.command(); err != nil {
			return err
		}
		p.skipSpace()
	}
	return nil
}

func upper(c byte) byte {
	if 'a' <= c && c <= 'z' {
		return c - 'a' + 'A'
	}
	return c
}

// n は数値、f は円弧のフラグ
func pathArguments(cmd byte) string {
	switch cmd {
	case 'H', 'V':
		return "n"
	case 'M', 'L', 'T':
		return "nn"
	case 'S', 'Q':
		return "nnnn"
	case 'C':
		return "nnnnnn"
	case 'A':
		return "nnnffnn"
	default:
		return ""
	}
}

func (p *pathReader) command() error {
	letter := p.s[p.pos]
	cmd := upper(letter)
	kinds := pathArguments(cmd)
	if kinds == "" && cmd != 'Z' {
		return p.errorf("expected a path command")
	}
	p.pos++
	if cmd == 'Z' {
		p.b.closePath()
		p.previous = cmd
		return nil
	}
	relative := letter != cmd
	p.skipSpace()
	for more := true; more; {
		start := p.pos
		args, err := p.arguments(kinds)
		if err != nil {
			return err
		}
		var base outline.Point
		if relative {
			base = p.b.cur
		}
		p.draw(cmd, base, args)
		if p.b.err != nil {
			p.pos = start
			return p.errorf(p.b.err.Error())
		}
		// M に続く 2 組目からは L
		if cmd == 'M' {
			cmd = 'L'
		}
		if more, err = p.more(); err != nil {
			return err
		}
	}
	return nil
}

func (p *pathReader) arguments(kinds string) ([maxPathArguments]float64, error) {
	var args [maxPathArguments]float64
	for i := range len(kinds) {
		if i > 0 {
			p.skipSeparator()
		}
		read := p.number
		if kinds[i] == 'f' {
			read = p.flag
		}
		v, err := read()
		if err != nil {
			return args, err
		}
		args[i] = v
	}
	return args, nil
}

// 円弧のフラグは 1 文字で、後ろの数値と区切らずに書ける
func (p *pathReader) flag() (float64, error) {
	switch {
	case p.skipByte('0'):
		return 0, nil
	case p.skipByte('1'):
		return 1, nil
	default:
		return 0, p.errorf("expected an arc flag 0 or 1")
	}
}

// base は相対のコマンドなら今の点、絶対なら原点
func (p *pathReader) draw(cmd byte, base outline.Point, a [maxPathArguments]float64) {
	const arcEnd = len("nnnff")
	point := func(i int) outline.Point { return outline.Point{X: base.X + a[i], Y: base.Y + a[i+1]} }
	switch cmd {
	case 'M':
		p.b.moveTo(point(0))
	case 'L':
		p.b.lineTo(point(0))
	case 'H':
		p.b.lineTo(outline.Point{X: base.X + a[0], Y: p.b.cur.Y})
	case 'V':
		p.b.lineTo(outline.Point{X: p.b.cur.X, Y: base.Y + a[0]})
	case 'A':
		p.b.ellipticalArc(ellipse{
			rx: math.Abs(a[0]), ry: math.Abs(a[1]), tilt: radians(a[2]), large: a[3] != 0, positive: a[4] != 0,
		}, point(arcEnd))
	default:
		cmd = p.drawCurve(cmd, point)
	}
	p.previous = cmd
}

func (p *pathReader) drawCurve(cmd byte, point func(int) outline.Point) byte {
	const second, third = 2, 4
	switch cmd {
	case 'C':
		p.cubic(point(0), point(second), point(third))
	case 'S':
		p.cubic(p.reflected('C'), point(0), point(second))
	case 'Q':
		p.quad(point(0), point(second))
	default: // T
		p.quad(p.reflected('Q'), point(0))
	}
	if cmd == 'C' || cmd == 'S' {
		return 'C'
	}
	return 'Q'
}

func (p *pathReader) cubic(c1, c2, end outline.Point) {
	p.b.cubicTo(c1, c2, end)
	p.control = c2
}

func (p *pathReader) quad(c, end outline.Point) {
	p.b.quadTo(c, end)
	p.control = c
}

// 今の点をはさんで反対側
func (p *pathReader) reflected(kind byte) outline.Point {
	if p.previous != kind {
		return p.b.cur
	}
	const beyond = 2
	return curve.Lerp(p.control, p.b.cur, beyond)
}

type ellipse struct {
	rx, ry, tilt    float64
	large, positive bool
}

// 楕円を単位円に移して中心を解く
// （https://www.w3.org/TR/SVG2/implnote.html#ArcImplementationNotes）
func (b *builder) ellipticalArc(e ellipse, end outline.Point) {
	if end == b.cur {
		return
	}
	if e.rx == 0 || e.ry == 0 {
		b.lineTo(end)
		return
	}
	const half = 0.5
	mid := curve.Lerp(b.cur, end, half)
	// 中点から見た始点。終点は原点をはさんで反対側
	from := rotation(-e.tilt).apply(outline.Point{X: b.cur.X - mid.X, Y: b.cur.Y - mid.Y})
	from.X /= e.rx
	from.Y /= e.ry
	d := math.Hypot(from.X, from.Y)
	// 届かない半径は、届くまで広げる
	grow := max(d, 1)
	from.X /= grow
	from.Y /= grow
	d /= grow
	k := math.Sqrt(max(0, 1/(d*d)-1))
	if e.large == e.positive {
		k = -k
	}
	center := outline.Point{X: k * from.Y, Y: -k * from.X}
	start := math.Atan2(from.Y-center.Y, from.X-center.X)
	sweep := math.Atan2(-from.Y-center.Y, -from.X-center.X) - start
	if e.positive && sweep < 0 {
		sweep += fullTurn
	}
	if !e.positive && sweep > 0 {
		sweep -= fullTurn
	}
	circle := translation(mid.X, mid.Y).mul(rotation(e.tilt)).
		mul(scaling(e.rx*grow, e.ry*grow)).mul(translation(center.X, center.Y))
	b.arc(circle, start, sweep, end)
}
