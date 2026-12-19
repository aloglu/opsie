package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// Layout breakpoints, in columns. Below mediumFrom everything is one
// column and the tabs are at the bottom, within reach of a thumb: that's
// what a phone in portrait gets. From wideFrom the tabs are a rail down
// the left side. An item's details take the page's place at every size.
const (
	minWidth   = 30
	minHeight  = 10
	wideFrom   = 110
	mediumFrom = 72
	// railW is how wide the rail is, with the gap after it.
	railW = 22
	// tallFrom is how tall a phone's screen has to be for the tabs and
	// buttons to be made for thumbs.
	tallFrom = 24
)

func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "opsie"
	if host := m.snap.Host.Hostname; host != "" {
		v.WindowTitle = "opsie · " + host
	}
	return v
}

// narrow reports whether the phone layout is in use, and wide whether the
// one with the rail is.
func (m *Model) narrow() bool { return m.width < mediumFrom }
func (m *Model) wide() bool   { return m.width >= wideFrom }

// contentW is how wide the page is, beside the rail if there is one.
func (m *Model) contentW() int {
	if m.wide() {
		return m.width - railW
	}
	return m.width
}

func (m *Model) footerRows() int {
	switch {
	case m.narrow() && m.height >= tallFrom:
		return 3 // a rule, then the tabs with room around them
	case m.narrow():
		return 2
	}
	return 1
}

func (m *Model) bodyHeight() int { return m.height - m.headerRows() - m.footerRows() }

// headerRows is the page's name and, below it, the tabs where they're
// across the top, or room to breathe beside the rail. A phone has its
// tabs at the bottom, so its header is the one row.
func (m *Model) headerRows() int {
	if m.narrow() {
		return 1
	}
	return 2
}

