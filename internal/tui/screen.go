package tui

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/design/all"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// This is where opsie meets its designs: what's on the screen, as plain
// content with no colors in it, and what comes of the taps. How it looks
// is in internal/design, and no design is named here: see the README.md
// there.

// design is the one that's chosen. A name opsie doesn't have, such as a
// design that was removed, is the first there is.
func (m *Model) design() design.Design {
	if d, ok := all.Named(m.env.Config.Design); ok {
		return d
	}
	return all.Designs[0]
}

// The least a screen can be.
const (
	minWidth  = 30
	minHeight = 10
)

func (m *Model) View() tea.View {
	if x := &m.motion; x.draws() {
		c := m.compose()
		if x.drawn = true; m.painter != nil {
			m.painter.Show(c)
		} else {
			x.text = c.String()
			c.Done()
		}
	}
	m.made = nil // a design may have what's in it move
	text := m.motion.text
	if m.painter != nil {
		// Nothing for Bubble Tea to draw. Without anything at all it would
		// clear the screen again and again.
		text = " "
	}
	v := tea.NewView(text)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.WindowTitle = "opsie"
	if host := m.snap.Host.Hostname; host != "" {
		v.WindowTitle = "opsie · " + host
	}
	return v
}

func (m *Model) phone() bool { return design.IsPhone(m.width) }

// Run shows the dashboard until it's closed.
func Run(env *app.Env) (*Model, error) {
	m := New(env)
	m.painter = design.NewPainter(os.Stdout)
	_, err := tea.NewProgram(m, tea.WithOutput(m.painter)).Run()
	return m, err
}

// render is the screen as text.
func (m *Model) render() string {
	c := m.compose()
	defer c.Done()
	return c.String()
}

func (m *Model) compose() *design.Canvas {
	m.targets = m.targets[:0]
	if m.width < minWidth || m.height < minHeight {
		pal := m.design().Palette()
		c := design.NewCanvas(max(m.width, 0), max(m.height, 0), pal.Ground)
		lines := design.Wrap("Make the window a little bigger for opsie.", max(m.width, 1))
		for i, l := range lines {
			c.Text(0, max((m.height-len(lines))/2, 0)+i, l, pal.Ink, false)
		}
		return c
	}
	s := m.motion.content(time.Now(), m.screen)
	l := &m.lists[m.tab]
	v := design.View{Scroll: l.scroll, Follow: l.follow, Targets: m.targets}
	if !l.moved && m.firstItem(m.tab) > 0 {
		// What's lit first is under the tiles, perhaps out of sight. The page
		// starts at its top all the same.
		v.Follow = false
	}
	switch {
	case m.find != nil:
		v.Inside = m.find.scroll
	case m.modal != nil:
		v.Inside, v.Seek, v.Act, v.End = m.modal.scroll, m.modal.seek, m.modal.actScroll, m.modal.follow
	}
	v.Bar = m.bar.shown()
	out := design.Compose(m.design(), m.width, m.height, s, v)
	if m.bar.drawn(m.barPlace(), out) && !v.Bar {
		out.ShowBars()
	}
	l.scroll, l.follow = out.Scroll, false
	switch {
	case m.find != nil:
		m.find.scroll = out.Inside
	case m.modal != nil:
		m.modal.scroll, m.modal.most, m.modal.seek = out.Inside, out.Most, false
		m.modal.actScroll, m.modal.actMost = out.Act, out.ActMost
	}
	if m.tab == tabLogs {
		if list := m.logLines(); l.scroll < len(list) {
			m.logs.top = list[l.scroll]
		}
	}
	m.targets = out.Targets
	return out.Screen
}

