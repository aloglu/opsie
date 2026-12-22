package tui

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/design/all"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/systemd"
	"github.com/aloglu/opsie/internal/update"
)

func press(m *Model, keys string) {
	for _, r := range keys {
		m.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// arrow presses one of the keys that has a name.
func arrow(m *Model, name string) {
	m.handleKey(tea.KeyPressMsg{Code: map[string]rune{"up": tea.KeyUp, "left": tea.KeyLeft, "right": tea.KeyRight, "down": tea.KeyDown, "enter": tea.KeyEnter, "esc": tea.KeyEscape}[name]})
}

// A warning can be put off for a day. A problem can't, and a warning that
// turns into one is back right away.
func TestSnoozeIsForWarningsOnly(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 50
	has := func(id string) bool {
		for _, r := range m.alerts() {
			if r.ID == id {
				return true
			}
		}
		return false
	}
	// Snooze is offered in the details of what needs you.
	var on string
	offered := func() bool {
		for _, f := range m.detailFor("result:" + on).fixes {
			if f.Label == "Snooze" {
				return true
			}
		}
		return false
	}
	var crit, warn string
	for _, r := range m.alerts() {
		if r.Status == health.Crit && crit == "" {
			crit = r.ID
		}
		if r.Status == health.Warn && warn == "" {
			warn = r.ID
		}
	}
	on = crit
	if offered() {
		t.Fatal("a problem can be put off")
	}
	m.setSnooze(crit, m.now.Add(snoozeFor))
	if !has(crit) {
		t.Fatal("a problem was put off all the same")
	}
	before := len(m.alerts())
	on = warn
	if !offered() {
		t.Fatal("a warning can't be put off")
	}
	m.openItem(tabNow, "need:"+warn)
	m.render()
	press(m, "z")
	if after := len(m.alerts()); has(warn) || after != before-1 {
		t.Fatalf("%s is still there, %d warnings of %d", warn, after, before)
	}

	// It's still on the page, further down, where it can be brought back.
	if !strings.Contains(" "+strings.Join(m.items(tabNow), " ")+" ", " also:"+warn+" ") {
		t.Fatal("it's gone from the page altogether")
	}
	back := false
	for _, f := range m.detailFor("result:" + warn).fixes {
		back = back || f.Special == "unsnooze:"+warn
	}
	if !back {
		t.Fatal("there's no way to bring it back")
	}

	// It's remembered by the next run, and only this user can read it.
	if st, err := os.Stat(m.snoozeFile()); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("not saved: %v %v", st, err)
	}
	m.snooze = nil
	m.loadSnoozes()
	if has(warn) {
		t.Fatal("forgotten after a restart")
	}
	for i := range m.results {
		if m.results[i].ID == warn {
			m.results[i].Status = health.Crit
		}
	}
	if !has(warn) {
		t.Fatal("it got worse and stayed hidden")
	}
	for i := range m.results {
		if m.results[i].ID == warn {
			m.results[i].Status = health.Warn
		}
	}
	m.now = m.now.Add(snoozeFor + time.Minute)
	if !has(warn) {
		t.Fatal("it should be back the next day")
	}
}

// The letters of actions work in details, and not from the page: there
// they do nothing, or what the key does on every page.
func TestLettersOnThePageDontReachItems(t *testing.T) {
	for _, width := range []int{45, 90, 140} {
		for _, id := range []string{"proj:site", "ctr:worker", "app:/home/debian/apps/a-sleeping-app-with-a-long-name"} {
			m := testModel(t)
			m.width, m.height = width, 40
			for _, k := range letters(m.detailFor(id).fixes) {
				m := testModel(t)
				m.width, m.height = width, 40
				m.switchTab(tabServices)
				m.lists[tabServices].pick(id, m.items(tabServices))
				press(m, k)
				if m.modal != nil || len(m.jobs) > 0 {
					t.Fatalf("width %d, %s: %q on the page reached into the item", width, id, k)
				}
			}
		}
	}
}

// What changes the server asks first, however it's chosen, with Cancel
// lit (nothing on a phone); letters and digits don't answer, and Cancel goes back to the
// details.
func TestActionsAskFirst(t *testing.T) {
	for _, width := range []int{45, 90, 140} {
		for _, id := range []string{"proj:site", "ctr:worker", "app:/home/debian/apps/a-sleeping-app-with-a-long-name"} {
			open := func() *Model {
				m := testModel(t)
				m.width, m.height = width, 40
				m.switchTab(tabServices)
				m.openItem(tabServices, id)
				m.render()
				return m
			}
			asked := 0
			for i, f := range open().detailFor(id).fixes {
				if f.Op == "" {
					continue
				}
				asked++
				m := open()
				b := openButton(t, m, m.buttonsOf(m.detailFor(id))[i].label)
				press(m, b.key)
				if !asks(m) {
					t.Fatalf("width %d, %s: %q didn't ask, with Cancel lit", width, id, f.Label)
				}
				press(m, b.key+"y17")
				if !asks(m) {
					t.Fatalf("%q: a letter answered the question", f.Label)
				}
				if m.phone() {
					m.handleKey(tea.KeyPressMsg{Code: tea.KeyRight}) // lights Cancel
				}
				m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
				if m.modal == nil || m.modal.stage != stageView {
					t.Fatalf("%q: Cancel should go back to the details", f.Label)
				}
			}
			if asked == 0 {
				t.Errorf("width %d, %s: nothing to do?", width, id)
			}
		}
	}
}

// No two actions share a letter, and none takes one that moves around.
func TestLettersAreTheirOwn(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	services(m)
	for tab := tabNow; tab < tabCount; tab++ {
		for _, id := range m.items(tab) {
			used := map[string]string{}
			fixes := m.detailFor(itemKey(id)).fixes
			for i, k := range letters(fixes) {
				if k == "" || fixes[i].Special == "span" {
					continue // what the charts show is always h
				}
				if other, ok := used[k]; ok || strings.Contains(taken, k) {
					t.Errorf("%s: %q is %q, which is taken %s", id, fixes[i].Label, k, other)
				}
				used[k] = fixes[i].Label
			}
		}
	}
}

func TestUpdateSaysItsSteps(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 50
	m.switchTab(tabServices)
	m.openItem(tabServices, "proj:site")
	var update health.Fix
	for _, f := range m.detailFor("proj:site").fixes {
		if f.Label == "Update" {
			update = f
		}
	}
	if update.Op != "compose.update" || !update.Danger || update.Args[withBackup] == "" {
		t.Fatalf("update is %+v", update)
	}
	m.chooseFix(update)
	page := ansi.Strip(m.render())
	for _, want := range []string{"Back up", "Download", "Recreate", "See that it works", "Without a backup", "docker compose pull"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q:\n%s", want, page)
		}
	}
	if !asks(m) {
		t.Error("the question doesn't start on Cancel")
	}
	alt, ok := m.otherWay(update)
	if _, marked := alt.Args[withBackup]; !ok || marked || alt.Args["project"] != "site" || update.Args[withBackup] == "" {
		t.Errorf("without a backup: %+v, and the update is now %+v", alt, update)
	}
}

