package blocks

import (
	"fmt"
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
	for state, want := range map[string]string{"up 19h 47m": "up 19h", "1 of 2 up": "1 of 2", "new version": "new version", "down": "down"} {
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
