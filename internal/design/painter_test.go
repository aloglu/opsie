package design

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// terminal is as much of one as the painter needs: it moves, sets colors and
// shows text.
type terminal struct {
	*Canvas
	x, y int
	pen  cell
}

func (c *terminal) take(t *testing.T, s string) {
	t.Helper()
	for s != "" {
		if s[0] == '\x1b' {
			end := 2 + strings.IndexFunc(s[2:], func(r rune) bool { return r >= '@' })
			args, kind := s[2:end], s[end]
			s = s[end+1:]
			switch {
			case strings.HasPrefix(args, "?"):
			case kind == 'H':
				if n, _ := fmt.Sscanf(args, "%d;%d", &c.y, &c.x); n != 2 {
					t.Fatalf("goes to %q", args)
				}
				c.x, c.y = c.x-1, c.y-1
			case kind == 'C':
				n, _ := strconv.Atoi(args)
				c.x += n
			case kind == 'X':
				n, _ := strconv.Atoi(args)
				if c.x+n > c.W {
					t.Fatalf("clears %d at %d", n, c.x)
				}
				for i := range n {
					p := c.putRune(c.x+i, c.y, ' ')
					p.fg, p.bg = RGB{}, c.pen.bg
				}
			case kind == 'm':
				var v RGB
				for more := true; more; {
					var one string
					one, args, more = strings.Cut(args, ";")
					switch one {
					case "":
						c.pen = cell{}
					case "1":
						c.pen.ch |= cellBold
					case "22":
						c.pen.ch &^= cellBold
					case "38", "48":
						if n, _ := fmt.Sscanf(args, "2;%d;%d;%d", &v[0], &v[1], &v[2]); n != 3 {
							t.Fatalf("sets %q", args)
						}
						if one == "38" {
							c.pen.fg = v
						} else {
							c.pen.bg = v
						}
						parts := strings.SplitN(args, ";", 5)
						if more = len(parts) == 5; more {
							args = parts[4]
						}
					default:
						t.Fatalf("sets %q", one)
					}
				}
			default:
				t.Fatalf("does %q %c", args, kind)
			}
			continue
		}
		cluster, w := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		s = s[len(cluster):]
		if c.x+w > c.W || c.y >= c.H {
			t.Fatalf("writes %q at %d, %d", cluster, c.x, c.y)
		}
		for i := range w {
			var p *cell
			if i == 0 {
				p = c.putCluster(c.x, c.y, cluster)
				if c.pen.isBold() {
					p.ch |= cellBold
				}
			} else {
				p = c.putRune(c.x+i, c.y, 0)
			}
			p.fg, p.bg = c.pen.fg, c.pen.bg
		}
		c.x += w
	}
}

// putCluster writes a cluster string (single or multi-rune) into cell (x, y).
func (c *Canvas) putCluster(x, y int, text string) *cell {
	if text == "" {
		return c.putRune(x, y, 0)
	}
	if len(text) == 1 && text[0] < 0x80 {
		return c.putRune(x, y, rune(text[0]))
	}
	r, n := utf8.DecodeRuneInString(text)
	if n == len(text) {
		return c.putRune(x, y, r)
	}
	p := c.putRune(x, y, 0)
	if p != nil {
		p.ch = cellMulti
		p.extra = c.addExtra(text)
	}
	return p
}

