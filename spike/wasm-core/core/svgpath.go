package core

import (
	"strconv"
	"strings"

	clip "github.com/bolom009/go-clipper2"
)

// ParsePathData: minimal SVG path-data parser (M L H V C Q Z, abs+rel). Spike only.
func ParsePathData(d string, tol float64) clip.PathsD {
	toks := tokenize(d)
	f := newFlattener(tol)
	var cmd byte
	cur := [2]float64{}
	start := cur
	num := func(i *int) float64 { v, _ := strconv.ParseFloat(toks[*i], 64); *i++; return v }
	for i := 0; i < len(toks); {
		if c := toks[i][0]; (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			cmd = c
			i++
		}
		rel := cmd >= 'a'
		off := func(x, y float64) [2]float64 {
			if rel {
				return [2]float64{cur[0] + x, cur[1] + y}
			}
			return [2]float64{x, y}
		}
		switch cmd | 0x20 {
		case 'm':
			p := off(num(&i), num(&i))
			f.moveTo(p)
			cur, start = p, p
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'l':
			p := off(num(&i), num(&i))
			f.lineTo(p)
			cur = p
		case 'h':
			x := num(&i)
			if rel {
				x += cur[0]
			}
			cur = [2]float64{x, cur[1]}
			f.lineTo(cur)
		case 'v':
			y := num(&i)
			if rel {
				y += cur[1]
			}
			cur = [2]float64{cur[0], y}
			f.lineTo(cur)
		case 'c':
			c1, c2, p := off(num(&i), num(&i)), off(num(&i), num(&i)), off(num(&i), num(&i))
			f.cubeTo(c1, c2, p)
			cur = p
		case 'q':
			c, p := off(num(&i), num(&i)), off(num(&i), num(&i))
			f.quadTo(c, p)
			cur = p
		case 'z':
			f.close()
			cur = start
		default:
			i++
		}
	}
	return f.done()
}

func tokenize(d string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for i := 0; i < len(d); i++ {
		c := d[i]
		switch {
		case (c >= 'a' && c <= 'z' && c != 'e') || (c >= 'A' && c <= 'Z' && c != 'E'):
			flush()
			out = append(out, string(c))
		case c == ' ' || c == ',' || c == '\n' || c == '\t':
			flush()
		case c == '-' && b.Len() > 0 && d[i-1] != 'e' && d[i-1] != 'E':
			flush()
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return out
}
