package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/history"
)

// The graphs are live, or of an hour, 12, 24 or a week: h goes round them, the
// page says which it is, and it's the same on every page and the next time.
// They start with the last hour.
func TestGraphRanges(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		ticks := map[string]int{"live": 0, "1h": 4, "12h": 6, "24h": 8, "7d": 7}
		names := map[string]string{"live": "Live", "1h": "Last hour", "12h": "Last 12 hours", "24h": "Last 24 hours", "7d": "Last 7 days"}
		for _, want := range []string{"1h", "12h", "24h", "7d", "live", "1h"} {
			for _, tab := range []tabID{tabNow, tabCPU, tabMemory, tabNetwork} {
				m.switchTab(tab)
				s := m.screen()
				list := m.pageCharts()
				if tab == tabNow {
					list = s.Overview.Charts
				}
				if c := list[0]; c.Rolling != (want == "live") || len(c.Ticks) < ticks[want]-1 || len(c.Ticks) > ticks[want] {
					t.Errorf("%s at %s: rolling %v, %d times under it", tabs[tab].name, want, c.Rolling, len(c.Ticks))
				}
				hasAll(t, shown(m), names[want], "h range")
			}
			m.switchTab(tabNow)
			press(m, "h")
		}
		if cfg, err := config.Load(m.env.Paths.ConfigFile()); err != nil || cfg.Graphs != "12h" {
			t.Errorf("the file says %q, %v", cfg.Graphs, err)
		}
		for _, size := range [][2]int{{130, 50}, {45, 44}} {
			m.width, m.height = size[0], size[1]
			was := m.env.Config.Graphs
			m.render()
			i := slices.IndexFunc(m.targets, func(g design.Target) bool { return g.Do == design.Range })
			if i < 0 {
				t.Fatalf("%v: nothing to tap", size)
			}
			if m.tapped(m.targets[i]); m.env.Config.Graphs == was {
				t.Errorf("%v: a tap on it changes nothing", size)
			}
		}
	})
}

// Details have the same ranges as the pages, and open with the one that's
// chosen there. What's only kept for a day has those up to a day.
func TestDetailsHaveTheSameRanges(t *testing.T) {
	round := func(key string) (names []string) {
		m := openAt(t, key, 120, 40)
		for i := 24*60 - 1; i >= 0; i-- {
			used := history.AppSample{At: m.now.Add(-time.Duration(i) * time.Minute), CPU: map[string]float64{"site": 2, "worker": 1, "ssh": 1}}
			m.hist.apps, m.hist.services = append(m.hist.apps, used), append(m.hist.services, used)
		}
		for range graphRanges {
			m.modal.deep = true
			s := m.opened(m.modal)
			if s.span == nil {
				t.Errorf("%s has no range", key)
				return names
			}
			names = append(names, graphRanges[slices.Index(spans, s.body.span)])
			m.modalKey(design.SpanKey)
		}
		return names
	}
	for key, want := range map[string]string{
		"result:memory": "1h 12h 24h 7d live", "history:net": "1h 12h 24h 7d live", "vol:/": "7d 1h 12h 24h 7d",
		"proj:site": "1h 12h 24h 1h 12h", "ctr:worker": "1h 12h 24h 1h 12h", "unit:ssh.service": "1h 12h 24h 1h 12h",
	} {
		if got := strings.Join(round(key), " "); got != want {
			t.Errorf("%s: %s, not %s", key, got, want)
		}
	}
}

// Going back from live graphs shows the last hour, and now is live again.
func TestLiveGraphsGoBackInTime(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.env.Config.Graphs = "live"
		live := func() bool { return m.overview().Charts[0].Rolling }
		for _, key := range []string{"left", "["} {
			if !live() {
				t.Fatal("it doesn't start live")
			}
			if key == "[" {
				press(m, key)
			} else {
				arrow(m, key)
			}
			if o := m.overview(); live() || o.Moment.Live || len(o.Charts[0].Ticks) == 0 {
				t.Errorf("%s doesn't show the time before: %+v", key, o.Moment)
			}
			arrow(m, "esc")
		}
		if !live() {
			t.Error("esc doesn't go back to live")
		}
	})
}

// Going back past the start of the graphs shows a longer stretch, which stays
// until you're back at now. h goes on from the one that's shown.
func TestGoingBackWidens(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.travelTo(m.now.Add(-59 * time.Minute))
		if m.span() != hourSpan {
			t.Fatalf("59 minutes ago is in the %s", m.span().name())
		}
		arrow(m, "left")
		if m.span() != halfSpan || m.live() {
			t.Fatalf("past the hour is the %s", m.span().name())
		}
		for range 4 {
			arrow(m, "right")
		}
		if m.span() != halfSpan || m.live() {
			t.Error("the charts changed their scale on the way back")
		}
		press(m, "h")
		if m.span() != daySpan || m.live() {
			t.Errorf("h shows the %s", m.span().name())
		}
		m.env.Config.Graphs = "1h"
		if arrow(m, "esc"); m.span() != hourSpan || !m.live() {
			t.Errorf("now is in the %s", m.span().name())
		}
		// Three days ago there's no telling what the apps used.
		m.travelTo(m.now.Add(-72 * time.Hour))
		o := m.overview()
		if m.span() != weekSpan || o.Lately != "Last 7 days" || o.Behind[0].Empty != "Only kept for 24 hours." {
			t.Errorf("three days ago is in the %s, %q, %q", m.span().name(), o.Lately, o.Behind[0].Empty)
		}
		shown(m)
	})
}

// What happened before the last 12 hours is still in reach from them.
func TestTwelveHoursReachTheDay(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.env.Config.Graphs = "12h"
		at := m.now.Add(-20 * time.Hour)
		m.runs[0].Started, m.runs[0].Ended = at, at.Add(time.Second)
		m.made = nil
		for _, e := range m.today() {
			if e.Here {
				t.Error("something is lit at now")
			}
		}
		for m.span() == halfSpan && (m.moment.IsZero() || m.moment.After(at)) {
			was := m.moment
			press(m, "[")
			if m.moment.Equal(was) {
				break
			}
		}
		o := m.overview()
		if m.span() != daySpan || o.Moment.Event.Text != "Restarted web" || o.Moment.At > .2 {
			t.Errorf("[ went to %+v", o.Moment)
		}
		hits := 0
		for _, e := range m.today() {
			if e.Here {
				hits++
			}
		}
		if hits != 1 {
			t.Errorf("%d events are lit", hits)
		}
		arrow(m, "esc")
		if m.span() != halfSpan {
			t.Error("now isn't the last 12 hours again")
		}
		// A tap goes to the time it's on.
		m.render()
		for _, g := range m.targets {
			if g.Do == design.Travel {
				m.tapped(g)
				break
			}
		}
		if ago := m.now.Sub(m.moment); ago < 11*time.Hour || ago > 12*time.Hour {
			t.Errorf("a tap on the left end went %s back", ago)
		}
	})
}

// Storage's disks hardly change in a day: they keep their week, and what's
// read and written there is of the week too, or live.
func TestStorageKeepsItsWeek(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 50
	m.switchTab(tabStorage)
	for _, want := range []bool{false, true, false} {
		list := m.pageCharts()
		if list[0].Rolling || list[1].Rolling != want {
			t.Errorf("rolling: %v, %v", list[0].Rolling, list[1].Rolling)
		}
		if !strings.Contains(shown(m), map[bool]string{true: "Live", false: "Last 7 days"}[want]) {
			t.Errorf("it doesn't say what it shows:\n%s", shown(m))
		}
		m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	}
}
