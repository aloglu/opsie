package design

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestTextKeepsItsCells(t *testing.T) {
	c := NewCanvas(12, 1, RGB{})
	// Nothing from outside may steer the terminal.
	c.Text(0, 0, "a\x1b[31mb\n写真é", RGB{255, 255, 255}, false)
	if got := ansi.Strip(c.String()); strings.TrimRight(got, " ") != "a[31mb写真é" || ansi.StringWidth(got) != 12 {
		t.Errorf("%q", got)
	}
	// Half of a wide character can't stay behind.
	c.Text(7, 0, "x", RGB{}, false)
	if got := ansi.Strip(c.String()); ansi.StringWidth(got) != 12 || strings.Contains(got, "写") || !strings.Contains(got, " x真") {
		t.Errorf("%q", got)
	}
	c.Text(-3, 5, "off the screen", RGB{}, false)
	c.Text(11, 0, "写", RGB{}, false)
	if got := ansi.StringWidth(c.String()); got != 12 {
		t.Errorf("%d wide", got)
	}
}

func TestColumnsKeepTheHighest(t *testing.T) {
	v := make([]float64, 288)
	v[100] = 1
	for _, n := range []int{1, 7, 60, 288, 500} {
		high := 0.0
		for _, x := range Columns(v, n) {
			high = max(high, x)
		}
		if high != 1 {
			t.Errorf("%d columns lost the spike", n)
		}
	}
	if got := len(Columns(nil, 3)); got != 3 {
		t.Errorf("%d columns", got)
	}
}

func TestAreaIsAnAmount(t *testing.T) {
	c := NewCanvas(3, 2, RGB{})
	c.Area(0, 0, 3, 2, []float64{0, .5, 1}, func(_, _ float64, _ RGB, _ int) RGB { return RGB{9, 9, 9} })
	if got := ansi.Strip(c.String()); got != "  ▀\n ▀▀" {
		t.Errorf("%q", got)
	}
}

func TestRolesBecomeThePalettesColors(t *testing.T) {
	pal := Palette{Ink: RGB{1, 1, 1}, Soft: RGB{2, 2, 2}, WarnText: RGB{3, 3, 3}, Link: RGB{4, 4, 4}}
	pal.Kinds[Disk] = RGB{5, 5, 5}
	p := &Pen{Canvas: NewCanvas(30, 1, RGB{}), pal: pal}
	// Other colors, links and whatever else don't come through.
	s := "a" + Quiet.Say("b") + "c" + Caution.Say("d") + "\x1b[1me\x1b[22mf\x1b[31mg\x1b[0m\x1b]8;;http://x\x07h\x1b]8;;\x07" + Key.Say("i") + (Of + Role(Disk)).Say("j")
	if end := p.Styled(0, 0, s); end != 10 {
		t.Errorf("it's %d wide", end)
	}
	if got := strings.TrimSpace(ansi.Strip(p.String())); got != "abcdefghij" {
		t.Errorf("%q", got)
	}
	want := []uint8{1, 2, 1, 3, 1, 1, 1, 1, 1, 5}
	for i, n := range want {
		if c := p.cells[i]; c.fg[0] != n || c.isBold() != (i == 4 || i == 8) {
			t.Errorf("%s is %v, bold %v", p.cellText(c), c.fg, c.isBold())
		}
	}
}

func TestWrapKeepsRoles(t *testing.T) {
	pal := Palette{Ink: RGB{1}, WarnText: RGB{3}}
	for i, l := range Wrap("one "+Caution.Say("two three four five")+" six", 9) {
		p := &Pen{Canvas: NewCanvas(9, 1, RGB{}), pal: pal}
		p.Styled(0, 0, l)
		for _, c := range p.cells {
			if txt := p.cellText(c); strings.Contains("twothreefourfive", txt) && i > 0 && i < 3 && c.fg != pal.WarnText {
				t.Errorf("line %d: %q lost its role", i, txt)
			}
		}
	}
}

// Mixing goes by a table, which has to have every color there is.
func TestMixKeepsColors(t *testing.T) {
	for i := range 256 {
		c := RGB{uint8(i), uint8(i), uint8(i)}
		if got := Mix(c, c, .5); got != c {
			t.Errorf("%v mixed with itself is %v", c, got)
		}
	}
}

// A canvas that's used again has nothing left of the last one on it.
func TestCanvasesStartClean(t *testing.T) {
	for range 5 {
		c := NewCanvas(8, 2, RGB{1, 2, 3})
		for _, p := range c.cells {
			if p != (cell{ch: ' ', fg: c.ground, bg: c.ground}) {
				t.Fatalf("it starts with %+v", p)
			}
		}
		c.Text(0, 0, "left", RGB{9, 9, 9}, true)
		c.done()
	}
}

// What comes from outside, like a log, can't steer the terminal.
func TestTextHasNoControlCharacters(t *testing.T) {
	for _, s := range []string{"a\x1b]0;x\x07b", "a\x1b[2Jb", "a\x9b2Jb", "a\u009b2Jb", "a\x9d0;x\x9cb", "é\x9bb", "a\r\n\bb", "a\x7fb", "a\u202eb"} {
		c := NewCanvas(20, 1, RGB{})
		c.Text(0, 0, s, RGB{255, 255, 255}, false)
		out := ansi.Strip(c.String())
		if !utf8.ValidString(c.String()) || strings.ContainsFunc(out, func(r rune) bool { return unicode.IsControl(r) || r == '\u202e' }) {
			t.Errorf("%q gets to the terminal as %q", s, out)
		}
	}
}

// The scroll bar is half a column. It leaves what's behind the cells as it is:
// terminals go on with that of the last column into their margin.
func TestThumbStaysInItsColumn(t *testing.T) {
	red, ink := Hex("#aa2030"), Hex("#ffffff")
	c := NewCanvas(4, 3, Hex("#101018"))
	c.Rect(0, 1, 4, 1, red)
	c.Text(3, 2, "x", ink, false)
	var was []RGB
	for y := range 3 {
		was = append(was, c.at(3, y).bg)
	}
	c.thumb(3, 0, 5, ink) // and nothing under the screen
	for y, r := range []rune("▐▐x") {
		p := c.at(3, y)
		if p.rune() != r {
			t.Errorf("row %d has %q, not %q", y, p.rune(), r)
		}
		if p.bg != was[y] {
			t.Errorf("row %d has %v behind it, not %v", y, p.bg, was[y])
		}
	}
}
