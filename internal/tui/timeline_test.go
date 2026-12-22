package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/history"
)

// withDay is a model that has recorded a day of what site used: 2% of a core,
// and 5 hours ago 300% for a minute.
func withDay(t *testing.T, key string) *Model {
	t.Helper()
	m := openAt(t, key, 120, 40)
	for i := 24*60 - 1; i >= 0; i-- {
		used := history.AppSample{At: m.now.Add(-time.Duration(i) * time.Minute), CPU: map[string]float64{"site": 2, "worker": 1, "ssh": 1},
			Mem: map[string]float64{"site": 1 << 28, "worker": 1 << 20, "ssh": 1 << 20}}
		if i == 5*60 {
			used.CPU["site"] = 300
		}
		m.hist.apps, m.hist.services = append(m.hist.apps, used), append(m.hist.services, used)
	}
	return m
}

// ← and → pass nothing over: what a chart shows for a moment is the highest of
// the whole notch they go by, whichever step of it that was in.
func TestNothingIsPassedOver(t *testing.T) {
	for _, r := range []string{"1h", "12h", "24h", "7d"} {
		s := spans[slices.Index(graphRanges, r)]
		for _, back := range []int{1, 2, 3, 4} {
			m := testModel(t)
			newTabs(m)
			m.env.Config.Graphs = r
			spike := m.now.Truncate(s.step).Add(-time.Duration(back)*s.step + time.Second)
			for i := range m.hist.samples {
				m.hist.samples[i].CPU = 10
			}
			m.hist.samples = append(m.hist.samples, history.Sample{At: spike, CPU: 77})
			slices.SortFunc(m.hist.samples, func(a, b history.Sample) int { return a.At.Compare(b.At) })
			seen := 0
			for range 6 {
				was := m.moment
				arrow(m, "left")
				if !was.IsZero() && was.Sub(m.moment) != s.notch() {
					t.Fatalf("%s: ← goes %v back, not %v", r, was.Sub(m.moment), s.notch())
				}
				if got := m.overview().Charts[0].Figure; got == "77" {
					seen++
				}
			}
			if seen == 0 {
				t.Errorf("%s: a minute of 77%% %d steps ago is shown at none of the moments", r, back)
			}
		}
	}
}