func TestNotUp(t *testing.T) {
	up := map[string]bool{"web": true}
	for _, c := range []struct {
		state, health, want string
	}{
		{"running", "", ""}, {"running", "healthy", ""}, {"running", "starting", "web-1 is starting"},
		{"running", "unhealthy", "web-1 is unhealthy"}, {"exited", "", "web-1 isn't running"},
	} {
		list := []priv.Container{{Name: "web-1", Project: "site", Service: "web", State: c.state, Health: c.health},
			{Name: "job", Project: "site", Service: "job", State: "exited"}}
		if got := ops.NotUp(list, "site", up); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if got := ops.NotUp(nil, "site", up); got != "web has no container" {
		t.Errorf("gone: %q", got)
	}
}

func TestFind(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 130, 40
	first := func(query string) string {
		if list := m.search(query); len(list) > 0 {
			return list[0].name
		}
		return ""
	}
	for query, want := range map[string]string{"restart site": "Restart site", "speed": "Run a speed test", "ssh.serv": "", "zzz": ""} {
		if got := first(query); want != "" && got != want {
			t.Errorf("%q found %q, want %q", query, got, want)
		}
	}
	if got := m.search("zzz"); len(got) != 0 {
		t.Errorf("zzz found %v", got)
	}

	// Everything typed goes to the box, even what's a key elsewhere.
	press(m, "/q2,restart site")
	if m.find == nil || m.find.input.Value() != "q2,restart site" || m.tab != tabNow {
		t.Fatalf("keys leaked out of Find: %+v", m.find)
	}
	m.find.input.SetValue("restart site")
	m.render()
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.render()
	if m.find != nil || !asks(m) {
		t.Fatalf("Find should ask before it restarts anything: %+v", m.modal)
	}
	m.modal = nil

	// Every place it knows of is really there.
	for _, f := range m.known() {
		if f.group == findDo {
			continue
		}
		m.modal, m.find = nil, nil
		m.switchTab(tabNow)
		f.press(m)
		if m.modal != nil && len(m.detailFor(m.modal.key).title) == 0 {
			t.Errorf("%s (%s) leads nowhere", f.name, f.about)
		}
	}
	m.modal = nil
	press(m, "/")
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.find != nil {
		t.Fatal("esc should close Find")
	}
}

// Links and alerts from before there were fewer pages still work.
func TestOldTabNames(t *testing.T) {
	for name, want := range map[string]tabID{"overview": tabNow, "now": tabNow, "docker": tabServices, "services": tabServices, "processes": tabCPU, "system": tabCPU, "updates": tabSettings, "Settings": tabSettings, "storage": tabStorage} {
		if got, ok := tabNamed(name); !ok || got != want {
			t.Errorf("%s is %v, %v", name, got, ok)
		}
	}
	if _, ok := tabNamed("nope"); ok {
		t.Error("found a page that isn't")
	}
}

// How long a disk lasts is only said when it's been filling up steadily.
func TestDiskPace(t *testing.T) {
	m := testModel(t)
	pace := func(m *Model) string {
		days, ok := m.diskDays("/", 30<<30, 100<<30)
		if !ok {
			return ""
		}
		return daysLeft(days)
	}
	week := func(at func(day float64) float64) string {
		m.hist.samples = nil
		for h := 0; h <= 7*24; h++ {
			m.hist.samples = append(m.hist.samples, history.Sample{At: m.now.Add(time.Duration(h-7*24) * time.Hour), Disks: map[string]float64{"/": at(float64(h) / 24)}})
		}
		return pace(m)
	}
	if got := week(func(d float64) float64 { return 63 + d }); got != "about 30 days" {
		t.Errorf("steady: %q", got)
	}
	if got := week(func(d float64) float64 { return 70 }); got != "" {
		t.Errorf("flat: %q", got)
	}
	if got := week(func(d float64) float64 {
		if d > 6 {
			return 70
		}
		return 50
	}); got != "" {
		t.Errorf("one jump: %q", got)
	}
	m.hist.samples = m.hist.samples[:24]
	if got := pace(m); got != "" {
		t.Errorf("a day isn't enough: %q", got)
	}
}

// A style that runs over a line's end is there on the next one.
func TestWrapKeepsStyle(t *testing.T) {
	dim, _, _ := strings.Cut(newTheme().dim.Render("x"), "x")
	lines := design.Wrap(newTheme().dim.Render("some words that go over")+" and plain", 12)
	for i, line := range lines[:2] {
		if !strings.HasPrefix(line, dim) || tea.Width(line) > 12 {
			t.Errorf("line %d: %q", i, line)
		}
	}
	if last := lines[len(lines)-1]; strings.Contains(last, dim) {
		t.Errorf("the plain end took the style: %q", last)
	}
}

func init() {
	// The made-up server's times are UTC, wherever the tests run.
	time.Local = time.UTC
	screens["now-last"] = func(m *Model) { m.move(1 << 20) }
	screens["events"] = func(m *Model) { m.openItem(tabNow, "events") }
	screens["fine"] = func(m *Model) { m.openItem(tabNow, "fine") }
	screens["find"] = func(m *Model) { m.openFind() }
	screens["find-typed"] = func(m *Model) { newTabs(m); m.openFind(); m.find.input.SetValue("s"); m.findMove(9) }
	screens["find-nothing"] = func(m *Model) { m.openFind(); m.find.input.SetValue("zzz") }
	screens["procs-all"] = func(m *Model) { m.switchTab(tabCPU); m.openItem(tabCPU, "procs:all") }
	screens["services-last"] = func(m *Model) { m.switchTab(tabServices); m.move(1 << 20) }
	screens["update-confirm"] = func(m *Model) {
		m.switchTab(tabServices)
		m.openItem(tabServices, "proj:site")
		for _, f := range m.detailFor("proj:site").fixes {
			if f.Label == "Update" {
				m.chooseFix(f)
			}
		}
	}
}

func TestNiceTop(t *testing.T) {
	for v, want := range map[float64]float64{56: 60, 0.43: 0.45, 0: 1, 100: 100, 101: 150, 7: 7, 7.2: 7.5} {
		if got := niceTop(v); math.Abs(got-want) > 1e-9 {
			t.Errorf("niceTop(%v) = %v, want %v", v, got, want)
		}
	}
}

// When what a page lists changes under it, as folders finish measuring,
// the selection stays on the item it was on, not the row.
func TestSelectionFollowsItsItem(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 140, 50
	m.switchTab(tabStorage)
	m.lists[tabStorage].pick("clean:apt", m.items(tabStorage))
	m.lists[tabStorage].moved = true
	before := m.lists[tabStorage].sel
	m.Update(duMsg{path: "/", u: priv.DirUsage{Path: "/", Size: 100 << 30, Children: []priv.DirSize{
		{Path: "/home", Size: 60 << 30}, {Path: "/var", Size: 30 << 30}, {Path: "/srv", Size: 5 << 30}, {Path: "/opt", Size: 4 << 30}}}})
	if got := m.selectedID(); got != "clean:apt" {
		t.Fatalf("the selection moved to %s (row %d, was %d)", got, m.lists[tabStorage].sel, before)
	}
}

// closeAt is where a tap closes the open details, or -1: in their
// head.
func closeAt(m *Model) (x, y int) {
	m.render()
	for _, t := range m.targets {
		if t.Do == design.Close && t.W < m.width/2 && t.H <= 4 || t.Do == design.PressButton && t.ID == design.CloseKey {
			return t.X, t.Y
		}
	}
	return -1, -1
}

// A tap closes every detail view, at every size, in its head.
func TestDetailViewsCloseWithTheirX(t *testing.T) {
	for _, size := range [][2]int{{45, 40}, {90, 40}, {140, 45}} {
		for _, c := range []struct {
			tab tabID
			id  string
		}{{tabNow, "also:fine"}, {tabCPU, "pid:4242"}, {tabStorage, "vol:/"}} {
			m := testModel(t)
			newTabs(m)
			m.width, m.height = size[0], size[1]
			m.switchTab(c.tab)
			m.openItem(c.tab, c.id)
			x, y := closeAt(m)
			if x < 0 {
				t.Fatalf("%v %s: no way to close it", size, c.id)
			}
			key := m.modal.key
			m.handleMouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			if m.modal != nil && m.modal.key == key {
				t.Errorf("%v %s: tapping it at %d,%d didn't close it", size, c.id, x, y)
			}
		}
	}
}

// Details open the same way whatever they're about, whichever page it's
// on: as a phone's page, or everywhere else in a popup that's as tall as it
// needs to be, and as wide as a card or as details are. Closing them goes back to the item they were opened
// from. Inconsistency is the enemy: see docs/design.md.
func TestDetailsOpenTheSameWayEverywhere(t *testing.T) {
	for _, size := range [][2]int{{45, 34}, {100, 30}, {140, 45}} {
		opened := 0
		where := map[string]string{}
		for _, tb := range tabs {
			m := testModel(t)
			newTabs(m)
			m.width, m.height = size[0], size[1]
			m.switchTab(tb.id)
			for n, it := range m.items(tb.id) {
				if n == 8 {
					break
				}
				m.modal = nil
				m.lists[tb.id].pick(it, m.items(tb.id))
				if m.openSelected(); m.modal == nil {
					continue // an event goes to its time
				}
				frame := m.render()
				if lines := strings.Split(frame, "\n"); len(lines) != size[1] {
					t.Fatalf("%v %s: %d lines", size, it, len(lines))
				}
				title := []rune(m.detailFor(m.modal.key).title)
				find(t, frame, string(title[:min(len(title), 12)]))
				// The same way for the same kind: a card, or what's opened whole.
				kind := "whole"
				if m.opened(m.modal).brief {
					kind = "card"
				}
				// Its end, as Back is a letter shorter than Close.
				cx, cy := closeAt(m)
				at := ""
				for _, g := range m.targets {
					if g.X == cx && g.Y == cy {
						at = fmt.Sprint(g.X + g.W)
					}
				}
				if was, ok := where[kind]; ok && was != at {
					t.Errorf("%v: %s closes at %s, others at %s", size, it, at, was)
				}
				where[kind] = at
				opened++
				m.modalKey("esc")
				if m.modal != nil || m.tab != tb.id || m.lists[tb.id].id != it {
					t.Errorf("%v %s: closing went to %q", size, it, m.lists[m.tab].id)
				}
			}
		}
		if opened < 20 {
			t.Fatalf("%v: only %d details opened", size, opened)
		}
	}
}

// What needs you is at the top of Overview, worst first, and opens right
// there, with a button to the page it's about; closing it leaves you where
// you were, at the same time.
func TestOverviewListsWhatNeedsYou(t *testing.T) {
	for _, width := range []int{45, 100, 140} {
		m := testModel(t)
		m.width, m.height = width, 40
		alerts := m.alerts()
		needs := m.needs()
		if len(needs) != needsShown+1 || needs[0].ID != "need:"+alerts[0].ID {
			t.Fatalf("the page lists %+v", needs)
		}
		for i := 1; i < len(alerts); i++ {
			if alerts[i].Status > alerts[i-1].Status {
				t.Error("the worst should come first")
			}
		}
		frame := shown(m)
		hasAll(t, frame, needs[0].Name[:15])
		m.travelTo(m.now.Add(-15 * time.Hour))
		when := m.moment
		for _, n := range needs[:needsShown] {
			m.openItem(tabNow, n.ID)
			id := strings.TrimPrefix(n.ID, "need:")
			if m.modal == nil || m.modal.key != "result:"+id || m.tab != tabNow {
				t.Fatalf("%s opened %v on page %d", id, m.modal, m.tab)
			}
			// One goes to the page it's about, and no more than one.
			var goes []string
			for _, f := range m.detailFor(m.modal.key).fixes {
				if page := f.Page(); page != "" {
					goes = append(goes, page)
				}
			}
			var want []string
			if tab := resultTab(id); tab != tabNow {
				want = []string{strings.ToLower(tabs[tab].name)}
			}
			if !slices.Equal(goes, want) {
				t.Errorf("%s goes to %v, not %v", id, goes, want)
			}
			m.modalKey("esc")
			if m.modal != nil || m.tab != tabNow || m.selectedID() != n.ID || !m.moment.Equal(when) {
				t.Fatalf("%s: going back went to page %d, %s, %v", id, m.tab, m.selectedID(), m.moment)
			}
		}
		// The rest are in the list of them all, which each goes back to.
		m.openItem(tabNow, "need:attention")
		if links := m.detailFor(m.modal.key).links; len(links) != len(alerts) {
			t.Fatalf("the list has %d rows for %d things", len(links), len(alerts))
		}
		m.render()
		if m.phone() {
			m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown}) // nothing is lit there
		}
		m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.modal == nil || m.modal.key != "result:"+alerts[0].ID {
			t.Fatalf("⏎ on the first row opened %v", m.modal)
		}
		m.modalKey("esc")
		if m.modal == nil || m.modal.key != "attention" {
			t.Fatal("going back from one should go back to the list")
		}
	}
}

// Each app's day of CPU, memory and network is charted in its details, once
// it's recorded, and a service's CPU and memory in its.
func TestUsedCharts(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 45
	m.hist.apps = nil
	for i := 24*60 - 5; i >= 0; i -= 5 {
		m.hist.apps = append(m.hist.apps, history.AppSample{At: m.now.Add(-time.Duration(i) * time.Minute), CPU: map[string]float64{"site": 3 + float64(i%60)/10}})
	}
	body := bodyText(m.detailFor("proj:site"))
	for _, want := range []string{"CPU", "avg", "high 8.5%"} {
		if !strings.Contains(body, want) {
			t.Errorf("the chart lacks %q:\n%s", want, body)
		}
	}
	names := func(key string) (out []string) {
		for _, c := range m.detailFor(key).body.charts {
			out = append(out, c.Name+" "+c.Figure+c.Unit)
		}
		return out
	}
	if got := names("proj:site"); !slices.Equal(got, []string{"CPU 3.0%"}) {
		t.Errorf("from an opsie that only kept CPU: %q", got)
	}
	for i := range m.hist.apps {
		s := &m.hist.apps[i]
		s.Mem, s.Rx, s.Tx = map[string]float64{"site": 300 << 20}, map[string]float64{"site": 2048}, map[string]float64{"site": 1024}
	}
	if got := names("proj:site"); !slices.Equal(got, []string{"CPU 3.0%", "Memory 300M", "Network 3.0K/s"}) {
		t.Errorf("charts are %q", got)
	}
	m.svc.loaded = true
	m.svc.units = []systemd.Unit{{Name: "ssh.service", Active: "active", Sub: "running"}, {Name: "off.service", Active: "inactive"}}
	m.hist.services = []history.AppSample{{At: m.now.Add(-time.Minute), CPU: map[string]float64{"ssh": 1.5}, Mem: map[string]float64{"ssh": 5 << 20}}}
	if got := names("unit:ssh.service"); !slices.Equal(got, []string{"CPU 1.5%", "Memory 5.0M"}) {
		t.Errorf("a service's charts are %q", got)
	}
	if got := bodyText(m.detailFor("unit:off.service")); strings.Contains(got, "hart") {
		t.Errorf("a service that's off talks of charts:\n%s", got)
	}
	if body := bodyText(m.detailFor("ctr:worker")); !strings.Contains(body, "hasn't run in that time") {
		t.Errorf("an app with no minutes:\n%s", body)
	}
	m.hist.apps = nil
	if body := bodyText(m.detailFor("proj:site")); !strings.Contains(body, "while the background checks are on") {
		t.Errorf("before anything's recorded:\n%s", body)
	}
}

