package horizon

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
)

// What's written on color reads: on what's selected, on the bars over parts
// of a page, and names in the colors they can have.
func TestColorsRead(t *testing.T) {
	reads := func(name string, text, back design.RGB, least float64) {
		t.Helper()
		if got := design.Contrast(text, back); got < least {
			t.Errorf("%s has a contrast of %.1f, under %.1f", name, got, least)
		}
	}
	brightest := design.Mix(button, cream, glow)
	reads("what's selected", ink, brightest, 4.5)
	reads("a bar over a part of the page", ink, slate, 4.5)
	reads("what's beside its name", idle, slate, 3)
	for l, r := range alarms {
		reads(fmt.Sprintf("a bar of level %d", l), ink, r[0], 4.5)
	}
	reads("a page's name", idle, panel, 4.5)
	reads("the page you're on", ground, cream, 4.5)
	reads("a note", soft, ground, 4.5)
	reads("a note beside the picture", soft, panel, 4.5)
	reads("the moment's time", ground, ink, 4.5)
	for c, name := range map[design.RGB]design.RGB{warn: warn, bad: pale} {
		reads("a need's name", name, design.Mix(panel, c, alert), 4.5)
		reads("a need", ink, design.Mix(panel, c, alert), 4.5)
		reads("more about a need", idle, design.Mix(panel, c, alert), 4.5)
	}
	reads("a problem in the log", pale, design.Mix(ground, bad, .13), 4.5)
	if len(own) < 60 {
		t.Errorf("only %d colors for apps", len(own))
	}
	for _, c := range own {
		reads(fmt.Sprintf("app color %v", c), c, ground, 4.5)
	}
}

// The sky has no edges: from one moment to the next, also over midnight, it
// changes too little to see a line.
func TestSkyIsSmooth(t *testing.T) {
	for name, day := range map[string]*ramp{"high": high, "low": low} {
		if a, b := day[0], day[len(day)-1]; design.Apart(a, b) > .01 {
			t.Errorf("%s: midnight is %v and %v", name, a, b)
		}
		for i := 2; i < len(day); i++ {
			before, after := design.Apart(day[i-2], day[i-1]), design.Apart(day[i-1], day[i])
			if after > .06 || after-before > .025 || before-after > .025 {
				t.Errorf("%s: at %.1f it changes by %.3f, then by %.3f", name, float64(i)*24/128, before, after)
			}
		}
	}
}

// A column of the sky is the hour it stands for, over midnight too.
func TestHours(t *testing.T) {
	day := hours(&design.Chart{Hour: 18, Hours: 24}, 24)
	for i, want := range map[int]float64{0: 18.5, 6: .5, 12: 6.5, 23: 17.5} {
		if got := float64(day[i]) * 24 / 128; got < want-.1 || got > want+.1 {
			t.Errorf("column %d is at %.1f, not %.1f", i, got, want)
		}
	}
	for name, c := range map[string]design.Chart{"live": {Hour: 13}, "a week too narrow for its days": {Hour: 13, Hours: 168}} {
		if d := hours(&c, 46); len(slices.Compact(d)) != 1 {
			t.Errorf("%s: the sky has %d hours", name, len(slices.Compact(d)))
		}
	}
	if d := hours(&design.Chart{Hours: 168}, 120); len(slices.Compact(d)) < 60 {
		t.Error("a wide week has no days")
	}
}

// Each chart is somewhere in the picture, once, and where one knows it from.
func TestScene(t *testing.T) {
	of := func(kinds ...design.Kind) (out []design.Chart) {
		for _, k := range kinds {
			out = append(out, design.Chart{Kind: k})
		}
		return out
	}
	cpu, mem, net, disk := design.CPU, design.Memory, design.Network, design.Disk
	for _, c := range []struct {
		list        []design.Chart
		rise        []design.Kind
		hang, shore bool
	}{
		{of(cpu, mem, net, disk), []design.Kind{mem, cpu}, true, true},
		{of(net, net), []design.Kind{net}, true, false},
		{of(disk, disk), []design.Kind{disk}, true, false},
		{of(cpu, mem), []design.Kind{mem, cpu}, false, false},
		{of(cpu, mem, net), []design.Kind{mem, cpu}, true, false},
		{of(net), []design.Kind{net}, false, false},
		{of(mem), []design.Kind{mem}, false, false},
	} {
		s := sceneOf(c.list)
		var rise []design.Kind
		for _, r := range s.rise {
			rise = append(rise, r.Kind)
		}
		if !slices.Equal(rise, c.rise) || (s.hang != nil) != c.hang || (s.shore != nil) != c.shore {
			t.Errorf("%d charts: %v rise, hangs %v, shore %v", len(c.list), rise, s.hang != nil, s.shore != nil)
		}
	}
}