// Whatever was on the screen, what's written turns it into what's drawn, and
// when nothing changed nothing is written.
func TestPainterWritesWhatChanged(t *testing.T) {
	const w, h = 40, 12
	r := rand.New(rand.NewSource(1))
	texts := []string{"a", "opsie  2.3K/s", "▀▄", "写真", "é", "👩‍👩‍👧 x", " ", "▁▂▃"}
	// Some are alike and some aren't.
	color := func() RGB { return RGB{uint8(r.Intn(8)), uint8(r.Intn(2)), 9} }
	draw := func(c *Canvas) {
		for range 1 + r.Intn(6) {
			if x, y := r.Intn(w), r.Intn(h); r.Intn(3) == 0 {
				c.Rect(x, y, r.Intn(9), r.Intn(4), color())
			} else {
				c.Text(x, y, texts[r.Intn(len(texts))], color(), r.Intn(2) == 0)
			}
		}
	}
	p := &Painter{profile: colorprofile.TrueColor}
	screen := &terminal{Canvas: NewCanvas(w, h, RGB{1, 2, 3})}
	var was *Canvas
	for round := range 600 {
		c := NewCanvas(w, h, RGB{})
		if was != nil {
			copy(c.cells, was.cells)
			c.extra = append([]string(nil), was.extra...)
		}
		draw(c)
		p.synced, p.erases = round%2 == 0, round%3 > 0
		if round%50 == 0 {
			was = nil // all of it
		}
		drawn := append([]cell(nil), c.cells...)
		screen.take(t, string(p.changes(nil, was, c)))
		for i := range c.cells {
			// What's kept is what the terminal shows, to the letter, so that
			// what's off never adds up.
			if shown := screen.cells[i]; shown.ch != 0 && (c.cells[i].bg != shown.bg || !c.cells[i].blank() && c.cells[i].fg != shown.fg) {
				t.Fatalf("round %d: at %d, %d there's %+v, not %+v as kept", round, i%w, i/w, shown, c.cells[i])
			}
			if !sameCell(c, &drawn[i], c, &c.cells[i]) {
				t.Fatalf("round %d: at %d, %d %+v became %+v", round, i%w, i/w, drawn[i], c.cells[i])
			}
			if c.cells[i].ch == 0 && screen.cells[i].ch == 0 {
				continue // the other half of a wide character
			}
			if !sameCell(c, &c.cells[i], screen.Canvas, &screen.cells[i]) {
				t.Fatalf("round %d: at %d, %d there's %+v (%q), not %+v (%q)", round, i%w, i/w, screen.cells[i], screen.cellText(screen.cells[i]), c.cells[i], c.cellText(c.cells[i]))
			}
		}
		if b := p.changes(nil, c, c); len(b) != 0 {
			t.Fatalf("round %d: %q for nothing", round, b)
		}
		was = c
	}
}

// With fewer colors the terminal gets ones it has, and without any only text.
func TestPainterWithFewerColors(t *testing.T) {
	c := NewCanvas(5, 1, Hex("#101820"))
	c.Text(0, 0, "opsie", Hex("#ff5f5f"), false)
	for profile, want := range map[colorprofile.Profile]string{
		colorprofile.ANSI256: "\x1b[38;5;203;48;5;", colorprofile.ANSI: "\x1b[9", colorprofile.ASCII: "\x1b[m\x1b[1;1Hopsie",
	} {
		got := string((&Painter{profile: profile}).changes(nil, nil, c))
		if !strings.Contains(got, want) || strings.Contains(got, ";2;") {
			t.Errorf("%v: %q", profile, got)
		}
	}
}

// The painter only paints on the screen for programs, and paints all of it
// again when anything else was written there.
func TestPainterAroundBubbleTea(t *testing.T) {
	from, to, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	p := NewPainter(to)
	show := func(s string) {
		c := NewCanvas(8, 1, RGB{})
		c.Text(0, 0, s, RGB{9, 9, 9}, false)
		p.Show(c)
		for range 200 {
			p.mu.Lock()
			done := p.shown == c
			p.mu.Unlock()
			if done {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("never painted")
	}
	show("early") // not on the shell's screen
	p.Write([]byte("\x1b[?1049h\x1b[2J"))
	show("eerly")
	p.Write([]byte("\x1b]2;title\x07"))
	p.Write([]byte("\x1b[?1049l"))
	show("late") // after it has ended
	to.Close()
	all, _ := io.ReadAll(from)
	got := ansi.Strip(string(all))
	if want := "early   " + "e" + "eerly   "; got != want {
		t.Errorf("%q, not %q", got, want)
	}
	if i := bytes.Index(all, shellScreen); i < 0 || i+len(shellScreen) != len(all) {
		t.Errorf("after the end: %q", all[max(i, 0):])
	}
}
