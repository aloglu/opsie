package tui

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
)

type histState struct {
	samples []history.Sample
	// apps is each app's CPU over the last day.
	apps    []history.AppSample
	at      time.Time
	loading bool
	err     string
}

type histMsg struct {
	samples []history.Sample
	apps    []history.AppSample
	err     error
}

// historyDir is where the background checks record. A development build has
// none of its own running, so OPSIE_HISTORY points it at another copy's.
func (m *Model) historyDir() string {
	if dir := os.Getenv("OPSIE_HISTORY"); m.env.Dev && dir != "" {
		return dir
	}
	return m.env.Paths.Service
}

// loadHistory reads what the background checks recorded, at most once a
// minute.
func (m *Model) loadHistory() tea.Cmd {
	if m.hist.loading || (!m.hist.at.IsZero() && time.Since(m.hist.at) < time.Minute) {
		return nil
	}
	m.hist.loading = true
	dir := m.historyDir()
	return func() tea.Msg {
		s, err := history.Read(dir, time.Now().Add(-7*24*time.Hour))
		apps, _ := history.ReadApps(dir, time.Now().Add(-24*time.Hour))
		return histMsg{samples: s, apps: apps, err: err}
	}
}

func (m *Model) histUpdated(msg histMsg) {
	m.hist = histState{samples: msg.samples, apps: msg.apps, at: time.Now()}
	// No file yet is no history yet, not a failure.
	if msg.err != nil && !errors.Is(msg.err, fs.ErrNotExist) {
		m.hist.err = msg.err.Error()
	}
}

// historyKind says which chart a modal shows, or "".
func historyKind(key string) string {
	switch {
	case key == "result:load":
		return "cpu"
	case key == "result:memory":
		return "mem"
	case key == "result:swap":
		return "swap"
	case strings.HasPrefix(key, "result:disk:"):
		return "disk:" + strings.TrimPrefix(key, "result:disk:")
	case strings.HasPrefix(key, "vol:"):
		return "disk:" + strings.TrimPrefix(key, "vol:")
	case key == "history:net":
		return "net"
	case key == "history:io":
		return "io"
	}
	return ""
}

type chartLine struct {
	label string
	pick  func(history.Sample) (float64, bool)
	color func(v float64) colorT
	// rate values are bytes per second; the others are percentages.
	rate bool
	// show writes a value; scale, when set, picks the chart's top from
	// its highest value.
	show  func(float64) string
	scale func(high float64) float64
	// live is what this window has seen, for when there's no history.
	live series
}

func (m *Model) chartLines(kind string) []chartLine {
	lines := m.kindLines(kind)
	for i := range lines {
		if lines[i].rate {
			lines[i].show = human.Rate
		} else {
			lines[i].show = func(v float64) string { return fmt.Sprintf("%.0f%%", v) }
		}
	}
	return lines
}