// Network says how a visit gets in: the sites, the tunnel they come
// through, and the server's addresses.
func TestTheWayIn(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	page := rowsText(m.tables(tabNetwork))
	hasAll(t, page, "# Sites", "site.example.com", "# Connection", "Tunnel", "Addresses", "203.0.113.50 and 1 more", "Speed test")
	hasAll(t, bodyText(m.detailFor("tunnel:cloudflared-tunnel-with-a-long-name")), "fra03")
	m.facts.Tunnels[0].Running = false
	if row, _ := rowOf(m, tabNetwork, "tunnel:cloudflared-tunnel-with-a-long-name"); row.Level == design.Calm || !strings.Contains(row.Text, "stopped") {
		t.Errorf("a stopped tunnel: %+v", row)
	}
}

// A page has no buttons of its own: they're only in details, where every
// action lives (docs/design.md).
func TestPagesHaveNoButtons(t *testing.T) {
	for _, size := range [][2]int{{45, 40}, {90, 40}} {
		for _, tb := range tabs {
			m := testModel(t)
			newTabs(m)
			m.width, m.height = size[0], size[1]
			m.switchTab(tb.id)
			m.render()
			for _, target := range m.targets {
				if target.Do == design.PressButton {
					t.Errorf("%v: %s draws a button, %s", size, tb.name, target.ID)
				}
			}
		}
	}
}

// A selected row in a list inside details keeps all of it: nothing at its
// end is pushed off by the band behind it.
func TestSelectedLinkKeepsItsEnd(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabNow)
	m.openItem(tabNow, "need:attention")
	frame := ansi.Strip(m.render())
	for _, r := range m.alerts() {
		if !strings.Contains(frame, r.Summary) {
			t.Errorf("%q isn't drawn whole", r.Summary)
		}
	}
}

// The line at the bottom has the keys that work where you are, and only
// those, and a tap on one is pressing it.
func TestHintsShowTheKeysThatWork(t *testing.T) {
	has := func(m *Model, key string) bool {
		return slices.ContainsFunc(m.hints(), func(h hint) bool { return h.key == key })
	}
	m := testModel(t)
	m.width, m.height = 140, 40
	if !has(m, "←→") || has(m, "l") || has(m, "- +") {
		t.Errorf("Overview: %+v", m.hints())
	}
	m.switchTab(tabSettings)
	for id, want := range map[string]bool{"set:version": false, "clock": false, "set:backup.dir": false, "set:motion": true, "set:thresholds.disk_warn": true} {
		atSetting(t, m, id)
		if has(m, "←→") != want {
			t.Errorf("← and → change %s: %v, the hints say otherwise", id, want)
		}
	}
	m.modal = nil
	m.lists[tabSettings].pick("sec:alerts", m.items(tabSettings))
	if has(m, "←→") || !has(m, "↑↓←→") {
		t.Errorf("among the sections: %+v", m.hints())
	}
	m.switchTab(tabServices)
	m.lists[tabServices].pick("ctr:worker", m.items(tabServices))
	if !has(m, "l") {
		t.Error("an app has a log")
	}
	m.render()
	tapped := false
	for _, target := range m.targets {
		if target.Do == design.Press && target.ID == "?" {
			m.handleMouse(tea.MouseClickMsg{X: target.X, Y: target.Y, Button: tea.MouseLeft})
			tapped = m.modal != nil && m.modal.key == "set:keys"
			break
		}
	}
	if !tapped {
		t.Error("a tap on ? doesn't open the keys")
	}
}

// Checking again says what it found: what's fine now, what's new, or that
// nothing changed, in the color of the worst of it.
func TestCheckSaysWhatItFound(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabNow)
	m.refresh()
	if !strings.Contains(m.flash.text, "Checking") {
		t.Fatalf("checking should say so: %q", m.flash.text)
	}
	before := m.asked
	m.sayChecked(before)
	if !strings.Contains(m.flash.text, "nothing changed") || m.flash.kind == flashOK {
		t.Errorf("the same as before: %q", m.flash.text)
	}
	gone := map[string]health.Result{"gone": {ID: "gone", Title: "old-thing", Status: health.Warn}}
	for k, v := range before {
		gone[k] = v
	}
	m.sayChecked(gone)
	if !strings.Contains(m.flash.text, "old-thing fine now") {
		t.Errorf("what was dealt with should be named: %q", m.flash.text)
	}
	m.sayChecked(map[string]health.Result{})
	if !strings.Contains(m.flash.text, "new: ") {
		t.Errorf("what's new should be named: %q", m.flash.text)
	}
}

// Find has the settings' sections under a heading of their own.
func TestFindHasSettingsSections(t *testing.T) {
	m := testModel(t)
	found := false
	for _, f := range m.search("alerts") {
		if f.group == findSettings && f.name == "Alerts" {
			found = true
		}
	}
	if !found {
		t.Error("Find should have the section of the alerts under Settings")
	}
}

// On a phone every page is along the bottom or in the menu.
func TestPhoneReachesEverything(t *testing.T) {
	for _, size := range [][2]int{{34, 20}, {45, 40}, {70, 30}} {
		m := testModel(t)
		m.width, m.height = size[0], size[1]
		for _, tb := range tabs {
			m.switchTab(tabNow)
			m.render()
			if !tb.main {
				i := slices.IndexFunc(m.targets, func(t design.Target) bool { return t.Do == design.OpenMenu })
				if i < 0 {
					t.Fatalf("%v: no menu", size)
				}
				m.tapped(m.targets[i])
				m.render()
			}
			i := slices.IndexFunc(m.targets, func(t design.Target) bool { return t.Do == design.Go && t.ID == tb.name })
			if i < 0 {
				t.Errorf("%v: no way to %s", size, tb.name)
				continue
			}
			m.tapped(m.targets[i])
			if m.tab != tb.id || m.menu {
				t.Errorf("%v: %s went to %d", size, tb.name, m.tab)
			}
		}
	}
}

// How opsie looks is one setting, with the designs there are.
func TestTheLookIsOneSetting(t *testing.T) {
	m := testModel(t)
	for _, id := range settingItems(m) {
		if strings.Contains(id, "theme") || strings.Contains(id, "background") || strings.Contains(id, "charts.") {
			t.Errorf("there's no %s now", id)
		}
	}
	row, ok := settingRow(m, "set:design")
	if !ok || row.Text != all.Names()[0] {
		t.Errorf("the design's row is %+v", row)
	}
	if n := len(m.detailFor("set:design").fixes); n != len(all.Names()) {
		t.Errorf("%d designs to choose from, there are %d", n, len(all.Names()))
	}
}

// Every page starts at its top when you come to it, whatever was
// selected on it before.
func TestPagesStartAtTheTop(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabServices)
	m.render()
	ids := m.items(tabServices)
	if len(ids) < 3 {
		t.Fatalf("System has %d items", len(ids))
	}
	m.lists[tabServices].pick(ids[2], ids)
	m.switchTab(tabStorage)
	m.switchTab(tabServices)
	if got, want := m.selectedID(), ids[len(m.tiles(tabServices))]; got != want {
		t.Errorf("back on Services, %q is selected, want the first in its lists, %q", got, want)
	}
}

// Services starts on the first row of its lists, never on a tile, whatever
// comes in or however wide it gets, and shows its top even where that row is
// out of sight.
func TestServicesStartsOnItsList(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.facts.Containers = nil
	for i := range 10 {
		m.facts.Containers = append(m.facts.Containers, priv.Container{Name: fmt.Sprintf("app-%d", i), State: "running"})
	}
	m.svc = svcState{}
	m.width, m.height = 120, 40
	m.switchTab(tabServices)
	if id := m.selectedID(); strings.HasPrefix(id, "ctr:") || strings.HasPrefix(id, "sum:") {
		t.Errorf("before systemd is read, %q is lit", id)
	}
	m.Update(servicesMsg{at: time.Now(), units: []systemd.Unit{
		{Name: "ssh.service", Active: "active", Sub: "running", HaveMemory: true, Memory: 5 << 20},
		{Name: "cron.service", Active: "active", Sub: "running", HaveMemory: true, Memory: 2 << 20},
	}})
	first := func(when string) {
		t.Helper()
		m.render()
		want := ""
		if list := m.needsOn(tabServices); len(list) > 0 {
			want = list[0].ID
		}
		for _, tb := range m.tables(tabServices) {
			if want == "" && len(tb.Rows) > 0 {
				want = tb.Rows[0].ID
			}
		}
		if got := m.selectedID(); got != want || want == "" {
			t.Errorf("%s %q is lit, not %q", when, got, want)
		}
		if at := m.lists[tabServices].scroll; at != 0 {
			t.Errorf("%s the page starts %d rows down", when, at)
		}
	}
	first("at 120 columns")
	for _, size := range [][2]int{{200, 50}, {80, 24}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		first(fmt.Sprintf("at %d columns", size[0]))
	}
	// Going there lights a tile, and brings it into sight.
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
	if at := slices.Index(m.items(tabServices), m.selectedID()); at < 0 || at >= len(m.tiles(tabServices)) {
		t.Errorf("↑ lit item %d, not a tile", at)
	}
}

// Find has the pages under a heading of their own, and a section of the
// settings is gone to: they're all on the page.
func TestFindGoesToSettingsSections(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	var page, section *found
	list := m.search("agents")
	for i := range list {
		switch {
		case list[i].group == findPages && list[i].name == "Agents":
			page = &list[i]
		case list[i].group == findSettings && list[i].name == "Agents":
			section = &list[i]
		}
	}
	if page == nil || section == nil {
		t.Fatalf("agents should find the page and the section: %+v", list)
	}
	m.openFind()
	section.press(m)
	if m.modal == nil || m.modal.key != "sec:agents" || m.tab != tabSettings || m.selectedID() != "sec:agents" {
		t.Errorf("should have opened Agents in Settings, at %v %q, %+v", m.tab, m.selectedID(), m.modal)
	}
}

// ? opens the keys as details, like anything else, over what's open, and
// going back goes back there.
func TestKeysAreDetails(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabServices)
	m.handleKey(tea.KeyPressMsg{Code: '?', Text: "?"})
	if m.modal == nil || m.modal.key != "set:keys" {
		t.Fatalf("? should open the keys, got %v", m.modal)
	}
	frame := ansi.Strip(m.render())
	if !strings.Contains(frame, "Keys") || !strings.Contains(frame, "esc Close") || !strings.Contains(frame, "Everywhere") {
		t.Errorf("the keys should look like details:\n%s", frame)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.modal != nil || m.tab != tabServices {
		t.Error("esc should go back to the page")
	}
	m.openItem(tabServices, m.items(tabServices)[0])
	opened := m.modal.key
	m.openKeys()
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.modal == nil || m.modal.key != opened {
		t.Errorf("back from the keys should be back to %q", opened)
	}
}

