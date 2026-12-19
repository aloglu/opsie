package design

import (
	"strings"
	"testing"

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
		if c := p.cells[i]; c.fg[0] != n || c.bold != (i == 4 || i == 8) {
			t.Errorf("%s is %v, bold %v", c.text, c.fg, c.bold)
		}
	}
}

func TestWrapKeepsRoles(t *testing.T) {
	pal := Palette{Ink: RGB{1}, WarnText: RGB{3}}
	for i, l := range Wrap("one "+Caution.Say("two three four five")+" six", 9) {
		p := &Pen{Canvas: NewCanvas(9, 1, RGB{}), pal: pal}
		p.Styled(0, 0, l)
		for _, c := range p.cells {
			if w := strings.Contains("twothreefourfive", c.text) && i > 0 && i < 3; w && c.fg != pal.WarnText {
				t.Errorf("line %d: %q lost its role", i, c.text)
			}
		}
	}
}