func (m *Model) kindLines(kind string) []chartLine {
	t := m.th
	th := m.env.Config.Thresholds
	pct := func(warn, crit float64) func(float64) colorT {
		return func(v float64) colorT { return t.rangeColor(v, warn, crit) }
	}
	switch {
	case kind == "cpu":
		return []chartLine{{label: "CPU", pick: func(s history.Sample) (float64, bool) { return s.CPU, true }, color: pct(80, 95), live: m.cpu}}
	case kind == "mem":
		return []chartLine{{label: "Memory", pick: func(s history.Sample) (float64, bool) { return s.Mem, true }, color: pct(th.MemoryWarn, th.MemoryCrit), live: m.mem}}
	case kind == "swap":
		return []chartLine{{label: "Swap", pick: func(s history.Sample) (float64, bool) { return s.Swap, true }, color: pct(th.SwapWarn, 101), live: m.swap}}
	case strings.HasPrefix(kind, "disk:"):
		mount := strings.TrimPrefix(kind, "disk:")
		return []chartLine{{label: "Disk " + mount, pick: func(s history.Sample) (float64, bool) {
			v, ok := s.Disks[mount]
			return v, ok
		}, color: pct(th.DiskWarn, th.DiskCrit)}}
	case kind == "net":
		in, out := t.primary, t.secondary
		return []chartLine{
			{label: "In", pick: func(s history.Sample) (float64, bool) { return s.Rx, true }, color: func(float64) colorT { return in }, rate: true, live: m.rx},
			{label: "Out", pick: func(s history.Sample) (float64, bool) { return s.Tx, true }, color: func(float64) colorT { return out }, rate: true, live: m.tx},
		}
	case kind == "io":
		// Samples from before this was recorded have nothing to show.
		side := func(i int) func(history.Sample) (float64, bool) {
			return func(s history.Sample) (float64, bool) {
				if len(s.IO) != 2 {
					return 0, false
				}
				return s.IO[i], true
			}
		}
		rd, wr := t.primary, t.secondary
		return []chartLine{
			{label: "Read", pick: side(0), color: func(float64) colorT { return rd }, rate: true, live: m.rd},
			{label: "Written", pick: side(1), color: func(float64) colorT { return wr }, rate: true, live: m.wr},
		}
	}
	return nil
}

// historyCharts draws a reading's last hour, day and week, from what the
// background checks recorded. Before there's any, it draws what this
// window has seen and returns the button that turns the checks on.
func (m *Model) historyCharts(kind string, b *detailBuilder) []health.Fix {
	t := m.th
	lines := m.chartLines(kind)
	if len(lines) == 0 {
		return nil
	}
	h := m.hist
	switch {
	case h.at.IsZero() || h.loading:
		b.text("Reading the history…", t.dim)
		return nil
	case h.err != "":
		b.text("Couldn't read the history: "+h.err, t.subtle)
		return nil
	case len(h.samples) == 0:
		return m.sinceOpened(kind, lines, b)
	}
	style := m.chartStyle(chartReading(kind))
	rows := 4
	if len(lines) == 1 && m.width >= wideFrom {
		rows = 6
	}
	for _, span := range chartSpans {
		from := m.now.Add(-span.d)
		b.para = true
		if len(lines) > 1 {
			b.row(t.bold.Render(span.name))
		}
		for _, l := range lines {
			name := span.name
			if len(lines) > 1 {
				name = "  " + l.label
			}
			m.spanChart(b, h.samples, from, span, l, name, style, rows)
		}
	}
	if kind == "cpu" {
		m.cpuBusiest(b, lines[0])
	}
	return nil
}

// chartSpan is a stretch of history a detail charts.
type chartSpan struct {
	name string
	d    time.Duration
	// tick is how far apart the time axis marks go.
	tick time.Duration
}

var chartSpans = []chartSpan{
	{"Last hour", time.Hour, 15 * time.Minute},
	{"Last 24 hours", 24 * time.Hour, 6 * time.Hour},
	{"Last 7 days", 7 * 24 * time.Hour, 24 * time.Hour},
}

// chartReading is the Settings name for how a kind of chart is drawn.
func chartReading(kind string) string {
	switch {
	case kind == "cpu":
		return "cpu"
	case kind == "net":
		return "network"
	case kind == "io", strings.HasPrefix(kind, "disk:"):
		return "disk"
	}
	return "memory"
}

// yWidth is the column of scale labels at a chart's left.
const yWidth = 7