// Descriptions are short, and only in a setting's details: they say in a
// sentence or two what its name and value don't. In its section it has a note
// of a few words, which always fits, and says how it is now.
func TestDescriptionsAreShort(t *testing.T) {
	for _, g := range settingGroups {
		for _, s := range g.settings {
			if n := len([]rune(s.help)); n > 160 {
				t.Errorf("%s: %d characters of description", s.key, n)
			}
			if s.hidden || strings.HasPrefix(s.key, "thresholds.") {
				continue
			}
			for _, o := range append(slices.Clone(s.options), "")[:max(len(s.options), 1)] {
				if n := design.Width(s.about(o)); n == 0 && s.key != "graphs" || n > 29 {
					t.Errorf("%s: %q is said of it", s.key, s.about(o))
				}
			}
		}
	}
}

// On every page at every size, ↓ goes through every item once, never
// back to one it has been to, and stops at the last; ↑ goes back the same
// way and stops at the first. Nothing loops.
func TestArrowsNeverLoop(t *testing.T) {
	for _, width := range []int{50, 90, 140, 200} {
		for _, tb := range tabs {
			if tb.id == tabLogs {
				continue // its lines: TestLogsFollowAndScroll
			}
			m := testModel(t)
			newTabs(m)
			m.width, m.height = width, 40
			m.switchTab(tb.id)
			m.render()
			total := len(m.items(tb.id))
			if g := m.tileGrid(); g.n > 0 {
				total -= g.n - g.n/g.cols // ↓ goes by rows there: TestTilesAreAGrid, TestArrowsAmongTheSections
			}
			if m.firstItem(tb.id) != 0 {
				// It starts past tiles, and on a phone nowhere:
				// TestServicesStartsOnItsList, TestNothingIsLitOnAPhone.
				m.handleKey(tea.KeyPressMsg{Code: tea.KeyHome})
			}
			var path []string
			seen := map[string]bool{m.selectedID(): true}
			press := func(code rune) bool {
				before := m.selectedID()
				m.handleKey(tea.KeyPressMsg{Code: code})
				m.render()
				return m.selectedID() != before
			}
			for i := 0; i < 500 && press(tea.KeyDown); i++ {
				id := m.selectedID()
				if seen[id] {
					t.Fatalf("width %d, %s: ↓ came back to %s after %v", width, tb.name, id, path)
				}
				seen[id] = true
				path = append(path, id)
			}
			if len(seen) != total {
				t.Errorf("width %d, %s: ↓ reached %d of %d items", width, tb.name, len(seen), total)
			}
			last := m.selectedID()
			if press(tea.KeyDown) {
				t.Errorf("width %d, %s: ↓ on the last item, %s, went on to %s", width, tb.name, last, m.selectedID())
			}
			for i := 0; i < 500 && press(tea.KeyUp); i++ {
			}
			if first := m.items(tb.id)[0]; m.selectedID() != first && len(path) > 0 {
				t.Errorf("width %d, %s: ↑ ended on %s, want the first, %s", width, tb.name, m.selectedID(), first)
			}
		}
	}
}

// Before there's any history, a chart shows what opsie has seen since it
// opened, and offers to turn on the checks that record it.
func TestNoHistoryOffersTheChecks(t *testing.T) {
	m := testModel(t)
	m.env.Dev = false
	m.hist = histState{at: time.Now()}
	m.results = append(m.results, health.Result{ID: "watcher", Fixes: []health.Fix{{Label: "Turn on", Op: "service.install"}}})
	for _, key := range []string{"result:load", "result:memory", "history:net", "history:io"} {
		d := m.detailFor(key)
		body := bodyText(d)
		if !strings.Contains(body, "ince you opened opsie") {
			t.Errorf("%s draws nothing:\n%s", key, body)
		}
		found := false
		for _, f := range d.fixes {
			found = found || (f.Label == "Turn on checks" && f.Op == "service.install")
		}
		if !found {
			t.Errorf("%s doesn't offer the checks: %+v", key, d.fixes)
		}
	}
}

// The busiest stretches are the longest at 80% or more, and a gap in the
// record ends one.
func TestBusyRuns(t *testing.T) {
	at := time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC)
	var s []history.Sample
	add := func(minute int, cpu float64) {
		s = append(s, history.Sample{At: at.Add(time.Duration(minute) * time.Minute), CPU: cpu})
	}
	for i := 0; i < 5; i++ {
		add(i, 90) // 5 minutes
	}
	add(5, 20)
	for i := 10; i < 20; i++ {
		add(i, 85+float64(i%3)) // 10 minutes
	}
	add(40, 99) // after a gap: its own minute
	runs := busyRuns(s, at.Add(-time.Hour), 80, func(s history.Sample) (float64, bool) { return s.CPU, true })
	if len(runs) != 3 || runs[0].d != 10*time.Minute || runs[1].d != 5*time.Minute || runs[2].d != time.Minute || runs[0].high != 87 {
		t.Errorf("runs %+v", runs)
	}
}

// Settings lists names and values, and nothing under them.
func TestSettingsHasNoFooter(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 50
	m.switchTab(tabSettings)
	if page := ansi.Strip(m.render()); strings.Contains(page, "Dim:") || strings.Contains(page, "config.toml") {
		t.Errorf("Settings has a footer:\n%s", page)
	}
}

// An online pass that was under way when you asked doesn't answer for
// the check you asked for: another goes, and that one answers.
func TestCheckWaitsForItsOwnOnlinePass(t *testing.T) {
	m := testModel(t)
	m.checkingOnline = true // a pass from before
	m.refresh()
	m.Update(factsMsg(m.facts))
	m.Update(onlineMsg(m.facts))
	if m.asked == nil || !strings.Contains(m.flash.text, "Checking") {
		t.Fatalf("the earlier pass answered: %q", m.flash.text)
	}
	if !m.checkingOnline {
		t.Fatal("another online pass should have started")
	}
	m.Update(onlineMsg(m.facts))
	if m.asked != nil || strings.Contains(m.flash.text, "Checking") {
		t.Errorf("its own pass should answer: %q", m.flash.text)
	}
}

// With nothing typed, Find's Do lists only what needs doing, even when
// some of what needs you has nothing to do from there.
func TestEmptyFindListsOnlyWhatNeedsDoing(t *testing.T) {
	m := testModel(t)
	m.results = []health.Result{
		{ID: "a", Title: "A", Status: health.Warn, Fixes: []health.Fix{{Label: "Open Security", Special: "open:security:"}}},
		{ID: "b", Title: "B", Status: health.Warn, Fixes: []health.Fix{{Label: "Open Security", Special: "open:security:"}}},
	}
	for _, f := range m.search("") {
		if f.group == findDo {
			t.Errorf("%q is listed as needing doing", f.name)
		}
	}
}

// A site that's down in more than one way is still one site down.
func TestSiteDownCountsOnce(t *testing.T) {
	m := testModel(t)
	m.facts.Tunnels = []priv.Tunnel{{Name: "cf", Remote: true, Routes: []priv.Route{{Host: "a.example.com", Service: "http://web:80"}}}}
	m.facts.Containers = append(m.facts.Containers, priv.Container{Name: "web", State: "exited"})
	m.facts.Sites = []sites.Result{{URL: "https://a.example.com", Route: true, Err: "timeout"}}
	if got := m.sitesTable().Note; !strings.HasPrefix(got, "0 of 1") {
		t.Errorf("note %q", got)
	}
}

// Once a big folder is measured and one folder in it holds nearly all of
// it, that one is measured next, so Storage can show what's inside.
func TestStorageMeasuresTheFolderInside(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabStorage)
	m.du = map[string]duEntry{"/": {at: time.Now(), u: priv.DirUsage{Path: "/", Size: 20 << 30, Children: []priv.DirSize{{Path: "/var", Size: 10 << 30}}}}}
	m.Update(duMsg{path: "/var", u: priv.DirUsage{Path: "/var", Size: 10 << 30, Children: []priv.DirSize{{Path: "/var/lib", Size: 19 << 29}}}})
	if _, ok := m.du["/var/lib"]; !ok {
		t.Error("/var/lib wasn't asked for")
	}
}

// Overview's second line says when the main disk will be full, if that's
// soon, also when nothing needs you yet; what's years away isn't said.
func TestOverviewSaysWhenTheDiskIsFull(t *testing.T) {
	m := testModel(t)
	week := func(grew float64) {
		m.hist.samples = nil
		for h := 0; h <= 7*24; h++ {
			m.hist.samples = append(m.hist.samples, history.Sample{At: m.now.Add(time.Duration(h-7*24) * time.Hour),
				Disks: map[string]float64{"/": 92 - grew + grew*float64(h)/(7*24)}})
		}
	}
	week(14) // 2% a day, with 3G of 40G left
	day := m.now.Add(4 * 24 * time.Hour).Format("Monday")
	if got := m.overview().Soon; got.Text != "/ is full on "+day+" at this pace." || got.Level != design.Warn {
		t.Errorf("filling up: %+v", got)
	}
	m.results = nil
	if got := m.overview().Title; got != "Nothing needs you yet." {
		t.Errorf("with nothing else: %q", got)
	}
	week(0)
	if o := m.overview(); o.Soon.Text != "" || o.Title != "All is well." {
		t.Errorf("not filling up: %q, %+v", o.Title, o.Soon)
	}
}

