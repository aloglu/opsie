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
// in it, which is now unless you moved. What's open over a page starts at the
// page's moment. Moving through time in it moves only that: the page stays as
// it was, and so does a card behind its details.

// when is a time that's shown.
type when struct {
	// moment is the time, or zero for now, and wide the place in spans of the
	// stretch that going back to it took.
	moment time.Time
	wide   int
	// stay is a chart's window that stays while you move in it.
	stay stay
}

// apart gives what's open a time of its own, before it moves.
func (m *Model) apart() {
	d := m.modal
	if d == nil {
		return
	}
	if m.page == nil {
		page := m.when
		m.page = &page
	}
	if d.was == nil {
		was := m.when
		d.was = &was
	}
}

// rejoin goes back to the time from before you moved in what's open, as you
// leave it.
func (m *Model) rejoin(d *modal) {
	if d.was != nil {
		m.when, d.was = *d.was, nil
	}
}

// uncovered gives the page its own time back once nothing's open over it.
func (m *Model) uncovered() {
	if m.modal == nil && m.page != nil {
		m.when, m.page = *m.page, nil
	}
}

// onPage works something out as the page has it, whatever is open over it.
func onPage[T any](m *Model, make func() T) T {
	if m.modal == nil {
		return make()
	}
	at, d := m.when, m.modal
	if m.modal = nil; m.page != nil {
		m.when = *m.page
	}
	defer func() { m.when, m.modal = at, d }()
	return make()
}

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

// spans are what charts can show, each longer than the one before, and
// graphRanges what the setting calls them.
var (
	spans       = []span{liveSpan, hourSpan, halfSpan, daySpan, weekSpan}
	graphRanges = []string{"live", "1h", "12h", "24h", "7d"}
)

// chosen is the stretch that's chosen for graphs, by its place in spans.
func (m *Model) chosen() int { return max(slices.Index(graphRanges, m.env.Config.Graphs), 0) }

func (s span) steps() int { return int(s.d / s.step) }

// notch is how far ← and → go in it: far enough to get anywhere, and all that
// happened in a notch is told while it's shown, so nothing is passed over.
func (s span) notch() time.Duration {
	if s == daySpan || s == weekSpan {
		return 2 * s.step
	}
	return s.step
}

// middle is a step of it as a part of it, for a chart.
func (s span) middle(step int) float64 { return design.Middle(step, s.steps()) }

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

// ranges reports whether the page is about any stretch you choose. Storage's
// disks hardly change in less than its week.
func (m *Model) ranges() bool { return tabs[m.tab].watched && tabs[m.tab].span != weekSpan }

// span is the stretch the page you're on is about, and moves through. Pages
// without one have no time to move through.
func (m *Model) span() span {
	if !m.ranges() {
		return tabs[m.tab].span
	}
	if s := m.ranged(); s != liveSpan {
		return s
	}
	return hourSpan // where going back from live starts
}

// ranged is the stretch that's shown in graphs.
func (m *Model) ranged() span { return m.rangeOf(m.moment) }

// rangeOf is the stretch graphs show a moment in: the one that's chosen, or
// if that doesn't go back so far, the first that does. Once it's a longer one
// it stays so until you're back at now: a chart doesn't change its scale under
// your hand. Only now can be live.
func (m *Model) rangeOf(at time.Time) span {
	list := spans[m.chosen():]
	if at.IsZero() {
		return list[0]
	}
	if !m.moment.IsZero() && m.wide > m.chosen() {
		list = spans[m.wide:]
	}
	for _, s := range list {
		if from, _ := m.window(s); s != liveSpan && !at.Before(from) {
			return s
		}
	}
	return weekSpan
}

// reach is how far back the page can go.
func (m *Model) reach() span {
	if m.ranges() {
		return weekSpan
	}
	return tabs[m.tab].span
}

// graphSpan is what the page's graphs of readings show.
func (m *Model) graphSpan() span {
	if m.ranges() || tabs[m.tab].watched && m.ranged() == liveSpan {
		return m.ranged()
	}
	return m.span()
}

// rangeable reports whether the page has graphs that can show another range.
func (m *Model) rangeable() bool { return tabs[m.tab].watched && m.haveDay() }