// spanChart draws one line over one span: its name and figures, then the
// chart with its scale on the left and the time along the bottom.
func (m *Model) spanChart(b *detailBuilder, samples []history.Sample, from time.Time, span chartSpan, l chartLine, name, style string, rows int) {
	t := m.th
	w := b.inner
	avg, high, at, n := peak(samples, from, l.pick)
	if n == 0 {
		b.row(t.bold.Render(name) + t.dim.Render(" · nothing recorded"))
		return
	}
	when := at.Local().Format("15:04")
	if span.d > 24*time.Hour {
		when = at.Local().Format("Mon 15:04")
	}
	figures := "avg " + l.show(avg) + " · high " + l.show(high)
	head := t.bold.Render(name)
	switch full := figures + " at " + when; {
	case lipgloss.Width(head)+2+len(full) <= w:
		head, _ = spread(head, t.subtle.Render(full), w)
	case lipgloss.Width(head)+2+len(figures) <= w:
		head, _ = spread(head, t.subtle.Render(figures), w)
	default:
		b.line(head)
		head = t.subtle.Render(full)
	}
	b.line(head)

	base, top := 0.0, 100.0
	if l.scale != nil {
		top = l.scale(high)
	} else if l.rate {
		top = max(high, 1024)
	} else {
		low, _, _, _ := history.Stats(samples, from, l.pick)
		base, top = zoom(low, high)
	}
	pw := max(w-yWidth, 8)
	buckets := history.Buckets(samples, from, m.now, pw*perColumn(style), l.pick)
	values := make([]float64, len(buckets))
	// A chart wider than its span has minutes holds each minute over
	// the columns until the next, rather than leaving gaps; a longer gap
	// is the record missing.
	hold := int(math.Ceil(2 * time.Minute.Seconds() / (span.d.Seconds() / float64(max(len(buckets), 1)))))
	last, since := 0.0, hold
	for i, bk := range buckets {
		switch {
		case bk.N > 0:
			last, since = max(bk.Max-base, 0.01), 0
			values[i] = last
		case since < hold:
			since++
			values[i] = last
		}
	}
	color := func(v float64) colorT { return l.color(v + base) }
	plot := t.plot(style, values, pw, rows, top-base, color)
	for i, line := range plot {
		label := ""
		switch {
		case i == 0:
			label = l.show(top)
		case i == len(plot)-1 && !l.rate && l.scale == nil:
			label = l.show(base)
		}
		b.body = append(b.body, t.dim.Render(fmt.Sprintf("%*s ", yWidth-1, fit(label, yWidth-1)))+line)
	}
	rule, marks := m.timeAxis(from, span, pw)
	pad := strings.Repeat(" ", yWidth)
	b.body = append(b.body, pad+t.borderText.Render(rule), pad+t.dim.Render(marks))
	b.para = true
}

// timeAxis is the rule under a chart, with a mark at each round time, and
// the times under it, ending in "now".
func (m *Model) timeAxis(from time.Time, span chartSpan, w int) (rule, marks string) {
	r := []rune(strings.Repeat("─", w))
	labels := []rune(strings.Repeat(" ", w))
	end := w - len("now")
	copy(labels[end:], []rune("now"))
	local := from.Local()
	tick := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	for tick.Before(local) {
		tick = tick.Add(span.tick)
	}
	free := 0
	for ; tick.Before(m.now); tick = tick.Add(span.tick) {
		x := int(float64(w) * float64(tick.Sub(from)) / float64(span.d))
		if x < 0 || x >= w {
			continue
		}
		r[x] = '┬'
		text := tick.Format("15:04")
		if span.d > 24*time.Hour {
			text = tick.Format("Mon")
		}
		// The time sits centred under its mark.
		at := max(x-len(text)/2, 0)
		if at >= free && at+len(text) < end-1 {
			copy(labels[at:], []rune(text))
			free = at + len(text) + 1
		}
	}
	return string(r), string(labels)
}

// peak is a line's average since from, and its highest value and when.
func peak(samples []history.Sample, from time.Time, pick func(history.Sample) (float64, bool)) (avg, high float64, at time.Time, n int) {
	sum := 0.0
	for _, s := range samples {
		if s.At.Before(from) {
			continue
		}
		v, ok := pick(s)
		if !ok {
			continue
		}
		if n == 0 || v > high {
			high, at = v, s.At
		}
		sum += v
		n++
	}
	if n > 0 {
		avg = sum / float64(n)
	}
	return avg, high, at, n
}

// busyRun is a stretch of minutes the CPU spent at 80% or more.
type busyRun struct {
	from time.Time
	d    time.Duration
	high float64
}