// ← and → change the selected setting, as far as there's something to change
// it to, and write it down. What has to be typed, or only opens, stays.
func TestArrowsChangeSettings(t *testing.T) {
	m := testModel(t)
	m.env.Paths.Config = t.TempDir()
	m.width, m.height = 140, 40
	m.switchTab(tabSettings)
	on := func(id string) { atSetting(t, m, id) }
	open := func() string {
		if m.modal == nil {
			return "the page"
		}
		return m.modal.key
	}
	shown := func(id string) (string, bool, bool) {
		r, ok := settingRow(m, id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		return r.Text, r.Less, r.More
	}
	// Choices, in the order their details have them, round and round.
	on("set:notify.logins")
	for _, step := range []struct {
		key, want string
	}{{"left", "off"}, {"right", "new"}, {"right", "all"}, {"right", "off"}, {"right", "new"}} {
		arrow(m, step.key)
		if say, less, more := shown("set:notify.logins"); say != step.want || !less || !more || open() != "sec:alerts" {
			t.Errorf("%s went to %s, with %v and %v", step.key, say, less, more)
		}
	}
	on("set:motion")
	arrow(m, "right")
	if m.env.Config.Motion {
		t.Error("→ should turn it off")
	}
	arrow(m, "right")
	if !m.env.Config.Motion {
		t.Error("→ again should turn it on")
	}
	arrow(m, "left")
	arrow(m, "left")
	if !m.env.Config.Motion {
		t.Error("← twice should come back to on")
	}

	// A tap on an arrow does the same.
	m.render()
	for _, g := range m.targets {
		if g.Do == design.More {
			m.handleMouse(tea.MouseClickMsg{X: g.X + 1, Y: g.Y, Button: tea.MouseLeft})
			break
		}
	}
	if m.env.Config.Motion || open() != "sec:customize" {
		t.Errorf("a tap on > left it on, or opened %s", open())
	}

	// Numbers go by steps, and a warning stays under its problem.
	th := &m.env.Config.Thresholds
	before := *th
	on("set:thresholds.disk_warn")
	arrow(m, "left")
	if th.DiskWarn != before.DiskWarn-1 {
		t.Errorf("← went from %v to %v", before.DiskWarn, th.DiskWarn)
	}
	for range 60 {
		arrow(m, "right")
	}
	if th.DiskWarn != th.DiskCrit || th.DiskCrit != before.DiskCrit {
		t.Errorf("a warning at %v, past its problem at %v", th.DiskWarn, th.DiskCrit)
	}
	on("set:thresholds.load_warn")
	arrow(m, "right")
	if math.Abs(th.LoadWarn-before.LoadWarn-.1) > 1e-9 {
		t.Errorf("load went from %v to %v", before.LoadWarn, th.LoadWarn)
	}
	on("set:check_seconds")
	arrow(m, "right")
	if m.env.Config.CheckSeconds != 35 {
		t.Errorf("every %v seconds", m.env.Config.CheckSeconds)
	}
	if text, err := os.ReadFile(m.env.Paths.ConfigFile()); err != nil || !strings.Contains(string(text), "disk_warn") {
		t.Errorf("it wasn't written down: %v\n%s", err, text)
	}

	// A change that deletes files isn't made in passing, and nothing else
	// moves either.
	was := m.env.Config.Values()
	for _, r := range settingRows(m) {
		s, _ := settingFor(strings.TrimPrefix(r.ID, "set:"))
		if r.Turns {
			if s.typed || s.secret || s.asks != "" {
				t.Errorf("%s shouldn't change with the arrows", r.ID)
			}
			continue
		}
		on(r.ID)
		in := open()
		arrow(m, "left")
		arrow(m, "right")
		if open() != in || m.modal.link != r.ID {
			t.Fatalf("an arrow went from %s to %s in %s", r.ID, m.modal.link, open())
		}
	}
	for key, v := range m.env.Config.Values() {
		if formatValue(v) != formatValue(was[key]) {
			t.Errorf("%s went from %v to %v", key, was[key], v)
		}
	}
	for _, key := range []string{"backup.keep", "backup.keep_remote"} {
		if s, _ := settingFor(key); !s.typed {
			t.Errorf("%s decides what's deleted", key)
		}
	}
}

// What ← and → do is shown on the selected setting, and the value stays
// where it was.
func TestTheSelectedSettingShowsItsArrows(t *testing.T) {
	for _, size := range sizes {
		m := testModel(t)
		m.width, m.height = size[0], 60
		m.switchTab(tabSettings)
		row := func() string {
			for _, l := range strings.Split(ansi.Strip(m.render()), "\n") {
				if strings.Contains(l, "SSH l") {
					return strings.TrimRight(l, " ")
				}
			}
			return ""
		}
		m.env.Config.Notify.Logins = "all"
		atSetting(t, m, "set:notify.level")
		before := row()
		atSetting(t, m, "set:notify.logins")
		lit := row()
		if !strings.Contains(lit, "<") || !strings.Contains(lit, "all >") || strings.ContainsAny(before, "<>") {
			t.Errorf("%v: %q, lit %q", size, before, lit)
		}
		if plain := strings.NewReplacer("<", " ", ">", " ").Replace(lit); strings.TrimRight(plain, " ") != before {
			t.Errorf("%v: it moved:\n%q\n%q", size, before, lit)
		}
	}
}

// A fact that's a link is lit like the rows are, and ⏎ opens it; esc comes
// back to the details it's in, and from there to their card.
func TestFactsThatOpen(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 40
	m.switchTab(tabServices)
	m.openItem(tabServices, "ctr:web")
	if opens := m.detailFor("ctr:web").opens(); len(opens) == 0 || opens[0] != "proj:site" {
		t.Fatalf("web's app should open: %v", opens)
	}
	m.render()
	m.modalKey(detailsKey)
	m.render()
	if m.modal.link != "proj:site" {
		t.Fatalf("%q is lit first", m.modal.link)
	}
	m.modalKey("enter")
	if m.modal.key != "proj:site" {
		t.Fatalf("⏎ opened %q", m.modal.key)
	}
	m.modalKey("esc")
	if m.modal == nil || m.modal.key != "ctr:web" || !m.modal.deep {
		t.Error("esc should go back to the details of web")
	}
	m.modalKey("esc")
	if m.modal == nil || m.modal.key != "ctr:web" || m.modal.deep {
		t.Error("esc should go back to the card of web")
	}
}

// All there is to set is one ⏎ away, in its section, and those are on the
// page in the order of their names, each with the first of what's in it.
// What only matters with remote access on is there when it is.
func TestSettingsAreInTheirSections(t *testing.T) {
	was := mcpServiceInstalled
	t.Cleanup(func() { mcpServiceInstalled = was })
	for i, size := range [][2]int{{45, 40}, {45, 40}, {80, 24}, {80, 24}, {100, 30}, {100, 30}, {140, 45}, {140, 45}} {
		remote := i%2 == 0
		mcpServiceInstalled = func() bool { return remote }
		m := testModel(t)
		m.width, m.height = size[0], size[1]
		m.switchTab(tabSettings)
		seen := map[string]bool{}
		for _, r := range settingRows(m) {
			if seen[r.ID] {
				t.Errorf("%s is there twice", r.ID)
			}
			seen[r.ID] = true
		}
		for _, g := range settingGroups {
			for _, s := range g.settings {
				want := !s.hidden && (remote || !remoteOnly[s.key])
				if want && !seen["set:"+s.key] {
					t.Errorf("%s is in no section, with remote access %v", s.key, remote)
				}
				if remoteOnly[s.key] && !remote && seen["set:"+s.key] {
					t.Errorf("%s is there without remote access", s.key)
				}
			}
		}
		var names, ids []string
		for _, s := range m.sections() {
			names, ids = append(names, strings.ToLower(s.name)), append(ids, "sec:"+s.id)
		}
		if !slices.IsSorted(names) {
			t.Errorf("the sections aren't in alphabetical order: %v", names)
		}
		items := m.items(tabSettings)
		if !slices.Equal(items[len(items)-len(ids):], ids) {
			t.Errorf("the page has %v", items)
		}
		page := ansi.Strip(design.Draw(m.design(), size[0], 200, m.screen(), design.View{}).Text)
		for _, s := range m.sections() {
			if !strings.Contains(page, s.name) {
				t.Errorf("%v: %s isn't on the page", size, s.name)
			}
			for _, r := range s.first {
				if !strings.Contains(page, r.Name) || !strings.Contains(page, r.Text) {
					t.Errorf("%v: %s doesn't say %s %s", size, s.name, r.Name, r.Text)
				}
			}
		}

		// ⏎ opens one, ⏎ again a setting in it, and esc goes back the same way.
		m.lists[tabSettings].pick("sec:backups", items)
		arrow(m, "enter")
		if m.modal == nil || m.modal.key != "sec:backups" || m.modal.prev != nil {
			t.Fatalf("⏎ opened %+v", m.modal)
		}
		if frame := ansi.Strip(m.render()); !strings.Contains(frame, "Backups") || !strings.Contains(frame, "Exempt apps") {
			t.Errorf("%v: Backups is open as\n%s", size, frame)
		}
		for n := 0; m.modal.link != "set:backup.stop"; n++ {
			if n > 60 {
				t.Fatalf("%v: the arrows don't get to the schedule, they're at %s", size, m.modal.link)
			}
			arrow(m, "down")
		}
		arrow(m, "enter")
		if m.modal == nil || m.modal.key != "set:backup.stop" || len(m.detailFor(m.modal.key).fixes) != 2 {
			t.Fatalf("⏎ opened %+v", m.modal)
		}
		arrow(m, "esc")
		if m.modal == nil || m.modal.key != "sec:backups" || m.modal.link != "set:backup.stop" {
			t.Fatalf("esc went back to %+v", m.modal)
		}
		arrow(m, "esc")
		if m.modal != nil || m.selectedID() != "sec:backups" {
			t.Errorf("closing it went to %s", m.selectedID())
		}
	}
}

// Whatever opens a setting without its section, such as Find, closes both:
// nobody opened that. [ and ] go along the section all the same.
func TestTheSectionOnTheWayClosesToo(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 45
	back := func() string {
		for _, h := range m.hints() {
			if h.key == "esc" {
				return h.label
			}
		}
		return ""
	}
	m.switchTab(tabSettings)
	goTo(tabSettings, "set:notify.logins")(m)
	if m.modal.key != "set:notify.logins" || m.selectedID() != "sec:alerts" || !strings.Contains(m.place(m.modal), " of ") || back() != "close" {
		t.Fatalf("Find opened %+v, over %s, %q, esc to %q", m.modal, m.selectedID(), m.place(m.modal), back())
	}
	press(m, "]")
	if m.modal.key != "set:notify.quiet_hours" || m.selectedID() != "sec:alerts" {
		t.Fatalf("] went to %s", m.modal.key)
	}
	arrow(m, "esc")
	if m.modal != nil || m.selectedID() != "sec:alerts" {
		t.Errorf("esc left %+v open, on %s", m.modal, m.selectedID())
	}

	// From another page it's back to that.
	m.switchTab(tabServices)
	goTo(tabSettings, "set:notify.logins")(m)
	if m.tab != tabSettings || back() != "back" {
		t.Fatalf("on %v, esc to %q", m.tab, back())
	}
	arrow(m, "esc")
	if m.modal != nil || m.tab != tabServices {
		t.Errorf("esc went to %v, with %+v", m.tab, m.modal)
	}
}

// Among the sections the arrows go as they're drawn, and never past the ends.
func TestArrowsAmongTheSections(t *testing.T) {
	for _, d := range all.Designs {
		for _, size := range [][2]int{{45, 40}, {80, 24}, {130, 45}, {220, 50}} {
			m := testModel(t)
			m.env.Config.Design = d.Name()
			m.width, m.height = size[0], size[1]
			m.switchTab(tabSettings)
			items := m.items(tabSettings)
			g := m.tileGrid()
			if g.n != len(m.sections()) || g.from+g.n != len(items) || g.n%g.cols != 0 || (size[0] < 60) != (g.cols == 1) {
				t.Fatalf("%s %v: %+v of %d", d.Name(), size, g, len(items))
			}
			at := func() int { return slices.Index(items, m.selectedID()) - g.from }
			for i := range g.n {
				m.lists[tabSettings].pick(items[g.from+i], items)
				for key, want := range map[string]int{"up": i - g.cols, "down": i + g.cols, "left": i - 1, "right": i + 1} {
					if want >= g.n || want < 0 || g.cols == 1 && (key == "left" || key == "right") {
						if want = i; key == "up" && g.from > 0 {
							want = -1 // what needs you is over them
						}
					}
					arrow(m, key)
					if at() != want {
						t.Errorf("%s %v: %s from %d went to %d, not %d", d.Name(), size, key, i, at(), want)
					}
					m.lists[tabSettings].pick(items[g.from+i], items)
				}
			}
			if g.from > 0 {
				m.lists[tabSettings].pick(items[g.from-1], items)
				arrow(m, "down")
				if at() != 0 {
					t.Errorf("%s %v: ↓ from what needs you went to %d", d.Name(), size, at())
				}
			}
		}
	}
}

// A section says the first of what's in it in few words: a name and how it is,
// each short enough for the narrowest tile.
func TestSectionsAreShort(t *testing.T) {
	m := testModel(t)
	c := &m.env.Config
	c.Notify.NtfyURL, c.Notify.TelegramToken, c.Notify.TelegramChat, c.Notify.WebhookURL = "https://ntfy.sh/x", "1:a", "1", "https://example.com/hook"
	c.Backup.Nightly = []string{"photos", "chat", "wiki", "sync"}
	c.Backup.SSH, c.MCP.Listen = "backup@nas.example:/srv/backups", "unix:/run/opsie-mcp/mcp.sock"
	c.Logs.Hide = []string{"minecraft", "sudo", "photos-database"}
	c.Docker.PublicPorts = []string{"game-server:27015/udp"}
	m.facts.Time.Known, m.facts.Time.Timezone = true, "America/Argentina/Buenos_Aires"
	says := map[string]string{}
	for _, s := range m.sections() {
		if len(s.first) == 0 || len(s.first) > mostFirst {
			t.Errorf("%s has %d rows", s.name, len(s.first))
		}
		if design.Width(s.short) > design.SectionSay+1 {
			t.Errorf("%s: %q is long", s.name, s.short)
		}
		for _, r := range s.first {
			if design.Width(r.Name) > 19 || design.Width(r.Text) > design.SectionSay || r.Text == "" {
				t.Errorf("%s: %q, %q", s.name, r.Name, r.Text)
			}
			says[s.name+" "+r.Name] = r.Text
		}
	}
	for name, want := range map[string]string{"Alerts Channels": "3 channels", "Backups Scheduled apps": "4 apps", "Backups Remote": "SSH",
		"System Hidden logs": "3 logs", "System Allowed ports": "1 port", "System Clock": "Buenos Aires"} {
		if says[name] != want {
			t.Errorf("%s: %q, not %q", name, says[name], want)
		}
	}
}

// Blocks shows a section's rows and not what's next to its name, so what that
// says is always a row as well, however the server is. Only Updates has none
// for it: how many there are is what its rows come to.
func TestWhatASectionSaysIsInItsRows(t *testing.T) {
	for name, make := range map[string]func(m *Model){
		"as it comes": func(m *Model) {},
		"starting":    func(m *Model) { m.haveFacts, m.haveWatcher, m.facts = false, false, facts.Facts{} },
		"locked": func(m *Model) {
			m.facts.Admin.Available, m.facts.Apt, m.facts.ImageChecks, m.updateVersion = false, priv.AptState{}, nil, ""
		},
		"apt broken": func(m *Model) {
			m.facts.AptErr = "E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 4242 (apt-get)"
		},
		"apt only": func(m *Model) {
			m.facts.AptErr, m.facts.ImageChecks, m.updateVersion = "E: The list of sources could not be read.", nil, ""
		},
		"up to date": func(m *Model) { m.facts.Apt, m.facts.ImageChecks, m.updateVersion = priv.AptState{}, nil, "" },
		"alerts":     func(m *Model) { m.env.Config.Notify.NtfyURL = "https://ntfy.sh/x" },
		"many alerts": func(m *Model) {
			n := &m.env.Config.Notify
			n.NtfyURL, n.TelegramToken, n.TelegramChat, n.WebhookURL = "https://ntfy.sh/x", "1:a", "1", "https://example.com/hook"
		},
		"backups":        func(m *Model) { m.bk = backupsState{at: m.now, b: priv.Backups{List: madeUpBackups(m.now)}} },
		"no backups":     func(m *Model) { m.bk = backupsState{at: m.now} },
		"backups locked": func(m *Model) { m.bk = backupsState{at: m.now, err: "the helper is gone, and with it what it said"} },
	} {
		m := testModel(t)
		make(m)
		for _, s := range m.sections() {
			if design.Width(s.short) > design.SectionSay+1 || strings.Contains(s.short, "\n") {
				t.Errorf("%s: %s says %q, which is long", name, s.name, s.short)
			}
			said := 0
			for _, r := range s.first {
				if r.Text == "" || design.Width(r.Text) > design.SectionSay {
					t.Errorf("%s: %s has %q, %q", name, s.name, r.Name, r.Text)
				}
				if r.Said {
					said++
					if r.Text != s.short || r.Name == "" {
						t.Errorf("%s: %s says %q, and in its row %q", name, s.name, s.short, r.Text)
					}
				}
			}
			if s.id == "updates" {
				if len(s.first) < 3 || said > 0 {
					t.Errorf("%s: Updates has %+v", name, s.first)
				}
			} else if (s.short != "") != (said == 1) {
				t.Errorf("%s: %s says %q, and %d of its rows do", name, s.name, s.short, said)
			}
		}
	}
}

// How many updates there are, and what's said when it can't be known.
func TestHowManyUpdates(t *testing.T) {
	m := testModel(t)
	is := func(want, short string) {
		t.Helper()
		if say, s := m.updatesSay(); say != want || s != short {
			t.Errorf("%q, in short %q, not %q and %q", say, s, want, short)
		}
	}
	is("3 updates", "3 updates") // an image and two packages: a dev build isn't updated
	m.env.Dev, m.env.Version = false, "v1.0.0"
	update.Forget(m.env.Paths.MetaFile(), "v9.9.9") // what GitHub said last
	is("4 updates", "4 updates")
	m.facts.AptErr = "E: Could not get lock"
	is("2 updates", "2 updates")
	m.env.Version, m.facts.ImageChecks = "v9.9.9", nil
	is("E: Could not get lock", "can't be read")
	m.facts.Admin.Available = false
	is("locked", "locked")
	m.facts.Admin.Available, m.facts.AptErr, m.facts.Apt.Packages = true, "", nil
	is("up to date", "up to date")
	m.haveFacts = false
	is("checking…", "checking…")
}

// What's over its threshold is said by its name, or how many there are.
func TestASectionSaysWhatsOver(t *testing.T) {
	m := testModel(t)
	over := func() design.Line { return whatsOver(m.thresholdsTable()) }
	m.snap.Mem.Percent, m.snap.Swap.Percent, m.snap.Load = 40, 10, [3]float64{}
	for i := range m.snap.Disks {
		m.snap.Disks[i].Percent = 20
	}
	if r := over(); r.Name != "Thresholds" || r.Text != "none over" || r.Level != design.Calm {
		t.Errorf("%+v", r)
	}
	m.snap.Mem.Percent = 98 // over the problem and the warning
	if r := over(); r.Name != "Memory" || r.Text != "98%, over 97%" || r.Level != design.Bad {
		t.Errorf("%+v", r)
	}
	m.snap.Swap.Percent = 80
	if r := over(); r.Name != "Thresholds" || r.Text != "2 over" || r.Level != design.Bad {
		t.Errorf("%+v", r)
	}
}

// Names in Settings are short, and away from their section no two settings
// are called the same.
func TestSettingsHaveShortNames(t *testing.T) {
	full := map[string]string{}
	for _, g := range settingGroups {
		if len(strings.Fields(g.title)) > 2 {
			t.Errorf("%q is long for a title", g.title)
		}
		for _, s := range g.settings {
			if len(strings.Fields(s.label)) > 4 || len([]rune(s.label)) > 20 {
				t.Errorf("%q is long for a setting", s.label)
			}
			if other := full[s.name()]; other != "" {
				t.Errorf("%s and %s are both %q", other, s.key, s.name())
			}
			full[s.name()] = s.key
		}
	}
	m := testModel(t)
	for _, f := range m.known() {
		if f.group == findChange && f.name == "Interval" {
			t.Error("Find should say what the interval is of")
		}
	}
	m.openItem(tabSettings, "set:backup.every_days")
	if got := m.detailFor(m.modal.key).title; got != "Backup interval" {
		t.Errorf("its details say %q", got)
	}
	for _, s := range m.sections() {
		if len(strings.Fields(s.name)) > 1 {
			t.Errorf("%q is long for a section", s.name)
		}
	}
}

// Things about the same subject are on the same page: what's open with the
// rules that decide it, and what Docker takes with the rest of the disk.
func TestWhereThingsAre(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	titles := func(tab tabID) string {
		var out []string
		for _, t := range m.tables(tab) {
			out = append(out, t.Title)
		}
		return strings.Join(out, "\n")
	}
	if got := titles(tabSecurity); !strings.Contains(got, "Open ports") {
		t.Errorf("Security has\n%s", got)
	}
	if got := titles(tabNetwork); strings.Contains(got, "ports") {
		t.Errorf("Network has\n%s", got)
	}
	if !slices.Contains(m.items(tabStorage), "prune:images") {
		t.Errorf("Storage lacks Docker's images: %v", m.items(tabStorage))
	}
	for _, tb := range tabs {
		seen := map[string]bool{}
		for _, id := range m.items(tb.id) {
			if seen[id] {
				t.Errorf("%s has %s twice", tb.name, id)
			}
			seen[id] = true
		}
	}
}

// [ and ] go from one item's details straight to the next one's, in the
// list they were opened from, and stop at its ends; so do the arrows in
// their head. Closing lands on the one that was shown last.
func TestJumpingBetweenDetails(t *testing.T) {
	for _, size := range [][2]int{{45, 40}, {100, 30}, {140, 45}} {
		m := testModel(t)
		newTabs(m)
		m.width, m.height = size[0], size[1]
		m.switchTab(tabStorage)
		ids := m.items(tabStorage)
		m.lists[tabStorage].pick(ids[0], ids)
		m.openSelected()
		press(m, "[")
		if m.modal.key != itemKey(ids[0]) {
			t.Fatalf("%v: [ on the first went to %s", size, m.modal.key)
		}
		seen := 1
		for range 100 {
			was := m.modal.key
			press(m, "]")
			if m.modal == nil || m.modal.stage != stageView {
				t.Fatalf("%v: ] after %s opened %+v", size, was, m.modal)
			}
			if m.modal.key == was {
				break
			}
			seen++
		}
		if want := len(m.around(m.modal)); seen != want || m.place(m.modal) != fmt.Sprintf("%d of %d", want, want) {
			t.Errorf("%v: went through %d of %d, at %q", size, seen, want, m.place(m.modal))
		}
		m.render()
		last := m.modal.key
		for _, g := range m.targets {
			if g.Do == design.Jump && g.ID == "back" {
				m.tapped(g)
				break
			}
		}
		if m.modal.key == last {
			t.Errorf("%v: the arrow in the head went nowhere", size)
		}
		last = m.modal.key
		press(m, "q")
		if m.modal != nil || itemKey(m.selectedID()) != last {
			t.Errorf("%v: closing %s landed on %s", size, last, m.selectedID())
		}

		// On Settings it's the next setting.
		m.switchTab(tabSettings)
		m.openItem(tabSettings, "set:check_seconds")
		press(m, "]")
		if m.modal == nil || m.modal.key != "set:sites.check" || m.selectedID() != "sec:monitoring" {
			t.Errorf("%v: on Settings, ] landed on %+v", size, m.modal)
		}
	}
}

// What Overview says is under its charts: nothing is over them.
func TestChartsAreAtTheTop(t *testing.T) {
	for i := range len(sizes) * len(graphRanges) {
		size := sizes[i/len(graphRanges)]
		m := testModel(t)
		m.env.Config.Graphs = graphRanges[i%len(graphRanges)]
		m.width, m.height = size[0], size[1]
		m.lists[tabNow].follow = false
		x, y := -1, 0
		m.render()
		for _, g := range m.targets {
			// A live chart has no times to tap, but leads to its page, as a
			// name in the row of pages does, which is one row high.
			if g.Do == design.Travel || g.Do == design.Open || g.Do == design.Go && g.H > 1 && g.Y < m.height-3 {
				x, y = g.X, g.Y
				if g.Do == design.Open {
					t.Errorf("%v: %s is over the charts", size, g.ID)
				}
				break
			}
		}
		if x >= 0 && y > 2 {
			t.Errorf("%v: the charts start at row %d", size, y)
		}
	}
}

// Nothing in a phone's bar moves or grows, whatever is open or lit.
func TestPhoneBarStaysPut(t *testing.T) {
	for _, w := range []int{30, 46, 70} {
		m := testModel(t)
		m.width, m.height = w, 40
		bar := func() string {
			frame := strings.Split(shown(m), "\n")
			out := frame[len(frame)-2]
			for _, t := range m.targets {
				if t.Y >= m.height-3 && (t.Do == design.Go || t.Do == design.OpenMenu) {
					out += fmt.Sprintf(" %d+%d", t.X, t.W)
				}
			}
			return out
		}
		want := bar()
		if w >= 46 && !strings.Contains(want, "Other") {
			t.Errorf("no menu in %q", want)
		}
		for _, tb := range tabs {
			m.switchTab(tb.id)
			if got := bar(); got != want {
				t.Errorf("%d wide, on %s:\n%q, not\n%q", w, tb.name, got, want)
			}
		}
		m.toggleMenu()
		if got := bar(); got != want {
			t.Errorf("%d wide, with the menu open:\n%q, not\n%q", w, got, want)
		}
	}
}

// Services has a tile for each app, with what it uses now, and no list of
// them; only a server without apps has a chart there.
func TestServicesTiles(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		newTabs(m)
		m.switchTab(tabServices)
		tiles := m.tiles(tabServices)
		if len(tiles) < 2 || m.items(tabServices)[0] != tiles[0].ID || tiles[0].Level == design.Calm {
			t.Fatalf("tiles are %+v", tiles)
		}
		for _, tb := range m.tables(tabServices) {
			if tb.Title == "Apps" {
				t.Error("the apps are in a list too")
			}
		}
		// They're live: the next reading is on them.
		m.dock.stats = map[string]priv.Stats{"web": {Name: "web", CPU: 12.4, MemUsed: 96 << 20}}
		m.dock.net = map[string]netRate{"web": {rxRate: 2048, txRate: 1024, ready: true}}
		hasAll(t, shown(m), "site", "worker", "not running", "96M", "↓ 2.0K/s", "↑ 1.0K/s")
		i := slices.IndexFunc(m.tiles(tabServices), func(t design.Tile) bool { return t.Name == "site" })
		if got := m.tiles(tabServices)[i]; got.Figure != "12" || got.Unit != "%" {
			t.Errorf("12.4%% is shown as %s%s", got.Figure, got.Unit)
		}
		// A tap opens it.
		for _, g := range m.targets {
			if g.Do == design.Open && g.ID == "proj:site" {
				m.tapped(g)
				break
			}
		}
		if m.modal == nil || m.modal.key != "proj:site" {
			t.Errorf("a tap opened %+v", m.modal)
		}
		m.closeModal()

		m.facts.Containers = nil
		m.svc.units = []systemd.Unit{{Name: "ssh.service", Active: "active", Sub: "running", HaveMemory: true, Memory: 5 << 20}}
		if c := m.servicesCharts(); len(c) != 1 || c[0].Parts[0].Name != "ssh" {
			t.Errorf("without apps it's %+v", c)
		}
	})
}

