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
	if len(m.alerts()) > 0 {
		ids = append(ids, "attention")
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
	events, notes, fine := m.eventsSection(selected), m.notesSection(selected), m.fineSection(selected)
	blocks = append(blocks, m.cardBlock(events(w-4), w, 0))
	if w >= mediumFrom {
		blocks = append(blocks, m.row(colGap, split(w, 2, colGap), notes, fine))
	} else {
		blocks = append(blocks, m.cardBlock(notes(w-4), w, 0), m.cardBlock(fine(w-4), w, 0))
	}
	return vstack(w, blocks...)
}

// --- what needs you ---

// isAlert reports whether id is one of the things that need you.
func (m *Model) isAlert(id string) bool {
	for _, r := range m.alerts() {
		if r.ID == id {
			return true
		}
	}
	return false
}

// attentionWord says how many things need you.
func attentionWord(n int) string {
	words := []string{"", "One thing", "Two things", "Three things", "Four things", "Five things"}
	if n < len(words) {
		return words[n] + " need" + map[bool]string{true: "s", false: ""}[n == 1] + " you"
	}
	return fmt.Sprintf("%d things need you", n)
}

// alertsBlock is the banner that says what needs you. It's one item, like
// every other: opening it lists them all, worst first.
func (m *Model) alertsBlock(w int, selected string) block {
	t := m.th
	b := newBlock(w)
	list := m.alerts()
	if len(list) == 0 {
		return b
	}
	worst := list[0]
	inner := w - 4
	// The page's title already says how many; the banner says what they
	// are: the worst first, then the rest as far as the line goes.
	see := t.navText.Render("see them ›")
	if len(list) == 1 {
		see = t.navText.Render("see it ›")
	}
	title := t.statusIcon(worst.Status) + " " + t.bold.Render(worst.Title)
	head, ok := spread(title, see, inner)
	if !ok {
		head, _ = spread(fit(title, inner-lipgloss.Width(see)-2), see, inner)
	}
	body := []string{"", head}
	line := t.subtle.Render(worst.Summary)
	if len(list) > 1 {
		line = t.subtle.Render(list[1].Title)
		for i, r := range list[2:] {
			more := fmt.Sprintf(", and %d more", len(list)-2-i)
			next := line + t.subtle.Render(", "+r.Title)
			if lipgloss.Width(next)+lipgloss.Width(more) > inner-2 && i < len(list)-3 {
				line += t.subtle.Render(more)
				break
			}
			line = next
		}
	}
	body = append(body, "  "+fit(line, inner-2), "")
	if selected == "attention" {
		// Selected, it has the selection's bar and band, in the color of
		// the worst of them rather than the accent, so it still says how
		// bad things are.
		for _, line := range body {
			b.lines = append(b.lines, t.solid(t.statusColor(worst.Status), fit("  "+fit(line, w-4)+"  ", w)))
		}
	} else {
		b.lines = append(b.lines, t.panel(t.statusColor(worst.Status), body, w)...)
	}
	b.hits = append(b.hits, hit{x: 0, y: 0, w: w, h: len(body), id: "attention", click: func(m *Model) tea.Cmd { return m.openItem(tabNow, "attention") }})
	if selected == "attention" {
		b.focus = [2]int{0, len(body)}
	}
	b.lines = append(b.lines, strings.Repeat(" ", w))
	return b
}

