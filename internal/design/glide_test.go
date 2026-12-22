package design

import (
	"slices"
	"testing"
	"time"
)

// reading is a screen with a chart, a tile and a row of a table on it.
func reading(page, figure, unit string, at float64, rate, use string, part float64) *Screen {
	return &Screen{Pages: []Page{{ID: page, On: true}}, Sheet: &Sheet{
		Charts: []Chart{{Kind: CPU, Figure: figure, Unit: unit, Values: []float64{.1, at}}},
		Tiles:  []Tile{{ID: "app", Facts: []Fact{{Value: rate}}}},
		Tables: []Table{{Rows: []Line{{ID: "pid:1", Name: "one", Main: &Amount{Value: use, Part: part}}}}},
	}}
}

// What's measured goes from what was on the screen to the new reading, and
// ends at exactly what that says.
func TestReadingsGlide(t *testing.T) {
	var g Glide
	start := time.Unix(1000, 0)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	s := reading("CPU", "10", "%", .2, "↓ 900B/s", "5.0%", .1)
	g.Aim(s, at(0), time.Second)
	if g.Moving(at(0)) || s.Sheet.Charts[0].Figure != "10" {
		t.Fatal("the first screen isn't there at once")
	}
	s = reading("CPU", "90", "%", .8, "↓ 2.0M/s", "9.5%", .9)
	g.Aim(s, at(0), time.Second)
	c, rate, row := &s.Sheet.Charts[0], &s.Sheet.Tiles[0].Facts[0].Value, s.Sheet.Tables[0].Rows[0].Main
	if c.Figure != "10" || c.Values[1] != .2 || *rate != "↓ 900B/s" || row.Value != "5.0%" || row.Part != .1 {
		t.Errorf("it starts at %s, %v, %s, %s, %v", c.Figure, c.Values, *rate, row.Value, row.Part)
	}
	last := .2
	for ms := 100; ms < 900; ms += 100 {
		g.Move(at(ms))
		if !g.Moving(at(ms)) || c.Values[1] <= last || c.Values[1] >= .8 || c.Values[0] != .1 {
			t.Errorf("after %d ms the chart is %v", ms, c.Values)
		}
		last = c.Values[1]
	}
	if c.Figure == "10" || *rate == "↓ 900B/s" || row.Value == "5.0%" {
		t.Errorf("nearly there it's still %s, %s, %s", c.Figure, *rate, row.Value)
	}
	g.Move(at(1000))
	if g.Moving(at(1000)) || c.Figure != "90" || c.Unit != "%" || c.Values[1] != .8 || *rate != "↓ 2.0M/s" || row.Value != "9.5%" || row.Part != .9 {
		t.Errorf("it ends at %s%s, %v, %s, %s, %v", c.Figure, c.Unit, c.Values, *rate, row.Value, row.Part)
	}
}

// A reading that comes in on the way goes on from where things are.
func TestGlideTurnsOnTheWay(t *testing.T) {
	var g Glide
	start := time.Unix(1000, 0)
	g.Aim(reading("CPU", "10", "%", 0, "", "", 0), start, time.Second)
	s := reading("CPU", "10", "%", 1, "", "", 0)
	g.Aim(s, start, time.Second)
	g.Move(start.Add(300 * time.Millisecond))
	was := s.Sheet.Charts[0].Values[1]
	s = reading("CPU", "10", "%", .5, "", "", 0)
	g.Aim(s, start.Add(300*time.Millisecond), time.Second)
	if got := s.Sheet.Charts[0].Values[1]; got != was || was <= 0 || was >= 1 {
		t.Errorf("it jumped from %v to %v", was, got)
	}
	// The same again doesn't start it over.
	s = reading("CPU", "10", "%", .5, "", "", 0)
	g.Aim(s, start.Add(800*time.Millisecond), time.Second)
	if g.Moving(start.Add(1300 * time.Millisecond)) {
		t.Error("drawing the same again made it take longer")
	}
}

