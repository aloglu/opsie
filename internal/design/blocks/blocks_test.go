package blocks

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
)

// Whatever color an app gets, what's written on it reads: on its own, on the
// darker part of its tile, and what's quiet too.
func TestTilesRead(t *testing.T) {
	if len(own) < 60 {
		t.Errorf("only %d colors to choose from", len(own))
	}
	for _, c := range own {
		label, ink, quiet := shades(c)
		for name, pair := range map[string][2]design.RGB{"text": {ink, c}, "the figure": {ink, label}, "quiet text": {quiet, c}} {
			if got := design.Contrast(pair[0], pair[1]); got < 4.5 {
				t.Errorf("%s on %v has a contrast of %.1f", name, c, got)
			}
		}
	}
}

// How wide a tile has to be follows from the names, but not from what's
// read, and one long name doesn't decide for all.
func TestTileWidth(t *testing.T) {
	list := make([]design.Tile, 10)
	for i := range list {
		list[i] = design.Tile{Name: "app", State: "up 9h", Figure: "0.1"}
	}
	short := Design{}.TileWidth(120, list)
	list[3].Figure, list[3].State, list[3].Facts = "100", "up 19h 47m", []design.Fact{{Value: "↓ 1023K/s"}}
	list[4].Name = "an-app-with-a-very-long-name-indeed"
	if got := (Design{}).TileWidth(120, list); got != short {
		t.Errorf("%d became %d", short, got)
	}
	for i := range list {
		list[i].Name = "a-name-that-takes-some-room"
	}
	if got := (Design{}).TileWidth(120, list); got <= short || got > short*3/2 {
		t.Errorf("long names make it %d, from %d", got, short)
	}
	for state, want := range map[string]string{"up 19h 47m": "up 19h", "1 of 2 up": "1 of 2", "update": "update", "down": "down"} {
		if got := shorter(state); got != want {
			t.Errorf("%q became %q", state, got)
		}
	}
}

// In a list, figures end under each other and lines start under each other,
// each as long as its part, with nothing after it and none at all for
// nothing. So what's drawn is only ever an amount.
func TestLinesAreAmounts(t *testing.T) {
	parts := []float64{1, .5, .25, .001, 0}
	for _, w := range []int{46, 80, 120, 200} {
		table := design.Table{Title: "Processes", Cols: []string{"CPU", "Memory"}}
		for i, p := range parts {
			table.Rows = append(table.Rows, design.Line{ID: fmt.Sprint(i), Name: fmt.Sprint("name-", i), Side: "up 9d",
				Main: &design.Amount{Kind: design.CPU, Value: fmt.Sprint(int(p*100), "%"), Part: p}, Also: &design.Amount{Kind: design.Memory, Value: "12M", Part: 1 - p}})
		}
		s := &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Tables: []design.Table{table}}}
		var rows [][]rune
		for _, l := range strings.Split(ansi.Strip(design.Draw(Design{}, w, 40, s, design.View{}).Text), "\n") {
			if strings.Contains(l, "name-") {
				rows = append(rows, []rune(l))
			}
		}
		if len(rows) != len(parts) {
			t.Fatalf("%d wide: %d rows", w, len(rows))
		}
		at := func(row []rune, s string) int { return strings.Index(string(row), s) }
		figure, start := at(rows[0], "%"), at(rows[0], "━")
		full := 0
		for _, r := range rows[0][start:] {
			if r != '━' {
				break
			}
			full++
		}
		if full < 3 {
			t.Fatalf("%d wide: the longest line is %d", w, full)
		}
		for i, row := range rows {
			if at(row, "%") != figure {
				t.Errorf("%d wide: figure %d ends at %d, not %d", w, i, at(row, "%"), figure)
			}
			halves := 0
			for _, r := range row[start : start+full] {
				switch r {
				case '━':
					halves += 2
				case '╸':
					halves++
				case ' ':
				default:
					t.Fatalf("%d wide: row %d has %q in its line", w, i, r)
				}
			}
			want := int(parts[i]*float64(full)*2 + .5)
			if parts[i] > 0 {
				want = max(want, 1)
			}
			if halves != want {
				t.Errorf("%d wide: %v is %d halves of %d, not %d", w, parts[i], halves, full*2, want)
			}
		}
	}
}

// Lines read on every row they can be on: calm, selected, or a problem.
func TestLinesRead(t *testing.T) {
	for k, u := range hues {
		for name, pair := range map[string][2]design.RGB{"even": {u.fill, even}, "odd": {u.fill, odd}, "selected": {u.fill, cream}, "a problem": {u.fill, rust}} {
			if got := design.Contrast(pair[0], pair[1]); got < 2 {
				t.Errorf("kind %d on a row that's %s has a contrast of %.1f", k, name, got)
			}
		}
	}
}