// busyRuns are the longest stretches at or above level since from, longest
// first. A gap in the record ends a stretch.
func busyRuns(samples []history.Sample, from time.Time, level float64, pick func(history.Sample) (float64, bool)) []busyRun {
	var runs []busyRun
	var cur *busyRun
	var last time.Time
	for _, s := range samples {
		if s.At.Before(from) {
			continue
		}
		v, ok := pick(s)
		if !ok || v < level || (cur != nil && s.At.Sub(last) > 3*time.Minute) {
			cur = nil
		}
		if ok && v >= level {
			if cur == nil {
				runs = append(runs, busyRun{from: s.At})
				cur = &runs[len(runs)-1]
			}
			cur.d = s.At.Sub(cur.from) + time.Minute
			cur.high = max(cur.high, v)
		}
		last = s.At
	}
	sort.SliceStable(runs, func(i, j int) bool {
		if runs[i].d != runs[j].d {
			return runs[i].d > runs[j].d
		}
		return runs[i].high > runs[j].high
	})
	return runs
}

// cpuBusiest lists when the CPU worked hardest for longest.
func (m *Model) cpuBusiest(b *detailBuilder, l chartLine) {
	t := m.th
	b.para = true
	b.line(t.heading("Busiest", t.subtle.Render("last 7 days"), b.inner, false))
	runs := busyRuns(m.hist.samples, m.now.Add(-7*24*time.Hour), 80, l.pick)
	if len(runs) == 0 {
		b.row(t.subtle.Render("It didn't reach 80% in that time."))
		return
	}
	for _, r := range runs[:min(len(runs), 3)] {
		b.row("  " + t.subtle.Render(r.from.Local().Format("Mon 15:04")) + "  " + fmt.Sprintf("%.0f%% for %s", r.high, human.Duration(r.d)))
	}
}

// sinceOpened charts what this window has seen, for a reading with no
// history yet, and offers to turn the background checks on.
func (m *Model) sinceOpened(kind string, lines []chartLine, b *detailBuilder) []health.Fix {
	t := m.th
	w := b.inner
	pw := max(w-yWidth, 8)
	style := m.chartStyle(chartReading(kind))
	every := m.refreshEvery()
	for _, l := range lines {
		if len(l.live) == 0 {
			continue
		}
		name := "Since you opened opsie"
		if len(lines) > 1 {
			name = l.label + ", since you opened opsie"
		}
		b.para = true
		head, _ := spread(t.bold.Render(name), t.subtle.Render(human.Duration(time.Duration(len(l.live))*every)), w)
		b.line(head)
		n := pw * perColumn(style)
		live := l.live[max(len(l.live)-n, 0):]
		// The chart fills from the right; what's left of it is before
		// opsie opened.
		values := make([]float64, len(live))
		top := 100.0
		if l.rate {
			top = 1024
			for _, v := range live {
				top = max(top, v)
			}
		}
		for i, v := range live {
			values[i] = max(v, 0.01)
		}
		plot := t.plot(style, values, pw, 4, top, l.color)
		for i, line := range plot {
			label := ""
			switch {
			case i == 0:
				label = l.show(top)
			case i == len(plot)-1 && !l.rate:
				label = l.show(0)
			}
			b.body = append(b.body, t.dim.Render(fmt.Sprintf("%*s ", yWidth-1, fit(label, yWidth-1)))+line)
		}
		pad := strings.Repeat(" ", yWidth)
		ago := human.Duration(time.Duration(len(live))*every) + " ago"
		marks, _ := spread(ago, "now", pw)
		b.body = append(b.body, pad+t.borderText.Render(strings.Repeat("─", pw)), pad+t.dim.Render(marks))
	}
	note := "There's no history further back: the background checks keep 8 days of it, once they're on."
	if m.env.Dev {
		note = "There's no history further back. In a development build it's recorded while `make daemon` runs."
	}
	b.text(note, t.subtle)
	for _, r := range m.results {
		if r.ID != "watcher" {
			continue
		}
		for _, f := range r.Fixes {
			if f.Op == "service.install" {
				f.Label = "Turn on background checks"
				return []health.Fix{f}
			}
		}
	}
	return nil
}