// Among tiles the arrows go the way they point: every tile is in reach, they
// stop at the edges, and ↓ goes on to the lists.
func TestTilesAreAGrid(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.facts.Containers = nil
	for i := range 10 {
		m.facts.Containers = append(m.facts.Containers, priv.Container{Name: fmt.Sprintf("app-%d", i), State: "running"})
	}
	// Four fit, but ten don't make rows of four: with both sums they do.
	m.width, m.height = 120, 40
	m.switchTab(tabServices)
	tiles := m.tiles(tabServices)
	if rows := design.TileRows(m.design(), m.width, tiles); len(rows) != 3 || len(rows[0]) != 4 || tiles[10].ID != allApps || tiles[11].ID != restOfThem {
		t.Fatalf("the tiles are %+v", tiles)
	}
	at := func() int { return slices.Index(m.items(tabServices), m.selectedID()) }
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyHome}) // it starts on the list under them
	const left, right, up, down = tea.KeyLeft, tea.KeyRight, tea.KeyUp, tea.KeyDown
	for i, step := range []struct {
		key  rune
		want int
	}{
		{left, 0}, {up, 0}, {right, 1}, {down, 5}, {right, 6}, {down, 10}, {right, 11}, {right, 11}, {up, 7}, {up, 3}, {up, 3},
		{down, 7}, {down, 11}, {down, 12}, {right, 12}, {down, 13}, {up, 12}, {up, 8}, {up, 4}, {up, 0},
	} {
		if m.handleKey(tea.KeyPressMsg{Code: step.key}); at() != step.want {
			t.Fatalf("step %d, %v, went to %d, not %d", i, tea.KeyPressMsg{Code: step.key}, at(), step.want)
		}
	}
	for i := range 11 {
		if m.handleKey(tea.KeyPressMsg{Code: right}); at() != i+1 {
			t.Fatalf("→ went to %d, not %d", at(), i+1)
		}
	}
	// The sums open too, to what they're of.
	m.openItem(tabServices, allApps)
	hasAll(t, shown(m), "All apps", "10 apps", "app-3")
	m.closeModal()
	m.openItem(tabServices, restOfThem)
	hasAll(t, shown(m), "System services")
}

