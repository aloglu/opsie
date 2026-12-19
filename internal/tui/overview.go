package tui

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/design/all"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
)

// This is where opsie meets its designs: what a page says, as plain
// content with no colors in it, and what comes of the keys and taps. How
// it looks is in internal/design, and no design is named here: see the
// README.md there. They draw the first page so far; every other page, and
// what opens over this one, is still drawn by the rest of this package,
// which is the look called classic.

const classic = "classic"

// designNames are the looks to choose from in Settings.
func designNames() []string { return append([]string{classic}, all.Names()...) }

// designed is the design that draws the first page, if one is chosen. A
// name opsie doesn't have, such as a design that was removed, is classic.
func (m *Model) designed() (design.Design, bool) { return all.Named(m.env.Config.Design) }

// drawn is the design that draws what's on the screen now, if one does.
func (m *Model) drawn() (design.Design, bool) {
	if m.tab != tabNow || m.modal != nil || m.logs != nil || m.find != nil {
		return nil, false
	}
	return m.designed()
}

func (m *Model) drawDesign(d design.Design) string {
	l := &m.lists[m.tab]
	s := m.screen()
	out := design.Draw(d, m.width, m.height, s, design.View{Scroll: l.scroll, Follow: l.follow})
	l.scroll, l.follow = out.Scroll, false
	// The arrows go through the items in their order, which is the same in
	// every design, and not by where this one puts them.
	m.spots = m.spots[:0]
	for _, t := range out.Targets {
		m.hits = append(m.hits, hit{x: t.X, y: t.Y, w: t.W, h: t.H, click: m.tapped(t)})
	}
	return out.Text
}

// tapped is what a tap on a target does.
func (m *Model) tapped(t design.Target) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		switch t.Do {
		case design.Open:
			return m.openItem(m.tab, t.ID)
		case design.Go:
			return m.goPage(t.ID)
		case design.Travel:
			m.travel(int(math.Round(t.At * float64(daySteps-1))))
		case design.Now:
			m.travel(daySteps - 1)
		case design.OpenMenu:
			m.toggleMenu()
		case design.OpenJob:
			if _, open := m.jobBadge(); open != nil {
				return open(m)
			}
		case design.Press:
			for _, h := range m.overviewHints() {
				if h.key == t.ID && h.press != nil {
					return h.press(m)
				}
			}
		case design.Dismiss:
			m.flash = flash{}
		}
		return nil
	}
}

func (m *Model) goPage(id string) tea.Cmd {
	m.menu = false
	tab, ok := tabNamed(id)
	if !ok {
		return nil
	}
	return m.switchTab(tab)
}

func levelOf(s health.Status) design.Level {
	switch s {
	case health.Warn:
		return design.Warn
	case health.Crit:
		return design.Bad
	}
	return design.Calm
}

// --- the frame ---

func (m *Model) screen() *design.Screen {
	host, _, _ := strings.Cut(m.snap.Host.Hostname, ".")
	s := &design.Screen{Host: host, Clock: m.now.Format("15:04"), Selected: m.selectedID(), Menu: m.menu, MenuPage: m.menuPage, Overview: m.overview()}
	for _, tb := range tabs {
		s.Pages = append(s.Pages, design.Page{ID: tb.name, Key: tb.key, Name: tb.name, On: tb.id == m.tab,
			Level: levelOf(m.tabStatus(tb.id)), Main: mainTab(tb.id), Say: ansi.Strip(m.railFigure(tb.id))})
	}
	for _, h := range m.overviewHints() {
		s.Hints = append(s.Hints, design.Hint{Key: h.key, Label: h.label})
	}
	if badge, _ := m.jobBadge(); badge != "" {
		// The badge opens with the mark for how it went.
		s.Job.Text = ansi.Strip(badge)
		switch {
		case strings.HasPrefix(s.Job.Text, "✗"):
			s.Job.Level = design.Bad
		case strings.HasPrefix(s.Job.Text, "▲"):
			s.Job.Level = design.Warn
		}
	}
	if f := m.flash; f.text != "" && time.Now().Before(f.until) {
		s.Flash.Text = f.text
		switch f.kind {
		case flashWarn:
			s.Flash.Level = design.Warn
		case flashError:
			s.Flash.Level = design.Bad
		}
	}
	return s
}

// mainTab reports whether a page is along the bottom of a phone, and not
// in its menu.
func mainTab(id tabID) bool { return id == tabNow || id == tabApps || id == tabSystem }

