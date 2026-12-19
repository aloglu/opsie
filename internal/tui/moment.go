package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
)

// The time machine: a page is about a stretch of time, and shows a moment
// in it, which is now unless you moved.

// span is a stretch of time that ends now, drawn in steps that stay where
// they are, so a chart only changes when there's something new in it.
type span struct{ d, step time.Duration }

var (
	hourSpan = span{time.Hour, time.Minute}
	daySpan  = span{24 * time.Hour, 5 * time.Minute}
	weekSpan = span{7 * 24 * time.Hour, 30 * time.Minute}
)

func (s span) steps() int { return int(s.d / s.step) }

// name is what a button that shows it says.
func (s span) name() string {
	switch s {
	case hourSpan:
		return "Last hour"
	case weekSpan:
		return "Last 7 days"
	}
	return "Last 24 hours"
}

// clock writes a time in it: the days of a week need their names.
func (s span) clock(at time.Time) string {
	if s == weekSpan {
		return at.Local().Format("Mon 15:04")
	}
	return at.Local().Format("15:04")
}

// span is the stretch the page you're on is about. Pages without one have
// no time to move through.
func (m *Model) span() span { return tabs[m.tab].span }

// timed reports whether ←→ move through time here. Services is about now:
// there only the details have a day, and those opened from another page at
// another time are of that time.
func (m *Model) timed() bool {
	return m.span().d > 0 && m.haveDay() && (m.tab != tabServices || m.modal != nil)
}

// window is where a span begins and ends. Its last step is the one now is
// in.
func (m *Model) window(s span) (from, to time.Time) {
	to = m.now.Truncate(s.step).Add(s.step)
	return to.Add(-s.d), to
}

// haveDay reports whether there's a recorded day to draw. Without one the
// charts are of the last few minutes.
func (m *Model) haveDay() bool {
	n := len(m.hist.samples)
	return n > 0 && m.hist.samples[n-1].At.After(m.now.Add(-24*time.Hour))
}

// stepOf is the step of the page's span a time is in, kept within it.
func (m *Model) stepOf(at time.Time) int {
	s := m.span()
	if s.d == 0 {
		return 0
	}
	from, _ := m.window(s)
	return min(max(int(at.Sub(from)/s.step), 0), s.steps()-1)
}

// step is the step the page shows: the last one, unless you moved.
func (m *Model) step() int {
	if m.moment.IsZero() || !m.timed() {
		return max(m.lastStep(), 0)
	}
	return m.stepOf(m.moment)
}

func (m *Model) lastStep() int {
	if s := m.span(); s.d > 0 {
		return s.steps() - 1
	}
	return 0
}

func (m *Model) live() bool { return m.step() == m.lastStep() }

// travel moves the page to a step of its span. The last one is now, and
// keeps up with the time.
func (m *Model) travel(step int) {
	if !m.timed() {
		return
	}
	id := m.selectedID()
	l := &m.lists[m.tab]
	m.moment = time.Time{}
	if step = max(step, 0); step < m.lastStep() {
		s := m.span()
		from, _ := m.window(s)
		m.moment = from.Add(time.Duration(step) * s.step)
	}
	// What was behind it changes with the time. The selection stays on the
	// same thing, or if it's gone, on the same line.
	if ids := m.items(m.tab); id != "" && len(ids) > 0 && !slices.Contains(ids, id) {
		l.sel = min(l.sel, len(ids)-1)
		l.id = ids[l.sel]
	}
	m.syncLists()
}

