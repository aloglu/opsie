package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/priv"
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
	offered := func() bool {
		for _, b := range m.alertActions() {
			if b.label == "Tomorrow" {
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
	m.lists[tabNow].pick(crit, m.items(tabNow))
	if offered() {
		t.Fatal("a problem can be put off")
	}
	m.setSnooze(crit, m.now.Add(snoozeFor))
	if !has(crit) {
		t.Fatal("a problem was put off all the same")
	}
	_, before := m.issues()
	m.lists[tabNow].pick(warn, m.items(tabNow))
	if !offered() {
		t.Fatal("a warning can't be put off")
	}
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
				if m.modal == nil || m.modal.stage != stageConfirm {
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

// The details open beside the item, which stays in sight.
func TestDrawerLeavesItsItemVisible(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 45
	m.switchTab(tabSystem)
	for _, id := range []string{"unit:ssh.service", "pid:4242", "timer:apt-daily.timer"} {
		m.modal = nil
		m.lists[tabSystem].pick(id, m.items(tabSystem))
		m.openItem(tabSystem, id)
		m.render()
		s := m.spot()
		if s == nil {
			t.Fatalf("%s isn't drawn", id)
		}
		// A tap where the item is reaches the page, not the drawer.
		m.handleMouse(tea.MouseClickMsg{X: railW + s.x + 3, Y: headerRows + s.y - m.lists[tabSystem].scroll, Button: tea.MouseLeft})
		if m.lists[tabSystem].id != id {
			t.Errorf("%s is covered: the tap reached %s", id, m.lists[tabSystem].id)
		}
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
