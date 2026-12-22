package tui

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
)

// Overview: what needs you, the day, who was behind it, what happened, and
// what's merely worth knowing.

// alerts are the results that need looking at, the worst first.
func (m *Model) alerts() []health.Result {
	return once(m, "alerts", func() []health.Result {
		var out []health.Result
		for _, r := range m.results {
			if r.Status >= health.Warn && !m.snoozed(r) {
				out = append(out, r)
			}
		}
		return out
	})
}

// notes are the results worth knowing about that don't need anything, with
// the warnings that were put off.
func (m *Model) notes() []health.Result {
	return once(m, "notes", func() []health.Result {
		var out []health.Result
		for _, r := range m.results {
			if r.Status == health.Info || r.Status == health.Unknown || m.snoozed(r) {
				out = append(out, r)
			}
		}
		return out
	})
}

func (m *Model) fine() []health.Result {
	return once(m, "fine", func() []health.Result {
		var out []health.Result
		for _, r := range m.results {
			if r.Status == health.OK {
				out = append(out, r)
			}
		}
		return out
	})
}

func (m *Model) overview() *design.Overview {
	o := &design.Overview{Title: m.nowTitle(), Lately: human.Capitalize(strings.TrimPrefix(m.lately(), "in the ")), Soon: m.soon(), Needs: m.needs(), Behind: m.behindIt(), Events: m.today(), Also: m.also(), Moment: m.pageMoment()}
	if !m.haveSnap {
		return o
	}
	for _, r := range m.readings() {
		c := m.chart(r, m.graphSpan())
		if r.id == "mem" {
			at := r.last
			if !m.live() {
				_, at = m.values(r, m.span())
			}
			c.Note = human.Bytes(uint64(float64(m.snap.Mem.Total)*(100-min(at, 100))/100)) + " free"
		}
		o.Charts = append(o.Charts, c)
	}
	return o
}

// soon is what will need you before long: the main disk, when it's filling
// up.
func (m *Model) soon() design.Note {
	if d := mainDisk(m.snap.Disks); d.Mount != "" {
		if say, near := m.fullWord(d); near {
			return design.Note{Text: say + ".", Level: design.Warn}
		}
	}
	return design.Note{}
}

// nowTitle says how things are in a sentence.
func (m *Model) nowTitle() string {
	if !m.haveFacts {
		return "Looking around…"
	}
	list := m.alerts()
	if len(list) == 0 {
		if m.soon().Text != "" {
			return "Nothing needs you yet."
		}
		return "All is well."
	}
	crit := 0
	for _, r := range list {
		if r.Status == health.Crit {
			crit++
		}
	}
	var out []string
	if crit > 0 {
		out = append(out, spelled(crit)+" "+strings.TrimPrefix(human.Plural(crit, "problem", "problems"), fmt.Sprint(crit)+" "))
	}
	if n := len(list) - crit; n > 0 {
		out = append(out, spelled(n)+" "+strings.TrimPrefix(human.Plural(n, "warning", "warnings"), fmt.Sprint(n)+" "))
	}
	return human.Capitalize(strings.Join(out, " and ")) + "."
}

// spelled is a number as it's written in a sentence.
func spelled(n int) string {
	words := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	if n < len(words) {
		return words[n]
	}
	return fmt.Sprint(n)
}

// needsShown is how many of the things that need you are on the page, the
// worst first: a server with a lot wrong still has room for its charts.
const needsShown = 5

func (m *Model) needs() []design.Need {
	var out []design.Need
	rows, shown := inRows(m.alerts()), 0
	for i, r := range rows {
		if i == needsShown && len(rows) > needsShown+1 {
			// The rest are in the list of them all.
			more := design.Need{ID: "need:attention", Name: fmt.Sprintf("%d more", len(m.alerts())-shown), Say: "see them all", Level: levelOf(r[0].Status)}
			return append(out, more)
		}
		out = append(out, r.need("need:"))
		shown += len(r)
	}
	return out
}

// behindShown is how many lines a list of what was behind it has, and
// todayShown how many of the day's events are on the page.
const (
	behindShown = 6
	todayShown  = 8
)

// usedThen are the minutes of what apps used at the moment shown. Now is the
// last one kept: the step it's in may have nothing yet. Another moment is all
// of its step.
func (m *Model) usedThen() []*history.AppSample {
	var then []*history.AppSample
	if n := len(m.hist.apps); m.live() {
		if n > 0 && m.now.Sub(m.hist.apps[n-1].At) < 2*daySpan.step {
			then = append(then, &m.hist.apps[n-1])
		}
	} else {
		for i := range m.hist.apps {
			if s := &m.hist.apps[i]; m.then(s.At) {
				then = append(then, s)
			}
		}
	}
	return then
}