// Nothing moves in on another page: it's there.
func TestAnotherPageIsThereAtOnce(t *testing.T) {
	var g Glide
	now := time.Unix(1000, 0)
	g.Aim(reading("CPU", "10", "%", .2, "1.0K/s", "5.0%", .1), now, time.Second)
	s := reading("Memory", "90", "%", .8, "2.0M/s", "9.5%", .9)
	g.Aim(s, now, time.Second)
	if c := s.Sheet.Charts[0]; g.Moving(now) || c.Figure != "90" || c.Values[1] != .8 {
		t.Errorf("it's on its way from %s, %v", c.Figure, c.Values)
	}
}

// The latest readings move over for a new one; none of them changes.
func TestRollingChartsMoveOver(t *testing.T) {
	var g Glide
	now := time.Unix(1000, 0)
	chart := func(first int64, v ...float64) *Screen {
		return &Screen{Sheet: &Sheet{Charts: []Chart{{Rolling: true, Values: v, First: first}}}}
	}
	g.Aim(chart(0, .1, .5), now, time.Second)
	s := chart(0, .1, .5, .9)
	g.Aim(s, now, time.Second)
	c := &s.Sheet.Charts[0]
	if !slices.Equal(c.Values, []float64{.1, .5, .5}) {
		t.Errorf("it starts at %v", c.Values)
	}
	now = now.Add(time.Second)
	g.Move(now)
	s = chart(1, .5, .9, .3) // it's full
	g.Aim(s, now, time.Second)
	if c = &s.Sheet.Charts[0]; !slices.Equal(c.Values, []float64{.5, .9, .9}) {
		t.Errorf("a full one starts at %v", c.Values)
	}
	if got := c.Columns(5); !slices.Equal(got, []float64{0, 0, .5, .9, .9}) {
		t.Errorf("the newest isn't at the right: %v", got)
	}
	// Two at once move it over by two.
	now = now.Add(time.Second)
	g.Move(now)
	s = chart(3, .3, .6, .7)
	g.Aim(s, now, time.Second)
	if c = &s.Sheet.Charts[0]; !slices.Equal(c.Values, []float64{.3, .3, .3}) {
		t.Errorf("for two at once it starts at %v", c.Values)
	}
}

// Every text that moves is written the way opsie writes it.
func TestFormsAreKept(t *testing.T) {
	for _, s := range []string{"37%", "0.3%", "↓ 2.3K/s", "900B/s", "1023M", "12 of 30", "90% of 5 hours", "$3.20"} {
		f, v, ok := parse(s)
		if got := f.write(v); !ok || got != s {
			t.Errorf("%q is written %q", s, got)
		}
	}
	for _, s := range []string{"", "…", "not running"} {
		if _, _, ok := parse(s); ok {
			t.Errorf("%q has a number", s)
		}
	}
	f, _, _ := parse("900K/s")
	if n, unit := f.figure(1010 * 1024); n != "1.0" || unit != "M/s" {
		t.Errorf("a figure is %s %s", n, unit)
	}
}

// The last column of a live chart is the reading now, and the day is whole
// in the ones before it.
func TestLiveChartsEndNow(t *testing.T) {
	c := Chart{Values: []float64{.1, .2, .3, .9}, Live: true, Now: .25}
	if got := c.Columns(3); !slices.Equal(got, []float64{.2, .9, .25}) {
		t.Errorf("columns are %v", got)
	}
}

func TestBars(t *testing.T) {
	for part, want := range map[float64]string{0: "    ", .001: "▏   ", .5: "    ", .59: "  ▍ "} {
		c := NewCanvas(4, 1, RGB{})
		c.Bar(0, 0, 4, part, RGB{255, 0, 0})
		got := ""
		for _, p := range c.cells {
			got += c.cellText(p)
		}
		if got != want {
			t.Errorf("%v of 4 is %q, not %q", part, got, want)
		}
	}
}