// Claude Code, Codex and Antigravity have a chart each, always in that
// order. OpenRouter has one only where one of them is missing.
func TestAgentsCharts(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	services(m)
	names := func() (out []string) {
		for _, c := range m.agentsCharts() {
			out = append(out, c.Name)
		}
		return out
	}
	if got := names(); !slices.Equal(got, []string{"Claude Code", "Codex", "Antigravity"}) {
		t.Errorf("charts are %q", got)
	}
	m.agents.list = slices.DeleteFunc(slices.Clone(m.agents.list), func(a agents.Agent) bool { return a.ID == "codex" })
	if got := names(); !slices.Equal(got, []string{"Claude Code", "Antigravity", "OpenRouter"}) {
		t.Errorf("without Codex they're %q", got)
	}
	if c := m.agentsCharts()[2]; c.Figure != "$14.40" || len(c.Parts) != 3 {
		t.Errorf("OpenRouter's is %+v", c)
	}
}

// Every agent, and every service paid by use, is in its own company's
// color, in the charts and in the tables.
func TestAgentsAreToldApart(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.switchTab(tabAgents)
	seen := map[design.Kind]string{}
	for _, id := range []string{"claude", "codex", "antigravity", "openrouter"} {
		k := agentKind(id)
		if k == design.Tokens || seen[k] != "" {
			t.Errorf("%s looks like %q", id, seen[k])
		}
		seen[k] = id
	}
	for _, tb := range m.agentsTables() {
		for _, r := range tb.Rows {
			_, id, _ := strings.Cut(r.ID, ":")
			id, _, _ = strings.Cut(id, ":")
			if r.Main != nil && r.Main.Kind != agentKind(id) {
				t.Errorf("%s is of kind %d", r.ID, r.Main.Kind)
			}
		}
	}
}