func (m *Model) overviewHints() []hint {
	out := []hint{
		{key: "↑↓", label: "select"},
		{key: "⏎", label: "open", press: func(m *Model) tea.Cmd { return m.openSelected() }},
	}
	if m.haveDay() {
		out = append(out, hint{key: "←→", label: "move in time"}, hint{key: "[ ]", label: "events"})
	}
	if !m.moment.IsZero() {
		out = append(out, hint{key: "esc", label: "now", press: func(m *Model) tea.Cmd { m.moment = time.Time{}; return nil }})
	}
	return append(out,
		hint{key: "/", label: "find", press: func(m *Model) tea.Cmd { return m.openFind() }},
		hint{key: "F5", label: "check again", press: func(m *Model) tea.Cmd { return m.refresh() }},
		hint{key: "q", label: "quit", press: func(m *Model) tea.Cmd { return m.quit() }},
		hint{key: "?", label: "keys", press: func(m *Model) tea.Cmd { return m.openKeys() }},
	)
}

// designKey handles the keys that only a designed page has, and reports
// whether it was one.
func (m *Model) designKey(key string) (tea.Cmd, bool) {
	if _, ok := m.drawn(); !ok {
		return nil, false
	}
	if m.menu && design.IsPhone(m.width) {
		return m.menuKey(key)
	}
	at := m.step()
	switch key {
	case "left", "h":
		m.travel(at - 2)
	case "right", "l":
		m.travel(at + 2)
	case "[", "]":
		m.nextEvent(key == "]")
	case "esc":
		m.travel(daySteps - 1)
	case "m":
		if !design.IsPhone(m.width) {
			return nil, false
		}
		m.toggleMenu()
	default:
		return nil, false
	}
	return nil, true
}

// --- a phone's menu ---

func (m *Model) menuPages() []string {
	var out []string
	for _, tb := range tabs {
		if !mainTab(tb.id) {
			out = append(out, tb.name)
		}
	}
	return out
}

func (m *Model) toggleMenu() {
	m.menu, m.menuPage = !m.menu, m.menuPages()[0]
}

func (m *Model) menuKey(key string) (tea.Cmd, bool) {
	pages := m.menuPages()
	at := slices.Index(pages, m.menuPage)
	switch key {
	case "up", "k":
		m.menuPage = pages[max(at-1, 0)]
	case "down", "j":
		m.menuPage = pages[min(at+1, len(pages)-1)]
	case "enter":
		return m.goPage(m.menuPage), true
	case "esc", "m", "q":
		m.menu = false
	default:
		// The rest, like a page's number, work as they do without it.
		m.menu = false
		return nil, false
	}
	return nil, true
}

// --- the time machine ---

// The day is drawn in steps of five minutes that stay where they are, so a
// chart only changes when there's something new in it.
const (
	dayStep  = 5 * time.Minute
	daySteps = int(24 * time.Hour / dayStep)
)

// day is the 24 hours the page is about. The last step is the one now is in.
func (m *Model) day() (from, to time.Time) {
	to = m.now.Truncate(dayStep).Add(dayStep)
	return to.Add(-24 * time.Hour), to
}

// stepOf is the step of the day a time is in, kept within it.
func (m *Model) stepOf(at time.Time) int {
	from, _ := m.day()
	return min(max(int(at.Sub(from)/dayStep), 0), daySteps-1)
}

// step is the step the page shows: the last one, unless you moved.
func (m *Model) step() int {
	if m.moment.IsZero() || !m.haveDay() {
		return daySteps - 1
	}
	return m.stepOf(m.moment)
}

func (m *Model) live() bool { return m.step() == daySteps-1 }

// travel moves the page to a step of the day. The last one is now, and
// keeps up with the time.
func (m *Model) travel(step int) {
	if !m.haveDay() {
		return
	}
	sel := m.lists[m.tab].sel
	id := m.selectedID()
	m.moment = time.Time{}
	if step = max(step, 0); step < daySteps-1 {
		from, _ := m.day()
		m.moment = from.Add(time.Duration(step) * dayStep)
	}
	// What was behind it changes with the time. The selection stays on the
	// same thing, or if it's gone, on the same line.
	if ids := m.items(m.tab); len(ids) > 0 && !slices.Contains(ids, id) {
		l := &m.lists[m.tab]
		l.sel = min(sel, len(ids)-1)
		l.id = ids[l.sel]
	}
	m.syncLists()
}

// nextEvent goes to the next thing that happened, or the one before.
func (m *Model) nextEvent(later bool) {
	at := m.step()
	to := 0
	if later {
		to = daySteps - 1
	}
	for _, e := range m.events() {
		s := m.stepOf(e.at)
		if later && s > at {
			m.travel(s)
			return
		}
		if !later && s < at {
			to = s
		}
	}
	m.travel(to)
}

// --- what the page says ---