// nothingThen says why there's nothing about apps at the moment shown.
func (m *Model) nothingThen() string {
	if !m.live() && m.moment.Before(m.now.Add(-daySpan.d)) {
		return "Only kept for 24 hours."
	}
	return "Nothing was recorded then."
}

// behindIt is who used the most at the moment shown, of each thing that's
// recorded for apps.
func (m *Model) behindIt() []design.Ranking { return once(m, "behind", m.listBehind) }

// unrecorded is set when nothing says what apps used, and nothing will: the
// background checks are off. Overview offers them in one row then, instead
// of having empty lists.
func (m *Model) unrecorded() bool {
	return m.haveWatcher && len(m.hist.apps) == 0 && !m.watcher.Running(m.now)
}

func (m *Model) listBehind() []design.Ranking {
	if m.facts.NoDocker || m.unrecorded() {
		return nil
	}
	then := m.usedThen()
	var out []design.Ranking
	for _, ms := range measures {
		r := design.Ranking{Kind: ms.kind, Title: ms.name + " by app", Empty: m.nothingThen()}
		switch {
		case m.hist.at.IsZero():
			r.Empty = "Reading the history…"
		case len(m.hist.apps) == 0:
			r.Empty = "Not recorded yet."
		case ms.recorded(m.hist.apps):
		case ms.kind == design.Network && len(m.hist.apps[len(m.hist.apps)-1].Mem) > 0:
			r.Empty = "No app has a network of its own."
		default:
			r.Empty = "Not recorded yet."
		}
		most := map[string]float64{}
		for _, s := range then {
			for app := range ms.of(s) {
				v, _ := ms.pick(s, app)
				most[app] = max(most[app], v)
			}
		}
		names := byMost(most)
		part := scaled(ms.floor, slices.Collect(maps.Values(most))...)
		for _, app := range names[:min(len(names), behindShown)] {
			r.Rows = append(r.Rows, design.Share{ID: ms.item + ":" + app, Name: app, Value: ms.show(most[app]), Part: part(most[app])})
		}
		out = append(out, r)
	}
	return out
}

// appID is what the item of an app is called, if it's still here.
func (m *Model) appID(name string) (string, bool) {
	if slices.ContainsFunc(m.projects(), func(p project) bool { return p.name == name }) {
		return "proj:" + name, true
	}
	_, ok := m.container(name)
	return "ctr:" + name, ok
}

// byMost are the names in a list of amounts, the biggest first.
func byMost(list map[string]float64) []string {
	names := make([]string, 0, len(list))
	for n := range list {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if a, b := list[names[i]], list[names[j]]; a != b {
			return a > b
		}
		return names[i] < names[j]
	})
	return names
}

// todayID names an event, which is when it was and how many were at once.
func todayID(at time.Time, n int) string { return fmt.Sprintf("event:%d:%d", at.Unix(), n) }

// today is the latest of the day's events, or of the week's when the page is
// about that, newest first.
func (m *Model) today() []design.Event {
	var out []design.Event
	seen := map[int64]int{}
	format := "15:04"
	if m.span() == weekSpan {
		format = "Mon 15:04"
	}
	for _, e := range m.events() {
		n := seen[e.at.Unix()]
		seen[e.at.Unix()]++
		out = append(out, design.Event{ID: todayID(e.at, n), When: e.at.Local().Format(format), Say: e.text, Level: levelOf(e.status),
			Here: m.then(e.at)})
	}
	slices.Reverse(out)
	return out[:min(len(out), todayShown)]
}

// also is what's merely worth knowing, what's fine, and the way to
// everything that happened.
func (m *Model) also() []design.Row {
	var out []design.Row
	for _, r := range inRows(m.notes()) {
		row := design.Row{ID: "also:" + r.id(), Name: r.name(), Say: r.say()}
		switch {
		case m.snoozed(r[0]):
			row.Say, row.Level = m.offUntil(r[0]), levelOf(r[0].Status)
		case r[0].ID == "watcher" && m.unrecorded():
			// The lists of who used what would be from these, so they're
			// offered where those would start.
			if r[0].Summary == "off" {
				row.Say = "off, so nothing is recorded"
			}
			out = slices.Insert(out, 0, row)
			continue
		}
		out = append(out, row)
	}
	if n := len(m.events()); n > 0 {
		out = append(out, design.Row{ID: "also:events", Name: "Everything that happened", Say: human.Plural(n, "event", "events")})
	}
	if n := len(m.fine()); n > 0 {
		out = append(out, design.Row{ID: "also:fine", Name: "Everything that's fine", Say: human.Plural(n, "check", "checks")})
	}
	return out
}