// attentionDetail is everything that needs you, worst first, each opening
// its own details.
func (m *Model) attentionDetail(b *detailBuilder) detail {
	t := m.th
	list := m.alerts()
	d := detail{title: "Needs you", linksTitle: "Worst first"}
	if len(list) == 0 {
		b.text("Nothing needs you now.", t.subtle)
		d.headline = headline(t, health.OK, "all clear", "")
		d.body = b.body
		return d
	}
	crit := 0
	for _, r := range list {
		if r.Status == health.Crit {
			crit++
		}
	}
	summary := human.Plural(len(list), "thing", "things")
	if crit > 0 {
		summary = human.Plural(crit, "problem", "problems")
		if n := len(list) - crit; n > 0 {
			summary += ", " + human.Plural(n, "warning", "warnings")
		}
	}
	d.headline = headline(t, list[0].Status, statusWord(list[0].Status), summary)
	b.text("Warnings can be put off until tomorrow; problems can't.", t.subtle)
	d.body = b.body
	for _, r := range list {
		left := t.statusIcon(r.Status) + " " + t.bold.Render(r.Title)
		line, ok := spread(left, lipgloss.NewStyle().Foreground(t.statusColor(r.Status)).Render(r.Summary), b.links())
		if !ok {
			line = fit(left, b.links())
		}
		d.links = append(d.links, link{key: "result:" + r.ID, line: line})
	}
	return d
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
		{id: "cpu", name: "CPU", style: "cpu", now: fmt.Sprintf("%.0f%%", s.CPU), live: m.cpu, last: s.CPU, top: 100, warn: 80, crit: 95, c: t.primary,
			pick: func(h history.Sample) (float64, bool) { return h.CPU, true }},
		{id: "mem", name: "Memory", style: "memory", now: fmt.Sprintf("%.0f%%", s.Mem.Percent), under: human.Bytes(s.Mem.Available) + " free", live: m.mem, last: s.Mem.Percent,
			top: 100, warn: th.MemoryWarn, crit: th.MemoryCrit, c: t.primary,
			pick: func(h history.Sample) (float64, bool) { return h.Mem, true }},
	}
	if s.Net.Ready {
		rate := s.Net.RxRate + s.Net.TxRate
		out = append(out, reading{id: "net", name: "Network", style: "network", now: human.Rate(rate), live: sum(m.rx, m.tx), last: rate, c: t.primary,
			pick: func(h history.Sample) (float64, bool) { return h.Rx + h.Tx, true }})
	}
	if s.IO.Ready && len(s.IO.Devices) > 0 {
		rate := s.IO.ReadRate + s.IO.WriteRate
		out = append(out, reading{id: "io", name: "Disks", style: "disk", now: human.Rate(rate), live: sum(m.rd, m.wr), last: rate, c: t.primary,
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

// dayChart draws a reading's last day w cells wide, in the color of
// trouble where it went past its warning.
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
		if r.warn > 0 {
			return t.rangeColor(v, r.warn, r.crit)
		}
		return r.c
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
	// Each reading opens, so its first row ends in a ›.
	chartW := w - labelW - 4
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
			now = lipgloss.NewStyle().Foreground(t.levelColor(r.last, r.warn, r.crit)).Bold(true)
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
			end := "  "
			if row == 0 && id != last {
				end = " " + t.opens()
			}
			b.lines = append(b.lines, mark+fit(label, labelW-1)+" "+chart[row]+end)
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
	at     time.Time
	text   string
	status health.Status
	// run is the kept run it is, which opens with its steps; 0 if none.
	run int64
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
		e := event{at: first, text: "Backed up " + human.Plural(ok, "app", "apps")}
		if failed > 0 {
			e.status = health.Warn
			e.text = capitalize(human.Plural(failed, "backup", "backups") + " failed")
			if ok > 0 {
				e.text += ", " + fmt.Sprint(ok) + " worked"
			}
		}
		out = append(out, e)
	}
	// Actions done from here are runs, with their steps; the audit lines
	// they wrote are part of them.
	m.loadRuns()
	var windows [][2]time.Time
	for _, r := range m.runs {
		windows = append(windows, [2]time.Time{r.Started.Add(-2 * time.Second), r.Ended.Add(2 * time.Second)})
		if !in(r.Ended) {
			continue
		}
		e := event{at: r.Started, text: r.Done, run: r.ID}
		switch r.State {
		case "failed":
			e.status, e.text = health.Warn, r.Title+": failed"
		case "stopped":
			e.text = r.Title + ": stopped"
		default:
			if r.Partly {
				e.status = health.Warn
			}
		}
		out = append(out, e)
	}
	inRun := func(at time.Time) bool {
		for _, w := range windows {
			if !at.Before(w[0]) && !at.After(w[1]) {
				return true
			}
		}
		return false
	}
	for _, a := range m.auditList() {
		if !in(a.Time) || a.Unfinished || inRun(a.Time) {
			continue
		}
		text := describeAction(a.Entry)
		e := event{at: a.Time, text: text}
		if a.Result == "failed" {
			e.status = health.Warn
			e.text = text + ": failed"
		}
		out = append(out, e)
	}
	for _, h := range m.history {
		if !in(h.At) || (h.Kind != "problem" && h.Kind != "recovered") {
			continue
		}
		e := event{at: h.At, text: h.Line(), status: h.Status}
		if h.Kind == "recovered" {
			e.text, e.status = h.Title+": fine again", health.OK
		}
		out = append(out, e)
	}
	if at, d := m.busiest(since); d >= 5*time.Minute {
		out = append(out, event{at: at, text: "The CPU was busy for " + human.Duration(d), status: health.Warn})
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

func (m *Model) eventsDetail(b *detailBuilder) detail {
	t := m.th
	list := m.events()
	var links []link
	for i := len(list) - 1; i >= 0; i-- {
		e := list[i]
		if e.run != 0 {
			// A run opens with its steps and what it printed.
			mark := t.okText.Render("✓")
			if e.status >= health.Warn {
				mark = lipgloss.NewStyle().Foreground(t.statusColor(e.status)).Render("✗")
			}
			links = append(links, link{key: runKey(e.run), line: t.dim.Render(e.at.Local().Format("Mon 15:04")) + " " + mark + " " + e.text})
			continue
		}
		mark := t.accentText.Render("◆")
		if e.status >= health.Warn {
			mark = lipgloss.NewStyle().Foreground(t.statusColor(e.status)).Render("◆")
		}
		b.row(t.dim.Render(e.at.Local().Format("Mon 15:04")) + " " + mark + " " + e.text)
	}
	if len(list) == 0 {
		b.text("Nothing in the last 24 hours.", t.subtle)
	}
	title := "More"
	if len(links) > 0 {
		title = "Done from opsie"
	}
	links = append(links, link{key: "audit", line: "Everything done from opsie"})
	return detail{title: "What happened", headline: headline(t, health.Info, "last 24 hours", ""), body: b.body,
		links: links, linksTitle: title}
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

// eventsLines is how many of the last day's events the section shows,
// newest first; the rest are a tap away.
const eventsLines = 3

// eventsSection is what happened in the last day, as one item that opens
// all of it.
func (m *Model) eventsSection(selected string) func(inner int) cardSpec {
	return func(inner int) cardSpec {
		t := m.th
		s := section{title: "What happened"}
		list := m.events()
		if len(list) == 0 {
			s.intro = []string{t.dim.Render("Nothing in the last 24 hours.")}
			return m.sectionCard(tabNow, s, inner, selected)
		}
		s.badge = t.dim.Render(human.Plural(len(list), "event", "events"))
		var lines []string
		for i := len(list) - 1; i >= 0 && len(lines) < eventsLines; i-- {
			e := list[i]
			text := e.text
			if e.status >= health.Warn {
				text = lipgloss.NewStyle().Foreground(t.statusColor(e.status)).Render(text)
			}
			lines = append(lines, fit(t.dim.Render(e.at.Local().Format("Mon 15:04"))+"  "+text, inner))
		}
		if more := len(list) - len(lines); more > 0 {
			lines = append(lines, fit(t.subtle.Render(fmt.Sprintf("and %d more", more)), inner))
		}
		s.entries = []entry{{id: "events", lines: lines}}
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
		line, ok := spread(t.statusIcon(r.Status)+" "+r.Title, t.subtle.Render(r.Summary), b.links())
		if !ok {
			line = fit(t.statusIcon(r.Status)+" "+r.Title+"  "+t.subtle.Render(r.Summary), b.links())
		}
		links = append(links, link{key: "result:" + r.ID, line: line})
	}
	b.text("These checks found nothing wrong.", t.subtle)
	return detail{title: "Fine", headline: headline(t, health.OK, human.Plural(len(links), "check", "checks"), ""), body: b.body, links: links, linksTitle: "Checks"}
}