// What needs you goes from edge to edge like the lists under it, has the
// sign of how bad it is, and is cream all over when it's selected. No list
// is as wide as the page while others are beside each other.
func TestOverviewLinesUp(t *testing.T) {
	list := func(id string) design.Ranking {
		return design.Ranking{Title: id, Rows: []design.Share{{ID: id, Name: "app", Value: "1%", Part: 1}}}
	}
	for w := 76; w <= 240; w++ {
		for _, behind := range []int{0, 1, 2, 3} {
			o := &design.Overview{Title: "One warning.", Moment: design.Moment{Live: true}, Needs: []design.Need{{ID: "need", Name: "Swap", Say: "79% used", Level: design.Warn}},
				Events: []design.Event{{ID: "event", When: "10:00", Say: "Restarted web"}}}
			for i := range behind {
				o.Behind = append(o.Behind, list(fmt.Sprint("by", i)))
			}
			for i := range 9 {
				o.Also = append(o.Also, design.Row{ID: fmt.Sprint("also", i), Name: "SSH keys", Say: "1 key"})
			}
			out := design.Draw(Design{}, w, 60, &design.Screen{Overview: o, Selected: "need"}, design.View{})
			rows := map[int]int{} // where each row of lists ends
			most, least := 0, w
			for _, g := range out.Targets {
				switch {
				case g.Do != design.Open:
				case g.ID == "need":
					if g.X != 0 || g.W != w || g.H != 3 {
						t.Fatalf("%d wide: the warning is %+v", w, g)
					}
				default:
					rows[g.Y] = max(rows[g.Y], g.X+g.W)
					most, least = max(most, g.W), min(least, g.W)
				}
			}
			if most > least+1 {
				t.Errorf("%d wide, %d rankings: lists are %d to %d wide", w, behind, least, most)
			}
			if least < 37 {
				t.Errorf("%d wide, %d rankings: a list has %d columns", w, behind, least)
			}
			right := false
			for _, end := range rows {
				right = right || end == w
			}
			if !right {
				t.Errorf("%d wide, %d rankings: no list ends where the warning does", w, behind)
			}
			if !strings.Contains(ansi.Strip(out.Text), "⚠") {
				t.Fatalf("%d wide: no sign", w)
			}
		}
	}
}

// The tables of a page have the same columns, whichever of them has the
// longest names, also one that only tells something.
func TestTablesLineUp(t *testing.T) {
	cpu := func(v string) *design.Amount { return &design.Amount{Kind: design.CPU, Value: v, Part: .5} }
	s := &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true, Fixed: true}, Tables: []design.Table{
		{Title: "One", Rows: []design.Line{{ID: "a", Name: "short", Main: cpu("5%"), Side: "SIDE", Sub: "MORE"}}},
		{Title: "Two", Rows: []design.Line{{ID: "b", Name: "a-name-longer-than-the-others", Text: "TEXT", Side: "SIDE that is longer", Sub: "MORE"}}},
		{Title: "Three", Rows: []design.Line{{ID: "c", Name: "c", Text: "TEXT", Side: "SIDE"}}},
	}}}
	for _, w := range []int{120, 200} {
		at := map[string][]int{}
		for _, row := range strings.Split(ansi.Strip(design.Draw(Design{}, w, 40, s, design.View{}).Text), "\n") {
			for _, word := range []string{"TEXT", "SIDE", "MORE"} {
				if i := strings.Index(row, word); i >= 0 {
					at[word] = append(at[word], design.Width(row[:i]))
				}
			}
		}
		for word, n := range map[string]int{"TEXT": 2, "SIDE": 3, "MORE": 2} {
			if len(at[word]) != n || len(slices.Compact(slices.Clone(at[word]))) != 1 {
				t.Errorf("at %d columns %s is at %v", w, word, at[word])
			}
		}
	}
}

// A section's name is alone on its color: how things are in it is a row like
// the others, on the dark.
func TestOnlyTheNameIsOnASection(t *testing.T) {
	names := []string{"Alerts", "Backups"}
	s := &design.Screen{Sheet: &design.Sheet{Sections: []design.Section{
		{ID: "a", Name: "Alerts", Say: "only in opsie", All: names, Rows: []design.Line{{Name: "Channels", Text: "only in opsie", Said: true}, {Name: "SSH logins", Text: "new"}}},
		{ID: "b", Name: "Backups", Say: "1 of 12 apps", All: names, Rows: []design.Line{{Name: "Backed up", Text: "1 of 12 apps", Said: true}}}}}}
	colors := design.Distinct(names, own)
	for _, w := range []int{46, 80, 100, 180} {
		on, bed := map[design.RGB]string{}, ""
		for _, part := range strings.Split(design.Draw(Design{}, w, 40, s, design.View{}).Text, "\x1b[") {
			codes, text, _ := strings.Cut(part, "m")
			if _, back, ok := strings.Cut(codes, "48;2;"); ok {
				bed = strings.Join(strings.Split(back, ";")[:3], " ")
			}
			for _, c := range colors {
				if bed == fmt.Sprintf("%d %d %d", c[0], c[1], c[2]) {
					on[c] += strings.TrimSpace(text)
				}
			}
		}
		for _, name := range names {
			if on[colors[name]] != name {
				t.Errorf("%d wide: %q is on the color of %s", w, on[colors[name]], name)
			}
		}
	}
}

// On a phone nothing is between the head of details and their charts, as
// nothing is between that of a card and its readings. Text keeps an empty row.
func TestPhoneChartsTouchTheHead(t *testing.T) {
	top := func(h int, about ...string) int {
		s := &design.Screen{Sheet: &design.Sheet{}, Detail: &design.Detail{Title: "photos", About: about, Moment: design.Moment{Live: true},
			Charts: []design.Chart{{Kind: design.CPU, Name: "CPU", Figure: "1.9", Unit: "%"}}}}
		y := h
		for _, g := range design.Draw(Design{}, 55, h, s, design.View{}).Targets {
			if g.Do == design.Travel {
				y = min(y, g.Y)
			}
		}
		return y
	}
	for h, head := range map[int]int{38: 4, 18: 2} {
		if y := top(h); y != head {
			t.Errorf("%d rows: the head has %d rows, and the chart starts in row %d", h, head, y)
		}
		if y := top(h, "It's slow."); y != head+3 {
			t.Errorf("%d rows: under a line of text the chart starts in row %d, not %d", h, y, head+3)
		}
	}
}
