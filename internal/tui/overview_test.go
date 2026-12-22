package tui

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/design/all"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
)

// These hold for every design there is, and name none.

// eachDesign runs a test on a server with a day behind it, in every design.
func eachDesign(t *testing.T, test func(t *testing.T, m *Model)) {
	for _, name := range all.Names() {
		t.Run(name, func(t *testing.T) {
			m := testModel(t)
			m.width, m.height = 130, 60
			m.env.Config.Design = name
			m.hist = histState{at: m.now}
			spike := m.now.Add(-6 * time.Hour)
			for i := 24*60 - 1; i >= 0; i-- {
				at := m.now.Add(-time.Duration(i) * time.Minute)
				s, apps := history.Sample{At: at, CPU: 5, Mem: 50, Rx: 1000, IO: []float64{10, 10}}, map[string]float64{"site": 2, "worker": 1}
				if d := at.Sub(spike).Abs(); d <= 10*time.Minute {
					s.CPU, apps["worker"] = 90, 400
				}
				m.hist.samples = append(m.hist.samples, s)
				m.hist.apps = append(m.hist.apps, history.AppSample{At: at, CPU: apps, Mem: map[string]float64{"site": 300 << 20, "worker": 80 << 20},
					Rx: map[string]float64{"site": 500, "worker": apps["worker"] * 1000}, Tx: map[string]float64{"site": 500, "worker": 0}})
			}
			m.runsRead = true
			m.runs = []runRecord{{ID: 7, Title: "Restart web", Done: "Restarted web", State: "done", Started: spike, Ended: spike.Add(time.Second)}}
			m.evaluate()
			m.syncLists()
			test(t, m)
		})
	}
}

func shown(m *Model) string { return ansi.Strip(m.render()) }

func hasAll(t *testing.T, frame string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(frame, s) {
			t.Errorf("%q isn't there:\n%s", s, frame)
		}
	}
}

func TestDesignFitsEverySize(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		for _, s := range sizes {
			m.width, m.height = s[0], s[1]
			for _, r := range graphRanges {
				m.env.Config.Graphs = r
				checkFrame(t, "overview "+r, m.render(), s[0], s[1])
			}
		}
		if f := os.Getenv("OPSIE_FRAMES"); f != "" {
			for name, s := range map[string][2]int{"wide": {130, 50}, "phone": {45, 44}} {
				m.width, m.height = s[0], s[1]
				os.WriteFile(f+"/need-"+name+"-"+m.env.Config.Design+".txt", []byte(m.render()), 0o600)
			}
		}
	})
}

// Moving in time changes the figures and who was behind them, and the
// charts and everything else stay.
func TestTimeMachine(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		if o := m.overview(); !o.Moment.Live || o.Charts[0].Figure != "37" || o.Behind[0].Rows[0].Name != "site" {
			t.Fatalf("now is %+v, %s%%, %s", o.Moment, o.Charts[0].Figure, o.Behind[0].Rows[0].Name)
		}
		press(m, "[")
		o := m.overview()
		if o.Moment.Live || o.Moment.Event.Text != "Restarted web" {
			t.Fatalf("[ went to %+v", o.Moment)
		}
		if c := o.Charts[0]; c.Figure != "90" || c.Level == 0 {
			t.Errorf("the CPU then is %s, level %d", c.Figure, c.Level)
		}
		if r := o.Behind[0].Rows[0]; r.Name != "worker" || r.Value != "400%" || r.Part != 1 {
			t.Errorf("behind it was %+v", r)
		}
		hasAll(t, shown(m), o.Moment.When, "Restarted web", "400%")

		// It stays at its time while the clock goes on.
		when := o.Moment.When
		m.Update(clockMsg(m.now.Add(17 * time.Minute)))
		if got := m.overview().Moment.When; got != when {
			t.Errorf("the moment moved from %s to %s", when, got)
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if !m.overview().Moment.Live {
			t.Error("esc doesn't go back to now")
		}
		// The ends are ends.
		m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		if !m.overview().Moment.Live {
			t.Error("→ went past now")
		}
		for range 2 * weekSpan.steps() {
			m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		}
		if at := m.overview().Moment.At; at != weekSpan.middle(0) {
			t.Errorf("← stops at %v", at)
		}
	})
}

// Without a recorded day there's no time to move through, and it says why.
func TestNoDayNoTimeMachine(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.hist = histState{at: m.now}
		m.runs = nil
		m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		if o := m.overview(); !o.Moment.Live || !o.Moment.Fixed || len(o.Charts[0].Values) == 0 {
			t.Errorf("%+v", o.Moment)
		}
		// The checks that record it are offered once, where the lists would
		// start, and not in each of them.
		m.watcher, m.haveWatcher = health.Watcher{}, true
		m.evaluate()
		frame := shown(m)
		hasAll(t, frame, "Background checks", "off, so nothing is recorded")
		if strings.Contains(frame, "by app") || strings.Count(frame, "ackground checks") != 1 {
			t.Errorf("the lists they're for are there all the same:\n%s", frame)
		}
		if also := m.also(); also[0].ID != "also:watcher" {
			t.Errorf("they're offered under %v", also[0])
		}
		if f := fixCalled(t, m, "result:watcher", "Turn on"); f.Op != "service.install" || !f.Wanted {
			t.Errorf("there they're turned on with %+v", f)
		}
		// Once they're on, or while they're being asked, the lists are back.
		m.watcher = health.Watcher{Installed: true, HaveStatus: true, Checked: m.now, Every: 60}
		m.evaluate()
		hasAll(t, shown(m), "CPU by app", "Not recorded yet.")
	})
}