// appCPU charts an app's last day of CPU, as Docker counts it, where 100%
// is one core: the unit the rest of Apps uses.
func (m *Model) appCPU(app string, b *detailBuilder) {
	t := m.th
	h := m.hist
	if h.at.IsZero() {
		return
	}
	b.para = true
	samples := history.AppSamples(h.apps, app)
	span := chartSpans[1]
	from := m.now.Add(-span.d)
	pick := func(s history.Sample) (float64, bool) { return s.CPU, true }
	if _, _, _, n := history.Stats(samples, from, pick); n == 0 {
		note := "CPU, 24 hours: recorded while the background checks are on."
		if len(h.apps) > 0 {
			note = "CPU, 24 hours: it hasn't run in that time."
		}
		b.text(note, t.dim)
		return
	}
	cores := float64(max(m.snap.Cores, 1))
	// The top is a round figure over its busiest minute, so an app that
	// never gets near a whole core still shows its shape.
	l := chartLine{label: "CPU", pick: pick, scale: niceTop, show: cpuPct,
		color: func(v float64) colorT { return t.rangeColor(v/cores, 80, 95) }}
	m.spanChart(b, samples, from, span, l, "CPU, 24 hours", m.chartStyle("cpu"), 4)
}

// cpuPct is a CPU figure with a decimal when it's small.
func cpuPct(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1f%%", v)
	}
	return fmt.Sprintf("%.0f%%", v)
}

// niceTop is a round figure at or above v: 56 becomes 60, 0.43 becomes
// 0.45, and nothing at all becomes 1.
func niceTop(v float64) float64 {
	if v <= 0 {
		return 1
	}
	step := math.Pow(10, math.Floor(math.Log10(v))) / 2
	return math.Ceil(v/step) * step
}

func (m *Model) netHistoryDetail(b *detailBuilder) detail {
	t := m.th
	n := m.snap.Net
	if n.Ready {
		b.kv("Now", "↓ "+human.Rate(n.RxRate)+"  ↑ "+human.Rate(n.TxRate))
		b.kv("Since boot", "↓ "+human.Bytes(n.RxTotal)+"  ↑ "+human.Bytes(n.TxTotal))
	}
	fixes := m.historyCharts("net", b)
	return detail{title: "Network", headline: headline(t, health.Info, "traffic", strings.Join(n.Interfaces, " ")), body: b.body, fixes: fixes}
}

func (m *Model) ioHistoryDetail(b *detailBuilder) detail {
	t := m.th
	io := m.snap.IO
	if io.Ready {
		b.kv("Now", "read "+human.Rate(io.ReadRate)+" · written "+human.Rate(io.WriteRate))
		b.kv("Busy", fmt.Sprintf("%.0f%% of the time", io.Busy))
	}
	b.kv("Since boot", "read "+human.Bytes(io.ReadTotal)+" · written "+human.Bytes(io.WriteTotal))
	b.text("Busy: how often the busiest disk had work waiting. Near 100% for long, everything waits on it.", t.dim)
	fixes := m.historyCharts("io", b)
	return detail{title: "Disk activity", headline: headline(t, health.Info, "activity", strings.Join(io.Devices, " ")), body: b.body, fixes: fixes}
}

// zoom picks the range a percentage chart shows: all of 0–100 when the
// values move a lot, or a closer band around them when they don't, so a
// disk creeping from 70% to 80% visibly climbs.
func zoom(low, high float64) (base, top float64) {
	if high-low >= 40 {
		return 0, 100
	}
	base = math.Max(0, math.Floor((low-5)/10)*10)
	top = math.Min(100, math.Ceil((high+5)/10)*10)
	if top-base < 20 {
		top = math.Min(100, base+20)
		base = top - 20
	}
	return base, top
}