// overviewItems are the page's items, in order.
func (m *Model) overviewItems() []string {
	var ids []string
	for _, n := range m.needs() {
		ids = append(ids, n.ID)
	}
	for _, r := range m.behindIt() {
		for _, s := range r.Rows {
			ids = append(ids, s.ID)
		}
	}
	for _, e := range m.today() {
		ids = append(ids, e.ID)
	}
	for _, r := range m.also() {
		ids = append(ids, r.ID)
	}
	return ids
}

// openOverview opens one of the page's items: an event takes the page to
// when it was, and anything else opens right here, with a button to the page
// it's about: see homeFix.
func (m *Model) openOverview(id string) tea.Cmd {
	m.lists[tabNow].pick(id, m.items(tabNow))
	kind, name, _ := strings.Cut(id, ":")
	switch kind {
	case "event":
		for _, e := range m.events() {
			if strings.HasPrefix(id, fmt.Sprintf("event:%d:", e.at.Unix())) {
				m.travelTo(e.at)
			}
		}
		return nil
	case "app", "appmem", "appnet":
		if id, ok := m.appID(name); ok {
			m.modal = &modal{key: id}
			return m.entered()
		}
		return m.setFlash(name+" isn't here any more", flashInfo, 4*time.Second)
	}
	m.modal = &modal{key: itemKey(id)}
	return m.entered()
}

// homeFix goes to the page something on Overview or Logs is about, with it
// lit there. It's for what was opened on one of those; anywhere else you're there
// already, or came by a link and go back to where you were.
func (m *Model) homeFix(key string) (health.Fix, bool) {
	if m.tab != tabNow && m.tab != tabLogs {
		return health.Fix{}, false
	}
	tab := tabNow
	switch kind, name, _ := strings.Cut(key, ":"); kind {
	case "result":
		tab = resultTab(name)
	case "proj", "ctr", "unit":
		tab = tabServices
	}
	if tab == tabNow {
		return health.Fix{}, false
	}
	return health.Fix{Label: "Open " + tabs[tab].name, Special: "page:" + tabs[tab].name + ":" + key}, true
}

// openPage is homeFix's action.
func (m *Model) openPage(name, key string) tea.Cmd {
	tab, ok := tabNamed(name)
	if !ok {
		return nil
	}
	cmd := m.switchTab(tab)
	if !m.phone() { // nothing is lit there until you choose it
		m.lists[tab].pick(m.rowWith(tab, key), m.items(tab))
	}
	return cmd
}

// attentionWord says how many things need you.
func attentionWord(n int) string {
	words := []string{"", "One thing", "Two things", "Three things", "Four things", "Five things"}
	if n < len(words) {
		return words[n] + " need" + map[bool]string{true: "s", false: ""}[n == 1] + " you"
	}
	return fmt.Sprintf("%d things need you", n)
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
	d.headline = headline(t, list[0].Status, m.countThem(list), "")
	b.text("Warnings can be put off until tomorrow; problems can't.", t.subtle)
	d.body = b.body
	for _, r := range inRows(list) {
		d.links = append(d.links, link{key: "result:" + r.id(), name: r.name(), say: r.say(), status: r[0].Status})
	}
	return d
}

// countThem says how many problems and warnings there are.
func (m *Model) countThem(list []health.Result) string {
	crit := 0
	for _, r := range list {
		if r.Status == health.Crit {
			crit++
		}
	}
	var out []string
	if crit > 0 {
		out = append(out, human.Plural(crit, "problem", "problems"))
	}
	if n := len(list) - crit; n > 0 {
		out = append(out, human.Plural(n, "warning", "warnings"))
	}
	return strings.Join(out, ", ")
}

// --- what happened ---

// event is something that happened in the last day.
type event struct {
	at     time.Time
	text   string
	status health.Status
	// run is the kept run it is, which opens with its steps; 0 if none.
	run int64
	// from and to are when it began and ended. keys are what it was done to.
	from, to time.Time
	keys     []string
	// op is the operation of what's only in the audit log.
	op string
}

// events are what happened in the last day, oldest first: backups, what
// was done from opsie and by apt, what the checks found, the server's
// restarts, and the CPU being busy.
func (m *Model) events() []event { return once(m, "events", m.listEvents) }

