package tui

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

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
	// Bubble Tea only has to look now and then whether there's something to
	// tell the terminal, such as another title.
	_, err := tea.NewProgram(m, tea.WithOutput(m.painter), tea.WithFPS(20)).Run()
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
	v := design.View{Scroll: l.scroll, Follow: l.follow, Top: l.top}
	if !l.moved && m.firstItem(m.tab) > 0 {
		// What's lit first is under the tiles, perhaps out of sight. The page
		// starts at its top all the same.
		v.Follow = false
	}
	switch {
	case m.find != nil:
		v.Inside = m.find.scroll
	case m.modal != nil:
		v.Inside, v.Seek, v.Ask = m.modal.scroll, m.modal.seek, m.modal.askScroll
	}
	v.Bar = m.bar.shown()
	out := design.Compose(m.design(), m.width, m.height, s, v)
	if m.bar.drawn(m.barPlace(), out) && !v.Bar {
		v.Scroll, v.Follow, v.Inside, v.Seek, v.Ask, v.Bar = out.Scroll, false, out.Inside, false, out.Ask, true
		out.Screen.Done()
		out = design.Compose(m.design(), m.width, m.height, s, v)
	}
	l.scroll, l.follow = out.Scroll, false
	switch {
	case m.find != nil:
		m.find.scroll = out.Inside
	case m.modal != nil:
		m.modal.scroll, m.modal.most, m.modal.seek = out.Inside, out.Most, false
		m.modal.askScroll, m.modal.askMost = out.Ask, out.AskMost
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
		s := m.span()
		if m.modal != nil {
			if m.modal.span != (span{}) {
				return nil
			}
			s = m.detailFor(m.modal.key).body.span
		}
		if s.d > 0 {
			from, _ := m.spanAt(s)
			m.travelTo(from.Add(time.Duration(t.At*float64(s.steps()-1)+.5) * s.step))
		}
	case design.Now:
		m.travel(m.lastStep())
	case design.OpenMenu:
		return m.toggleMenu()
	case design.OpenJob:
		if _, open := m.jobBadge(); open != nil {
			return open(m)
		}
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
		for i, b := range m.buttonsOf(m.detailFor(m.modal.key)) {
			if b.key == t.ID {
				m.modal.arrived, m.modal.focus, m.modal.link = true, i, ""
				return b.press(m)
			}
		}
	case design.FollowLink:
		return m.openLink(t.ID)
	case design.Close:
		if m.find != nil {
			m.find = nil
			return nil
		}
		m.closeModal()
	case design.Answer:
		return m.answer(map[string]design.Reply{"yes": design.Yes, "other": design.Other}[t.ID])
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
	host, _, _ := strings.Cut(m.snap.Host.Hostname, ".")
	s := &design.Screen{Host: host, Clock: m.now.Format("15:04"), Selected: m.selectedID(), Menu: m.menu, MenuPage: m.menuPage}
	for _, tb := range tabs {
		p := design.Page{ID: tb.name, Key: tb.key, Name: tb.name, On: tb.id == m.tab, Main: tb.main}
		if m.menu && !tb.main {
			p.Say, p.Figure = m.pageSay(tb.id)
		}
		s.Pages = append(s.Pages, p)
	}
	s.Job, _ = m.jobBadge()
	if f := m.flash; f.text != "" && time.Now().Before(f.until) {
		s.Flash.Text = f.text
		switch f.kind {
		case flashWarn:
			s.Flash.Level = design.Warn
		case flashError:
			s.Flash.Level = design.Bad
		}
	}

	switch m.tab {
	case tabNow:
		s.Overview = m.overview()
	case tabLogs:
		s.Log = m.logPage()
	default:
		s.Sheet = &design.Sheet{Charts: m.pageCharts(), Tiles: m.tiles(m.tab), TilesTitle: "Apps", Moment: m.pageMoment(), Note: m.pageNote(), Needs: m.needsOn(m.tab), Tables: m.tables(m.tab)}
	}
	if d := m.modal; d != nil {
		if d.direct && d.stage != stageView {
			d = d.prev // it's only a question, over what it was opened from
		}
		if d != nil {
			s.Detail = m.drawnDetail(d)
		}
	}
	if m.modal != nil && m.modal.stage != stageView {
		s.Ask = m.ask()
	}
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
	for _, r := range m.alerts() {
		if resultTab(r.ID) == tab {
			say = r.Title + ": " + r.Summary
			break
		}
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
	c := m.detailFor(d.key)
	btns := m.buttonsOf(c)
	d.arrive(c, btns, m.phone())
	out := &design.Detail{ID: d.key, Title: design.Clean(c.title), State: design.Clean(c.headline.text), Level: levelOf(c.headline.status),
		Place: m.place(d),
		Back:  d.prev != nil || m.from != nil,
		About: c.body.about, Charts: c.body.charts, Moment: c.body.moment, Facts: c.body.facts,
		StepsTitle: c.body.stepsTitle, Steps: c.body.steps, Text: c.body.more,
		Tables: c.tables, LinksTitle: c.linksTitle, Lit: d.link, LogTitle: c.body.logTitle, Log: c.body.log, Picked: d.focus}
	if d.err != "" {
		out.About = append([]string{m.th.dangerText.Render("✗ " + d.err), ""}, out.About...)
	}
	for _, b := range btns[:len(btns)-1] {
		out.Buttons = append(out.Buttons, design.Button{Key: b.key, Label: b.label, Tone: b.tone})
	}
	for _, l := range c.links {
		out.Links = append(out.Links, design.Row{ID: l.key, Name: l.name, Say: design.Clean(l.say), Level: levelOf(l.status)})
	}
	return out
}

// answers are the ones to the question that's open, in their order.
func (m *Model) answers() []design.Reply {
	d := m.modal
	switch d.stage {
	case stageCountdown:
		return []design.Reply{design.No}
	case stageConfirm:
		if _, ok := m.otherWay(d.fix); ok {
			return []design.Reply{design.No, design.Other, design.Yes}
		}
	}
	return []design.Reply{design.No, design.Yes}
}

// ask is the question that's open: what's about to happen and what it
// means, something to type, or the last seconds before it's done.
func (m *Model) ask() *design.Ask {
	d := m.modal
	t := m.th
	a := &design.Ask{No: "Cancel", Yes: d.fix.Label, Tone: toneOfDoing(d.fix), Picked: d.answer}
	if d.fix.Special == "config:set" && a.Yes == "on" {
		a.Yes = "Turn on" // as an answer "on" says nothing
	}
	name, _ := subjectOf(d.fix)
	if name == "" && !d.direct {
		name = design.Clean(m.detailFor(d.key).title)
	}
	a.Title = titled(d.fix, "")
	if name != "" && !strings.Contains(strings.ToLower(a.Title), strings.ToLower(name)) {
		a.Title = name + ": " + strings.ToLower(a.Title[:1]) + a.Title[1:]
	}
	switch d.stage {
	case stageInput:
		in := d.fix.Input
		a.Say = []string{in.Prompt}
		value := d.input.Value()
		if in.Secret {
			value = strings.Repeat("•", len([]rune(value)))
		}
		a.Input = &design.Input{Value: value, Hint: in.Placeholder, Error: d.err, At: d.input.Position()}
		if note, _ := checkInput(in.Kind, strings.TrimSpace(d.input.Value())); note != "" {
			a.Input.Note = note
		}
		return a
	case stageCountdown:
		a.Say = []string{"Cancel stops it."}
		a.Wait, a.Yes = fmt.Sprintf("%s in %d…", d.fix.Label, d.count), ""
		return a
	}
	a.Title = strings.TrimSuffix(a.Title, "?") + "?"
	a.Say = m.confirmText(d.fix, a.Title)
	if alt, ok := m.otherWay(d.fix); ok {
		a.Other = alt.Label // it does the same, so its tone is too
	}
	if d.err != "" {
		a.Say = append(a.Say, t.dangerText.Render(d.err))
	}
	return a
}

// confirmText is what an action is about to do, for deciding whether to go
// ahead.
func (m *Model) confirmText(f health.Fix, title string) []string {
	t := m.th
	if steps, after := m.stepsOf(f); len(steps) > 0 {
		var list []string
		for i, s := range steps {
			list = append(list, fmt.Sprintf("%d  %s %s", i+1, t.bold.Render(s.name+"."), capitalize(s.about)+"."))
		}
		out := append(list, after)
		if hand := m.byHand(f); len(hand) > 0 {
			out = append(out, t.subtle.Render("By hand: "+strings.Join(hand, " && ")))
		}
		return out
	}
	var out []string
	if f.Confirm != "" && !sameQuestion(f.Confirm, title) {
		out = append(out, f.Confirm)
	}
	if f.Op != "" {
		// What goes out of service with it, and what's run.
		j := m.jobFor(f, nil)
		if j.meaning != "" {
			out = append(out, j.meaning)
		}
		if len(out) == 0 && len(j.steps) > 0 && j.steps[0].about != "" && j.steps[0].about != f.Confirm {
			out = append(out, t.subtle.Render("Runs: ")+j.steps[0].about)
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
		cancel := hint{key: "esc", label: "cancel", press: func(m *Model) tea.Cmd { return m.answer(design.No) }}
		if m.modal.stage == stageInput {
			return []hint{{key: "⏎", label: "go on", press: func(m *Model) tea.Cmd { return m.submitInput() }}, {key: "tab", label: "choose"}, cancel}
		}
		return []hint{{key: "←→", label: "choose"}, {key: "⏎", label: "answer"}, cancel}
	case m.modal != nil:
		var out []hint
		d := m.detailFor(m.modal.key)
		if len(d.fixes) > 0 {
			out = append(out, hint{key: "←→", label: "choose"})
		}
		if len(d.opens()) > 0 {
			out = append(out, hint{key: "↑↓", label: "select"})
		} else if m.modal.most > 0 {
			out = append(out, hint{key: "↑↓", label: "scroll"})
		}
		enter := hint{key: "⏎", label: "press"}
		if m.modal.link != "" {
			enter.label = "open"
		}
		out = append(out, enter)
		if len(m.around(m.modal)) > 1 {
			out = append(out, hint{key: "[ ]", label: "previous, next"})
		}
		label := "close"
		if m.modal.prev != nil || m.from != nil {
			label = "back"
		}
		return append(out, hint{key: "esc", label: label, press: func(m *Model) tea.Cmd { m.closeModal(); return nil }}, find, keys)
	case m.tab == tabLogs && m.logs.typing:
		return m.logsHints() // there they're only characters
	case m.tab == tabLogs:
		return append(m.logsHints(), find, keys)
	}
	arrows := "↑↓"
	if m.tileCols() > 1 {
		arrows = "↑↓←→"
	}
	out := []hint{
		{key: arrows, label: "select"},
		{key: "⏎", label: "open", press: func(m *Model) tea.Cmd { return m.openSelected() }},
	}
	if row := m.selectedSetting(); row.Turns {
		out = append(out, hint{key: "←→", label: "change"})
	}
	if m.timed() {
		out = append(out, hint{key: "←→", label: "move in time"}, hint{key: "[ ]", label: "events"})
	}
	if m.rangeable() {
		out = append(out, hint{key: "h", label: "range", press: func(m *Model) tea.Cmd { return m.nextRange() }})
	}
	if !m.live() {
		out = append(out, hint{key: "esc", label: "now", press: func(m *Model) tea.Cmd { m.travel(m.lastStep()); return nil }})
	}
	if m.logOf(m.selectedID()) != nil {
		out = append(out, hint{key: "l", label: "log", press: func(m *Model) tea.Cmd { return m.openLogOf(m.selectedID()) }})
	}
	return append(out,
		hint{key: "r", label: "check again", press: func(m *Model) tea.Cmd { return m.refresh() }},
		hint{key: "q", label: "quit", press: func(m *Model) tea.Cmd { return m.quit() }},
		find, keys)
}