func rows(t *testing.T, w int, s *design.Screen, with string) (out []string) {
	t.Helper()
	for _, l := range strings.Split(ansi.Strip(design.Draw(Design{}, w, 60, s, design.View{}).Text), "\n") {
		if strings.Contains(l, with) {
			out = append(out, l)
		}
	}
	return out
}

func column(row, s string) int { return design.Width(row[:strings.Index(row, s)]) }

// In a list figures end under each other, and meters are under each other
// and all as long, whatever they're at.
func TestMetersLineUp(t *testing.T) {
	for _, w := range []int{46, 80, 120, 200} {
		for _, days := range []bool{false, true} {
			table := design.Table{Title: "Processes", Cols: []string{"CPU", "Memory"}}
			for i, part := range []float64{1, .5, .001, 0} {
				r := design.Line{ID: fmt.Sprint(i), Name: fmt.Sprint("name-", i), Side: "up 9d",
					Main: &design.Amount{Kind: design.CPU, Value: fmt.Sprint(int(part*10), "%"), Part: part}, Also: &design.Amount{Kind: design.Memory, Value: "12M", Part: 1}}
				if days {
					r.Day = []float64{-1, 0, part, 1}
				}
				table.Rows = append(table.Rows, r)
			}
			list := rows(t, w, &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Tables: []design.Table{table}}}, "name-")
			if len(list) != 4 {
				t.Fatalf("%d wide: %d rows", w, len(list))
			}
			for _, row := range list {
				if column(row, "%") != column(list[0], "%") || column(row, "▄") != column(list[0], "▄") || strings.Count(row, "▄") < 3 {
					t.Errorf("%d wide, days %v: %q isn't under %q", w, days, row, list[0])
				}
				if a, b := strings.Count(row, "▄"), strings.Count(list[1], "▄"); a != b {
					t.Errorf("%d wide, days %v: one is %d long, another %d", w, days, a, b)
				}
			}
		}
	}
}

// A busy process is busy and a calm one calm, wherever they are in the list.
func TestBusy(t *testing.T) {
	for value, want := range map[string]float64{"0.0%": 0, "70%": 1, "400%": 1} {
		if got, ok := busy(value); !ok || got != want {
			t.Errorf("%s is %v, %v", value, got, ok)
		}
	}
	if v, _ := busy("4%"); v > .3 {
		t.Errorf("4%% is %.2f", v)
	}
	for _, value := range []string{"", "…", "1.5 a core"} {
		if _, ok := busy(value); ok {
			t.Errorf("%q is a share of the CPU", value)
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
				at = append(at, column(row, word))
			}
			if len(at) != n || len(slices.Compact(slices.Clone(at))) != 1 {
				t.Errorf("%d wide: %s is at %v", w, word, at)
			}
		}
	}
}

// A picture is as tall whether it has times under it or not, so nothing under
// it moves when the range changes, and the moment's time is never against
// another.
func TestPicturesKeepTheirHeight(t *testing.T) {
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

// What the picture says in words stays where it is as its figures change.
func TestReadingStays(t *testing.T) {
	at := func(w int, cpu, rate string) (out []int) {
		list := []design.Chart{
			{Name: "CPU", Kind: design.CPU, Figure: cpu, Unit: "%"}, {Name: "Memory", Kind: design.Memory, Figure: "50", Unit: "%"},
			{Name: "Network", Kind: design.Network, Figure: rate, Unit: "K/s"}, {Name: "Drive", Kind: design.Disk, Figure: "0", Unit: "B/s"},
		}
		for _, row := range rows(t, w, &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Charts: list}}, "■") {
			for i, r := range []rune(row) {
				if r == '■' {
					out = append(out, i)
				}
			}
		}
		return out
	}
	for _, w := range []int{30, 46, 60, 80, 120, 200} {
		if a, b := at(w, "2", "1"), at(w, "100", "1023"); len(a) != 4 || !slices.Equal(a, b) {
			t.Errorf("%d wide: at %v, then at %v", w, a, b)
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

// An app's highest peak leaves sky between it and the range above.
func TestPeaksStandApart(t *testing.T) {
	day := make([]float64, 288)
	for i := range day {
		day[i] = 1
	}
	s := &design.Screen{Sheet: &design.Sheet{TilesTitle: "Apps", Moment: design.Moment{Live: true, Fixed: true}, Tiles: []design.Tile{
		{ID: "a", Name: "app-a", Figure: "1", Unit: "%", Day: day}, {ID: "b", Name: "app-b", Figure: "1", Unit: "%", Day: day}}}}
	for _, w := range []int{46, 80, 120, 200} {
		for _, row := range rows(t, w, s, "app-") {
			if !strings.Contains(row, "▄▄▄▄") || strings.Contains(row, "█") {
				t.Errorf("%d wide: the peak is %q", w, row)
			}
		}
	}
	if day[0] != 1 {
		t.Error("drawing changed the content")
	}
}