// A tap on a chart's column has the needle there, on a page and in details at
// any range, and the figure is what the column shows.
func TestATapShowsItsColumn(t *testing.T) {
	eachDesign(t, func(t *testing.T, base *Model) {
		for _, r := range []string{"1h", "12h", "24h"} {
			m := withDay(t, "proj:site")
			m.env.Config.Design, m.env.Config.Graphs = base.env.Config.Design, "7d"
			m.modal.deep = true
			for m.detailFor("proj:site").body.span != spans[slices.Index(graphRanges, r)] {
				m.modalKey(design.SpanKey)
			}
			m.render()
			list := charts(m)
			if len(list) == 0 {
				t.Fatalf("%s: no charts", r)
			}
			from, to, y := list[0][0], list[0][1], list[0][2]
			for _, x := range []int{from, from + 7, (from + to) / 2, to - 9} {
				mouse(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				d := m.drawnDetail(m.modal)
				c, w := &d.Charts[0], to-from+1
				if d.Moment.Live {
					t.Fatalf("%s: a tap on column %d goes nowhere", r, x-from)
				}
				if got := c.Col(d.Moment.At, w); max(got-(x-from), x-from-got) > w/len(c.Values)+1 {
					t.Errorf("%s: a tap on column %d has the needle on %d", r, x-from, got)
				}
				if !strings.Contains(d.State, "at "+d.Moment.When) {
					t.Errorf("%s: the head is %q", r, d.State)
				}
				mouse(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
			}
		}
	})
}

// The one minute an app was busy is found by a tap on its peak, however many
// steps there are to a column.
func TestATapFindsThePeak(t *testing.T) {
	eachDesign(t, func(t *testing.T, base *Model) {
		for _, w := range []int{46, 80, 120} {
			m := withDay(t, "proj:site")
			m.env.Config.Design, m.env.Config.Graphs, m.width = base.env.Config.Design, "24h", w
			m.modal.deep = true
			m.render()
			c := m.drawnDetail(m.modal).Charts[0]
			list := charts(m)
			from, wide := list[0][0], list[0][1]-list[0][0]+1
			cols := c.Columns(wide)
			top := slices.Index(cols, slices.Max(cols))
			mouse(m, tea.MouseClickMsg{X: from + top, Y: list[0][2], Button: tea.MouseLeft})
			if got := m.drawnDetail(m.modal).Charts[0]; got.Figure+got.Unit != "300%" {
				t.Errorf("at %d: a tap on the peak says %s%s", w, got.Figure, got.Unit)
			}
		}
	})
}

// In details h goes round all ranges, live ones too, and the head says which.
// Live goes back to now. What was started from a page's range comes back.
func TestDetailsGoLive(t *testing.T) {
	for _, key := range []string{"proj:site", "unit:ssh.service"} {
		m := withDay(t, key)
		m.env.Config.Graphs = "live"
		m.modal.deep = true
		for i := range 5 {
			m.record(appTape, map[string][3]float64{"site": {float64(i), 1 << 28, 0}})
			m.record(unitTape, map[string][3]float64{"ssh": {float64(i), 1 << 20, 0}})
			for _, tp := range m.tapes {
				tp.last-- // as if a beat went by
			}
		}
		d := m.drawnDetail(m.modal)
		if !d.Charts[0].Rolling || !strings.HasSuffix(d.State, "live") || !d.Moment.Live || d.Moment.Fixed {
			t.Fatalf("%s opens with %q, %+v", key, d.State, d.Moment)
		}
		if v := d.Charts[0].Values; len(v) != 5 || v[4] <= v[1] {
			t.Errorf("%s: the live chart has %v", key, v)
		}
		names := []string{}
		for range usedSpans {
			m.modalKey(design.SpanKey)
			names = append(names, m.drawnDetail(m.modal).State)
		}
		if got := strings.Join(names, ", "); got != "details · last hour, details · last 12 hours, details · last 24 hours, details · live" {
			t.Errorf("%s: h shows %s", key, got)
		}
		arrow(m, "left")
		if d := m.drawnDetail(m.modal); m.live() || d.Charts[0].Rolling || !strings.HasSuffix(d.State, "last hour") {
			t.Errorf("%s: ← from live shows %q", key, d.State)
		}
		arrow(m, "right")
		arrow(m, "right")
		if d := m.drawnDetail(m.modal); !m.live() || !d.Charts[0].Rolling {
			t.Errorf("%s: → doesn't come back to live, but to %q", key, d.State)
		}
		arrow(m, "left")
		m.modalKey(design.SpanKey)
		for m.modal.span != liveSpan {
			m.modalKey(design.SpanKey)
		}
		if !m.live() {
			t.Errorf("%s: h to live stays at %s", key, m.moment)
		}
	}
}

// ← in details shows a longer stretch past the start of the one there is, and
// stops where there's no record.
func TestDetailsWiden(t *testing.T) {
	m := withDay(t, "proj:site")
	m.modal.deep = true
	m.env.Config.Graphs = "7d"
	for m.detailFor("proj:site").body.span != hourSpan {
		m.modalKey(design.SpanKey)
	}
	seen := []string{}
	for range 1000 {
		was := m.moment
		arrow(m, "left")
		if m.moment.Equal(was) {
			break
		}
		if n := m.detailFor("proj:site").body.span.name(); !slices.Contains(seen, n) {
			seen = append(seen, n)
		}
	}
	if got := strings.Join(seen, ", "); got != "Last hour, Last 12 hours, Last 24 hours" {
		t.Errorf("it goes through %s", got)
	}
	if ago := m.now.Sub(m.moment); ago < 23*time.Hour || ago > 24*time.Hour {
		t.Errorf("it stops %v ago", ago)
	}
}

// A chart of an hour long ago stays where it is while you move in it, also
// when it's dragged along, and the page behind keeps its own range.
func TestAWindowStaysPut(t *testing.T) {
	m := openAt(t, "history:net", 120, 40)
	m.env.Config.Graphs = "7d"
	m.travelTo(m.now.Add(-50 * time.Hour))
	for m.detailFor("history:net").body.span != hourSpan {
		m.modalKey(design.SpanKey)
	}
	list := charts(m)
	from, to, y := list[0][0], list[0][1], list[0][2]
	start, _ := m.spanAt(hourSpan)
	mouse(m, tea.MouseClickMsg{X: from + 5, Y: y, Button: tea.MouseLeft})
	was := m.moment
	for x := from + 5; x < to; x += 9 {
		mouse(m, tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
		if at, _ := m.spanAt(hourSpan); !at.Equal(start) {
			t.Fatalf("the chart ran from %v to %v", start, at)
		}
		if m.moment.Before(was) {
			t.Fatalf("dragged to the right it goes from %v to %v", was, m.moment)
		}
		was = m.moment
	}
	if gone := was.Sub(start); gone < 50*time.Minute || gone > time.Hour {
		t.Errorf("at its end it's %v along", gone)
	}
	if m.span() != weekSpan {
		t.Errorf("the page shows the %s", m.span().name())
	}
}

// The average of a stretch in the past is only of that.
func TestAveragesEndWithTheirStretch(t *testing.T) {
	m := testModel(t)
	for i := range m.hist.samples {
		s := &m.hist.samples[i]
		if s.CPU = 10; m.now.Sub(s.At) < 24*time.Hour {
			s.CPU = 90
		}
	}
	m.env.Config.Graphs = "7d"
	m.travelTo(m.now.Add(-60 * time.Hour))
	if got := m.averages(m.cpuReading(), hourSpan); !strings.HasPrefix(got, "avg 10% · high 10%") {
		t.Errorf("two days ago it was %s", got)
	}
}

// Times under a chart are those on the clock, also on the day it's set back.
func TestTicksOnTheDayTheClockChanges(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	m := testModel(t)
	m.now = time.Date(2026, 10, 25, 20, 0, 0, 0, zone)
	m.hist.samples = []history.Sample{{At: m.now}}
	var got []string
	for _, k := range m.ticks(daySpan) {
		got = append(got, k.Text)
	}
	if s := strings.Join(got, " "); s != "00:00 03:00 06:00 09:00 12:00 15:00 18:00" {
		t.Errorf("the times are %s", s)
	}
}

// Every beat has a column in a live chart, whether or not it was read: while
// nobody looks readings are ten seconds apart.
func TestBeats(t *testing.T) {
	var b beats
	at := time.Unix(5000, 1e6)
	want := func(now time.Time, every time.Duration, n int) {
		t.Helper()
		if got := b.pass(now, every); got != n {
			t.Errorf("%v later it's %d beats, not %d", now.Sub(at), got, n)
		}
	}
	want(at, time.Second, 1)
	want(at.Add(300*time.Millisecond), time.Second, 0)
	want(at.Add(time.Second), time.Second, 1)
	want(at.Add(11*time.Second), time.Second, 10)
	want(at.Add(time.Hour), time.Second, historyLen)
	want(at.Add(time.Hour+time.Second), 2*time.Second, 1) // another beat
	want(at, 2*time.Second, 1)                            // the clock was set back
	s := series{1, 2}
	s.add(5, 0)
	s.add(7, 2)
	if got := fmt.Sprint(s); got != "[1 5 7 7]" {
		t.Errorf("the readings are %s", got)
	}
}

// What an app used while nobody looked isn't made up.
func TestTapesHaveNoMadeUpReadings(t *testing.T) {
	m := testModel(t)
	use := map[string][3]float64{"site": {5, 6, 7}}
	m.record(appTape, use)
	tp := m.tapes[appTape+"site"]
	tp.last -= 10
	if m.record(appTape, use); len(tp.of[0]) != 11 {
		t.Errorf("ten seconds later it has %d readings", len(tp.of[0]))
	}
	tp.last -= 100
	if m.record(appTape, use); len(tp.of[0]) != 1 {
		t.Errorf("after a gap it has %d readings", len(tp.of[0]))
	}
	tp.last--
	if m.record(appTape, nil); len(tp.of[0]) != 2 || tp.of[0][1] != 0 {
		t.Errorf("once it's gone it has %v", tp.of[0])
	}
	tp.seen = tp.seen.Add(-time.Hour)
	if m.record(appTape, nil); m.tapes[appTape+"site"] != nil {
		t.Error("it's never forgotten")
	}
}
