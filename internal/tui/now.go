package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
)

// The Now page: what needs you first, with what can be done about it, then
// the last day, then what's merely worth knowing and what's fine.

// alerts are the results that need looking at, the worst first.
func (m *Model) alerts() []health.Result {
	var out []health.Result
	for _, r := range m.results {
		if r.Status >= health.Warn && !m.snoozed(r) {
			out = append(out, r)
		}
	}
	return out
}

// notes are the results worth knowing about that don't need anything, with
// the warnings that were put off.
func (m *Model) notes() []health.Result {
	var out []health.Result
	for _, r := range m.results {
		if r.Status == health.Info || r.Status == health.Unknown || m.snoozed(r) {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) fine() []health.Result {
	var out []health.Result
	for _, r := range m.results {
		if r.Status == health.OK {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) nowItems() []string {
	var ids []string
	for _, r := range m.alerts() {
		ids = append(ids, r.ID)
	}
	if m.haveSnap {
		for _, r := range m.readings() {
			ids = append(ids, "chart:"+r.id)
		}
	}
	if len(m.events()) > 0 {
		ids = append(ids, "events")
	}
	for _, r := range m.notes() {
		ids = append(ids, r.ID)
	}
	if len(m.fine()) > 0 {
		ids = append(ids, "fine")
	}
	return ids
}

// nowTitle says how things are in a sentence.
func (m *Model) nowTitle() string {
	if !m.haveFacts {
		return "Looking around…"
	}
	switch n := len(m.alerts()); n {
	case 0:
		return "All is well."
	case 1:
		return "One thing needs you."
	case 2:
		return "Two things need you."
	case 3:
		return "Three things need you."
	default:
		return fmt.Sprintf("%d things need you.", n)
	}
}

// nowPage builds the page, letting the charts grow into any spare height.
func (m *Model) nowPage(w, h int) block {
	m.grow = 0
	content := m.nowAt(w)
	if spare := h - content.height(); spare > 0 && w >= mediumFrom {
		if m.grow = min(spare/max(len(m.readings()), 1), 5); m.grow > 0 {
			content = m.nowAt(w)
		}
	}
	return content
}

func (m *Model) nowAt(w int) block {
	selected := m.selectedID()
	blocks := []block{m.alertsBlock(w, selected), m.dayBlock(w, selected)}
	notes, fine := m.notesSection(selected), m.fineSection(selected)
	if w >= mediumFrom {
		blocks = append(blocks, m.row(colGap, split(w, 2, colGap), notes, fine))
	} else {
		blocks = append(blocks, m.cardBlock(notes(w-4), w, 0), m.cardBlock(fine(w-4), w, 0))
	}
	return vstack(w, blocks...)
}

// --- what needs you ---

// alertOn is the alert the keys act on: the selected one, or the first
// while something else is selected.
func (m *Model) alertOn() (health.Result, bool) {
	list := m.alerts()
	if len(list) == 0 {
		return health.Result{}, false
	}
	id := m.selectedID()
	for _, r := range list {
		if r.ID == id {
			return r, true
		}
	}
	return list[0], true
}

func (m *Model) alertSelected() bool {
	r, ok := m.alertOn()
	return ok && m.tab == tabNow && r.ID == m.selectedID()
}

// alertActions are what can be done about the selected alert, the first on
// Enter: its own fixes, its details, and putting it off.
func (m *Model) alertActions() []button {
	r, ok := m.alertOn()
	if !ok {
		return nil
	}
	details := button{label: "Details", key: "w", press: func(m *Model) tea.Cmd { return m.openItem(tabNow, r.ID) }}
	var out []button
	keys := letters(r.Fixes)
	for i, f := range r.Fixes {
		if strings.HasPrefix(f.Special, "tab:") {
			continue // the tabs are right there
		}
		if keys[i] == "w" || keys[i] == "z" || keys[i] == "s" {
			keys[i] = ""
		}
		out = append(out, button{label: f.Label, key: keys[i], danger: f.Danger, calm: len(out) == 0, press: func(m *Model) tea.Cmd {
			m.lists[tabNow].pick(r.ID, m.items(tabNow))
			return m.quickFix(f)
		}})
	}
	if len(out) > 0 {
		out[0].key = "⏎"
		out = slices.Insert(out, 1, details)
	} else {
		details.key = "⏎"
		out = append(out, details)
	}
	if r.Status == health.Warn {
		at := min(2, len(out))
		if m.narrow() {
			at = 1 // a tap anywhere else on it is its details
		}
		out = slices.Insert(out, at, button{label: "Tomorrow", key: "z", press: func(m *Model) tea.Cmd { return m.setSnooze(r.ID, m.now.Add(snoozeFor)) }})
	}
	return out
}

// alertsBlock is a panel for the alert the keys act on, with its buttons,
// and a line for each of the others.
func (m *Model) alertsBlock(w int, selected string) block {
	t := m.th
	b := newBlock(w)
	on, ok := m.alertOn()
	if !ok {
		return b
	}
	inner := w - 4
	for _, r := range m.alerts() {
		id := r.ID
		top := len(b.lines)
		style := lipgloss.NewStyle().Foreground(t.statusColor(r.Status))
		open := func(m *Model) tea.Cmd { return m.openItem(tabNow, id) }
		if r.ID != on.ID {
			line, ok := spread(t.statusIcon(r.Status)+" "+t.bold.Render(r.Title), style.Render(r.Summary), inner)
			if !ok {
				line = fit(t.statusIcon(r.Status)+" "+t.bold.Render(r.Title)+"  "+style.Render(r.Summary), inner)
			}
			b.lines = append(b.lines, fit("  "+line, w))
			b.hits = append(b.hits, hit{x: 0, y: top, w: w, h: 1, id: id, click: open})
			continue
		}
		body := []string{""}
		head, ok := spread(t.statusIcon(r.Status)+" "+t.bold.Render(r.Title), style.Render(r.Summary), inner)
		body = append(body, head)
		if !ok {
			body = append(body, "  "+fit(style.Render(r.Summary), inner-2))
		}
		if len(r.Detail) > 0 {
			most := 2
			if m.narrow() {
				most = 3
			}
			lines := wrap(r.Detail[0], inner-2)
			if len(lines) > most {
				lines = lines[:most]
				lines[most-1] = fit(lines[most-1], inner-3) + "…"
			}
			for _, line := range lines {
				body = append(body, "  "+t.subtle.Render(line))
			}
		}
		body = append(body, "")
		btns := m.alertActions()
		focus := -1
		if id == selected {
			focus = 0
		}
		var btnLines []string
		var spots []btnSpot
		// As many as fit, the likeliest first; the rest are in its details.
		for n := len(btns); n > 0 && btnLines == nil; n-- {
			if m.narrow() && m.height >= tallFrom {
				btnLines, spots = m.thumbButtons(btns[:n], inner-2, focus, 3)
			} else {
				btnLines, spots = m.buttonRow(btns[:n], inner-2, focus)
			}
		}
		at := len(body)
		for _, line := range btnLines {
			body = append(body, "  "+line)
		}
		body = append(body, "")
		b.lines = append(b.lines, t.panel(t.statusColor(r.Status), body, w)...)
		b.hits = append(b.hits, hit{x: 0, y: top, w: w, h: len(body), id: id, click: open})
		for i, sp := range spots {
			b.hits = append(b.hits, hit{x: 4 + sp.x, y: top + at + sp.top, w: sp.w, h: sp.h, click: btns[i].press})
		}
		if id == selected {
			b.focus = [2]int{top, top + len(body)}
		}
	}
	// A line that's selected becomes the panel, so there's always one.
	b.lines = append(b.lines, strings.Repeat(" ", w))
	return b
}

// --- the last day ---

// reading is one of the charts of the last day.
type reading struct {
	// id names it on Now, and item is what it opens elsewhere.
	id, item, name string
	// style is the setting that says how it's drawn.
	style string
	// now is where it is, and under what's said below that.
	now, under string
	pick       func(history.Sample) (float64, bool)
	live       series
	last       float64
	// top is what a full chart stands for, or 0 for the most there's been.
	top  float64
	warn float64
	crit float64
	c    colorT
}

func (m *Model) readings() []reading {
	t, s := m.th, m.snap
	th := m.env.Config.Thresholds
	sum := func(a, b series) series {
		out := make(series, min(len(a), len(b)))
		for i := range out {
			out[i] = a[len(a)-len(out)+i] + b[len(b)-len(out)+i]
		}
		return out
	}
	out := []reading{
		{id: "cpu", name: "CPU", style: "cpu", now: fmt.Sprintf("%.0f%%", s.CPU), live: m.cpu, last: s.CPU, top: 100, warn: 80, crit: 95, c: t.cpu,
			pick: func(h history.Sample) (float64, bool) { return h.CPU, true }},
		{id: "mem", name: "Memory", style: "memory", now: fmt.Sprintf("%.0f%%", s.Mem.Percent), under: human.Bytes(s.Mem.Available) + " free", live: m.mem, last: s.Mem.Percent,
			top: 100, warn: th.MemoryWarn, crit: th.MemoryCrit, c: t.mem,
			pick: func(h history.Sample) (float64, bool) { return h.Mem, true }},
	}
	if s.Net.Ready {
		rate := s.Net.RxRate + s.Net.TxRate
		out = append(out, reading{id: "net", name: "Network", style: "network", now: human.Rate(rate), live: sum(m.rx, m.tx), last: rate, c: t.rx,
			pick: func(h history.Sample) (float64, bool) { return h.Rx + h.Tx, true }})
	}
	if s.IO.Ready && len(s.IO.Devices) > 0 {
		rate := s.IO.ReadRate + s.IO.WriteRate
		out = append(out, reading{id: "io", name: "Disks", style: "disk", now: human.Rate(rate), live: sum(m.rd, m.wr), last: rate, c: t.disk,
			pick: func(h history.Sample) (float64, bool) {
				if len(h.IO) != 2 {
					return 0, false
				}
				return h.IO[0] + h.IO[1], true
			}})
	}
	return out
}

// haveDay reports whether there's a recorded day to draw. Without one the
// charts are of the last few minutes.
func (m *Model) haveDay() bool {
	return len(m.hist.samples) > 0 && m.hist.samples[len(m.hist.samples)-1].At.After(m.now.Add(-24*time.Hour))
}

// dayValues is the most a reading reached in each of n stretches of the
// last day, and the most in all of it. The last stretch is now.
func (m *Model) dayValues(r reading, n int) (values []float64, peak float64) {
	if !m.haveDay() {
		values = append(values, r.live[max(len(r.live)-n, 0):]...)
		for _, v := range values {
			peak = max(peak, v)
		}
		return values, peak
	}
	values = make([]float64, n)
	for i, b := range history.Buckets(m.hist.samples, m.now.Add(-24*time.Hour), m.now, n, r.pick) {
		values[i] = b.Max
	}
	if n > 0 {
		values[n-1] = max(values[n-1], r.last)
	}
	for _, v := range values {
		peak = max(peak, v)
	}
	return values, peak
}

// dayChart draws a reading's last day w cells wide: grey, or the color of
// trouble where it ran high, with now in the accent color.
func (m *Model) dayChart(r reading, w, h int) (lines []string, peak float64) {
	t := m.th
	style := m.chartStyle(r.style)
	if h < 2 {
		style = "bars"
	}
	values, peak := m.dayValues(r, w*perColumn(style))
	top := r.top
	if top == 0 {
		top = max(peak, 1024)
	}
	return t.plotAt(style, values, w, h, top, func(col int, v float64) colorT {
		c := r.c
		if r.warn > 0 {
			c = t.level(c, v, r.warn, r.crit)
		}
		if col == w-1 && sameColor(c, r.c) {
			return t.accent
		}
		return c
	}), peak
}

// dayLabelW is how much of a chart's row its name and figures take.
func dayLabelW(w int) int {
	if w >= mediumFrom {
		return 19
	}
	return 11
}

// dayBlock is the readings over the last day on one axis of time, and what
// happened when.
func (m *Model) dayBlock(w int, selected string) block {
	t := m.th
	if !m.haveSnap {
		b := newBlock(w)
		b.lines = []string{t.heading("The last 24 hours", "", w, false), "  " + t.dim.Render("Sampling…"), ""}
		return b
	}
	title := "The last 24 hours"
	if !m.haveDay() {
		title = "The last few minutes"
	}
	b := m.dayCharts(w, title, "", tabNow, m.readings())
	if events := m.events(); len(events) > 0 {
		labelW := dayLabelW(w)
		top := len(b.lines)
		label := "What happened"
		if w < mediumFrom {
			label = human.Plural(len(events), "event", "events")
		}
		mark := "  "
		if selected == "events" {
			mark = t.accentText.Render("▌") + " "
			b.focus = [2]int{top - 1, top + 1}
		}
		b.lines = append(b.lines, mark+t.subtle.Render(fit(label, labelW-1))+" "+m.eventMarks(events, w-labelW-2, w >= mediumFrom))
		b.hits = append(b.hits, hit{x: 0, y: top, w: w, h: 1, id: "events", click: func(m *Model) tea.Cmd { return m.openItem(tabNow, "events") }})
	}
	b.lines = append(b.lines, "")
	return b
}

// dayCharts draws readings over the last day one above the other, with
// the hours under them.
func (m *Model) dayCharts(w int, title, badge string, tab tabID, list []reading) block {
	t := m.th
	b := newBlock(w)
	selected := m.selectedID()
	if badge != "" {
		badge = t.dim.Render(badge)
	}
	b.lines = append(b.lines, t.heading(title, badge, w, false))
	labelW, rows := dayLabelW(w), 3+m.grow
	if w < mediumFrom {
		rows = 2
	}
	chartW := w - labelW - 2
	last := ""
	for i, r := range list {
		id := r.item
		if id == "" {
			id = "chart:" + r.id
		}
		chart, peak := m.dayChart(r, chartW, rows)
		under := r.under
		if under == "" {
			under = "peak " + human.Rate(peak)
			if r.top > 0 {
				under = fmt.Sprintf("peak %.0f%%", peak)
			}
		}
		now := t.bold
		if r.warn > 0 && r.last >= r.warn {
			now = lipgloss.NewStyle().Foreground(t.level(r.c, r.last, r.warn, r.crit)).Bold(true)
		}
		labels := []string{t.subtle.Render(r.name), now.Render(r.now), t.dim.Render(under)}
		top := len(b.lines)
		for row := range chart {
			label := ""
			if row < len(labels) {
				label = labels[row]
			}
			mark := "  "
			if id == selected {
				mark = t.accentText.Render("▌") + " "
			}
			b.lines = append(b.lines, mark+fit(label, labelW-1)+" "+chart[row])
		}
		h := hit{x: 0, y: top, w: w, h: rows, id: id, click: func(m *Model) tea.Cmd { return m.openItem(tab, id) }}
		if id == last {
			h.id = "" // the pair is one item
		}
		last = id
		b.hits = append(b.hits, h)
		if id == selected {
			if b.focus[0] < 0 {
				b.focus[0] = top
			}
			b.focus[1] = len(b.lines) + 1
		}
		if w >= mediumFrom && i < len(list)-1 {
			b.lines = append(b.lines, "")
		}
	}
	left := strings.Repeat(" ", labelW+2)
	switch {
	case m.haveDay():
		b.lines = append(b.lines, left+m.dayAxis(chartW))
	case m.hist.loading || m.hist.at.IsZero():
		b.lines = append(b.lines, left+t.dim.Render(fit("Reading the last day…", chartW)))
	default:
		for _, line := range wrap("The background checks record a full day of this once they're on.", chartW) {
			b.lines = append(b.lines, left+t.dim.Render(line))
		}
	}
	return b
}

// dayAxis is the hours under the charts of the last day.
func (m *Model) dayAxis(w int) string {
	step, layout := 3, "15:04"
	if w < 60 {
		step, layout = 6, "15"
	}
	line := []rune(strings.Repeat(" ", w))
	from := m.now.Add(-24 * time.Hour)
	// The hours on the clock that the server keeps.
	at := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	for ; at.Before(m.now); at = at.Add(time.Duration(step) * time.Hour) {
		if at.Before(from) {
			continue
		}
		text := []rune(at.Format(layout))
		x := int(at.Sub(from).Hours()/24*float64(w)) - len(text)/2
		if x < 0 || x+len(text) > w-5 {
			continue
		}
		copy(line[x:], text)
	}
	return m.th.dim.Render(string(line[:w-3])) + m.th.bold.Render("now")
}

// --- what happened ---

// event is something that happened in the last day.
type event struct {
	at   time.Time
	text string
	// short is the text under the charts, where there's little room.
	short  string
	status health.Status
}

// events are what happened in the last day, oldest first: backups, what
// was done from opsie, what the checks found, and the CPU being busy.
func (m *Model) events() []event {
	since := m.now.Add(-24 * time.Hour)
	in := func(at time.Time) bool { return at.After(since) && !at.After(m.now.Add(time.Minute)) }
	var out []event

	// A night's backups are one thing that happened.
	runs := slices.Clone(m.watcher.Backups)
	sort.Slice(runs, func(i, j int) bool { return runs[i].At.Before(runs[j].At) })
	for i := 0; i < len(runs); {
		first, ok, failed := runs[i].At, 0, 0
		j := i
		for ; j < len(runs) && runs[j].At.Sub(first) < time.Hour; j++ {
			if runs[j].OK {
				ok++
			} else {
				failed++
			}
		}
		i = j
		if !in(first) {
			continue
		}
		e := event{at: first, text: "Backed up " + human.Plural(ok, "app", "apps"), short: "backups, " + human.Plural(ok, "app", "apps")}
		if failed > 0 {
			e.status = health.Warn
			e.short = human.Plural(failed, "backup", "backups") + " failed"
			e.text = capitalize(e.short)
			if ok > 0 {
				e.text += ", " + fmt.Sprint(ok) + " worked"
			}
		}
		out = append(out, e)
	}
	for _, a := range m.auditList() {
		if !in(a.Time) || a.Unfinished {
			continue
		}
		text := describeAction(a.Entry)
		e := event{at: a.Time, text: text, short: strings.ToLower(text[:min(1, len(text))]) + text[min(1, len(text)):]}
		if a.Result == "failed" {
			e.status = health.Warn
			e.text, e.short = text+": failed", e.short+" failed"
		}
		out = append(out, e)
	}
	for _, h := range m.history {
		if !in(h.At) || (h.Kind != "problem" && h.Kind != "recovered") {
			continue
		}
		e := event{at: h.At, text: h.Line(), short: h.Title, status: h.Status}
		if h.Kind == "recovered" {
			e.text, e.short, e.status = h.Title+": fine again", h.Title+" fine again", health.OK
		}
		out = append(out, e)
	}
	if at, d := m.busiest(since); d >= 5*time.Minute {
		out = append(out, event{at: at, text: "The CPU was busy for " + human.Duration(d), short: "CPU busy for " + human.Duration(d), status: health.Warn})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out
}

// busiest is the longest the CPU was over 80% since a time, and when that
// started.
func (m *Model) busiest(since time.Time) (at time.Time, d time.Duration) {
	var start, last time.Time
	for _, s := range m.hist.samples {
		if s.At.Before(since) {
			continue
		}
		if s.CPU < 80 || (!last.IsZero() && s.At.Sub(last) > 10*time.Minute) {
			start, last = time.Time{}, time.Time{}
		}
		if s.CPU < 80 {
			continue
		}
		if start.IsZero() {
			start = s.At
		}
		last = s.At
		if run := last.Sub(start); run > d {
			at, d = start, run
		}
	}
	return at, d
}

// eventMarks puts a mark under the charts where each event was, with what
// it was when there's room before the next one.
func (m *Model) eventMarks(events []event, w int, named bool) string {
	t := m.th
	var b strings.Builder
	x := 0
	col := func(e event) int {
		return min(max(int(float64(w)*(1-m.now.Sub(e.at).Hours()/24)), 0), w-1)
	}
	for i := 0; i < len(events); i++ {
		e := events[i]
		at := col(e)
		if at < x {
			continue // it's where the last one is
		}
		b.WriteString(strings.Repeat(" ", at-x))
		c := t.accent
		for j := i; j < len(events) && col(events[j]) == at; j++ {
			// The worst of those in one place gives the color.
			if events[j].status >= health.Warn {
				c = t.statusColor(events[j].status)
			}
		}
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render("◆"))
		x = at + 1
		if !named {
			continue
		}
		next := w + 1
		for j := i + 1; j < len(events); j++ {
			if c := col(events[j]); c > at {
				next = c
				break
			}
		}
		if n := lipgloss.Width(e.short); x+1+n < next {
			b.WriteString(" " + t.subtle.Render(e.short))
			x += 1 + n
		}
	}
	return fit(b.String(), w)
}

func (m *Model) eventsDetail(b *detailBuilder) detail {
	t := m.th
	list := m.events()
	for i := len(list) - 1; i >= 0; i-- {
		e := list[i]
		mark := t.accentText.Render("◆")
		if e.status >= health.Warn {
			mark = lipgloss.NewStyle().Foreground(t.statusColor(e.status)).Render("◆")
		}
		b.row(t.dim.Render(e.at.Local().Format("Mon 15:04")) + " " + mark + " " + e.text)
	}
	if len(list) == 0 {
		b.text("Nothing in the last 24 hours.", t.subtle)
	}
	return detail{title: "What happened", headline: headline(t, health.Info, "last 24 hours", ""), body: b.body,
		links: []link{{key: "audit", line: "Everything done from opsie"}}, linksTitle: "More"}
}

// --- the rest ---

func (m *Model) notesSection(selected string) func(inner int) cardSpec {
	return func(inner int) cardSpec {
		t := m.th
		s := section{title: "Worth knowing"}
		list := m.notes()
		if len(list) > 0 {
			s.badge = t.dim.Render(fmt.Sprint(len(list)))
		} else {
			s.intro = []string{t.dim.Render("Nothing right now.")}
			if !m.haveFacts {
				s.intro = []string{t.dim.Render("Running checks…")}
			}
		}
		for _, r := range list {
			left, right := r.Title, t.subtle.Render(r.Summary)
			switch {
			case m.snoozed(r):
				left, right = t.warnText.Render("▲ ")+left, t.dim.Render("until "+m.snooze.until(r.ID).Local().Format("Mon 15:04"))
			case r.Status == health.Unknown:
				left = t.statusIcon(r.Status) + " " + left
			}
			line, ok := spread(left, right, inner)
			if !ok {
				line = fit(left+"  "+right, inner)
			}
			s.entries = append(s.entries, entry{id: r.ID, lines: []string{line}})
		}
		return m.sectionCard(tabNow, s, inner, selected)
	}
}

// fineSection is what's all right, as one sentence that opens the list.
func (m *Model) fineSection(selected string) func(inner int) cardSpec {
	return func(inner int) cardSpec {
		t := m.th
		s := section{title: "Fine"}
		list := m.fine()
		if len(list) == 0 {
			s.intro = []string{t.dim.Render("Nothing checked yet.")}
			return m.sectionCard(tabNow, s, inner, selected)
		}
		s.badge = t.dim.Render(human.Plural(len(list), "check", "checks"))
		var names []string
		for _, r := range list {
			names = append(names, r.Title)
		}
		var lines []string
		for _, line := range wrap(strings.Join(names, ", "), inner) {
			lines = append(lines, fit(t.subtle.Render(line), inner))
		}
		s.entries = []entry{{id: "fine", lines: lines}}
		return m.sectionCard(tabNow, s, inner, selected)
	}
}

// fineDetail is every check that found nothing, each opening what it saw.
func (m *Model) fineDetail(b *detailBuilder) detail {
	t := m.th
	var links []link
	for _, r := range m.fine() {
		line, ok := spread(t.statusIcon(r.Status)+" "+r.Title, t.subtle.Render(r.Summary), b.inner)
		if !ok {
			line = fit(t.statusIcon(r.Status)+" "+r.Title+"  "+t.subtle.Render(r.Summary), b.inner)
		}
		links = append(links, link{key: "result:" + r.ID, line: line})
	}
	b.text("These checks found nothing wrong.", t.subtle)
	return detail{title: "Fine", headline: headline(t, health.OK, human.Plural(len(links), "check", "checks"), ""), body: b.body, links: links, linksTitle: "Checks"}
}