func (m *Model) listEvents() []event {
	since := m.now.Add(-max(m.span().d, daySpan.d))
	in := func(at time.Time) bool { return at.After(since) && !at.After(m.now.Add(time.Minute)) }
	out := m.doneIn(in)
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
	for _, e := range m.killEvents() {
		if in(e.at) {
			out = append(out, e)
		}
	}
	if at, d := m.busiest(since); d >= 5*time.Minute {
		out = append(out, event{at: at, text: "The CPU was busy for " + human.Duration(d), status: health.Warn})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out
}

// doneIn is what was done to the server in a stretch of time, by you, by apt
// and by itself: backups, actions, packages and restarts.
func (m *Model) doneIn(in func(time.Time) bool) []event {
	var out []event

	// A night's backups are one thing that happened.
	runs := slices.Clone(m.watcher.Backups)
	sort.Slice(runs, func(i, j int) bool { return runs[i].At.Before(runs[j].At) })
	for i := 0; i < len(runs); {
		first, ok, failed := runs[i].At, 0, 0
		var last time.Time
		j := i
		for ; j < len(runs) && runs[j].At.Sub(first) < time.Hour; j++ {
			last = runs[j].At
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
		e := event{at: first, from: first, to: last, text: "Backed up " + human.Plural(ok, "app", "apps")}
		if failed > 0 {
			e.status = health.Warn
			e.text = human.Capitalize(human.Plural(failed, "backup", "backups") + " failed")
			if ok > 0 {
				e.text += ", " + fmt.Sprint(ok) + " worked"
			}
		}
		out = append(out, e)
	}
	// Actions done from here are runs, with their steps; the audit lines
	// they wrote are part of them.
	m.loadRuns()
	for _, r := range m.runs {
		if !in(r.Ended) || r.isReboot() && m.restarted(r.Ended) {
			continue
		}
		e := event{at: r.Started, from: r.Started, to: r.Ended, text: r.Done, run: r.ID, keys: r.Keys}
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
		return slices.ContainsFunc(m.runs, func(r runRecord) bool { return r.covers(at) })
	}
	for _, a := range m.auditList() {
		if !in(a.Time) || a.Unfinished || inRun(a.Time) || a.Action == "system.reboot" && m.restarted(a.Time) {
			continue
		}
		text := describeAction(a.Entry)
		e := event{at: a.Time, from: a.Asked, to: a.Time, text: text, keys: keysOf(a.Args), op: a.Action}
		if a.Result == "failed" {
			e.status = health.Warn
			e.text = text + ": failed"
		}
		out = append(out, e)
	}
	for _, e := range slices.Concat(m.bootEvents(), m.installEvents()) {
		if in(e.at) {
			out = append(out, e)
		}
	}
	return out
}

// busiest is the longest the CPU was over 80% since a time, and when that
// started.
func (m *Model) busiest(since time.Time) (at time.Time, d time.Duration) {
	samples := m.hist.samples
	sinceMin := since.Truncate(time.Minute).Unix()
	if bc := m.hist.busiest; bc.sinceMin == sinceMin && bc.sampleCount == len(samples) && len(samples) > 0 {
		return bc.at, bc.d
	}
	// Samples are oldest-first; skip everything before since with binary search.
	from := sort.Search(len(samples), func(i int) bool { return !samples[i].At.Before(since) })
	var start, last time.Time
	for i := from; i < len(samples); i++ {
		s := &samples[i]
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
	m.hist.busiest = busiestCache{sinceMin: sinceMin, sampleCount: len(samples), at: at, d: d}
	return at, d
}

// eventsDetail is everything that happened, newest first. What was done
// from opsie opens with its steps and what it printed.
func (m *Model) eventsDetail(b *detailBuilder) detail {
	t := m.th
	list := m.events()
	if len(list) == 0 {
		b.text("Nothing "+m.lately()+".", t.subtle)
	}
	var links []link
	for i := len(list) - 1; i >= 0; i-- {
		e := list[i]
		when := e.at.Local().Format("Mon 15:04")
		if e.run != 0 {
			links = append(links, link{key: runKey(e.run), name: e.text, say: when, status: e.status})
			continue
		}
		text := e.text
		if e.status >= health.Warn {
			text = t.statusText(e.status).Render(text)
		}
		b.row(t.dim.Render(when) + "  " + text)
	}
	title := "More"
	if len(links) > 0 {
		title = "Done from opsie"
	}
	links = append(links, link{key: "audit", name: "Everything done from opsie"})
	return detail{title: "What happened", headline: headline(t, health.Info, m.lately(), ""), body: b.body, links: links, linksTitle: title}
}

func (m *Model) lately() string {
	if m.span() == weekSpan {
		return "in the last 7 days"
	}
	return "in the last 24 hours"
}

// fineDetail is every check that found nothing, each opening what it saw.
func (m *Model) fineDetail(b *detailBuilder) detail {
	t := m.th
	var links []link
	for _, r := range m.fine() {
		links = append(links, link{key: "result:" + r.ID, name: r.Title, say: r.Summary})
	}
	b.text("These checks found nothing wrong.", t.subtle)
	return detail{title: "Fine", headline: headline(t, health.OK, human.Plural(len(links), "check", "checks"), ""), body: b.body, links: links, linksTitle: "Checks"}
}