// nextEvent goes to the next thing that happened, or the one before.
func (m *Model) nextEvent(later bool) {
	at := m.step()
	to := 0
	if later {
		to = m.lastStep()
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

// momentIn is the page's moment as charts of a span show it.
func (m *Model) momentIn(s span) design.Moment {
	if !m.haveDay() || s.d == 0 {
		return design.Moment{Live: true, At: 1, When: m.now.Format("15:04"), Fixed: true}
	}
	from, to := m.spanAt(s)
	if m.live() {
		return design.Moment{Live: true, At: 1, When: s.clock(m.now)}
	}
	out := design.Moment{At: design.Clamp(float64(m.moment.Sub(from)) / float64(to.Sub(from))), When: s.clock(m.moment)}
	step := m.step()
	for _, e := range m.events() {
		if m.stepOf(e.at) == step {
			out.Event = design.Note{Text: e.text, Level: levelOf(e.status)}
		}
	}
	return out
}

// spanAt is a span's window, or for one that's too short to reach the
// page's moment, the one around it.
func (m *Model) spanAt(s span) (from, to time.Time) {
	from, to = m.window(s)
	if !m.moment.IsZero() && m.moment.Before(from) {
		to = m.moment.Truncate(s.step).Add(s.d / 2)
		from = to.Add(-s.d)
	}
	return from, to
}

// ticks are the times under a span's charts.
func (m *Model) ticks(s span) []design.Tick {
	if !m.haveDay() || s.d == 0 {
		return nil
	}
	every := map[span]time.Duration{hourSpan: 15 * time.Minute, daySpan: 3 * time.Hour, weekSpan: 24 * time.Hour}[s]
	from, to := m.spanAt(s)
	var out []design.Tick
	// The hours on the clock that the server keeps.
	at := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	for ; at.Before(to); at = at.Add(every) {
		if !at.After(from) {
			continue
		}
		text := at.Format("15:04")
		if s == weekSpan {
			text = at.Format("Mon")
		}
		out = append(out, design.Tick{At: float64(at.Sub(from)) / float64(s.d), Text: text})
	}
	return out
}

// reading is something that's measured all the time, and recorded.
type reading struct {
	id, name string
	kind     design.Kind
	pick     func(history.Sample) (float64, bool)
	// samples is where it's recorded, if not with the server's own.
	samples []history.Sample
	// live is what this window has seen, for when there's no history, and
	// last the latest of it.
	live series
	last float64
	// top is what a full chart stands for, or 0 for the most there's been.
	top, warn, crit float64
	// show writes a value.
	show func(float64) string
	// hold is how many steps without a reading it keeps the last one for,
	// or 0 for two: a minute or two that's missing isn't a fall to nothing.
	hold int
	// note is said under the figure, or if it's "", what the top is.
	note string
	page tabID
}

func percent(v float64) string { return fmt.Sprintf("%.0f%%", v) }

// chart is a reading over a span, with its figure at the page's moment.
func (m *Model) chart(r reading, s span) design.Chart {
	c := design.Chart{Kind: r.kind, Name: r.name, Note: r.note, Ticks: m.ticks(s)}
	if r.page != tabNow {
		c.Page, c.Key = tabs[r.page].name, tabs[r.page].key
	}
	// Without a recorded day it's the last few minutes.
	values := slices.Clone([]float64(r.live))
	at := r.last
	if m.haveDay() && s.d > 0 {
		values, at = m.values(r, s)
	}
	top := r.top
	if top == 0 {
		for _, v := range values {
			top = max(top, v)
		}
		// So a day of next to nothing doesn't look busy.
		top = max(top, 1024)
		if c.Note == "" {
			c.Note = "top is " + r.show(top)
		}
	}
	c.Figure, c.Unit = figure(r.show(at))
	c.Warn, c.Bad = r.warn/top, r.crit/top
	switch {
	case r.crit > 0 && at >= r.crit:
		c.Level = design.Bad
	case r.warn > 0 && at >= r.warn:
		c.Level = design.Warn
	}
	for _, v := range values {
		c.Values = append(c.Values, design.Clamp(v/top))
	}
	return c
}

// values are the most a reading reached in each step of a span, and what it
// was at the page's moment.
func (m *Model) values(r reading, s span) (values []float64, at float64) {
	samples := r.samples
	if samples == nil {
		samples = m.hist.samples
	}
	from, to := m.spanAt(s)
	n := s.steps()
	values = make([]float64, n)
	hold := max(r.hold, 2)
	last, gap := 0.0, hold
	for i, b := range history.Buckets(samples, from, to, n, r.pick) {
		if b.N > 0 {
			last, gap = b.Max, 0
		} else if gap++; gap > hold {
			last = 0
		}
		values[i] = last
	}
	if m.live() {
		values[n-1] = max(values[n-1], r.last)
		return values, r.last
	}
	return values, values[min(max(int(m.moment.Sub(from)/s.step), 0), n-1)]
}

// averages says how a reading was over a span.
func (m *Model) averages(r reading, s span) string {
	samples := r.samples
	if samples == nil {
		samples = m.hist.samples
	}
	from, _ := m.spanAt(s)
	avg, high, at, n := peak(samples, from, r.pick)
	if n == 0 {
		return "nothing recorded"
	}
	return "avg " + r.show(avg) + " · high " + r.show(high) + " " + s.clock(at)
}

// figure parts a reading like "2.3K/s" into its number and its unit.
func figure(s string) (number, unit string) {
	i := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if i < 0 {
		return s, ""
	}
	number, unit = s[:i], strings.TrimSpace(s[i:])
	if unit == "" {
		return number, unit
	}
	// Four digits are too many for a big figure: 1010K/s is 1.0M/s.
	if next := map[byte]string{'K': "M", 'M': "G", 'G': "T"}[unit[0]]; next != "" && len(number) > 3 && !strings.Contains(number, ".") {
		number, unit = "1.0", next+unit[1:]
	}
	return number, unit
}

// readings are the four that sum the server up.
func (m *Model) readings() []reading {
	s := m.snap
	out := []reading{m.cpuReading(), m.memReading()}
	if s.Net.Ready {
		out = append(out, reading{id: "net", name: "Network", kind: design.Network, page: tabNetwork, show: human.Rate,
			live: sumOf(m.rx, m.tx), last: s.Net.RxRate + s.Net.TxRate,
			pick: func(h history.Sample) (float64, bool) { return h.Rx + h.Tx, true }})
	}
	if s.IO.Ready && len(s.IO.Devices) > 0 {
		out = append(out, reading{id: "io", name: "Drive", kind: design.Disk, page: tabStorage, show: human.Rate,
			live: sumOf(m.rd, m.wr), last: s.IO.ReadRate + s.IO.WriteRate,
			pick: func(h history.Sample) (float64, bool) {
				if len(h.IO) != 2 {
					return 0, false
				}
				return h.IO[0] + h.IO[1], true
			}})
	}
	return out
}

func (m *Model) cpuReading() reading {
	return reading{id: "cpu", name: "CPU", kind: design.CPU, page: tabCPU, show: percent, live: m.cpu, last: m.snap.CPU,
		top: 100, warn: 80, crit: 95, note: human.Plural(max(m.snap.Cores, 1), "core", "cores"),
		pick: func(h history.Sample) (float64, bool) { return h.CPU, true }}
}

func (m *Model) memReading() reading {
	th := m.env.Config.Thresholds
	return reading{id: "mem", name: "Memory", kind: design.Memory, page: tabMemory, show: percent, live: m.mem, last: m.snap.Mem.Percent,
		top: 100, warn: th.MemoryWarn, crit: th.MemoryCrit, note: "of " + human.Bytes(m.snap.Mem.Total),
		pick: func(h history.Sample) (float64, bool) { return h.Mem, true }}
}

func sumOf(a, b series) series {
	out := make(series, min(len(a), len(b)))
	for i := range out {
		out[i] = a[len(a)-len(out)+i] + b[len(b)-len(out)+i]
	}
	return out
}

// asItIsNow is the note of a table whose rows have no history, away from
// now.
func (m *Model) asItIsNow(note string) string {
	if m.live() {
		return note
	}
	return "as it is now"
}