// tapped does what a tap on a target does.
func (m *Model) tapped(t design.Target) tea.Cmd {
	switch t.Do {
	case design.Open:
		return m.openItem(m.tab, t.ID)
	case design.Less:
		return m.turn(t.ID, -1)
	case design.More:
		return m.turn(t.ID, 1)
	case design.Go:
		return m.goPage(t.ID)
	case design.Travel:
		// The charts in an open detail can be of another stretch.
		if m.modal == nil && m.tab == tabLogs {
			m.logTravel(t.At)
			return nil
		}
		m.travelAlong(t.At)
	case design.Now:
		m.toNow()
	case design.OpenMenu:
		return m.toggleMenu()
	case design.OpenAct:
		return m.openBar()
	case design.Range:
		return m.nextRange()
	case design.Press:
		for _, h := range m.hints() {
			if h.key == t.ID && h.press != nil {
				return h.press(m)
			}
		}
	case design.Dismiss:
		m.flash = flash{id: m.flash.id}
	case design.PressButton:
		if m.modal == nil {
			return nil
		}
		s := m.opened(m.modal)
		if t.ID == design.SpanKey && s.span != nil {
			return m.chooseFix(*s.span)
		}
		for i, b := range s.btns {
			if b.key == t.ID {
				m.modal.arrived, m.modal.focus, m.modal.link = true, i, ""
				return b.press(m)
			}
		}
	case design.FollowLink:
		return m.openLink(t.ID)
	case design.ScrollTo:
		if n, err := strconv.Atoi(t.ID); err == nil && m.modal != nil {
			m.modal.scroll = min(n, m.modal.most)
		}
	case design.Close:
		if m.find != nil {
			m.find = nil
			return nil
		}
		m.stepBack()
	case design.Choose:
		if m.modal == nil || m.modal.stage == stageView {
			return nil
		}
		return m.pressChoice(slices.IndexFunc(m.choices(), func(c choice) bool { return c.Key == t.ID }), false)
	case design.Narrow:
		return m.logsNarrow(t.ID)
	case design.Jump:
		return m.jump(t.ID == "next")
	case design.ReadLine:
		i, _ := strconv.Atoi(t.ID)
		return m.tapLogLine(i)
	case design.PickFound:
		i, _ := strconv.Atoi(t.ID)
		return m.findPress(i)
	}
	return nil
}

func (m *Model) goPage(id string) tea.Cmd {
	tab, ok := tabNamed(id)
	if !ok {
		return nil
	}
	return m.switchTab(tab)
}

// --- what's on the screen ---

