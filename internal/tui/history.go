package tui

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
)

type bucketKey struct {
	id             string
	d, step        time.Duration
	from, to       int64
	hold           int
	sampleCount    int
	lastSampleUnix int64
}

type busiestCache struct {
	sinceMin    int64
	sampleCount int
	at          time.Time
	d           time.Duration
}

type histState struct {
	samples []history.Sample
	// apps is what each app used over the last day, and services each of
	// the system's services.
	apps, services []history.AppSample
	// sites are the day's visits to them.
	sites   []history.SiteSample
	at      time.Time
	loading bool
	err     string
	// grew is how each disk filled up: see diskGrowth.
	grew map[string]growth
	// days are the last 24 hours of what's in lists: see days.go.
	days map[string]day
	// buckets caches computed chart buckets for the current history snapshot.
	buckets map[bucketKey][]float64
	// busiest caches the longest busy CPU run for the current history snapshot.
	busiest busiestCache
}

type histMsg struct {
	samples        []history.Sample
	apps, services []history.AppSample
	sites          []history.SiteSample
	err            error
}

// historyDir is where the background checks record. A development build has
// none of its own running, unless you started them, so it reads what the
// installed copy recorded, or the one OPSIE_HISTORY points at.
func (m *Model) historyDir() string {
	own := m.env.Paths.Service
	if !m.env.Dev || own == "" {
		return own
	}
	if dir := os.Getenv("OPSIE_HISTORY"); dir != "" {
		return dir
	}
	if s, _ := history.Read(own, time.Now().Add(-24*time.Hour)); len(s) > 0 {
		return own
	}
	return app.NewPaths(false).Service
}

// loadHistory reads what the background checks recorded, at most once a
// minute, reading all four files in parallel.
func (m *Model) loadHistory() tea.Cmd {
	if m.hist.loading || (!m.hist.at.IsZero() && time.Since(m.hist.at) < time.Minute) {
		return nil
	}
	m.hist.loading = true
	dir := m.historyDir()
	return func() tea.Msg {
		now := time.Now()
		weekAgo := now.Add(-7 * 24 * time.Hour)
		dayAgo := now.Add(-24 * time.Hour)
		var (
			msg histMsg
			wg  sync.WaitGroup
		)
		wg.Add(4)
		go func() { defer wg.Done(); msg.samples, msg.err = history.Read(dir, weekAgo) }()
		go func() { defer wg.Done(); msg.apps, _ = history.ReadApps(dir, dayAgo) }()
		go func() { defer wg.Done(); msg.services, _ = history.ReadServices(dir, dayAgo) }()
		go func() { defer wg.Done(); msg.sites, _ = history.ReadSites(dir, dayAgo) }()
		wg.Wait()
		return msg
	}
}

