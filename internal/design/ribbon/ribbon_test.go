package ribbon

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
)

// What's written on color reads, all along it: labels on their ramps, text
// on the glow and on the pages' row, and figures in the color they can have.
func TestColorsRead(t *testing.T) {
	reads := func(name string, text, back design.RGB, least float64) {
		t.Helper()
		if got := design.Contrast(text, back); got < least {
			t.Errorf("%s has a contrast of %.1f, under %.1f", name, got, least)
		}
	}
	for i := range 129 {
		at := float64(i) / 128
		for name, f := range map[string]*ramp{"pink": pink, "hot": hot, "amber": amber} {
			reads(fmt.Sprintf("a label on %s at %.2f", name, at), ground, f.at(at), 4.5)
		}
		for k, f := range ramps {
			reads(fmt.Sprintf("a label on kind %d at %.2f", k, at), ground, f.at(at), 4.5)
			reads(fmt.Sprintf("a figure of kind %d at %.2f", k, at), shine(f, at), ground, 4.5)
			reads(fmt.Sprintf("a figure of kind %d in a popup at %.2f", k, at), shine(f, at), panel, 4.5)
		}
		reads(fmt.Sprintf("text on the glow at %.2f", at), ink, glow.at(at), 4.5)
		reads(fmt.Sprintf("a page's name at %.2f", at), idle, night.at(at), 4.5)
	}
	reads("a time under a chart", dim, ground, 3)
	reads("a tag", ground, mint, 4.5)
	if len(own) < 60 {
		t.Errorf("only %d colors for apps", len(own))
	}
	for _, c := range own {
		reads(fmt.Sprintf("app color %v", c), c, ground, 4.5)
		for _, at := range []float64{0, .5, 1} {
			reads(fmt.Sprintf("a label on app color %v", c), ground, tails[c].at(at), 4.5)
		}
	}
}

func rows(t *testing.T, w int, s *design.Screen, with string) (out [][]rune) {
	t.Helper()
	for _, l := range strings.Split(ansi.Strip(design.Draw(Design{}, w, 60, s, design.View{}).Text), "\n") {
		if strings.Contains(l, with) {
			out = append(out, []rune(l))
		}
	}
	return out
}

func find(row []rune, s string) int { return strings.Index(string(row), s) }

// In a list figures end under each other and pips start under each other,
// all rows of them as long, and nothing has none.
func TestPipsLineUp(t *testing.T) {
	for _, w := range []int{46, 80, 120, 200} {
		table := design.Table{Title: "Processes", Cols: []string{"CPU", "Memory"}}
		for i, part := range []float64{1, .5, .001, 0} {
			table.Rows = append(table.Rows, design.Line{ID: fmt.Sprint(i), Name: fmt.Sprint("name-", i), Side: "up 9d",
				Main: &design.Amount{Kind: design.CPU, Value: fmt.Sprint(int(part*100), "%"), Part: part}, Also: &design.Amount{Kind: design.Memory, Value: "12M", Part: 1}})
		}
		list := rows(t, w, &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Tables: []design.Table{table}}}, "name-")
		if len(list) != 4 {
			t.Fatalf("%d wide: %d rows", w, len(list))
		}
		cut := func(row []rune) string { // from the first figure up to the second
			s := string(row)
			return strings.TrimRight(s[strings.Index(s, "%"):strings.Index(s, "12M")], " ")
		}
		for i, row := range list {
			if at, want := len([]rune(string(row)[:find(row, "%")])), len([]rune(string(list[0])[:find(list[0], "%")])); at != want {
				t.Errorf("%d wide: figure %d ends at %d, not %d", w, i, at, want)
			}
			switch got := cut(row); {
			case i < 3 && got != cut(list[0]):
				t.Errorf("%d wide: row %d is %q, not %q", w, i, got, cut(list[0]))
			case i == 3 && got != "%":
				t.Errorf("%d wide: nothing is drawn as %q", w, got)
			}
		}
	}
	for part, want := range map[float64]int{0: 0, .001: 1, .5: 5, 1: 10, 3: 10} {
		if got := filled(part, 10); got != want {
			t.Errorf("%v fills %d of 10, not %d", part, got, want)
		}
	}
}

// The tables of a page have the same columns, whichever has the longest
// names, also one that only tells.
func TestTablesLineUp(t *testing.T) {
	cpu := &design.Amount{Kind: design.CPU, Value: "5%", Part: .5}
	s := &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true, Fixed: true}, Tables: []design.Table{
		{Title: "One", Rows: []design.Line{{ID: "a", Name: "short", Main: cpu, Side: "SIDE", Sub: "MORE"}}},
		{Title: "Two", Rows: []design.Line{{ID: "b", Name: "a-name-longer-than-the-others", Text: "TEXT", Side: "SIDE that is longer", Sub: "MORE"}}},
		{Title: "Three", Rows: []design.Line{{ID: "c", Name: "c", Text: "TEXT", Side: "SIDE"}}},
	}}}
	for _, w := range []int{120, 200} {
		for word, n := range map[string]int{"TEXT": 2, "SIDE": 3, "MORE": 2} {
			var at []int
			for _, row := range rows(t, w, s, word) {
				at = append(at, design.Width(string(row)[:find(row, word)]))
			}
			if len(at) != n || len(slices.Compact(slices.Clone(at))) != 1 {
				t.Errorf("%d wide: %s is at %v", w, word, at)
			}
		}
	}
}

