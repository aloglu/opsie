package tui

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

func press(m *Model, keys string) {
	for _, r := range keys {
		m.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// A warning can be put off for a day. A problem can't, and a warning that
// turns into one is back right away.
func TestTomorrowIsForWarningsOnly(t *testing.T) {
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
	// Tomorrow is offered in the details of what needs you.
	var on string
	offered := func() bool {
		for _, f := range m.detailFor("result:"+on, 40).fixes {
			if f.Label == "Tomorrow" {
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
	_, before := m.issues()
	on = warn
	if !offered() {
		t.Fatal("a warning can't be put off")
	}
	m.openItem(tabNow, warn)
	m.render()
	press(m, "z")
	if _, after := m.issues(); has(warn) || after != before-1 {
		t.Fatalf("%s is still there, %d warnings of %d", warn, after, before)
	}

	// It's still on the page, further down, where it can be brought back.
	if !strings.Contains(" "+strings.Join(m.items(tabNow), " ")+" ", " "+warn+" ") {
		t.Fatal("it's gone from the page altogether")
	}
	back := false
	for _, f := range m.detailFor("result:"+warn, 40).fixes {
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

// A letter pressed on the page never changes the server by itself: it
// asks, with Cancel chosen, and a letter can't answer.
func TestLettersOnThePageAskFirst(t *testing.T) {
	for _, width := range []int{45, 90, 140} {
		for _, id := range []string{"proj:site", "ctr:worker", "app:/home/debian/apps/a-sleeping-app-with-a-long-name"} {
			fixes := func(m *Model) []health.Fix { return m.detailFor(id, 40).fixes }
			for i, k := range letters(fixes(testModel(t))) {
				m := testModel(t)
				m.width, m.height = width, 40
				m.switchTab(tabApps)
				m.lists[tabApps].pick(id, m.items(tabApps))
				f := fixes(m)[i]
				if k == "" || (f.Op == "" && !f.Danger) {
					continue
				}
				press(m, k)
				m.render()
				if m.modal == nil {
					continue // a page's letters don't reach into its items
				}
				if m.modal.stage != stageConfirm {
					t.Fatalf("width %d, %s: %q didn't ask", width, id, f.Label)
				}
				if b := m.buttons()[m.modal.focus]; b.label != "Cancel" {
					t.Fatalf("%q starts on %q", f.Label, b.label)
				}
				press(m, k+"y17")
				if m.modal == nil || m.modal.stage != stageConfirm {
					t.Fatalf("%q: a letter answered the question", f.Label)
				}
				m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
				if m.modal != nil {
					t.Fatalf("%q: Cancel should go back to the page", f.Label)
				}
			}
		}
	}
}

// A letter asks first in a detail view too: the same key that asks from
// the page doesn't act at once just because the view is open, on the
// right of a wide screen or anywhere else. A tap or Enter on the button
// is choosing it, and that's enough.
func TestLettersInADetailViewAskFirst(t *testing.T) {
	for _, width := range []int{45, 90, 140} {
		for _, id := range []string{"proj:site", "ctr:worker"} {
			m := testModel(t)
			m.width, m.height = width, 40
			m.switchTab(tabApps)
			m.openItem(tabApps, id)
			m.render()
			asked := 0
			for _, b := range m.buttons() {
				if b.key == "" || b.danger {
					continue
				}
				fresh := testModel(t)
				fresh.width, fresh.height = width, 40
				fresh.switchTab(tabApps)
				fresh.openItem(tabApps, id)
				fresh.render()
				press(fresh, b.key)
				if b.letter == nil {
					if fresh.modal != nil && fresh.modal.stage == stageConfirm {
						t.Errorf("width %d, %s: %q asked, but only looks", width, id, b.label)
					}
					continue
				}
				asked++
				if fresh.modal == nil || fresh.modal.stage != stageConfirm {
					t.Fatalf("width %d, %s: %q went ahead without asking", width, id, b.label)
				}
				if c := fresh.buttons()[fresh.modal.focus]; c.label != "Cancel" {
					t.Fatalf("%q starts on %q", b.label, c.label)
				}
				fresh.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
				if fresh.modal == nil || fresh.modal.stage != stageView {
					t.Fatalf("%q: Cancel should go back to the details", b.label)
				}
			}
			if asked == 0 {
				t.Errorf("width %d, %s: nothing to restart?", width, id)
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
			fixes := m.detailFor(itemKey(tab, id), 40).fixes
			for i, k := range letters(fixes) {
				if k == "" {
					continue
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
	m.switchTab(tabApps)
	m.openItem(tabApps, "proj:site")
	var update health.Fix
	for _, f := range m.detailFor("proj:site", 60).fixes {
		if f.Label == "Update" {
			update = f
		}
	}
	if update.Op != "compose.update" || !update.Danger || update.Args[withBackup] == "" {
		t.Fatalf("update is %+v", update)
	}
	m.chooseFix(update)
	page := ansi.Strip(m.render())
	for _, want := range []string{"What will happen", "Back up", "Download", "Start again", "Check", "Without a backup", "docker compose pull"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q:\n%s", want, page)
		}
	}
	if b := m.buttons()[m.modal.focus]; b.label != "Cancel" {
		t.Errorf("starts on %q", b.label)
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
		if got := notUp(list, "site", up); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if got := notUp(nil, "site", up); got != "web has no container" {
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
	if m.find != nil || m.modal == nil || m.modal.stage != stageConfirm || m.buttons()[m.modal.focus].label != "Cancel" {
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
		if m.modal != nil && len(m.detailFor(m.modal.key, 60).title) == 0 {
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
	for name, want := range map[string]tabID{"overview": tabNow, "docker": tabApps, "services": tabSystem, "processes": tabSystem, "updates": tabSecurity, "Settings": tabSettings, "storage": tabStorage} {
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
	week := func(at func(day float64) float64) string {
		m.hist.samples = nil
		for h := 0; h <= 7*24; h++ {
			m.hist.samples = append(m.hist.samples, history.Sample{At: m.now.Add(time.Duration(h-7*24) * time.Hour), Disks: map[string]float64{"/": at(float64(h) / 24)}})
		}
		return m.diskPace("/", 30<<30, 100<<30)
	}
	if got := week(func(d float64) float64 { return 63 + d }); got != "room for about 30 days at this pace" {
		t.Errorf("steady: %q", got)
	}
	if got := week(func(d float64) float64 { return 70 }); got != "hardly changing" {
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
	if got := m.diskPace("/", 30<<30, 100<<30); got != "" {
		t.Errorf("a day isn't enough: %q", got)
	}
}

// A style that runs over a line's end is there on the next one.
func TestWrapKeepsStyle(t *testing.T) {
	dim, _, _ := strings.Cut(newTheme().dim.Render("x"), "x")
	lines := wrap(newTheme().dim.Render("some words that go over")+" and plain", 12)
	for i, line := range lines[:2] {
		if !strings.HasPrefix(line, dim) || !strings.HasSuffix(line, "\x1b[m") || lipgloss.Width(line) > 12 {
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
	screens["procs-all"] = func(m *Model) { m.switchTab(tabSystem); m.openItem(tabSystem, "procs:all") }
	screens["system-last"] = func(m *Model) { m.switchTab(tabSystem); m.move(1 << 20) }
	screens["update-confirm"] = func(m *Model) {
		m.switchTab(tabApps)
		m.openItem(tabApps, "proj:site")
		for _, f := range m.detailFor("proj:site", 40).fixes {
			if f.Label == "Update" {
				m.chooseFix(f)
			}
		}
	}
	for _, name := range []string{"overview", "docker", "project", "services", "unit", "find-typed", "settings", "update-confirm"} {
		setup := screens[name]
		screens[name+"-dark"] = func(m *Model) { m.th = m.th.over(nil, groundDark); setup(m) }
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

// closeAt is where a frame's ✕ is, or -1.
func closeAt(frame string) (x, y int) {
	for y, line := range strings.Split(ansi.Strip(frame), "\n") {
		if i := strings.Index(line, "✕"); i >= 0 {
			return lipgloss.Width(line[:i]), y
		}
	}
	return -1, -1
}

// Every detail view has a ✕ that closes it, at every size.
func TestDetailViewsCloseWithTheirX(t *testing.T) {
	for _, size := range [][2]int{{45, 40}, {90, 40}, {140, 45}} {
		for _, c := range []struct {
			tab tabID
			id  string
		}{{tabNow, "disk:/"}, {tabSystem, "pid:4242"}, {tabStorage, "vol:/"}} {
			m := testModel(t)
			newTabs(m)
			m.width, m.height = size[0], size[1]
			m.switchTab(c.tab)
			m.openItem(c.tab, c.id)
			x, y := closeAt(m.render())
			if x < 0 {
				t.Fatalf("%v %s: no ✕", size, c.id)
			}
			key := m.modal.key
			m.handleMouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			if m.modal != nil && m.modal.key == key {
				t.Errorf("%v %s: tapping the ✕ at %d,%d didn't close it", size, c.id, x, y)
			}
		}
	}
}

// Details open the same way whatever they're about, whichever page it's
// on: in the page's place, the title on the same row, the ✕ in the same
// cell. Closing them goes back to the item they were opened from.
// Inconsistency is the enemy: see docs/design.md.
func TestDetailsOpenTheSameWayEverywhere(t *testing.T) {
	for _, size := range [][2]int{{45, 34}, {100, 30}, {140, 45}} {
		wantX, wantY, first := -1, -1, ""
		opened := 0
		for tab := tabID(0); tab < tabCount; tab++ {
			m := testModel(t)
			newTabs(m)
			m.width, m.height = size[0], size[1]
			m.switchTab(tab)
			for n, it := range m.items(tab) {
				if n == 8 {
					break
				}
				m.modal = nil
				m.lists[tab].pick(it, m.items(tab))
				m.render()
				if m.openSelected(); m.modal == nil || m.logs != nil {
					m.logs = nil
					continue // not every row opens details: some go straight to a log
				}
				frame := m.render()
				lines := strings.Split(frame, "\n")
				if len(lines) != size[1] {
					t.Fatalf("%v %s: %d lines", size, it, len(lines))
				}
				x, y := closeAt(frame)
				if wantX < 0 {
					wantX, wantY, first = x, y, it
				}
				if x != wantX || y != wantY {
					t.Errorf("%v: %s has its ✕ at %d,%d; %s at %d,%d", size, it, x, y, first, wantX, wantY)
				}
				opened++
				m.modalKey("esc")
				if m.modal != nil || m.lists[tab].id != it {
					t.Errorf("%v %s: closing went to %q", size, it, m.lists[tab].id)
				}
			}
		}
		if opened < 20 {
			t.Fatalf("%v: only %d details opened", size, opened)
		}
	}
}

// What needs you is one item on Now, like any other: a banner that opens
// the list of them, worst first, each opening its own details. Going back
// goes back the way you came.
func TestNowListsWhatNeedsYou(t *testing.T) {
	for _, width := range []int{45, 140} {
		m := testModel(t)
		m.width, m.height = width, 40
		m.switchTab(tabNow)
		alerts := m.alerts()
		if len(alerts) < 2 {
			t.Fatal("the test model should have a few things that need you")
		}
		if ids := m.items(tabNow); ids[0] != "attention" || slices.Contains(ids, alerts[0].ID) {
			t.Fatalf("the page should have one banner for them, got %v", ids)
		}
		// The title counts them; the banner says what they are, not the
		// count again.
		if frame := ansi.Strip(m.render()); strings.Count(frame, attentionWord(len(alerts))) != 1 || !strings.Contains(frame, alerts[0].Title[:min(20, len(alerts[0].Title))]) {
			t.Fatalf("%d: the count should be said once and the banner should name %q:\n%s", width, alerts[0].Title, frame)
		}
		m.openSelected()
		m.render()
		btns := m.buttons()
		if len(btns) != len(alerts) {
			t.Fatalf("the list has %d rows for %d things", len(btns), len(alerts))
		}
		for i, b := range btns {
			if b.label != "result:"+alerts[i].ID {
				t.Errorf("row %d is %s, want %s", i, b.label, alerts[i].ID)
			}
		}
		if alerts[0].Status < alerts[len(alerts)-1].Status {
			t.Error("the worst should come first")
		}
		m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.modal == nil || m.modal.key != "result:"+alerts[0].ID {
			t.Fatalf("⏎ on the first row opened %v", m.modal)
		}
		m.modalKey("esc")
		if m.modal == nil || m.modal.key != "attention" {
			t.Fatal("going back from one should go back to the list")
		}
		m.modalKey("esc")
		if m.modal != nil || m.selectedID() != "attention" {
			t.Fatal("going back from the list should go back to the banner")
		}
		// From anywhere else, like a notification, one opens in the list.
		m.openItem(tabNow, alerts[1].ID)
		if m.modal.key != "result:"+alerts[1].ID || m.modal.prev == nil || m.modal.prev.key != "attention" {
			t.Fatal("one opened from elsewhere should go back to the list")
		}
	}
}

// Each app's day of CPU is charted in its details, once it's recorded.
func TestAppCPUChart(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 45
	m.hist.apps = nil
	for i := 0; i < 24*60; i += 5 {
		m.hist.apps = append(m.hist.apps, history.AppSample{At: m.now.Add(-time.Duration(i) * time.Minute), CPU: map[string]float64{"site": 3 + float64(i%60)/10}})
	}
	body := ansi.Strip(strings.Join(m.detailFor("proj:site", 60).body, "\n"))
	for _, want := range []string{"CPU, 24 hours", "avg", "high 8.5%", "8.5%", "┬", "now"} {
		if !strings.Contains(body, want) {
			t.Errorf("the chart lacks %q:\n%s", want, body)
		}
	}
	if body := ansi.Strip(strings.Join(m.detailFor("ctr:worker", 60).body, "\n")); !strings.Contains(body, "hasn't run in that time") {
		t.Errorf("an app with no minutes:\n%s", body)
	}
	m.hist.apps = nil
	if body := ansi.Strip(strings.Join(m.detailFor("proj:site", 60).body, " ")); !strings.Contains(body, "while the background checks are on") {
		t.Errorf("before anything's recorded:\n%s", body)
	}
}

func TestDayAxis(t *testing.T) {
	to := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	got := dayAxis(to.Add(-8*24*time.Hour), to, 80)
	if len([]rune(got)) != 80 {
		t.Errorf("%d wide", len([]rune(got)))
	}
	if fields := strings.Fields(got); len(fields) < 7 || fields[len(fields)-1] != "Thu" {
		t.Errorf("%q", got)
	}
	// Too narrow for every name, the ones that would touch go.
	if fields := strings.Fields(dayAxis(to.Add(-8*24*time.Hour), to, 30)); len(fields) >= 8 {
		t.Errorf("crowded: %q", fields)
	}
}

// The system disk's bar is its biggest folders, the rest, and what's free,
// as wide as the card, and says which is which without color.
func TestFillBar(t *testing.T) {
	m := testModel(t)
	d := mainDisk(m.snap.Disks)
	m.du = map[string]duEntry{"/": {at: m.now, u: priv.DirUsage{Path: "/", Size: d.Used, Children: []priv.DirSize{
		{Path: "/home", Size: d.Used / 2}, {Path: "/var", Size: d.Used / 4}, {Path: "/usr", Size: d.Used / 20}}}}}
	bar, legend, ok := m.fillBar(d, 60)
	if !ok {
		t.Fatal("no bar")
	}
	if w := lipgloss.Width(bar); w != 60 {
		t.Errorf("the bar is %d wide", w)
	}
	text := ansi.Strip(strings.Join(legend, " "))
	for _, want := range []string{"■ /home", "■ /var", "▒ other", "□ free"} {
		if !strings.Contains(text, want) {
			t.Errorf("the legend lacks %q: %s", want, text)
		}
	}
	if strings.Contains(text, "/usr") {
		t.Error("a folder under a tenth of the disk is part of the rest")
	}
}

// Network draws how a visit gets in, with each step's state.
func TestPathFromTheInternet(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 140, 60
	m.switchTab(tabNetwork)
	page := ansi.Strip(m.render())
	for _, want := range []string{"Path from the internet", "Cloudflare", "fra03", "4 connections · 3 drops in 24h", "Tunnel", "up 6d", "3 public hostnames", "Sites", "Addresses"} {
		if !strings.Contains(page, want) {
			t.Errorf("Network lacks %q:\n%s", want, page)
		}
	}
	m.facts.Tunnels[0].Running = false
	if page := ansi.Strip(m.render()); !strings.Contains(page, "stopped") {
		t.Errorf("a stopped tunnel:\n%s", page)
	}
}

// A page has no buttons of its own: they're only drawn in details, where
// every action lives (docs/design.md).
func TestPagesHaveNoButtons(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "panel.go" || f == "draw.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), ".pill(") {
			t.Errorf("%s draws a button: buttons belong in details (panel.go)", f)
		}
	}
}

// A selected row in a list inside details keeps all of it: nothing at its
// end is pushed off by the band behind it.
func TestSelectedLinkKeepsItsEnd(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabNow)
	m.openItem(tabNow, "attention")
	frame := ansi.Strip(m.render())
	for _, r := range m.alerts() {
		if !strings.Contains(frame, r.Summary) {
			t.Errorf("%q isn't drawn whole", r.Summary)
		}
	}
}

// Nothing in a chart is marked out but what went past its warning: there's
// no column in a color of its own for now.
func TestChartsMarkOnlyTrouble(t *testing.T) {
	th := themeNamed("dusk", groundDark)
	m := testModel(t)
	m.width, m.height = 140, 45
	for _, r := range m.readings() {
		lines, _ := m.dayChart(r, 40, 3)
		if strings.Contains(strings.Join(lines, ""), hexOf(th.accent)) {
			t.Errorf("%s has a column in the accent color", r.name)
		}
	}
}

// What needs you is highlighted in the color of the worst of it, on any
// terminal.
func TestBannerHighlightsInItsColor(t *testing.T) {
	for _, g := range []ground{groundDark, groundLight, groundUnknown} {
		m := testModel(t)
		m.width, m.height = 140, 45
		m.ground = g
		m.applyTheme()
		m.switchTab(tabNow)
		worst := m.th.statusColor(m.alerts()[0].Status)
		on := m.alertsBlock(100, "attention").lines[1]
		off := m.alertsBlock(100, "").lines[1]
		if on == off {
			t.Errorf("%v: the banner looks the same selected", g)
		}
		r, gg, b, _ := worst.RGBA()
		want := fmt.Sprintf("48;2;%d;%d;%d", r>>8, gg>>8, b>>8)
		if !strings.Contains(on, want) {
			t.Errorf("%v: a selected banner should be on its worst's own color, not a shade of it", g)
		}
		// Every piece of text on it reads: the ones that wouldn't have
		// been given a color that does.
		for _, l := range m.alertsBlock(100, "attention").lines[:4] {
			for _, fg := range regexp.MustCompile(`38;2;(\d+);(\d+);(\d+)`).FindAllStringSubmatch(l, -1) {
				var c [3]uint8
				for i := range c {
					fmt.Sscan(fg[i+1], &c[i])
				}
				if k := contrast(color.RGBA{c[0], c[1], c[2], 255}, worst); k < minContrast {
					t.Errorf("%v: text %v on the banner has contrast %.1f", g, fg[0], k)
				}
			}
		}
		if a := m.th.tint; a != nil {
			r, gg, b, _ := a.RGBA()
			if strings.Contains(on, fmt.Sprintf("48;2;%d;%d;%d", r>>8, gg>>8, b>>8)) {
				t.Errorf("%v: a selected banner shouldn't be on the accent's band", g)
			}
		}
	}
}

func hexOf(c colorT) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("38;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

// The line at the bottom shows every key that does something where you
// are; when they don't fit, the ones that are the same everywhere give way
// first, and ? help, which lists them all, stays.
func TestHintsShowTheKeysThatWork(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabSettings)
	m.render()
	if foot := ansi.Strip(m.footer(m.contentW())); !strings.Contains(foot, "←→ section") {
		t.Errorf("Settings a group at a time should say ←→ moves between them: %q", foot)
	}
	m.width = 112
	m.render()
	foot := ansi.Strip(m.footer(m.contentW()))
	if !strings.Contains(foot, "←→ section") || !strings.Contains(foot, "? keys") {
		t.Errorf("short of room, the page's keys and help stay: %q", foot)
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
		t.Error("Find should have the Alerts section under Settings")
	}
}

// A phone has no menu across the top: the pages, Settings and Find are
// along the bottom, as they're in the rail. Help and Quit are in Settings,
// the same at every size.
func TestPhoneHasNoMenu(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 50, 30
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	for _, word := range []string{"Find", "Check", "Quit", "Help"} {
		if strings.Contains(lines[0]+lines[1], word) {
			t.Errorf("the top of a phone has %s: %q / %q", word, lines[0], lines[1])
		}
	}
	bar := lines[len(lines)-2]
	if !strings.Contains(bar, "Settings") || !strings.HasSuffix(strings.TrimSpace(bar), "Find") {
		t.Errorf("the bottom of a phone should end with Settings and Find: %q", bar)
	}
	findX := strings.Index(bar, "Find")
	m.handleMouse(tea.MouseClickMsg{X: findX + 1, Y: len(lines) - 2, Button: tea.MouseLeft})
	if m.find == nil {
		t.Error("tapping Find should open it")
	}
	var ids []string
	for _, s := range m.settingsSections(60) {
		for _, e := range s.entries {
			ids = append(ids, e.id)
		}
	}
	for _, want := range []string{"set:keys", "set:quit"} {
		if !slices.Contains(ids, want) {
			t.Errorf("Settings should have %s", want)
		}
	}
}

// Customize is how opsie looks, and nothing else; there's no second list
// of the settings you changed.
func TestCustomizeIsTheLook(t *testing.T) {
	m := testModel(t)
	for _, s := range m.settingsSections(60) {
		if s.title == "Yours" || s.title == "Look" || s.title == "Charts" {
			t.Errorf("there's no %s section now", s.title)
		}
		if s.title != "Customize" {
			continue
		}
		var keys []string
		for _, e := range s.entries {
			keys = append(keys, e.id)
		}
		want := []string{"set:design", "set:theme", "set:background", "set:charts.style", "set:charts.cpu", "set:charts.memory", "set:charts.network", "set:charts.disk", "set:charts.levels"}
		if !slices.Equal(keys, want) {
			t.Errorf("Customize: %v", keys)
		}
		return
	}
	t.Error("there should be a Customize section")
}

// Every page starts at its top when you come to it, whatever was
// selected on it before.
func TestPagesStartAtTheTop(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabSystem)
	m.render()
	ids := m.items(tabSystem)
	if len(ids) < 3 {
		t.Fatalf("System has %d items", len(ids))
	}
	m.lists[tabSystem].pick(ids[2], ids)
	m.switchTab(tabStorage)
	m.switchTab(tabSystem)
	if got := m.selectedID(); got != ids[0] {
		t.Errorf("back on System, %q is selected, want the top, %q", got, ids[0])
	}
}

// Find has the pages under a heading of their own, and a section of the
// settings goes to that section, at its top, with nothing opened.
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
	if m.modal != nil {
		t.Errorf("going to a section shouldn't open a setting, opened %q", m.modal.key)
	}
	if m.tab != tabSettings || m.selectedID() != "set:agents.claude_limits" {
		t.Errorf("should be at the top of Agents in Settings, at %v %q", m.tab, m.selectedID())
	}
}

// The page you're on has a block behind its name along the bottom of a
// phone, as in the rail.
func TestPhoneBarMarksThePage(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 50, 30
	m.ground = groundDark
	m.applyTheme()
	m.switchTab(tabApps)
	r, g, b, _ := m.th.tint.RGBA()
	band := fmt.Sprintf("48;2;%d;%d;%d", r>>8, g>>8, b>>8)
	lines := strings.Split(m.render(), "\n")
	bar := lines[len(lines)-2]
	at := strings.Index(bar, band)
	if at < 0 || !strings.HasPrefix(strings.TrimSpace(ansi.Strip(bar[at-2:])), "Apps") {
		t.Errorf("Apps should have the block behind it: %q", bar)
	}
}

// Changed from default lists every setting that isn't its default, which is also in
// its own section.
func TestChangedListsWhatYouChanged(t *testing.T) {
	m := testModel(t)
	path := m.env.Paths.ConfigFile()
	if err := config.Set(path, "charts.style", "line"); err != nil {
		t.Fatal(err)
	}
	var changed []string
	for _, s := range m.settingsSections(60) {
		if s.title == "Changed from default" {
			for _, e := range s.entries {
				changed = append(changed, e.id)
			}
		}
	}
	if !slices.Equal(changed, []string{"my:charts.style"}) {
		t.Errorf("Changed: %v", changed)
	}
	if d := m.detailFor("my:charts.style", 60); d.title != "Chart style" {
		t.Errorf("a changed setting opens as itself: %q", d.title)
	}
}

// On a wide screen, where Settings is a section at a time, ↑ ↓ stay in the
// section and stop at its ends; ← → go to the next. On a phone, where the
// sections are one list, ↓ runs on into the next one.
func TestSettingsSectionsHaveEnds(t *testing.T) {
	press := func(m *Model, keys ...string) {
		for _, k := range keys {
			m.render()
			code := map[string]rune{"up": tea.KeyUp, "down": tea.KeyDown, "G": 'G', "g": 'g'}[k]
			m.handleKey(tea.KeyPressMsg{Code: code, Text: map[string]string{"G": "G", "g": "g"}[k]})
		}
	}
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabSettings)
	first := m.groupIDs()
	press(m, "G")
	last := m.selectedID()
	if last != first[len(first)-1] {
		t.Fatalf("G should be the section's last, got %q", last)
	}
	press(m, "down", "down")
	if got := m.selectedID(); got != last {
		t.Errorf("↓ at the end of a section should stay, went to %q", got)
	}
	press(m, "g", "up")
	if got := m.selectedID(); got != first[0] {
		t.Errorf("↑ at the top of a section should stay, went to %q", got)
	}
	m.render()
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyRight})
	if slices.Contains(first, m.selectedID()) {
		t.Error("→ should go to the next section")
	}

	p := testModel(t)
	p.width, p.height = 50, 30
	p.switchTab(tabSettings)
	secs := p.settingsSections(60)
	ids := p.items(tabSettings)
	end := secs[0].entries[len(secs[0].entries)-1].id
	p.lists[tabSettings].pick(end, ids)
	press(p, "down")
	if got := p.selectedID(); got != secs[1].entries[0].id {
		t.Errorf("on a phone ↓ at a section's end should run on into the next, got %q", got)
	}
}

// ? opens the keys as details, like anything else, over what's open, and
// going back goes back there.
func TestKeysAreDetails(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 40
	m.switchTab(tabSystem)
	m.handleKey(tea.KeyPressMsg{Code: '?', Text: "?"})
	if m.modal == nil || m.modal.key != "set:keys" {
		t.Fatalf("? should open the keys, got %v", m.modal)
	}
	frame := ansi.Strip(m.render())
	if !strings.Contains(frame, "Keys") || !strings.Contains(frame, "✕") || !strings.Contains(frame, "Everywhere") {
		t.Errorf("the keys should look like details:\n%s", frame)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.modal != nil || m.tab != tabSystem {
		t.Error("esc should go back to the page")
	}
	m.openItem(tabSystem, m.items(tabSystem)[0])
	opened := m.modal.key
	m.openKeys()
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.modal == nil || m.modal.key != opened {
		t.Errorf("back from the keys should be back to %q", opened)
	}
}

// Descriptions are short, and only in a setting's details: they say in a
// sentence or two what its name and value don't. The list has the names
// and values alone.
func TestDescriptionsAreShort(t *testing.T) {
	for _, g := range settingGroups {
		for _, s := range g.settings {
			if n := len([]rune(s.help)); n > 160 {
				t.Errorf("%s: %d characters of description", s.key, n)
			}
		}
	}
	m := testModel(t)
	m.width, m.height = 140, 60
	m.switchTab(tabSettings)
	for _, sec := range m.settingsSections(100) {
		for _, e := range sec.entries {
			if len(e.lines) > 1 && !strings.Contains(ansi.Strip(strings.Join(e.lines, "")), "/") {
				t.Errorf("%s: more than its name and value in the list: %q", e.id, e.lines)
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
			if tb.id == tabSettings && width >= wideFrom {
				continue // a section at a time: TestSettingsSectionsHaveEnds
			}
			m := testModel(t)
			newTabs(m)
			m.width, m.height = width, 40
			m.switchTab(tb.id)
			m.render()
			total := len(m.spots)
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

// The block behind the page you're on keeps its shape at every phone
// size: a cell either side of the name and, when there's room, half a row
// above and below over the same cells. Where the names have no space
// between them, it's the name alone.
func TestPhoneBlockIsEven(t *testing.T) {
	for _, h := range []int{18, 30} {
		for w := 36; w < mediumFrom; w++ {
			for _, tab := range []tabID{tabNow, tabSystem, tabAgents, tabSettings} {
				m := testModel(t)
				m.width, m.height = w, h
				m.ground = groundDark
				m.applyTheme()
				m.switchTab(tab)
				m.flash = flash{}
				r, g, b, _ := m.th.tint.RGBA()
				band := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r>>8, g>>8, b>>8)
				bar := m.phoneBar(w)
				names := bar[len(bar)-1]
				if h >= tallFrom {
					names = bar[1]
				}
				from, to := tinted(names, band)
				plain := []rune(ansi.Strip(names))
				if from < 0 {
					t.Fatalf("%dx%d %v: no block: %q", w, h, tab, names)
				}
				inside := string(plain[from:to])
				spaced := strings.HasPrefix(inside, " ") && strings.HasSuffix(inside, " ") && !strings.Contains(strings.TrimSpace(inside), " ")
				bare := !strings.Contains(inside, " ")
				if !spaced && !bare {
					t.Errorf("%dx%d %v: the block isn't even: %q", w, h, tab, inside)
				}
				if h < tallFrom {
					continue
				}
				for i, edge := range map[int]string{0: "▄", 2: "▀"} {
					row := []rune(ansi.Strip(bar[i]))
					first, last := -1, -1
					for x, c := range row {
						if string(c) == edge {
							if first < 0 {
								first = x
							}
							last = x + 1
						}
					}
					if first != from || last != to {
						t.Errorf("%dx%d %v: the %s row covers %d-%d, the name's row %d-%d", w, h, tab, edge, first, last, from, to)
					}
				}
			}
		}
	}
}

// tinted is the cells of a line drawn on a background.
func tinted(line, band string) (from, to int) {
	from, to = -1, -1
	col, on := 0, false
	for len(line) > 0 {
		if strings.HasPrefix(line, "\x1b[") {
			end := strings.IndexAny(line[2:], "mABCDHJK") + 3
			seq := line[:end]
			switch {
			case seq == band:
				on = true
			case seq == "\x1b[m" || seq == "\x1b[0m" || seq == "\x1b[49m":
				on = false
			}
			line = line[end:]
			continue
		}
		_, size := utf8.DecodeRuneInString(line)
		if on {
			if from < 0 {
				from = col
			}
			to = col + 1
		}
		col++
		line = line[size:]
	}
	return from, to
}

// Every row that opens something ends in a ›, on every page and at every
// size: a page row, a card that opens as a whole, a reading on Now.
func TestEveryRowThatOpensEndsInAMark(t *testing.T) {
	m := testModel(t)
	checked := 0
	for _, size := range [][2]int{{50, 60}, {90, 60}, {130, 60}} {
		m.width, m.height = size[0], size[1]
		for tab := range tabs {
			m.switchTab(tabID(tab))
			lines := strings.Split(ansi.Strip(m.render()), "\n")
			for _, h := range m.hits {
				if h.id == "" || h.y < 1 || h.y >= len(lines) {
					continue
				}
				found := false
				for y := h.y - 1; y < min(h.y+h.h, len(lines)) && !found; y++ {
					row := []rune(lines[y])
					found = strings.ContainsRune(string(row[min(h.x, len(row)):min(h.x+h.w, len(row))]), '›')
				}
				checked++
				if !found {
					t.Errorf("%v %s: %q has no ›:\n%s", size, tabs[tab].name, h.id, lines[h.y])
				}
			}
		}
	}
	if checked < 100 {
		t.Errorf("only %d rows checked", checked)
	}
}

// What only tells is quiet, and what opens isn't: This server's time and
// start open, the rest are facts.
func TestFactsAreQuiet(t *testing.T) {
	m := testModel(t)
	s := m.serverSection(60)
	quiet := m.th.dim.Render("Kernel")
	if !strings.Contains(strings.Join(s.outro, "\n"), quiet) {
		t.Errorf("the kernel isn't a quiet fact: %q", s.outro)
	}
	for _, e := range s.entries {
		if strings.Contains(e.lines[0], m.th.dim.Render("Time")) || strings.Contains(e.lines[0], m.th.dim.Render("Started")) {
			t.Errorf("%s opens but looks like a fact: %q", e.id, e.lines[0])
		}
	}
	c := m.cardBlock(m.sectionCard(tabSystem, s, 60, ""), 64, 0)
	for _, line := range c.lines {
		plain := ansi.Strip(line)
		opens := strings.HasPrefix(strings.TrimSpace(plain), "Time") || strings.HasPrefix(strings.TrimSpace(plain), "Started")
		if strings.HasSuffix(plain, "›") != opens {
			t.Errorf("› on the wrong rows: %q", plain)
		}
	}
}

// Over a detail, the header names the page instead of saying what the
// page has to say, which would read as the detail's heading.
func TestDetailHeaderIsThePageName(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 50
	for tab := range tabs {
		m.switchTab(tabID(tab))
		m.modal = &modal{key: "result:load"}
		if title, sub, _ := m.pageTitle(); title != tabs[tab].name || sub != "" {
			t.Errorf("%s under a detail: %q %q", tabs[tab].name, title, sub)
		}
		m.modal = nil
	}
	m.switchTab(tabNow)
	if title, _, _ := m.pageTitle(); title == "Now" {
		t.Error("Now alone should still say what needs you")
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
		d := m.detailFor(key, 50)
		body := ansi.Strip(strings.Join(d.body, "\n"))
		if !strings.Contains(body, "ince you opened opsie") {
			t.Errorf("%s draws nothing:\n%s", key, body)
		}
		found := false
		for _, f := range d.fixes {
			found = found || (f.Label == "Turn on background checks" && f.Op == "service.install")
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
	s, _ := m.siteSpeeds(60)
	if got := ansi.Strip(s.badge); got != "1 down" {
		t.Errorf("badge %q", got)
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