// nextRange shows the next range in the graphs, of every page. Those that
// would look the same here are passed over: Storage has its week, or live.
func (m *Model) nextRange() tea.Cmd {
	if !m.rangeable() {
		return nil
	}
	next := graphRanges[(slices.Index(spans, m.ranged())+1)%len(graphRanges)]
	if !m.ranges() {
		next = "live"
		if m.chosen() == 0 {
			next = "7d"
		}
	}
	if m.wide = 0; next == "live" {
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

func (m *Model) live() bool { return m.moment.IsZero() || !m.timed() }

// toNow goes back to now.
func (m *Model) toNow() { m.travelTo(m.now) }

// notched is the time that many notches of a span back or on.
func (m *Model) notched(s span, by int) time.Time {
	at := m.moment
	if at.IsZero() {
		// What's shown is the reading now. The first step back is to the notch
		// the step before now's is in.
		at = m.now.Truncate(s.step)
		if by < 0 {
			at = at.Add(s.notch() - s.step)
		}
	}
	return at.Truncate(s.notch()).Add(time.Duration(by) * s.notch())
}

// travelTo moves the page to a time in what it can show, which may be more
// than its graphs do now.
func (m *Model) travelTo(at time.Time) { m.travelIn(span{}, at) }

// travelIn is that by a chart of a span, whose steps can be finer than the
// page's: charts in details can be of another stretch.
func (m *Model) travelIn(in span, at time.Time) {
	if !m.timed() {
		return
	}
	m.apart()
	id := m.selectedID()
	l := &m.lists[m.tab]
	if from, _ := m.window(m.reach()); at.Before(from) {
		at = from
	}
	s := m.reach()
	if m.ranges() {
		s = m.rangeOf(at)
		m.wide = slices.Index(spans, s)
	}
	step := s.step
	if in.step > 0 {
		step = min(step, in.step)
	}
	if at = at.Truncate(step); !at.Before(m.now.Truncate(step)) {
		at = time.Time{}
	}
	m.moment = at
	if m.modal != nil {
		return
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

// notchAt is the notch of a span that the moment is in: what's shown away from
// now is of all of it.
func (m *Model) notchAt(s span) (from, to time.Time) {
	from = m.moment.Truncate(s.notch())
	return from, from.Add(s.notch())
}

// then reports whether something was in the notch the page shows, away from
// now.
func (m *Model) then(at time.Time) bool { return m.thenIn(m.span(), at) }

func (m *Model) thenIn(s span, at time.Time) bool {
	if m.live() {
		return false
	}
	from, to := m.notchAt(s)
	return !at.Before(from) && at.Before(to)
}

// thenSteps are the steps of a span's chart, from first to last, that the
// moment's notch has.
func (m *Model) thenSteps(s span) (first, last int) {
	from, _ := m.spanAt(s)
	at, to := m.notchAt(s)
	in := func(t time.Time) int { return min(max(int(t.Sub(from)/s.step), 0), s.steps()-1) }
	return in(at), max(in(at), in(to.Add(-s.step)))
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
	from, _ := m.spanAt(s)
	if m.live() {
		return design.Moment{Live: true, At: 1, When: s.clock(m.now)}
	}
	at := m.moment.Truncate(s.step)
	out := design.Moment{At: s.middle(int(at.Sub(from) / s.step)), When: s.clock(at)}
	found := false
	for _, e := range m.events() {
		// What was in the very step comes before the rest of the notch.
		here := !e.at.Before(at) && e.at.Before(at.Add(s.step))
		if here || !found && m.thenIn(s, e.at) {
			out.Event = design.Note{Text: e.text, Level: levelOf(e.status)}
			found = found || here
		}
	}
	return out
}

// marksIn are where in a span something happened.
func (m *Model) marksIn(s span) []design.Mark {
	from, to := m.spanAt(s)
	var out []design.Mark
	for _, e := range m.events() {
		if !e.at.Before(from) && e.at.Before(to) {
			out = append(out, design.Mark{At: s.middle(int(e.at.Sub(from) / s.step)), Level: levelOf(e.status)})
		}
	}
	return out
}

// hourOf is the time of day as a number, 13.5 at half past one.
func hourOf(at time.Time) float64 {
	at = at.Local()
	return float64(at.Hour()) + float64(at.Minute())/60
}

// chartSpan is the stretch that a tap on a chart is in, and that ← and → go
// through: the page's, or that of what's open, which can be another.
func (m *Model) chartSpan() span {
	if m.modal == nil {
		return m.span()
	}
	if s := m.detailFor(m.modal.key).body.span; s != liveSpan {
		return s
	}
	return hourSpan // as on a page: where going back from live starts
}

// travelAlong goes to a part of the chart that was tapped, 0 to 1. Its end is
// now.
func (m *Model) travelAlong(part float64) {
	s := m.chartSpan()
	if s.d <= 0 {
		return
	}
	if part >= 1 {
		m.toNow()
		return
	}
	from, _ := m.spanAt(s)
	m.keep(s)
	m.travelIn(s, from.Add(time.Duration(min(int(part*float64(s.steps())), s.steps()-1))*s.step))
}

// travelBy goes that many notches back or on. Past the start of the charts
// they show a longer stretch, on a page (see rangeOf) and in what's open.
func (m *Model) travelBy(by int) {
	s := m.chartSpan()
	if s.d <= 0 {
		return
	}
	at := m.notched(s, by)
	if from, _ := m.window(s); m.modal != nil && at.Before(from) && !m.moment.Before(from) == !m.moment.IsZero() {
		can := m.detailFor(m.modal.key).body.can
		i := slices.IndexFunc(can, func(w span) bool { from, _ := m.window(w); return w.d > s.d && !at.Before(from) })
		if i < 0 {
			return // nothing is kept of before that
		}
		if m.modal.span != (span{}) {
			m.modal.span = can[i]
		}
	}
	m.keep(s)
	m.travelIn(s, at)
}

// stay is a window that stays where it is while the moment moves in it.
type stay struct {
	span
	to time.Time
}

// spanAt is a span's window, or for one that's too short to reach the
// page's moment, the one around it. That one stays while you move in it: a
// chart doesn't run away from under a finger.
func (m *Model) spanAt(s span) (from, to time.Time) {
	from, to = m.window(s)
	if m.moment.IsZero() || !m.moment.Before(from) {
		return from, to
	}
	if k := m.stay; k.span == s && m.moment.Before(k.to) && !m.moment.Before(k.to.Add(-s.d)) {
		return k.to.Add(-s.d), k.to
	}
	to = m.moment.Truncate(s.step).Add(s.d / 2).Truncate(s.step)
	return to.Add(-s.d), to
}

// keep has a span's window stay where it is.
func (m *Model) keep(s span) {
	_, to := m.spanAt(s)
	m.stay = stay{s, to}
}

// ticks are the times under a span's charts.
func (m *Model) ticks(s span) []design.Tick {
	if !m.haveDay() || s.d == 0 {
		return nil
	}
	every := map[span]int{hourSpan: 15, halfSpan: 2 * 60, daySpan: 3 * 60, weekSpan: 24 * 60}[s]
	from, to := m.spanAt(s)
	var out []design.Tick
	// The hours on the clock that the server keeps, also on a day that has
	// one more of them, or one less.
	for i := 0; ; i++ {
		at := time.Date(from.Year(), from.Month(), from.Day(), 0, i*every, 0, 0, from.Location())
		if !at.Before(to) {
			break
		}
		if !at.After(from) {
			continue
		}
		text := at.Format("15:04")
		if s == weekSpan {
			text = at.Format("Mon")
		}
		out = append(out, design.Tick{At: s.middle(int(at.Sub(from) / s.step)), Text: text})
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
	// beat is when the latest was read, if not with the server's own.
	beat int64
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
		from, end := m.spanAt(s)
		c.Rolling = false
		c.Live = end.After(m.now)
		c.First = from.Unix() / int64(s.step/time.Second)
	} else {
		values = []float64(r.live)
		c.Rolling = !r.slow && len(values) > 0
		beat := r.beat
		if beat == 0 {
			beat = m.beats.last
		}
		c.First = beat + 1 - int64(len(values))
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
	first, last := m.thenSteps(s)
	return base, -1, slices.Max(base[first : last+1])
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
	from, to := m.spanAt(s)
	avg, high, at, n := peak(samples, from, to, r.pick)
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
