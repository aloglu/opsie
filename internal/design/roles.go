package design

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Role is what a piece of text is for. opsie writes text with roles in it,
// and the design's palette decides what color each one is.
//
// A role is written as an ANSI 256-color number, from roleBase up, so that
// everything that measures, cuts or wraps text keeps working on it. Those
// numbers never reach a terminal: Styled turns them into the palette's.
type Role int

const (
	Plain Role = iota
	// Quiet is for labels and what only tells, Faint for what's quieter
	// than that.
	Quiet
	Faint
	// Link is what opens something, and Key is a key or what stands out.
	Link
	Key
	// Good is fine, Caution a warning and Trouble a problem.
	Good
	Caution
	Trouble
	// Chosen is a value of your own, in place of the one opsie has.
	Chosen
	// Of is the first of the kinds: Of + Role(CPU) and so on.
	Of
)

const roleBase = 200

// Number is the role as an ANSI 256-color number.
func (r Role) Number() int { return roleBase + int(r) }

// Say writes s in a role.
func (r Role) Say(s string) string {
	if s == "" {
		return ""
	}
	return "\x1b[38;5;" + strconv.Itoa(r.Number()) + "m" + s + "\x1b[39m"
}

// Clean takes the escape codes out of text from outside, which has to
// happen before it's given a role.
func Clean(s string) string { return ansi.Strip(s) }

func (p Palette) role(r Role) RGB {
	switch r {
	case Quiet:
		return p.Soft
	case Faint:
		return p.Faint
	case Link:
		return p.Link
	case Good:
		return p.Good
	case Caution:
		return p.WarnText
	case Trouble:
		return p.BadText
	case Chosen:
		return p.Own
	}
	if k := Kind(r - Of); k >= 0 && k < Kinds {
		return p.Kinds[k]
	}
	return p.Ink
}

// Styled writes text that has roles in it, and returns where it ended. All
// other escape codes are left out.
func (p *Pen) Styled(x, y int, s string) int {
	return p.styled(x, y, s, Plain, nil)
}

// styled is Styled with text that isn't in a role in the plain one. On what's
// selected, which is lit in a color, all of it is bold and in shades that can
// be read there.
func (p *Pen) styled(x, y int, s string, plain Role, lit *RGB) int {
	role, bold := plain, false
	for s != "" {
		i := strings.IndexByte(s, 0x1b)
		if i != 0 {
			if i < 0 {
				i = len(s)
			}
			ink := p.pal.role(role)
			if lit != nil {
				ink = Readable(ink, *lit)
			}
			x = p.Text(x, y, s[:i], ink, bold || role == Key || lit != nil)
			s = s[i:]
			continue
		}
		seq, _, n, _ := ansi.DecodeSequence(s, ansi.NormalState, nil)
		if n == 0 {
			break
		}
		s = s[n:]
		codes, ok := strings.CutSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
		if !ok {
			continue
		}
		list := strings.Split(codes, ";")
		for i := 0; i < len(list); i++ {
			switch n, _ := strconv.Atoi(list[i]); n {
			case 0:
				role, bold = plain, false
			case 1:
				bold = true
			case 22:
				bold = false
			case 39:
				role = plain
			case 38:
				if i+2 < len(list) && list[i+1] == "5" {
					n, _ := strconv.Atoi(list[i+2])
					if role = Role(n - roleBase); role < 0 || role >= Of+Role(Kinds) {
						role = plain
					}
					i += 2
				} else {
					i = len(list)
				}
			}
		}
	}
	return x
}

// Wrap breaks text with roles in it into lines w cells wide.
func Wrap(s string, w int) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(ansi.Wrap(s, max(w, 1), " "), "\n")
	// A role that runs over the end of a line goes on in the next one.
	open := ""
	for i, l := range lines {
		lines[i] = open + l
		for rest := l; rest != ""; {
			seq, _, n, _ := ansi.DecodeSequence(rest, ansi.NormalState, nil)
			if n == 0 {
				break
			}
			rest = rest[n:]
			switch {
			case !strings.HasPrefix(seq, "\x1b[") || !strings.HasSuffix(seq, "m"):
			case seq == "\x1b[m" || seq == "\x1b[0m":
				open = ""
			default:
				open += seq
			}
		}
	}
	return lines
}