func (m *Model) screen() *design.Screen {
	if m.made == nil {
		m.made = make(map[madeKey]any, 8)
		defer func() { m.made = nil }()
	}
	host, _, _ := strings.Cut(m.snap.Host.Hostname, ".")
	s := &design.Screen{Host: host, Clock: m.now.Format("15:04"), Selected: m.selectedID(), Menu: m.menu, MenuPage: m.menuPage}
	for _, tb := range tabs {
		p := design.Page{ID: tb.name, Key: tb.key, Name: tb.name, On: tb.id == m.tab, Main: tb.main}
		if m.menu && !tb.main {
			p.Say, p.Figure = m.pageSay(tb.id)
		}
		s.Pages = append(s.Pages, p)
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

	onPage(m, func() bool {
		switch m.tab {
		case tabNow:
			s.Overview = m.overview()
		case tabLogs:
			s.Log = m.logPage()
		default:
			s.Sheet = &design.Sheet{Charts: m.pageCharts(), Tiles: m.tiles(m.tab), TilesTitle: "Apps", Moment: m.pageMoment(), Note: m.pageNote(), Needs: m.needsOn(m.tab), Sections: drawn(m.sectionsOn(m.tab)), Tables: m.tables(m.tab)}
		}
		return true
	})
	switch d := m.modal; {
	case d == nil:
	case d.stage == stageView:
		s.Detail = m.drawnDetail(d)
	default:
		s.Act = m.act()
	}
	s.Bar = m.jobBar() // once what's open has shown how it went
	if m.find != nil {
		s.Find = m.findPage()
	}
	// Last, as they depend on what's lit.
	for _, h := range m.hints() {
		s.Hints = append(s.Hints, design.Hint{Key: h.key, Label: h.label, Input: h.input})
	}
	return s
}

// pageCharts are the charts at the top of the page you're on.
func (m *Model) pageCharts() []design.Chart {
	if !m.haveSnap {
		return nil
	}
	switch m.tab {
	case tabCPU:
		return m.cpuCharts()
	case tabMemory:
		return m.memoryCharts()
	case tabNetwork:
		return m.networkCharts()
	case tabStorage:
		return m.storageCharts()
	case tabServices:
		return m.servicesCharts()
	case tabSecurity:
		return m.securityCharts()
	case tabAgents:
		return m.agentsCharts()
	}
	return nil
}

// pageNote is the one thing to know about the page you're on.
func (m *Model) pageNote() design.Note {
	switch m.tab {
	case tabStorage:
		return m.storageNote()
	case tabSecurity:
		return m.securityNote()
	case tabAgents:
		return m.agentsNote()
	}
	return design.Note{}
}

// pageSay is how things are on a page in a few words, with its reading if
// it has one, for a phone's menu.
func (m *Model) pageSay(tab tabID) (say, figure string) {
	if list := m.needsOn(tab); len(list) > 0 {
		say = list[0].Name + ": " + list[0].Say
	}
	if !m.haveSnap {
		return say, ""
	}
	or := func(s string) string {
		if say != "" {
			return say
		}
		return s
	}
	switch tab {
	case tabMemory:
		return or("of " + human.Bytes(m.snap.Mem.Total)), percent(m.snap.Mem.Percent)
	case tabNetwork:
		if n := m.snap.Net; n.Ready {
			return or("in and out"), human.Rate(n.RxRate + n.TxRate)
		}
	case tabStorage:
		if d := mainDisk(m.snap.Disks); d.Mount != "" {
			return or(human.Bytes(d.Used) + " of " + human.Bytes(d.Total)), percent(d.Percent)
		}
	case tabSecurity:
		if list := m.securityCharts(); len(list) > 0 {
			return or("failed logins " + list[0].Note), list[0].Figure + list[0].Unit
		}
	case tabAgents:
		if n := m.allTokens(); n > 0 {
			if note := m.agentsNote().Text; note != "" {
				return or(note), tokens(n)
			}
			return or("tokens in 7 days"), tokens(n)
		}
	case tabSettings:
		if n := len(m.facts.Apt.Packages) + len(m.newImages()); n > 0 {
			return or(human.Plural(n, "update", "updates")), ""
		}
		if m.haveFacts {
			return or("everything is up to date"), ""
		}
	}
	return say, ""
}

// drawnDetail is a detail view as a design draws it.
func (m *Model) drawnDetail(d *modal) *design.Detail {
	c := m.opened(d)
	d.arrive(c, m.phone())
	out := &design.Detail{ID: d.key, Title: design.Clean(c.title), State: design.Clean(c.headline.text), Level: levelOf(c.headline.status),
		Place: m.place(d),
		Back:  c.deep || m.goesBack(d),
		Brief: c.brief, Stage: c.stage, Part: c.part,
		About: slices.Concat(c.body.news, c.body.about), Charts: c.body.charts, Moment: c.body.moment, Facts: c.body.facts,
		Text:    c.body.more,
		Section: c.section, Tables: c.tables, LinksTitle: c.linksTitle, Lit: d.link, LogTitle: c.body.logTitle, Log: c.body.log, Picked: d.focus}
	if !c.deep {
		out.Tone = c.headline.tone
	}
	if at := out.Moment; !c.brief && len(out.Charts) > 0 && at.Range != "" {
		// What its charts show, as a page says under its own.
		if !at.Live {
			out.State += " · at " + at.When
		}
		out.State += " · " + strings.ToLower(at.Range)
	}
	if d.err != "" {
		out.About = append([]string{m.th.dangerText.Render("✗ " + d.err), ""}, out.About...)
	}
	if c.ask != "" {
		out.About = append(out.About, "", m.th.bold.Render(c.ask))
	}
	if c.span != nil {
		out.Span = c.span.Label
	}
	for _, b := range c.btns[:len(c.btns)-1] {
		out.Choices = append(out.Choices, design.Choice{Key: b.key, Label: b.label, Say: b.say, Tag: b.tag, Tone: b.tone, Group: int(b.group)})
	}
	for _, l := range c.links {
		out.Links = append(out.Links, design.Row{ID: l.key, Name: l.name, Say: design.Clean(l.say), Level: levelOf(l.status)})
	}
	return out
}

// confirmText is what an action is about to do, for deciding whether to go
// ahead.
func (m *Model) confirmText(f health.Fix, title string) []string {
	t := m.th
	if f.Special == quitSpecial {
		return []string{m.quitMeans()} // it goes on while the question is open
	}
	if isUpdate(f) {
		out := []string{m.updateMeans(f)}
		if hand := m.byHand(f); len(hand) > 0 {
			out = append(out, "", t.subtle.Render("By hand: "+strings.Join(hand, " && ")))
		}
		return out
	}
	var out []string
	if f.Confirm != "" && !sameQuestion(f.Confirm, title) {
		out = append(out, f.Confirm)
	}
	if f.Op != "" {
		// What goes out of service with it.
		if j := m.jobFor(f, nil); j.meaning != "" {
			out = append(out, j.meaning)
		}
	}
	return out
}

// sameQuestion reports whether a question says no more than its title.
func sameQuestion(a, b string) bool {
	words := func(s string) []string {
		list := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" :?", r) })
		slices.Sort(list)
		return list
	}
	return slices.Equal(words(a), words(b))
}

// --- a phone's menu ---

func (m *Model) menuPages() []string {
	var out []string
	for _, tb := range tabs {
		if !tb.main {
			out = append(out, tb.name)
		}
	}
	return out
}