// Every item opens with enter, and going back comes back to it.
func TestDesignedItemsOpen(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		ids := m.items(tabNow)
		if len(ids) < 8 {
			t.Fatalf("only %v", ids)
		}
		for i, id := range ids {
			if m.selectedID() != id {
				t.Fatalf("item %d is %s, not %s", i, m.selectedID(), id)
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			if strings.HasPrefix(id, "event:") {
				if m.modal != nil || m.live() {
					t.Errorf("%s doesn't go to when it was", id)
				}
				m.toNow()
			} else {
				if m.modal == nil {
					t.Fatalf("%s opens nothing", id)
				}
				if f := shown(m); strings.Contains(f, "isn't there any more") {
					t.Errorf("%s opens %s:\n%s", id, m.modal.key, f)
				}
				key := m.modal.key
				m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
				if m.modal != nil {
					t.Fatalf("esc from %s stops at %s", id, m.modal.key)
				}
				if m.openItem(tabNow, id); m.modal == nil || m.modal.key != key {
					t.Errorf("%s opens something else the second time", id)
				}
				m.closeModal()
			}
			if m.selectedID() != id {
				t.Errorf("back from %s is on %s", id, m.selectedID())
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
		if m.selectedID() != ids[len(ids)-1] {
			t.Error("↓ goes past the end")
		}
	})
}

func TestDesignedTaps(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		tap := func(text string) {
			t.Helper()
			x, y := find(t, shown(m), text)
			m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
		tap("1.0%") // the worker's line
		if m.modal == nil || m.modal.key != "ctr:worker" {
			t.Fatal("a tap on an app doesn't open it")
		}
		m.closeModal()
		if m.selectedID() != "app:worker" {
			t.Errorf("back from it, %s is selected", m.selectedID())
		}
		tap("Restarted web")
		if m.live() {
			t.Error("a tap on an event stays at now")
		}
		tap("Security")
		if m.tab != tabSecurity {
			t.Errorf("a tap on a page went to %d", m.tab)
		}
		m.switchTab(tabNow)
		if !m.live() {
			t.Error("the page doesn't start at now")
		}

		// A phone has the rest of the pages in its menu.
		m.width, m.height = 45, 40
		tap("Other")
		if !m.menu {
			t.Fatal("no menu")
		}
		tap("Security")
		if m.tab != tabSecurity || m.menu {
			t.Errorf("the menu went to %d, open: %v", m.tab, m.menu)
		}
		m.switchTab(tabNow)
		press(m, "m")
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // lights the first
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.tab != tabNetwork {
			t.Errorf("the menu's second page is %d", m.tab)
		}
	})
}

// The setting takes effect at once, and a name opsie doesn't have, such as
// a design that was removed, is the first there is, without a word.
func TestDesignSetting(t *testing.T) {
	for _, name := range all.Names() {
		m := testModel(t)
		m.width, m.height = 130, 50
		m.saveSetting(health.Fix{Special: "config:set", Args: map[string]string{"key": "design", "value": name}})
		if got := m.design().Name(); got != name {
			t.Errorf("after choosing %s: %s", name, got)
		}
		cfg, err := config.Load(m.env.Paths.ConfigFile())
		if err != nil || cfg.Design != name {
			t.Errorf("the file says %q, %v", cfg.Design, err)
		}
	}
	for _, name := range []string{"", "one-that-was-removed"} {
		m := testModel(t)
		m.env.Config.Design = name
		m = New(m.env)
		if got := m.design().Name(); got != all.Names()[0] || m.flash.text != "" {
			t.Errorf("%q draws %s and says %q", name, got, m.flash.text)
		}
	}
}

// Every page with a time keeps its history up to date while it's open:
// without it there's no day to move through.
func TestTimedPagesReadTheHistory(t *testing.T) {
	for _, tb := range tabs {
		if tb.span.d == 0 {
			continue
		}
		m := testModel(t)
		m.tab = tb.id
		m.hist = histState{}
		m.tabPoll()
		if !m.hist.loading {
			t.Errorf("%s never reads the history", tb.name)
		}
	}
}

// Who used the most memory and network is beside who used the most CPU, at
// any time, and each line is an item of its own that opens the app.
func TestBehindItHasAll(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		top := func() (out []string) {
			for _, r := range m.behindIt() {
				out = append(out, r.Title+": "+r.Rows[0].Name+" "+r.Rows[0].Value)
			}
			return out
		}
		if got, want := top(), []string{"CPU by app: site 2.0%", "Memory by app: site 300M", "Network by app: site 1000B/s"}; !slices.Equal(got, want) {
			t.Errorf("now it's %q, not %q", got, want)
		}
		m.travelTo(m.now.Add(-6 * time.Hour))
		if got := top(); got[0] != "CPU by app: worker 400%" || got[2] != "Network by app: worker 391K/s" {
			t.Errorf("six hours ago it was %q", got)
		}
		seen := map[string]bool{}
		for _, id := range m.items(tabNow) {
			if seen[id] {
				t.Errorf("%s is there twice", id)
			}
			seen[id] = true
		}
		m.openItem(tabNow, "appnet:worker")
		if m.modal == nil || m.modal.key != "ctr:worker" {
			t.Errorf("its line opened %+v", m.modal)
		}
		m.modalKey("esc")
		if m.selectedID() != "appnet:worker" {
			t.Errorf("going back went to %s", m.selectedID())
		}

		// Minutes from an opsie that only kept the CPU say so.
		for i := range m.hist.apps {
			m.hist.apps[i].Mem, m.hist.apps[i].Rx, m.hist.apps[i].Tx = nil, nil, nil
		}
		if r := m.behindIt(); len(r) != 3 || len(r[0].Rows) == 0 || len(r[1].Rows) > 0 || r[1].Empty != "Not recorded yet." || r[2].Empty != r[1].Empty {
			t.Errorf("with only the CPU recorded: %+v", r)
		}
	})
}