func (m *Model) overview() *design.Overview {
	o := &design.Overview{Title: m.nowTitle(), Needs: m.needs(), Behind: m.behindIt(), Events: m.today(), Also: m.also()}
	step := m.step()
	from, _ := m.day()
	o.Moment = design.Moment{Live: m.live(), At: float64(step) / float64(daySteps-1), When: from.Add(time.Duration(step) * dayStep).Format("15:04"), Fixed: !m.haveDay()}
	for _, e := range m.events() {
		if m.stepOf(e.at) == step {
			o.Moment.Event = design.Note{Text: e.text, Level: levelOf(e.status)}
		}
	}
	if !m.haveSnap {
		return o
	}
	var hours []design.Tick
	if m.haveDay() {
		at := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
		for ; at.Before(m.now); at = at.Add(3 * time.Hour) {
			if at.After(from) {
				hours = append(hours, design.Tick{At: at.Sub(from).Hours() / 24, Text: at.Format("15:04")})
			}
		}
	}
	for _, r := range m.readings() {
		c := m.dayOf(r, step)
		c.Ticks = hours
		o.Charts = append(o.Charts, c)
	}
	return o
}

// dayOf is a reading as a chart of the day, with its figure at a step.
func (m *Model) dayOf(r reading, step int) design.Chart {
	c := design.Chart{Name: r.name}
	tab := tabSystem
	switch r.id {
	case "cpu":
		c.Kind, c.Note = design.CPU, human.Plural(max(m.snap.Cores, 1), "core", "cores")
	case "mem":
		c.Kind = design.Memory
	case "net":
		c.Kind, tab = design.Network, tabNetwork
	case "io":
		c.Kind, tab = design.Disk, tabStorage
	}
	for _, tb := range tabs {
		if tb.id == tab {
			c.Page, c.Key = tb.name, tb.key
		}
	}

	// Without a recorded day it's the last few minutes.
	values := slices.Clone([]float64(r.live))
	at := r.last
	if m.haveDay() {
		from, to := m.day()
		values = make([]float64, daySteps)
		for i, b := range history.Buckets(m.hist.samples, from, to, daySteps, r.pick) {
			values[i] = b.Max
		}
		values[daySteps-1] = max(values[daySteps-1], r.last)
		if !m.live() {
			at = values[step]
		}
	}
	top := r.top
	if top == 0 {
		for _, v := range values {
			top = max(top, v)
		}
		// So a day of next to nothing doesn't look busy.
		top = max(top, 1024)
		c.Note = "top is " + human.Rate(top)
		c.Figure, c.Unit = figure(human.Rate(at))
	} else {
		c.Figure, c.Unit = fmt.Sprintf("%.0f", at), "%"
		c.Warn, c.Bad = r.warn/top, r.crit/top
		switch {
		case at >= r.crit:
			c.Level = design.Bad
		case at >= r.warn:
			c.Level = design.Warn
		}
	}
	if r.id == "mem" {
		c.Note = human.Bytes(uint64(float64(m.snap.Mem.Total)*(100-min(at, 100))/100)) + " free"
	}
	for _, v := range values {
		c.Values = append(c.Values, v/top)
	}
	return c
}

// figure parts a reading like "2.3K/s" into its number and its unit.
func figure(s string) (number, unit string) {
	i := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if i < 0 {
		return s, ""
	}
	number, unit = s[:i], strings.TrimSpace(s[i:])
	// Four digits are too many for a big figure: 1010K/s is 1.0M/s.
	if next := map[byte]string{'K': "M", 'M': "G", 'G': "T"}[unit[0]]; next != "" && len(number) > 3 && !strings.Contains(number, ".") {
		number, unit = "1.0", next+unit[1:]
	}
	return number, unit
}

// needsShown is how many of the things that need you are on the page, the
// worst first: a server with a lot wrong still has room for its charts.
const needsShown = 5

func (m *Model) needs() []design.Need {
	var out []design.Need
	list := m.alerts()
	for i, r := range list {
		if i == needsShown && len(list) > needsShown+1 {
			// The rest are in the list of them all.
			more := design.Need{ID: "need:attention", Name: fmt.Sprintf("%d more", len(list)-i), Say: "see them all", Level: levelOf(r.Status)}
			return append(out, more)
		}
		out = append(out, design.Need{ID: "need:" + r.ID, Name: r.Title, Say: r.Summary, Level: levelOf(r.Status)})
	}
	return out
}

// behindShown is how many lines a list of what was behind it has, and
// todayShown how many of the day's events are on the page.
const (
	behindShown = 6
	todayShown  = 8
)