func (m *Model) toggleMenu() tea.Cmd {
	m.menu, m.menuPage = !m.menu, "" // nothing is lit on a phone until you pick it
	if !m.menu {
		return nil
	}
	m.modal, m.find, m.from = nil, nil, nil
	return m.readAgents(false) // for what it says about them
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
		if m.menuPage == "" {
			return nil, true
		}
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

// --- the keys that work ---

type hint struct {
	key, label string
	input      *design.Input
	press      func(m *Model) tea.Cmd
}

func (m *Model) hints() []hint {
	// Every page and every details end with these two.
	find := hint{key: "/", label: "find", press: func(m *Model) tea.Cmd { return m.openFind() }}
	keys := hint{key: "?", label: "keys", press: func(m *Model) tea.Cmd { return m.openKeys() }}
	switch {
	case m.find != nil:
		return []hint{
			{key: "⏎", label: "go", press: func(m *Model) tea.Cmd { return m.findPress(m.find.sel) }},
			{key: "↑↓", label: "choose"},
			{key: "esc", label: "close", press: func(m *Model) tea.Cmd { m.find = nil; return nil }},
		}
	case m.modal != nil && m.modal.stage != stageView:
		first := func(m *Model) tea.Cmd { return m.pressChoice(0, true) }
		out := []hint{{key: "↑↓", label: "choose"}, {key: "⏎", label: "do it"}}
		if m.modal.actMost > 0 {
			out = append(out, hint{key: "PgUp PgDn", label: "scroll"})
		}
		if m.modal.asking() {
			return append(out, hint{key: "esc", label: "cancel", press: first})
		}
		if !m.modal.direct && len(m.around(m.modal)) > 1 {
			out = append(out, hint{key: "[ ]", label: "previous, next"})
		}
		return append(out, hint{key: "esc", label: "close", press: first}, find, keys)
	case m.modal != nil:
		var out []hint
		c := m.opened(m.modal)
		switch {
		case len(c.fixes) > 0:
			out = append(out, hint{key: "↑↓", label: "choose"}, hint{key: "⏎", label: "do it"})
		case len(c.opens()) > 0:
			out = append(out, hint{key: "↑↓", label: "choose"}, hint{key: "⏎", label: "open"})
		case m.modal.most > 0:
			out = append(out, hint{key: "↑↓", label: "scroll"})
		}
		if m.modal.link != "" && len(out) > 1 {
			if out[1].label = "open"; strings.HasPrefix(m.modal.link, pickRow) {
				out[1].label = "tick"
			}
		}
		if m.modal.most > 0 && len(out) > 1 {
			out = append(out, hint{key: "PgUp PgDn", label: "scroll"})
		}
		switch {
		case m.turnsTime(c):
			out = append(out, hint{key: "←→", label: "move in time"})
		case c.row(m.modal.link).Turns:
			out = append(out, hint{key: "←→", label: "change"})
		}
		if c.span != nil {
			out = append(out, hint{key: design.SpanKey, label: "range", press: func(m *Model) tea.Cmd { return m.chooseFix(*c.span) }})
		}
		if len(m.around(m.modal)) > 1 {
			out = append(out, hint{key: "[ ]", label: "previous, next"})
		}
		label := "close"
		if c.deep || m.goesBack(m.modal) {
			label = "back"
		}
		return append(out, hint{key: "esc", label: label, press: func(m *Model) tea.Cmd { m.stepBack(); return nil }}, find, keys)
	case m.tab == tabLogs && m.logs.typing:
		return m.logsHints() // there they're only characters
	case m.tab == tabLogs:
		return append(m.logsHints(), find, keys)
	}
	arrows := "↑↓"
	if m.tileGrid().cols > 1 {
		arrows = "↑↓←→"
	}
	out := []hint{
		{key: arrows, label: "select"},
		{key: "⏎", label: "open", press: func(m *Model) tea.Cmd { return m.openSelected() }},
	}
	if m.timed() {
		out = append(out, hint{key: "←→", label: "move in time"}, hint{key: "[ ]", label: "events"})
	}
	if m.rangeable() {
		out = append(out, hint{key: "h", label: "range", press: func(m *Model) tea.Cmd { return m.nextRange() }})
	}
	if !m.live() {
		out = append(out, hint{key: "esc", label: "now", press: func(m *Model) tea.Cmd { m.toNow(); return nil }})
	}
	if m.logOf(m.selectedID()) != nil {
		out = append(out, hint{key: "l", label: "log", press: func(m *Model) tea.Cmd { return m.openLogOf(m.selectedID()) }})
	}
	return append(out,
		hint{key: "r", label: "check again", press: func(m *Model) tea.Cmd { return m.refresh() }},
		hint{key: "q", label: "quit", press: func(m *Model) tea.Cmd { return m.quit() }},
		find, keys)
}