func (m *Model) render() string {
	m.hits = m.hits[:0]
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		msg := m.th.subtle.Render("Make the window a little bigger for opsie.")
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			lipgloss.NewStyle().Width(m.width).Align(lipgloss.Center).Render(msg))
	}
	if d, ok := m.drawn(); ok {
		return m.drawDesign(d)
	}
	w, h := m.contentW(), m.bodyHeight()
	lines := append(m.header(w), m.body(w, h)...)
	if m.narrow() {
		lines = append(lines, m.phoneBar(w)...)
	} else {
		lines = append(lines, m.footer(w))
	}
	if m.wide() {
		// Everything so far was drawn as if the page were the whole
		// screen; the rail moves it over.
		for i := range m.hits {
			m.hits[i].x += railW
		}
		rail := m.rail(m.height)
		for i := range lines {
			lines[i] = rail[i] + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

// body is everything between the header and the footer: the page, or
// what's open in its place.
func (m *Model) body(w, h int) []string {
	switch {
	case m.logs != nil:
		return m.logsBody(w, h, m.headerRows())
	case m.find != nil:
		return m.findBody(m.behind(w, h), w, h, m.headerRows())
	case m.modal != nil:
		// Details take the page's place at every size, the same way
		// whatever they're about: nothing is half covered, and nothing
		// opens on one side here and the other there.
		return m.fullPanel(w, h, m.headerRows())
	}
	return m.page(w, h, m.headerRows())
}

// behind draws what's under Find: the details when they're open, or else
// the page. It can't be tapped.
func (m *Model) behind(w, h int) []string {
	mark := len(m.hits)
	bg := m.page(w, h, m.headerRows())
	if m.modal != nil {
		bg = m.fullPanel(w, h, m.headerRows())
	}
	m.hits = m.hits[:mark]
	return bg
}

// page renders the current tab's content, scrolled to keep the selection
// in view, with a scrollbar when it doesn't fit.
func (m *Model) page(w, h, top int) []string {
	build := func(w int) block {
		switch m.tab {
		case tabNow:
			return m.nowPage(w, h)
		case tabApps:
			return m.appsPage(w)
		case tabStorage:
			return m.storagePage(w)
		case tabNetwork:
			return m.networkPage(w)
		case tabSettings:
			return m.settingsPage(w)
		case tabAgents:
			// Its tables want the whole width.
			return m.sectionsSpread(tabAgents, w, map[string]bool{"Plan limits used, and when it starts over": true, "Tokens, seven days": true, "Money": true})
		}
		return m.sectionsPage(m.tab, w, "")
	}
	l := &m.lists[m.tab]
	content := build(w)
	scrollable := content.height() > h
	if scrollable {
		content = build(w - 1)
	}
	maxScroll := max(content.height()-h, 0)
	if l.follow && content.focus[0] >= 0 {
		f := content.focus
		if f[0] < l.scroll {
			l.scroll = f[0]
		}
		if f[1] > l.scroll+h {
			l.scroll = f[1] - h
		}
	}
	l.follow = false
	l.scroll = min(max(l.scroll, 0), maxScroll)
	m.spots = m.spots[:0]
	for _, hh := range content.hits {
		if hh.id != "" {
			m.spots = append(m.spots, hh)
		}
	}

	out := make([]string, h)
	for i := range out {
		row := l.scroll + i
		line := ""
		if row < content.height() {
			line = content.lines[row]
		}
		if scrollable {
			out[i] = fit(line, w-1) + m.scrollbar(i, h, content.height(), l.scroll)
		} else {
			out[i] = fit(line, w)
		}
	}
	m.placeHits(content.hits, l.scroll, h, top)
	return out
}

// placeHits records content hits that are on screen after scrolling.
func (m *Model) placeHits(hits []hit, scroll, h, top int) {
	for _, hh := range hits {
		y := hh.y - scroll
		if y+hh.h <= 0 || y >= h {
			continue
		}
		if y < 0 {
			hh.h += y
			y = 0
		}
		hh.h = min(hh.h, h-y)
		hh.y = y + top
		m.hits = append(m.hits, hh)
	}
}

func (m *Model) scrollbar(row, h, total, scroll int) string {
	thumb := max(h*h/total, 1)
	maxScroll := total - h
	pos := 0
	if maxScroll > 0 {
		pos = scroll * (h - thumb) / maxScroll
	}
	if row >= pos && row < pos+thumb {
		return m.th.subtle.Render("┃")
	}
	return m.th.borderText.Render("│")
}

// --- header, tabs and footer ---

// header is the page's name, or what it has to say, and under it the tabs
// where they aren't a rail or at the bottom.
func (m *Model) header(w int) []string {
	t := m.th
	title, sub, right := m.pageTitle()
	if !m.wide() {
		right = t.subtle.Render(m.now.Format("15:04"))
		if host, _, _ := strings.Cut(m.snap.Host.Hostname, "."); host != "" {
			right = t.dim.Render(fit(host, min(lipgloss.Width(host), 16))+" ") + right
		}
	}
	// A job running, or one that ended and hasn't been seen, takes the
	// right of the header on every page; it opens what it was done to.
	if badge, open := m.jobBadge(); badge != "" {
		room := max(w/2, 24)
		if m.narrow() {
			room = max(w-lipgloss.Width(title)-3, 12)
		}
		right = fit(badge, room)
		bw := lipgloss.Width(right)
		m.hits = append(m.hits, hit{x: w - bw - 1, y: 0, w: bw, h: 1, click: open})
	}
	pad := " "
	if m.wide() {
		pad = ""
	}
	left := pad + t.bold.Render(title)
	if sub != "" && !m.narrow() {
		if full := left + "  " + t.subtle.Render(sub); lipgloss.Width(full) < w {
			left = full
		}
	}
	line, ok := spread(left, right+" ", w)
	if !ok {
		line, _ = spread(left, t.subtle.Render(m.now.Format("15:04"))+" ", w)
	}
	switch {
	case m.wide():
		return []string{line, strings.Repeat(" ", w)}
	case m.narrow():
		return []string{line}
	}
	return []string{line, m.tabBar(w, 1)}
}

// rail is the tabs down the left side of a wide screen, each with its
// status or the figure that sums it up, over the two readings that matter
// on every page.
func (m *Model) rail(h int) []string {
	t := m.th
	const bandW = railW - 3
	out := make([]string, 0, h)
	put := func(line string) { out = append(out, fit(line, railW)) }
	name := " " + t.wordmark()
	if m.env.Dev {
		name += t.dim.Render(" dev")
	}
	m.hits = append(m.hits, hit{x: 0, y: 0, w: railW - 1, h: 1, click: func(m *Model) tea.Cmd { return m.switchTab(tabNow) }})
	put(name)
	// Short screens give up the space between things, then the host.
	items := len(tabs) + 1
	spare := h - 1 - items
	if spare >= 1 {
		put(" " + t.subtle.Render(fit(m.snap.Host.Hostname, bandW-1)))
		spare--
	}
	gap := min(spare/2, 1)
	for i := 0; i < gap; i++ {
		put("")
		spare--
	}
	row := func(key, label, right string, on bool, press func(m *Model) tea.Cmd) {
		m.hits = append(m.hits, hit{x: 0, y: len(out), w: railW - 1, h: 1, click: press})
		keyStyle, nameStyle := t.dim, t.subtle
		if on {
			keyStyle, nameStyle = t.accentText.Bold(true), t.bold
		}
		line, _ := spread("  "+keyStyle.Render(key)+" "+nameStyle.Render(label), right+" ", bandW)
		if on {
			line = t.highlight(line)
		}
		put(line)
	}
	for _, tb := range tabs {
		if tb.id == tabSettings && spare > 0 {
			put("")
			spare--
		}
		id := tb.id
		row(tb.key, tb.name, m.railFigure(id), id == m.tab, func(m *Model) tea.Cmd { return m.switchTab(id) })
	}
	row("/", "Find", "", m.find != nil, func(m *Model) tea.Cmd { return m.openFind() })

	var foot []string
	if m.haveSnap {
		th := m.env.Config.Thresholds
		reading := func(label string, pct, warn, crit float64) string {
			style := t.bold
			if pct >= warn {
				style = lipgloss.NewStyle().Foreground(t.levelColor(pct, warn, crit)).Bold(true)
			}
			line, _ := spread(" "+t.subtle.Render(label), style.Render(fmt.Sprintf("%.0f%%", pct))+" ", bandW)
			return line
		}
		foot = []string{
			reading("CPU", m.snap.CPU, 80, 95),
			reading("Memory", m.snap.Mem.Percent, th.MemoryWarn, th.MemoryCrit),
			" " + t.dim.Render("up "+human.Duration(m.snap.Host.Uptime)),
		}
	}
	if h-len(out) <= len(foot) {
		foot = nil
	}
	for len(out) < h-len(foot) {
		put("")
	}
	for _, line := range foot {
		put(line)
	}
	return out[:h]
}

// railFigure is what a tab's line in the rail ends in: its status when
// something's wrong, or else the number that sums it up.
func (m *Model) railFigure(tab tabID) string {
	t := m.th
	if mark := m.tabMark(tab); mark != "" {
		return mark
	}
	switch tab {
	case tabApps:
		if n := len(m.newImages()); n > 0 {
			return t.infoText.Render(fmt.Sprintf("%d new", n))
		}
	case tabStorage:
		if m.haveSnap && len(m.snap.Disks) > 0 {
			return t.dim.Render(fmt.Sprintf("%.0f%%", mainDisk(m.snap.Disks).Percent))
		}
	case tabAgents:
		if _, pct, ok := m.tightestLimit(); ok {
			return t.dim.Render(fmt.Sprintf("%.0f%%", pct))
		}
	}
	return ""
}

// tabBar draws the tabs on row y of a medium screen, under the page's
// name, as much of their names as the width has room for.
func (m *Model) tabBar(w, y int) string {
	t := m.th
	type cell struct {
		text  string
		width int
		press func(m *Model) tea.Cmd
	}
	build := func(numbered, short bool, gap int) ([]cell, int) {
		var cells []cell
		total := 1
		for _, tb := range tabs {
			name := tb.name
			if short {
				name = tb.short
			}
			num := ""
			if numbered {
				num = tb.key + " "
			}
			text := t.dim.Render(num) + t.subtle.Render(name)
			if tb.id == m.tab {
				text = t.tab.Render(num + name)
			}
			if mark := m.tabMark(tb.id); mark != "" {
				text += " " + mark
			}
			id := tb.id
			c := cell{text, lipgloss.Width(text), func(m *Model) tea.Cmd { return m.switchTab(id) }}
			cells = append(cells, c)
			total += c.width + gap
		}
		return cells, total - gap
	}
	var cells []cell
	gap := 1
	for _, f := range []struct {
		numbered, short bool
		gap             int
	}{{true, false, 3}, {true, false, 2}, {false, false, 2}, {false, true, 2}, {false, true, 1}} {
		got, total := build(f.numbered, f.short, f.gap)
		cells, gap = got, f.gap
		if total <= w-1 {
			break
		}
	}
	line, x := " ", 1
	for i, c := range cells {
		if i > 0 {
			line += strings.Repeat(" ", gap)
			x += gap
		}
		// A tab's target reaches halfway into the gaps beside it.
		m.hits = append(m.hits, hit{x: x - gap/2, y: y, w: c.width + gap/2 + (gap+1)/2, h: 1, click: c.press})
		line += c.text
		x += c.width
	}
	return fit(line, w)
}

// phoneBar is the bottom of a phone: a rule, or the latest message, and
// then the tabs. On a screen that's tall enough each is three rows, for a
// thumb. With something open, what can be done with it is there instead.
func (m *Model) phoneBar(w int) []string {
	t := m.th
	rows := m.footerRows() - 1
	top := m.height - rows
	rule := t.borderText.Render(strings.Repeat("─", w))
	f, flashing := m.flashLine(w, top-1)
	if flashing {
		rule = f
	} else if m.updateVersion != "" && m.modal == nil && m.logs == nil {
		note := " ↑ " + m.updateVersion + " "
		rule = t.borderText.Render(strings.Repeat("─", max(w-lipgloss.Width(note)-2, 0))) + t.infoText.Render(note) + t.borderText.Render("──")
	}
	type cell struct {
		text  string
		on    bool
		press func(m *Model) tea.Cmd
	}
	var cells []cell
	if m.modal != nil || m.logs != nil || m.find != nil {
		for _, h := range m.hints() {
			if h.press != nil {
				cells = append(cells, cell{text: t.navText.Render(h.label), press: h.press})
			}
		}
	} else {
		// The pages, Settings and Find, as in the rail. The names are
		// as long as there's room for, with at least a space between.
		type tabCell struct {
			names []string // longest first
			on    bool
			st    health.Status
			press func(m *Model) tea.Cmd
		}
		var list []tabCell
		for _, tb := range tabs {
			id := tb.id
			names := []string{tb.short}
			switch tb.id {
			case tabSettings:
				names = []string{"Settings", "Set"}
			case tabSystem:
				names = []string{"System", "Sys"}
			}
			list = append(list, tabCell{names: names, on: id == m.tab, st: m.tabStatus(id), press: func(m *Model) tea.Cmd { return m.switchTab(id) }})
		}
		list = append(list, tabCell{names: []string{"Find"}, press: func(m *Model) tea.Cmd { return m.openFind() }})
		pick := func(c tabCell, short int) string { return c.names[min(short, len(c.names)-1)] }
		short := 0
		for ; short < 2; short++ {
			used := 0
			for _, c := range list {
				used += lipgloss.Width(pick(c, short))
			}
			if used+len(list)-1 <= w {
				break
			}
		}
		for _, c := range list {
			style := t.subtle
			if c.st >= health.Warn {
				style = lipgloss.NewStyle().Foreground(t.statusColor(c.st)).Bold(true)
			}
			if c.on {
				style = t.tab.Underline(t.tint == nil)
			}
			cells = append(cells, cell{text: style.Render(pick(c, short)), on: c.on, press: c.press})
		}
	}
	used := 0
	for _, c := range cells {
		used += lipgloss.Width(c.text)
	}
	// What's left over is padding on both sides of every name, so the
	// targets are as wide as the row allows.
	for len(cells) > 1 && used > w {
		used -= lipgloss.Width(cells[len(cells)-1].text)
		cells = cells[:len(cells)-1]
	}
	pad := 0
	extra := 0
	if len(cells) > 0 {
		pad = (w - used) / (2 * len(cells))
		if len(cells) < 4 {
			pad = min(pad, 4)
		}
		extra = (w - used - 2*pad*len(cells)) / 2
	}
	// With no room to pad them, the names still have a space between.
	gap := 0
	if pad == 0 && used+len(cells)-1 <= w {
		gap = 1
		extra = (w - used - len(cells) + 1) / 2
	}
	names := strings.Repeat(" ", extra)
	x := extra
	// The page you're on has a block behind its name, a cell wider on
	// each side; with the room, half a row above and below, which is
	// about as much as a cell is wide, so it looks the same all round.
	from, to := -1, -1
	for i, c := range cells {
		cw := lipgloss.Width(c.text) + 2*pad
		if i < len(cells)-1 && gap > 0 {
			cw++
		}
		side := strings.Repeat(" ", pad)
		name := side + c.text + side
		if c.on {
			from, to = x+pad, x+pad+lipgloss.Width(c.text)
			// With no space beside it, on either side, it's the name alone.
			if (pad > 0 || gap > 0) && from > 0 && to < w {
				from, to = from-1, to+1
			}
		}
		names += fit(name, cw)
		// The row above is the block's top half, so it's part of the
		// target, unless a message is there.
		y, h := top, rows
		if rows >= 2 && !flashing {
			y, h = top-1, rows+1
		}
		m.hits = append(m.hits, hit{x: x, y: y, w: cw, h: h, click: c.press})
		x += cw
	}
	names = fit(names, w)
	blank := strings.Repeat(" ", w)
	if from >= 0 && t.tint != nil {
		names = ansi.Cut(names, 0, from) + on(t.tint, ansi.Cut(names, from, to)) + ansi.Cut(names, to, w)
	}
	half := func(line, edge string) string {
		if from < 0 || t.tint == nil {
			return line
		}
		return ansi.Cut(line, 0, from) + lipgloss.NewStyle().Foreground(t.tint).Render(strings.Repeat(edge, to-from)) + ansi.Cut(line, to, w)
	}
	if rows < 2 {
		return []string{rule, names}
	}
	if flashing {
		// The message has the top half's row, so the block is the one
		// row, the same above and below.
		return []string{rule, names, blank}
	}
	return []string{half(rule, "▄"), names, half(blank, "▀")}
}

// everywhere are the keys that do the same on every page.
var everywhere = map[string]bool{"/": true, "F5": true, "?": true, "q": true}

type hint struct {
	key, label string
	press      func(m *Model) tea.Cmd
}

func (m *Model) hints() []hint {
	switch {
	case m.logs != nil:
		return m.logsHints()
	case m.find != nil:
		return m.findHints()
	case m.modal != nil:
		back := hint{key: "esc", label: "back", press: func(m *Model) tea.Cmd { return m.modalKey("esc") }}
		if m.modal.stage == stageInput {
			return []hint{{key: "⏎", label: m.modal.fix.Label, press: func(m *Model) tea.Cmd { return m.submitInput() }}, {key: "tab", label: "choose"}, {key: "esc", label: "cancel", press: func(m *Model) tea.Cmd { m.leaveInput(); return nil }}}
		}
		if len(m.buttons()) > 1 {
			arrows := "←→"
			if m.modal.rows > 1 {
				arrows = "←→↑↓"
			}
			return []hint{{key: "⏎", label: "press"}, {key: arrows, label: "choose"}, back}
		}
		return []hint{{key: "⏎", label: "press"}, back}
	}
	var out []hint
	out = append(out, hint{key: "⏎", label: "open", press: func(m *Model) tea.Cmd { return m.openSelected() }}, hint{key: m.selectKeys(), label: "select"})
	out = append(out, m.pageHints()...)
	return append(out,
		hint{key: "/", label: "find", press: func(m *Model) tea.Cmd { return m.openFind() }},
		hint{key: "F5", label: "check again", press: func(m *Model) tea.Cmd { return m.refresh() }},
		hint{key: "?", label: "keys", press: func(m *Model) tea.Cmd { return m.openKeys() }},
		hint{key: "q", label: "quit", press: func(m *Model) tea.Cmd { return m.quit() }},
	)
}

// pageHints are the keys that only mean something on the page you're on.
func (m *Model) pageHints() []hint {
	open := func(id string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.openItem(m.tab, id) }
	}
	has := func(id string) bool {
		for _, x := range m.items(m.tab) {
			if x == id {
				return true
			}
		}
		return false
	}
	switch m.tab {
	case tabSystem:
		label := "by memory"
		if m.procs.byMem {
			label = "by CPU"
		}
		return []hint{{key: "s", label: label, press: func(m *Model) tea.Cmd { m.setProcSort(!m.procs.byMem); return nil }}}
	case tabStorage:
		return []hint{{key: "c", label: "free up space", press: open("clean")}}
	case tabNetwork:
		return []hint{{key: "t", label: "speed test", press: open("do:speedtest")}}
	case tabSecurity:
		if id := "do:keyadd:" + m.facts.User; has(id) {
			return []hint{{key: "a", label: "add a key", press: open(id)}}
		}
	case tabSettings:
		var out []hint
		if m.grouped() {
			// A group at a time, with the groups beside it.
			out = append(out, hint{key: "←→", label: "section", press: func(m *Model) tea.Cmd { m.moveGroup(1); return nil }})
		}
		if has("set:test") {
			out = append(out, hint{key: "t", label: "test alert", press: open("set:test")})
		}
		return out
	}
	return nil
}

// flashLine is the latest message, while it's still news. A tap clears it.
func (m *Model) flashLine(w, y int) (string, bool) {
	t := m.th
	f := m.flash
	if f.text == "" || !time.Now().Before(f.until) {
		return "", false
	}
	icon, style := "•", t.subtle
	switch f.kind {
	case flashOK:
		icon, style = "✓", t.okText
	case flashWarn:
		icon, style = "▲", t.warnText
	case flashError:
		icon, style = "✗", t.dangerText
	}
	m.hits = append(m.hits, hit{x: 0, y: y, w: w, h: 1, click: func(m *Model) tea.Cmd { m.flash = flash{}; return nil }})
	return fit(" "+style.Render(icon+" "+f.text), w), true
}

func (m *Model) footer(w int) string {
	t := m.th
	y := m.height - 1
	if line, ok := m.flashLine(w, y); ok {
		return line
	}
	right := ""
	if m.updateVersion != "" && m.modal == nil && m.logs == nil {
		right = t.infoText.Render("↑ "+m.updateVersion) + " "
	}
	if m.wide() {
		right += t.dim.Render(m.now.Format("15:04 MST")) + " "
	}
	room := w - lipgloss.Width(right)
	var b strings.Builder
	x := 0
	if !m.wide() {
		x = 1
		b.WriteString(" ")
	}
	list := m.hints()
	// When they don't all fit, the ones that are the same everywhere give
	// way, all but ? keys, which lists them all.
	width := func(l []hint) int {
		n := 0
		for i, h := range l {
			n += lipgloss.Width(h.key) + 1 + lipgloss.Width(h.label)
			if i > 0 {
				n += 3
			}
		}
		return n
	}
	for x+width(list) > room-1 && len(list) > 1 {
		drop := len(list) - 1
		for i := len(list) - 1; i >= 0; i-- {
			if everywhere[list[i].key] && list[i].key != "?" {
				drop = i
				break
			}
		}
		if list[drop].key == "?" {
			drop--
		}
		if drop < 0 {
			break
		}
		list = append(list[:drop:drop], list[drop+1:]...)
	}
	for i, h := range list {
		text := t.key.Render(h.key) + " " + t.subtle.Render(h.label)
		cell := lipgloss.Width(text)
		gap := 0
		if i > 0 {
			gap = 3
		}
		if x+gap+cell > room-1 {
			break
		}
		b.WriteString(strings.Repeat(" ", gap))
		x += gap
		if h.press != nil {
			m.hits = append(m.hits, hit{x: x, y: y, w: cell, h: 1, click: h.press})
		}
		b.WriteString(text)
		x += cell
	}
	line, ok := spread(b.String(), right, w)
	if !ok {
		line = fit(b.String(), w)
	}
	return line
}