// behindIt is what used the most at the moment shown. Only the CPU is
// recorded for each app so far, so that's the one there is.
func (m *Model) behindIt() []design.Ranking {
	if m.facts.NoDocker {
		return nil
	}
	out := design.Ranking{Kind: design.CPU, Title: "CPU by app", Empty: "The background checks record this once they're on."}
	if len(m.hist.apps) > 0 {
		out.Empty = "Nothing was recorded then."
	}
	from, to := m.day()
	step := m.step()
	// An app's bar is how much of the day's busiest app it is, so the same
	// length means the same thing at any time.
	top := 0.0
	most := map[string]float64{}
	if m.live() {
		// The step now is in may have nothing yet, so it's the last reading.
		if n := len(m.hist.apps); n > 0 && m.now.Sub(m.hist.apps[n-1].At) < 2*dayStep {
			most = m.hist.apps[n-1].CPU
		}
	}
	for _, s := range m.hist.apps {
		if s.At.Before(from) || !s.At.Before(to) {
			continue
		}
		here := !m.live() && m.stepOf(s.At) == step
		for app, v := range s.CPU {
			top = max(top, v)
			if here {
				most[app] = max(most[app], v)
			}
		}
	}
	names := make([]string, 0, len(most))
	for app := range most {
		names = append(names, app)
	}
	sort.Slice(names, func(i, j int) bool {
		if a, b := most[names[i]], most[names[j]]; a != b {
			return a > b
		}
		return names[i] < names[j]
	})
	for _, app := range names[:min(len(names), behindShown)] {
		out.Rows = append(out.Rows, design.Share{ID: "app:" + app, Name: app, Value: cpuPct(most[app]), Part: most[app] / max(top, 1)})
	}
	return []design.Ranking{out}
}

// todayID names an event, which is when it was and how many were at once.
func todayID(at time.Time, n int) string { return fmt.Sprintf("event:%d:%d", at.Unix(), n) }

// today is the latest of the day's events, newest first.
func (m *Model) today() []design.Event {
	var out []design.Event
	seen := map[int64]int{}
	step := m.step()
	for _, e := range m.events() {
		n := seen[e.at.Unix()]
		seen[e.at.Unix()]++
		out = append(out, design.Event{ID: todayID(e.at, n), When: e.at.Local().Format("15:04"), Say: e.text, Level: levelOf(e.status),
			Here: !m.live() && m.stepOf(e.at) == step})
	}
	slices.Reverse(out)
	return out[:min(len(out), todayShown)]
}

// also is what's merely worth knowing, what's fine, and the way to
// everything that happened.
func (m *Model) also() []design.Row {
	var out []design.Row
	for _, r := range m.notes() {
		row := design.Row{ID: "also:" + r.ID, Name: r.Title, Say: r.Summary}
		if m.snoozed(r) {
			row.Say, row.Level = "until "+m.snooze.until(r.ID).Local().Format("Mon 15:04"), levelOf(r.Status)
		}
		out = append(out, row)
	}
	if n := len(m.events()); n > 0 {
		out = append(out, design.Row{ID: "also:events", Name: "Everything that happened", Say: human.Plural(n, "event", "events")})
	}
	if n := len(m.fine()); n > 0 {
		out = append(out, design.Row{ID: "also:fine", Name: "Everything that's fine", Say: human.Plural(n, "check", "checks")})
	}
	return out
}

// overviewItems are the page's items, in order.
func (m *Model) overviewItems() []string {
	var ids []string
	for _, n := range m.needs() {
		ids = append(ids, n.ID)
	}
	for _, r := range m.behindIt() {
		for _, s := range r.Rows {
			ids = append(ids, s.ID)
		}
	}
	for _, e := range m.today() {
		ids = append(ids, e.ID)
	}
	for _, r := range m.also() {
		ids = append(ids, r.ID)
	}
	return ids
}

// openOverview opens one of the page's items: an event takes the page to
// when it was, and anything else shows its details.
func (m *Model) openOverview(id string) tea.Cmd {
	m.lists[tabNow].pick(id, m.items(tabNow))
	kind, name, _ := strings.Cut(id, ":")
	key := itemKey(tabNow, name)
	switch kind {
	case "event":
		for _, e := range m.events() {
			if strings.HasPrefix(id, fmt.Sprintf("event:%d:", e.at.Unix())) {
				m.travel(m.stepOf(e.at))
			}
		}
		return nil
	case "app":
		key = "proj:" + name
		if !slices.ContainsFunc(m.projects(), func(p project) bool { return p.name == name }) {
			key = "ctr:" + name
			if _, ok := m.container(name); !ok {
				return m.setFlash(name+" isn't here any more", flashInfo, 4*time.Second)
			}
		}
	}
	m.modal = &modal{key: key}
	return m.modalOpened()
}