func (m *Model) histUpdated(msg histMsg) {
	m.hist = histState{samples: msg.samples, apps: msg.apps, services: msg.services, sites: msg.sites, at: time.Now()}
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

// kindReadings are the lines of one kind of chart.
func (m *Model) kindReadings(kind string) []reading {
	th := m.env.Config.Thresholds
	switch {
	case kind == "cpu":
		return []reading{m.cpuReading()}
	case kind == "mem":
		return []reading{m.memReading()}
	case kind == "swap":
		return []reading{{id: "swap", name: "Swap", kind: design.Memory, show: percent, live: m.swap, last: m.snap.Swap.Percent, top: 100, warn: th.SwapWarn,
			pick: func(s history.Sample) (float64, bool) { return s.Swap, true }}}
	case strings.HasPrefix(kind, "disk:"):
		for _, d := range m.snap.Disks {
			if d.Mount == strings.TrimPrefix(kind, "disk:") {
				return []reading{m.diskReading(d)}
			}
		}
	case kind == "net":
		return m.netFlows()
	case kind == "io":
		return m.ioFlows()
	}
	return nil
}

// netFlows are what came in and went out, and ioFlows what the disks read
// and wrote.
func (m *Model) netFlows() []reading {
	n := m.snap.Net
	return []reading{
		{id: "net:in", name: "In", kind: design.Network, show: human.Rate, live: m.rx, last: n.RxRate, pick: func(h history.Sample) (float64, bool) { return h.Rx, true }},
		{id: "net:out", name: "Out", kind: design.Network, show: human.Rate, live: m.tx, last: n.TxRate, pick: func(h history.Sample) (float64, bool) { return h.Tx, true }},
	}
}

func (m *Model) ioFlows() []reading {
	io := m.snap.IO
	// Samples from before this was recorded have nothing to show.
	side := func(i int) func(history.Sample) (float64, bool) {
		return func(h history.Sample) (float64, bool) {
			if len(h.IO) != 2 {
				return 0, false
			}
			return h.IO[i], true
		}
	}
	return []reading{
		{id: "io:read", name: "Read", kind: design.Disk, show: human.Rate, live: m.rd, last: io.ReadRate, pick: side(0)},
		{id: "io:write", name: "Written", kind: design.Disk, show: human.Rate, live: m.wr, last: io.WriteRate, pick: side(1)},
	}
}

// diskReading is how full a disk is.
func (m *Model) diskReading(d metrics.Disk) reading {
	th := m.env.Config.Thresholds
	return reading{id: "disk:" + d.Mount, name: "Used on " + d.Mount, kind: design.Disk, show: percent, last: d.Percent, slow: true, live: series{d.Percent, d.Percent}, top: 100, warn: th.DiskWarn, crit: th.DiskCrit,
		note: human.Bytes(d.Used) + " of " + human.Bytes(d.Total),
		pick: func(h history.Sample) (float64, bool) { v, ok := h.Disks[d.Mount]; return v, ok }}
}

// detailSpan is the stretch the charts of the open details are of: the
// page's, until you choose another. A disk hardly changes in less than a week.
func (m *Model) detailSpan(list []reading) span {
	switch s := m.graphSpan(); {
	case m.modal != nil && m.modal.span == liveSpan && !m.live():
		return hourSpan // only now can be live
	case m.modal != nil && m.modal.span != (span{}):
		return m.modal.span
	case slices.ContainsFunc(list, func(r reading) bool { return r.slow }):
		return weekSpan
	case !tabs[m.tab].watched:
		if s = m.ranged(); s != liveSpan || watchable(list) {
			return s
		}
		return hourSpan
	case s == liveSpan && !watchable(list):
		return hourSpan
	default:
		return s
	}
}

// watchable reports whether readings can be shown live: they're read all
// the time, and change.
func watchable(list []reading) bool {
	return !slices.ContainsFunc(list, func(r reading) bool { return r.slow || len(r.live) == 0 })
}

// ofSpan says what stretch the charts of a detail are of, and which they can be.
// A tap on live ones goes back from now in the last hour, as on a page.
func (m *Model) ofSpan(s span, can []span, b *detailBuilder) {
	b.body.span, b.body.can = s, can
	if b.body.moment = m.momentIn(s); s == liveSpan {
		b.body.moment = m.momentIn(hourSpan)
	}
	if m.haveDay() {
		b.body.moment.Range = s.name()
	}
}

// spanFix has the charts of what's open show the next of the stretches they
// can: each is longer than the last, and round.
func spanFix(now span, can []span) health.Fix {
	next := can[(slices.Index(can, now)+1)%len(can)]
	return health.Fix{Label: next.name(), Special: "span", Args: map[string]string{"to": graphRanges[slices.Index(spans, next)]}}
}

// daySpans are what charts can show of what's kept for a day only: apps,
// services and sites. Sites aren't live: they're visited once in a while.
var (
	daySpans  = []span{hourSpan, halfSpan, daySpan}
	usedSpans = []span{liveSpan, hourSpan, halfSpan, daySpan}
)

// rangeIn is which of those the open details show: the page's, until you
// choose another.
func (m *Model) rangeIn(can []span) span {
	s := m.ranged()
	if m.modal != nil && m.modal.span != (span{}) {
		s = m.modal.span
	}
	if s == liveSpan && !m.live() {
		s = hourSpan // only now can be live
	}
	if !slices.Contains(can, s) {
		s = map[bool]span{true: can[0], false: can[len(can)-1]}[s.d < can[0].d]
	}
	return s
}

// historyCharts adds a reading's charts, from what the background checks
// recorded, with the button that shows another stretch. Before there's any
// it's what this window has seen, and the button turns the checks on.
func (m *Model) historyCharts(kind string, b *detailBuilder) []health.Fix {
	t := m.th
	list := m.kindReadings(kind)
	if len(list) == 0 {
		return nil
	}
	s := m.detailSpan(list)
	can := spans
	if !watchable(list) {
		can = spans[1:]
	}
	m.ofSpan(s, can, b)
	if m.haveDay() {
		for _, r := range list {
			if s != liveSpan {
				r.note = m.averages(r, s)
			}
			b.chart(m.chart(r, s))
		}
		if kind == "cpu" {
			m.cpuBusiest(b)
		}
		return []health.Fix{spanFix(s, can)}
	}
	for _, r := range list {
		if len(r.live) > 0 {
			b.chart(m.chart(r, s))
		}
	}
	switch h := m.hist; {
	case h.at.IsZero():
		b.text("Reading the history…", t.dim)
		return nil
	case h.err != "":
		b.text("Couldn't read the history: "+h.err, t.subtle)
		return nil
	}
	note := "The chart is since you opened opsie. There's no history further back: the background checks keep 8 days of it, once they're on."
	if m.env.Dev {
		note = "The chart is since you opened opsie. In a development build the history is recorded while `make daemon` runs."
	}
	b.text(note, t.subtle)
	for _, r := range m.results {
		if r.ID != "watcher" {
			continue
		}
		for _, f := range r.Fixes {
			if f.Op == "service.install" {
				f.Label, f.Full = "Turn on checks", "Turn on background checks"
				return []health.Fix{f}
			}
		}
	}
	return nil
}

// peak is a line's average between two times, and its highest value and when.
func peak(samples []history.Sample, from, to time.Time, pick func(history.Sample) (float64, bool)) (avg, high float64, at time.Time, n int) {
	sum := 0.0
	for _, s := range samples {
		if s.At.Before(from) || !s.At.Before(to) {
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
func (m *Model) cpuBusiest(b *detailBuilder) {
	t := m.th
	b.heading("Busiest in the last 7 days")
	runs := busyRuns(m.hist.samples, m.now.Add(-weekSpan.d), 80, m.cpuReading().pick)
	if len(runs) == 0 {
		b.row(t.subtle.Render("It didn't reach 80% in that time."))
		return
	}
	for _, r := range runs[:min(len(runs), 3)] {
		b.row(t.subtle.Render(r.from.Local().Format("Mon 15:04")) + "  " + fmt.Sprintf("%.0f%% for %s", r.high, human.Duration(r.d)))
	}
}

// measure is something that's recorded for each app.
type measure struct {
	kind design.Kind
	name string
	// item is what its lines on Overview are called, before the app's name.
	item string
	// floor is how much fills a line when nothing uses more.
	floor float64
	show  func(float64) string
	// of are the apps a minute has it for, and pick what one of them used.
	of   func(*history.AppSample) map[string]float64
	pick func(*history.AppSample, string) (float64, bool)
}

// measures are all of them, in the order they're shown. Docker counts CPU
// so that 100% is one core, as the rest of Services does. The network is
// what came in and went out together, as in Overview's chart.
const (
	cpuMeasure = iota // their places in measures
	memMeasure
	netMeasure
)

var measures = []measure{
	{kind: design.CPU, name: "CPU", item: "app", floor: cpuFloor, show: cpuPct,
		of:   func(s *history.AppSample) map[string]float64 { return s.CPU },
		pick: func(s *history.AppSample, app string) (float64, bool) { v, ok := s.CPU[app]; return v, ok }},
	{kind: design.Memory, name: "Memory", item: "appmem", floor: memFloor, show: func(v float64) string { return human.Bytes(uint64(v)) },
		of:   func(s *history.AppSample) map[string]float64 { return s.Mem },
		pick: func(s *history.AppSample, app string) (float64, bool) { v, ok := s.Mem[app]; return v, ok }},
	{kind: design.Network, name: "Network", item: "appnet", floor: netFloor, show: human.Rate,
		of:   func(s *history.AppSample) map[string]float64 { return s.Rx },
		pick: func(s *history.AppSample, app string) (float64, bool) { v, ok := s.Rx[app]; return v + s.Tx[app], ok }},
}

// recorded reports whether a measure is being recorded: the background
// checks may be off, or from an opsie that kept only the CPU.
func (ms measure) recorded(list []history.AppSample) bool {
	return len(list) > 0 && len(ms.of(&list[len(list)-1])) > 0
}

// tape is the latest readings of what one thing uses, for its live charts: a
// column for every beat, as the server's own have.
type tape struct {
	beats
	of   [3]series // by measure
	seen time.Time
}

// tapeGap is how far apart two readings can be for the later one to say how it
// was in between.
const tapeGap = 30 * time.Second

// record adds what things use now to their tapes. One that isn't there uses
// nothing, and is forgotten once that's all there is to see.
func (m *Model) record(kind string, now map[string][3]float64) {
	if m.tapes == nil {
		m.tapes = map[string]*tape{}
	}
	at, every := time.Now(), m.beatEvery()
	for name := range now {
		if m.tapes[kind+name] == nil {
			m.tapes[kind+name] = &tape{}
		}
	}
	for key, t := range m.tapes {
		name, ok := strings.CutPrefix(key, kind)
		if !ok {
			continue
		}
		use, there := now[name]
		switch {
		case there:
			t.seen = at
		case at.Sub(t.seen) > historyLen*every:
			delete(m.tapes, key)
			continue
		}
		n := t.pass(at, every)
		if time.Duration(n)*every > tapeGap {
			// Nobody looked for a while, and what it used then isn't known.
			t.of, n = [3]series{}, 1
		}
		for i := range t.of {
			t.of[i].add(use[i], n)
		}
	}
}

// recordApps does that with what's known of the containers, and recordUnits
// with the system's services.
func (m *Model) recordApps() {
	apps := map[string][]priv.Container{}
	for _, c := range m.facts.Containers {
		apps[appOf(c)] = append(apps[appOf(c)], c)
	}
	now := map[string][3]float64{}
	for name, list := range apps {
		if u := m.useOf(list); u.have {
			now[name] = [3]float64{u.cpu, float64(u.mem), u.rx + u.tx}
		}
	}
	m.record(appTape, now)
}

func (m *Model) recordUnits() {
	if m.svc.cpu == nil {
		return // there's only one reading yet
	}
	now := map[string][3]float64{}
	for _, u := range m.svc.units {
		if v, ok := m.svc.cpu[u.Name]; ok {
			now[u.Short()] = [3]float64{v, float64(u.Memory), 0}
		}
	}
	m.record(unitTape, now)
}

// The kinds of things that have tapes.
const (
	appTape  = "app:"
	unitTape = "unit:"
)

// usedCharts charts what an app, or one of the system's services, used: each
// measure there is a record of, or that's been seen since opsie was opened.
// It's scaled by the day, so that the same height is the same amount in all of
// its stretches.
func (m *Model) usedCharts(kind string, list []history.AppSample, name string, b *detailBuilder) []health.Fix {
	if m.hist.at.IsZero() {
		return nil
	}
	t, can := m.tapes[kind+name], usedSpans
	if t == nil {
		can = daySpans
	}
	s := m.rangeIn(can)
	from, _ := m.spanAt(daySpan)
	drawn := false
	for i, ms := range measures {
		r := reading{name: ms.name, kind: ms.kind, show: ms.show, samples: history.AppSamples(list, name, ms.pick), pick: func(s history.Sample) (float64, bool) { return s.CPU, true }}
		_, high, _, n := peak(r.samples, from, m.now.Add(time.Minute), r.pick)
		if n > 0 {
			if newest := r.samples[len(r.samples)-1]; m.now.Sub(newest.At) <= 2*daySpan.step {
				r.last = newest.CPU
			}
		}
		if t != nil {
			r.live, r.beat = t.of[i], t.last
			r.last = r.live[len(r.live)-1]
			high = max(high, slices.Max(r.live))
		}
		if n == 0 && (s != liveSpan || high == 0) {
			continue
		}
		// The top is a round figure over its busiest minute, so an app that
		// never gets near a whole core still shows its shape.
		r.top = niceTop(high)
		if cores := 100 * float64(max(m.snap.Cores, 1)); ms.kind == design.CPU && r.top >= .8*cores {
			r.warn, r.crit = .8*cores, .95*cores
		}
		if s == liveSpan {
			r.note = "high " + r.show(slices.Max(r.live))
		} else {
			r.note = m.averages(r, s)
		}
		b.chart(m.chart(r, s))
		drawn = true
	}
	if drawn {
		m.ofSpan(s, can, b)
	}
	switch {
	case len(list) == 0:
		b.text("What it uses is recorded while the background checks are on.", m.th.dim)
	case !drawn:
		b.text("No charts: it hasn't run in that time.", m.th.dim)
	}
	if !drawn && t == nil {
		return nil
	}
	return []health.Fix{spanFix(s, can)}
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
	n := m.snap.Net
	if n.Ready {
		b.kv("Now", "↓ "+human.Rate(n.RxRate)+"  ↑ "+human.Rate(n.TxRate))
		b.kv("Since boot", "↓ "+human.Bytes(n.RxTotal)+"  ↑ "+human.Bytes(n.TxTotal))
	}
	fixes := m.historyCharts("net", b)
	return detail{title: "Network", headline: headline(m.th, health.Info, "traffic", strings.Join(n.Interfaces, " ")), body: b.body, fixes: fixes}
}

func (m *Model) ioHistoryDetail(b *detailBuilder) detail {
	io := m.snap.IO
	b.text("Busy is how often the busiest disk had work waiting. Near 100% for long, everything waits on it.", m.th.subtle)
	if io.Ready {
		b.kv("Now", "read "+human.Rate(io.ReadRate)+" · written "+human.Rate(io.WriteRate))
		b.kv("Busy", fmt.Sprintf("%.0f%% of the time", io.Busy))
	}
	b.kv("Since boot", "read "+human.Bytes(io.ReadTotal)+" · written "+human.Bytes(io.WriteTotal))
	fixes := m.historyCharts("io", b)
	return detail{title: "Disk activity", headline: headline(m.th, health.Info, "activity", strings.Join(io.Devices, " ")), body: b.body, fixes: fixes}
}