// everything is the key of every detail view the pages lead to.
func everything(t *testing.T) []string {
	keys := []string{logsList, "keys", "clean", "prune", "restart", "shutdown", allApps, restOfThem}
	m := testModel(t)
	newTabs(m)
	for _, tb := range tabs {
		for _, id := range m.items(tb.id) {
			if key := itemKey(id); !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	return keys
}

// first is what's lit when something opens: the first choice of a card, or
// the first row that opens in a list or in what's opened whole.
func first(m *Model, key string) (link string, focus int) {
	s := m.opened(&modal{key: key})
	if opens := s.opens(); !s.brief && len(opens) > 0 {
		return opens[0], 0
	}
	return "", max(slices.IndexFunc(s.fixes, func(f health.Fix) bool { return f.Current }), 0)
}

// Whatever opens, the first thing in it is lit, and in sight. Enter on it
// starts nothing that changes the server: that asks first, with Cancel lit.
func TestFirstIsLit(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, key := range everything(t) {
			m := testModel(t)
			newTabs(m)
			m.width, m.height = size[0], size[1]
			m.modal = &modal{key: key}
			m.render()
			at := fmt.Sprintf("%s at %v", key, size)
			want, focus := first(m, key)
			if m.modal.link != want || m.modal.focus != focus {
				t.Errorf("%s: %q and choice %d are lit, not %q and %d", at, m.modal.link, m.modal.focus, want, focus)
				continue
			}
			lit := want
			if want == "" {
				lit = litButton(m).key
			}
			if !slices.ContainsFunc(m.targets, func(g design.Target) bool {
				return g.ID == lit && (g.Do == design.FollowLink || g.Do == design.PressButton)
			}) {
				t.Errorf("%s: %q is lit, but out of sight", at, lit)
			}
			m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
			// A speed test changes nothing.
			if len(m.jobs) > 0 && m.jobs[0].fix.Special != speedFix.Special {
				t.Errorf("%s: enter ran something", at)
			}
			if m.modal != nil && m.modal.stage == stageConfirm && m.modal.pick != 0 {
				t.Errorf("%s: the question doesn't start on Cancel", at)
			}
		}
	}

	// What comes in while nothing was pressed yet is lit as well.
	d := &modal{}
	links := detail{links: []link{{key: "one"}, {key: "two"}}}
	if d.arrive(opened{detail: links, btns: []button{{key: design.CloseKey}}}, false); d.link != "one" {
		t.Errorf("%q is lit", d.link)
	}
	if d.arrive(opened{detail: links, brief: true, btns: []button{{key: "a"}, {key: design.CloseKey}}}, false); d.focus != 0 || d.link != "" {
		t.Errorf("choice %d, %q", d.focus, d.link)
	}
}

// On a phone nothing is lit until you choose it: not on a page, in details,
// in a question, in the menu or in Find. enter does nothing then, and the
// first key that moves lights the first.
func TestNothingIsLitOnAPhone(t *testing.T) {
	phone := func() *Model {
		m := testModel(t)
		newTabs(m)
		services(m)
		m.width, m.height = 46, 40
		return m
	}
	press := func(m *Model, code rune) {
		m.handleKey(tea.KeyPressMsg{Code: code})
		m.render()
	}
	for _, tb := range tabs {
		if tb.id == tabLogs {
			continue // follows the newest with none lit, at every size
		}
		m := phone()
		m.switchTab(tb.id)
		m.Update(clockMsg(m.now)) // nor when something comes in
		m.render()
		if id := m.selectedID(); id != "" || m.screen().Selected != "" {
			t.Errorf("%s: %q is lit", tb.name, id)
		}
		if press(m, tea.KeyEnter); m.modal != nil {
			t.Errorf("%s: enter opened %s", tb.name, m.modal.key)
		}
		if press(m, tea.KeyDown); m.selectedID() != m.items(tb.id)[0] {
			t.Errorf("%s: ↓ lit %q, not the first", tb.name, m.selectedID())
		}
	}

	asked := 0
	for _, key := range everything(t) {
		m := phone()
		m.modal = &modal{key: key}
		m.render()
		if d := m.drawnDetail(m.modal); d.Lit != "" || d.Picked >= 0 {
			t.Errorf("%s: %q and button %d are lit", key, d.Lit, d.Picked)
		}
		press(m, tea.KeyEnter)
		if m.modal == nil || m.modal.key != key || m.modal.stage != stageView || len(m.jobs) > 0 {
			t.Errorf("%s: enter did something", key)
			continue
		}
		want, focus := first(m, key)
		if press(m, tea.KeyDown); m.modal.link != want || m.modal.focus != focus {
			t.Errorf("%s: ↓ lit %q and choice %d, not the first", key, m.modal.link, m.modal.focus)
		}
		for _, f := range m.detailFor(key).fixes {
			m := phone()
			m.modal = &modal{key: key}
			m.chooseFix(f)
			if m.modal == nil || m.modal.stage != stageConfirm {
				continue
			}
			asked++
			m.render()
			if got := m.act().Picked; got >= 0 {
				t.Errorf("%s, %s: choice %d is lit", key, f.Label, got)
			}
			if press(m, tea.KeyEnter); len(m.jobs) > 0 || m.modal.stage != stageConfirm {
				t.Errorf("%s, %s: enter answered", key, f.Label)
			}
			if press(m, tea.KeyRight); m.modal.pick != 0 {
				t.Errorf("%s, %s: → lit choice %d, not Cancel", key, f.Label, m.modal.pick)
			}
		}
	}
	if asked == 0 {
		t.Error("no question was asked")
	}

	// A row that was opened is lit when you come back: you chose it. What's
	// beside it is still in reach.
	m := phone()
	for _, key := range everything(t) {
		opens := m.opened(&modal{key: key}).opens()
		if len(opens) == 0 {
			continue
		}
		for _, code := range []rune{tea.KeyUp, tea.KeyDown, tea.KeyTab} {
			m.modal = &modal{key: key, focus: -1, link: opens[len(opens)-1], arrived: true}
			m.render()
			press(m, code)
		}
	}

	m = phone()
	m.toggleMenu()
	if m.menuPage != "" {
		t.Errorf("the menu opened on %s", m.menuPage)
	}
	if press(m, tea.KeyEnter); !m.menu {
		t.Error("enter left the menu")
	}
	if press(m, tea.KeyDown); m.menuPage != m.menuPages()[0] {
		t.Errorf("↓ in the menu lit %q", m.menuPage)
	}

	m = phone()
	m.openFind()
	if got := m.findPage().Selected; got != "-1" {
		t.Errorf("result %s is lit", got)
	}
	if press(m, tea.KeyEnter); m.find == nil {
		t.Error("enter opened something nobody asked for")
	}
	if press(m, tea.KeyDown); m.find.sel != 0 {
		t.Errorf("↓ in Find lit %d", m.find.sel)
	}
	// What's typed ends with enter, as in any field.
	m.openFind()
	for _, r := range "storage" {
		m.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if m.find.sel != -1 {
		t.Errorf("typing lit %d", m.find.sel)
	}
	if press(m, tea.KeyEnter); m.find != nil {
		t.Error("enter after typing didn't go to the first")
	}
}

// A button is a verb, or a few words: the details it's in say of what. Its
// question, Find and the jobs say it in full.
func TestButtonsAreShort(t *testing.T) {
	for _, key := range everything(t) {
		m := testModel(t)
		newTabs(m)
		m.width, m.height = 120, 40
		for _, f := range m.detailFor(key).fixes {
			// What a button is named after can be long: an app, a folder, a
			// backup's time.
			if strings.HasPrefix(f.Special, "explore:") || strings.HasPrefix(f.Special, "backup") || f.Special == "span" {
				continue
			}
			if len(strings.Fields(f.Label)) > 3 || len([]rune(f.Label)) > 20 {
				t.Errorf("%s: %q is long for a button", key, f.Label)
			}
			if asked := askFirst(f, m.detailFor(key).title); asked.Confirm != "" && len(strings.Fields(asked.Confirm)) < 2 {
				t.Errorf("%s: %q asks only %q", key, f.Label, asked.Confirm)
			}
		}
	}
	m := testModel(t)
	for _, f := range m.known() {
		if f.group == findDo && len(strings.Fields(f.name)) < 2 {
			t.Errorf("Find has %q, of what?", f.name)
		}
	}
}

// What can be done is always in the same order: by what it's for, and there
// from harmless to what can't be undone. What's called for is marked where it
// is. Neither is written down for any of them, nor is the color.
func TestChoicesAreWhereTheyAlwaysAre(t *testing.T) {
	toned := map[design.Tone]bool{}
	for _, key := range everything(t) {
		m := testModel(t)
		newTabs(m)
		m.width, m.height = 120, 40
		fixes := m.detailFor(key).fixes
		btns := m.buttonsOf(m.detailFor(key))
		wanted := 0
		for i, f := range fixes {
			e, known := health.EffectOf(f)
			if !known {
				t.Errorf("%s: what does %q do? Add it to all, in health/effect.go", key, f.Label)
			}
			toned[btns[i].tone] = true
			if i > 0 {
				was, _ := health.EffectOf(fixes[i-1])
				from, to := health.GroupOf(fixes[i-1]), health.GroupOf(f)
				if to < from || to == from && e < was && f.Special != "config:set" && !f.Leaves() && !fixes[i-1].Leaves() {
					t.Errorf("%s: %q comes after %q", key, f.Label, fixes[i-1].Label)
				}
			}
			if f.Wanted {
				if wanted++; btns[i].tone != design.Main || btns[i].tag != "suggested" || e >= health.Ends {
					t.Errorf("%s: %q is called for, with effect %d, tone %d and %q", key, f.Label, e, btns[i].tone, btns[i].tag)
				}
				continue
			}
			if tone := optionTone(f); tone != design.Usual && e < health.Interrupts {
				// An option of a setting has the color of how it would be.
				if btns[i].tone != tone {
					t.Errorf("%s: the option %q has tone %d, not %d", key, f.Label, btns[i].tone, tone)
				}
				continue
			}
			if (e >= health.Ends) != (btns[i].tone == design.Drastic) || (e == health.Interrupts) != (btns[i].tone == design.Careful) {
				t.Errorf("%s: %q has effect %d and tone %d", key, f.Label, e, btns[i].tone)
			}
		}
		if wanted > 1 {
			t.Errorf("%s: %d are called for", key, wanted)
		}
	}
	for _, tone := range []design.Tone{design.Usual, design.Main, design.Careful, design.Drastic} {
		if !toned[tone] {
			t.Errorf("nothing has tone %d", tone)
		}
	}

	// The question has the color of what it would do, called for or not.
	m := testModel(t)
	m.width, m.height = 120, 40
	for op, want := range map[string]design.Tone{"docker.start": design.Usual, "docker.restart": design.Careful, "docker.remove": design.Drastic} {
		m.modal = &modal{key: "ctr:worker", stage: stageConfirm, fix: health.Fix{Label: "Go", Op: op, Danger: true, Wanted: true, Args: map[string]string{"container": "worker"}}}
		if got := m.act().Choices[1].Tone; got != want {
			t.Errorf("%s asks in tone %d, not %d", op, got, want)
		}
	}
}

// Letting agents change the server is never done in passing: not with an
// arrow, and in the details only after a question that says what it means.
// Taking it back is done at once.
func TestLettingAgentsActAsksFirst(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 45
	m.env.Paths.Config = t.TempDir()
	m.switchTab(tabSettings)
	n := 0
	for _, g := range settingGroups {
		for _, s := range g.settings {
			if s.asks == "" {
				if strings.HasPrefix(s.key, "mcp.allow") {
					t.Errorf("%s doesn't ask", s.key)
				}
				continue
			}
			n++
			value := func() string { return formatValue(m.env.Config.Values()[s.key]) }
			choose := func(option string) {
				t.Helper()
				for _, f := range m.detailFor("set:" + s.key).fixes {
					if f.Label == option {
						m.chooseFix(f)
						return
					}
				}
				t.Fatalf("%s has no %q", s.key, option)
			}
			m.turn("set:"+s.key, 1)
			m.turn("set:"+s.key, -1)
			if value() != "off" {
				t.Fatalf("an arrow turns %s on", s.key)
			}
			m.modal = &modal{key: "set:" + s.key}
			choose("on")
			if value() != "off" || m.modal == nil || m.modal.stage != stageConfirm {
				t.Fatalf("%s is turned on without a question", s.key)
			}
			text := strings.Join(strings.Fields(ansi.Strip(strings.Join(m.confirmText(m.modal.fix, ""), " "))), " ")
			if !strings.Contains(text, "without asking you first") || !strings.Contains(ansi.Strip(m.render()), "Turn on") {
				t.Errorf("the question doesn't say what it means: %s", text)
			}
			arrow(m, "enter") // Cancel is lit
			if value() != "off" {
				t.Fatalf("%s is on after Cancel", s.key)
			}
			m.modal = &modal{key: "set:" + s.key}
			choose("on")
			arrow(m, "right")
			arrow(m, "enter")
			if value() != "on" {
				t.Fatalf("%s isn't on after saying yes", s.key)
			}
			m.modal = &modal{key: "set:" + s.key}
			choose("off")
			if value() != "off" {
				t.Errorf("turning %s off asks, too", s.key)
			}
			m.modal = nil
		}
	}
	if n != 2 {
		t.Errorf("%d settings ask", n)
	}
}
