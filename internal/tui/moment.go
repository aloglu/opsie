package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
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
	halfSpan = span{12 * time.Hour, 5 * time.Minute}
	daySpan  = span{24 * time.Hour, 5 * time.Minute}
	weekSpan = span{7 * 24 * time.Hour, 30 * time.Minute}
	// liveSpan isn't a stretch of what's recorded: it's the latest readings,
	// as many as there's room for.
	liveSpan = span{0, time.Second}
)

// graphRanges are what the graphs of a page can show, as the setting has it.
var graphRanges = []string{"live", "12h", "24h"}

func (s span) steps() int { return int(s.d / s.step) }

// name is what a button that shows it says.
func (s span) name() string {
	switch s {
	case liveSpan:
		return "Live"
	case hourSpan:
		return "Last hour"
	case halfSpan:
		return "Last 12 hours"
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

// span is the stretch the page you're on is about, and moves through. Pages
// without one have no time to move through.
func (m *Model) span() span {
	s := tabs[m.tab].span
	if tabs[m.tab].watched && s == daySpan && m.ranged() == halfSpan {
		return halfSpan
	}
	return s
}

// ranged is the stretch that's chosen for graphs. Only now can be live, and
// a moment from before the last 12 hours is shown in the day.
func (m *Model) ranged() span {
	half, _ := m.window(halfSpan)
	switch g := m.env.Config.Graphs; {
	case g == "24h":
		return daySpan
	case g == "12h" && (m.moment.IsZero() || !m.moment.Before(half)):
		return halfSpan
	case g != "12h" && m.moment.IsZero():
		return liveSpan
	}
	return daySpan
}

// graphSpan is what the page's graphs of readings show.
func (m *Model) graphSpan() span {
	if tabs[m.tab].watched && m.ranged() == liveSpan {
		return liveSpan
	}
	return m.span()
}

// rangeable reports whether the page has graphs that can show another range.
func (m *Model) rangeable() bool { return tabs[m.tab].watched && m.haveDay() }

// nextRange shows the next range in the graphs, of every page. One that
// would look the same here is passed over: Storage has a week or live.
func (m *Model) nextRange() tea.Cmd {
	if !m.rangeable() {
		return nil
	}
	at := max(slices.Index(graphRanges, m.env.Config.Graphs), 0)
	next := graphRanges[(at+1)%len(graphRanges)]
	if tabs[m.tab].span == weekSpan {
		next = "live"
		if at == 0 {
			next = "24h"
		}
	}
	if next == "live" {
		m.moment = time.Time{}
	}
	s, _ := settingFor("graphs")
	return m.saveSetting(health.Fix{Special: "config:set", Args: map[string]string{"key": s.key, "value": next}, Done: s.name() + ": " + s.say(next)})
}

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
	s := m.span()
	from, _ := m.window(s)
	m.travelTo(from.Add(time.Duration(max(step, 0)) * s.step))
}

// travelTo moves the page to a time in what it can show, which may be more
// than its graphs do now.
func (m *Model) travelTo(at time.Time) {
	if !m.timed() {
		return
	}
	id := m.selectedID()
	l := &m.lists[m.tab]
	s := tabs[m.tab].span
	from, to := m.window(s)
	if at = at.Truncate(s.step); at.Before(from) {
		at = from
	}
	if m.moment = at; !at.Before(to.Add(-s.step)) {
		m.moment = time.Time{}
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
	step := m.span().step
	at := m.moment
	if at.IsZero() {
		at = m.now.Truncate(step)
	}
	to, _ := m.window(m.span())
	if later {
		to = m.now
	}
	for _, e := range m.events() {
		t := e.at.Truncate(step)
		if later && t.After(at) {
			to = t
			break
		}
		if !later && t.Before(at) {
			to = t
		}
	}
	m.travelTo(to)
}

// then reports whether something was in the step the page shows, away from
// now.
func (m *Model) then(at time.Time) bool {
	return !m.live() && !at.Before(m.moment) && at.Before(m.moment.Add(m.span().step))
}

// pageMoment is the moment of the page's graphs, with what they show.
func (m *Model) pageMoment() design.Moment {
	out := m.momentIn(m.span())
	if m.rangeable() {
		out.Range = m.graphSpan().name()
	}
	if m.tab == tabNow && m.haveDay() && m.graphSpan().d > 0 {
		out.Marks = m.marksIn(m.span())
	}
	return out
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
	for _, e := range m.events() {
		if m.then(e.at) {
			out.Event = design.Note{Text: e.text, Level: levelOf(e.status)}
		}
	}
	return out
}

// marksIn are where in a span something happened.
func (m *Model) marksIn(s span) []design.Mark {
	from, to := m.spanAt(s)
	var out []design.Mark
	for _, e := range m.events() {
		if at := float64(e.at.Sub(from)) / float64(to.Sub(from)); at >= 0 && at < 1 {
			out = append(out, design.Mark{At: at, Level: levelOf(e.status)})
		}
	}
	return out
}

// hourOf is the time of day as a number, 13.5 at half past one.
func hourOf(at time.Time) float64 {
	at = at.Local()
	return float64(at.Hour()) + float64(at.Minute())/60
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
	every := map[span]time.Duration{hourSpan: 15 * time.Minute, halfSpan: 2 * time.Hour, daySpan: 3 * time.Hour, weekSpan: 24 * time.Hour}[s]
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
	// slow is set for what hardly changes: there's no point in watching it.
	slow bool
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
	// Avoid cloning r.live when recorded history is used.
	var values []float64
	at := r.last
	liveTail := -1.0
	if m.haveDay() && s.d > 0 {
		values, liveTail, at = m.valuesReadOnly(r, s)
		_, end := m.spanAt(s)
		c.Rolling = false
		c.Live = end.After(m.now)
	} else {
		values = []float64(r.live)
		c.Rolling = !r.slow && len(values) > 0
	}
	top := r.top
	if top == 0 {
		for _, v := range values {
			top = max(top, v)
		}
		if liveTail >= 0 {
			top = max(top, liveTail)
		}
		if c.Live {
			top = max(top, r.last) // also away from now, so moving doesn't rescale it
		}
		// So a day of next to nothing doesn't look busy.
		top = max(top, 1024)
		if c.Note == "" {
			c.Note = "top is " + r.show(top)
		}
	}
	c.Hour, c.Hours = hourOf(m.now), 0
	if !c.Rolling && m.haveDay() && s.d > 0 {
		from, _ := m.spanAt(s)
		c.Hour, c.Hours = hourOf(from), s.d.Hours()
	}
	c.Figure, c.Unit = figure(r.show(at))
	c.Warn, c.Bad = r.warn/top, r.crit/top
	switch {
	case r.crit > 0 && at >= r.crit:
		c.Level = design.Bad
	case r.warn > 0 && at >= r.warn:
		c.Level = design.Warn
	}
	c.Values = make([]float64, len(values))
	for i, v := range values {
		c.Values[i] = design.Clamp(v / top)
	}
	if liveTail >= 0 && len(c.Values) > 0 {
		c.Values[len(c.Values)-1] = design.Clamp(liveTail / top)
	}
	c.Now = design.Clamp(r.last / top)
	return c
}

// valuesReadOnly returns the cached (read-only) bucket slice, the live last
// bucket value (>= 0 when live), and the value at the page's moment without
// cloning the slice.
func (m *Model) valuesReadOnly(r reading, s span) (base []float64, liveTail, at float64) {
	samples := r.samples
	from, to := m.spanAt(s)
	n := s.steps()
	hold := max(r.hold, 2)
	if samples == nil {
		samples = m.hist.samples
		if r.id != "" {
			var lastUnix int64
			if len(samples) > 0 {
				lastUnix = samples[len(samples)-1].At.UnixNano()
			}
			key := bucketKey{id: r.id, d: s.d, step: s.step, from: from.Unix(), to: to.Unix(), hold: hold, sampleCount: len(samples), lastSampleUnix: lastUnix}
			if cached, ok := m.hist.buckets[key]; ok && len(cached) == n {
				base = cached
			} else {
				base = bucketValues(samples, from, to, n, hold, r.pick)
				if m.hist.buckets == nil {
					m.hist.buckets = make(map[bucketKey][]float64, 16)
				} else if len(m.hist.buckets) > 64 {
					clear(m.hist.buckets)
				}
				m.hist.buckets[key] = base
			}
		}
	}
	if base == nil {
		base = bucketValues(samples, from, to, n, hold, r.pick)
	}
	if m.live() {
		return base, max(base[n-1], r.last), r.last
	}
	return base, -1, base[min(max(int(m.moment.Sub(from)/s.step), 0), n-1)]
}

// values are the most a reading reached in each step of a span, and what it
// was at the page's moment.
func (m *Model) values(r reading, s span) (values []float64, at float64) {
	base, liveTail, at := m.valuesReadOnly(r, s)
	values = slices.Clone(base)
	if liveTail >= 0 && len(values) > 0 {
		values[len(values)-1] = liveTail
	}
	return values, at
}

func bucketValues(samples []history.Sample, from, to time.Time, n, hold int, pick func(history.Sample) (float64, bool)) []float64 {
	values := make([]float64, n)
	last, gap := 0.0, hold
	for i, b := range history.Buckets(samples, from, to, n, pick) {
		if b.N > 0 {
			last, gap = b.Max, 0
		} else if gap++; gap > hold {
			last = 0
		}
		values[i] = last
	}
	return values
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