// A chart is as tall whether it has times under it or not, so nothing under
// it moves when the range changes, and the moment's time is never against
// another.
func TestChartsKeepTheirHeight(t *testing.T) {
	var ticks []design.Tick
	for i := range 9 {
		ticks = append(ticks, design.Tick{At: float64(i) / 9, Text: fmt.Sprintf("%02d:00", i)})
	}
	draw := func(w, n int, ticks []design.Tick, m design.Moment) (int, string) {
		s := &design.Sheet{Moment: m, Tables: []design.Table{{Title: "Below"}}}
		for i := range n {
			s.Charts = append(s.Charts, design.Chart{Name: fmt.Sprint("chart", i), Ticks: ticks, Values: []float64{.5}, Rolling: ticks == nil})
		}
		text := ansi.Strip(design.Draw(Design{}, w, 60, &design.Screen{Sheet: s}, design.View{}).Text)
		return strings.Count(text[:strings.Index(text, "Below")], "\n"), text
	}
	for _, w := range []int{46, 80, 120, 200} {
		for n := 1; n <= 4; n++ {
			live, _ := draw(w, n, nil, design.Moment{Live: true, Range: "Live"})
			day, _ := draw(w, n, ticks, design.Moment{Live: true, Range: "Last 24 hours"})
			if live != day {
				t.Errorf("%d wide, %d charts: %d rows live, %d with times", w, n, live, day)
			}
			for at := 0.; at <= 1; at += .05 {
				then, text := draw(w, n, ticks, design.Moment{At: at, When: "18:45"})
				if then != day {
					t.Errorf("%d wide, %d charts: %d rows at a moment, not %d", w, n, then, day)
				}
				for _, l := range strings.Split(text, "\n") {
					for _, f := range strings.Fields(l) {
						if strings.Contains(f, ":") && len(f) != 5 {
							t.Fatalf("%d wide, at %.2f: times run together: %q", w, at, f)
						}
					}
				}
			}
		}
	}
}

// The apps are a list: names start and figures end under each other,
// whatever they read, and the figures are under what they're called.
func TestAppsLineUp(t *testing.T) {
	apps := func(cpu, mem string) *design.Screen {
		s := &design.Sheet{TilesTitle: "Apps", Moment: design.Moment{Live: true, Fixed: true}}
		for i, name := range []string{"app-a", "app-with-a-longer-name", "app-c"} {
			t := design.Tile{ID: name, Name: name, State: "up 9d", Figure: cpu, Unit: "%", Of: "CPU", Part: .5,
				Facts: []design.Fact{{Name: "Memory", Value: mem, Part: .5}, {Value: "↓ 12B/s"}, {Value: "↑ 12B/s"}}}
			if i == 2 {
				t.Figure, t.Facts[0].Value, t.Facts[1].Value = "0.1", "9M", "↓ 1023K/s"
			}
			s.Tiles = append(s.Tiles, t)
		}
		return &design.Screen{Sheet: s}
	}
	end := func(w int, s *design.Screen, with string) []int {
		var out []int
		for _, row := range rows(t, w, s, with) {
			i := strings.Index(string(row), with)
			out = append(out, design.Width(string(row)[:i+len(with)]))
		}
		return out
	}
	for _, w := range []int{46, 60, 80, 100, 120, 200} {
		a, b := apps("2.5", "12M"), apps("400", "999M")
		for _, pair := range [][3]string{{"2.5%", "400%", "0.1%"}, {"12M", "999M", "9M"}} {
			at := append(append(end(w, a, pair[0]), end(w, b, pair[1])...), end(w, a, " "+pair[2])...)
			if len(at) != 5 || len(slices.Compact(slices.Clone(at))) != 1 {
				t.Errorf("%d wide: %v end at %v", w, pair, at)
			}
		}
		if w < 80 {
			continue
		}
		for _, of := range [][2]string{{"CPU", "2.5%"}, {"Memory", "12M"}} {
			if head := end(w, a, of[0]); len(head) != 1 || head[0] != end(w, a, of[1])[0] {
				t.Errorf("%d wide: %s is at %v", w, of[0], head)
			}
		}
		if n := len(end(w, a, "↑ 12B/s")); n != 3 {
			t.Errorf("%d wide: %d say what they send", w, n)
		}
	}
}
