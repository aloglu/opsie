package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/systemd"
)

// What the Logs page has besides its lines: the chart of when they were
// written, and the list of logs there are.

// logWindow is the time the lines that are there cover.
func logWindow(list []shownLine) (from, to time.Time) {
	for _, l := range list {
		if l.at.IsZero() {
			continue
		}
		first := l.at
		if len(l.before) > 0 {
			first = l.before[0]
		}
		if from.IsZero() || first.Before(from) {
			from = first
		}
		if l.at.After(to) {
			to = l.at
		}
	}
	if !from.IsZero() && to.Sub(from) < time.Minute {
		from = to.Add(-time.Minute)
	}
	return from, to
}

// logColumns is how finely the chart counts.
const logColumns = 160

// logStepOf is which of those steps of the chart a time is in.
func logStepOf(at, from, to time.Time) int {
	return min(max(int(float64(at.Sub(from))/float64(max(to.Sub(from), 1))*logColumns), 0), logColumns-1)
}

// logChart is when the log's lines were written, with the errors among
// them, and where in that the selected one is. It's of every line that has
// what's looked for, also while only errors are listed.
func (m *Model) logChart(line shownLine) (*design.Chart, design.Moment) {
	v := &m.logs
	src := m.shownSource()
	if v.chartCache == nil || v.chartFor != v.shownFor || v.chartForSrc != src {
		c := &design.Chart{Kind: design.Seen, Name: sourceName(src), Values: make([]float64, logColumns), Errors: make([]float64, logColumns)}
		lines, bad := 0, 0
		from, to := logWindow(v.within)
		for i := range v.within {
			l := &v.within[i]
			lines += l.Times
			isBad := l.Level == design.Bad
			if isBad {
				bad += l.Times
			}
			if l.at.IsZero() {
				continue
			}
			for _, when := range l.before {
				idx := logStepOf(when, from, to)
				c.Values[idx]++
				if isBad {
					c.Errors[idx]++
				}
			}
			idx := logStepOf(l.at, from, to)
			c.Values[idx]++
			if isBad {
				c.Errors[idx]++
			}
		}
		if most := slices.Max(c.Values); most > 0 {
			scale := 1 / (most * 1.1)
			for i := range c.Values {
				c.Values[i] *= scale
				c.Errors[i] *= scale
			}
		}
		c.Figure, c.Unit = strconv.Itoa(bad), map[bool]string{true: "error", false: "errors"}[bad == 1]
		c.Note = "in " + human.Plural(lines, "line", "lines")
		if !from.IsZero() {
			c.Ticks = logTicks(from, to)
			c.Hour, c.Hours = hourOf(from), to.Sub(from).Hours()
		}
		v.chartCache, v.chartFrom, v.chartTo, v.chartFor, v.chartForSrc = c, from, to, v.shownFor, src
	}
	c := *v.chartCache
	from, to := v.chartFrom, v.chartTo
	at := design.Moment{Live: true, At: 1, Fixed: from.IsZero()}
	if from.IsZero() {
		c.Hour = hourOf(m.now)
		return &c, at
	}
	if v.held && !line.at.IsZero() {
		at.Live, at.At, at.When = false, design.Middle(logStepOf(line.at, from, to), logColumns), line.When
	}
	return &c, at
}

// shownSource is whose lines there are: without admin access, only
// opsie's own.
func (m *Model) shownSource() string {
	if m.logs.source == "" && m.locked() {
		return ownLog
	}
	return m.logs.source
}

// logTicks are times on the clock under the chart, about six of them,
// whatever stretch it's of.
func logTicks(from, to time.Time) []design.Tick {
	const day = 24 * time.Hour
	span, every := to.Sub(from), 90*day
	for _, d := range []time.Duration{10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, day, 2 * day, 7 * day, 14 * day, 30 * day} {
		if span/d <= 7 {
			every = d
			break
		}
	}
	format := "15:04"
	switch {
	case every < time.Minute:
		format = "15:04:05"
	case every >= day:
		format = "2 Jan"
	}
	from, to = from.Local(), to.Local()
	var out []design.Tick
	at := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	if every < day {
		at = at.Add(from.Sub(at).Truncate(every))
	}
	for ; at.Before(to); at = at.Add(every) {
		if at.After(from) {
			out = append(out, design.Tick{At: float64(at.Sub(from)) / float64(span), Text: at.Format(format)})
		}
	}
	return out
}

// logTravel selects the line written nearest to a part of the chart.
func (m *Model) logTravel(part float64) {
	list := m.logLines()
	from, to := logWindow(m.logs.within)
	if from.IsZero() || len(list) == 0 {
		return
	}
	want := from.Add(time.Duration(part * float64(to.Sub(from))))
	best, far := -1, time.Duration(0)
	for i, l := range list {
		if l.Mark || l.at.IsZero() {
			continue
		}
		if d := l.at.Sub(want).Abs(); best < 0 || d < far {
			best, far = i, d
		}
	}
	if best >= 0 {
		// The end of the chart is now.
		m.pickLine(best, list)
		m.logs.held = best > newestOf(list)
	}
}

// logStep moves along the chart by a sixtieth of it, and at least to
// another line.
func (m *Model) logStep(dir int) {
	was, ok := m.logLine()
	if !ok {
		return
	}
	from, to := logWindow(m.logs.within)
	before, held, on := m.logs.sel, m.logs.held, m.logs.on
	at := float64(was.at.Sub(from)) / float64(max(to.Sub(from), 1))
	m.logTravel(design.Clamp(at + float64(dir)/60))
	if now, _ := m.logLine(); now.at.Equal(was.at) {
		m.logs.sel, m.logs.held, m.logs.on = before, held, on
		m.logsMove(-dir) // later is up
	}
}

// --- the logs there are ---

// logsList is the detail that lists them, and logRow starts the ID of
// each.
const (
	logsList = "logs"
	logRow   = "log:"
	// hiddenRow starts the ID of one that's hidden, and hideKey hides one.
	hiddenRow = "hidden:"
	hideKey   = "i"
)

// hiddenLogs are those left out where all logs are together, by name.
func (m *Model) hiddenLogs() []string { return m.env.Config.Logs.Hide }

// hideable is who wrote the selected line, if it can be hidden: where all
// logs are together.
func (m *Model) hideable() string {
	if l, ok := m.logLine(); ok && m.logs.held && m.logs.source == "" && !l.Mark {
		return l.Who
	}
	return ""
}

// hideLog leaves out what the selected line's writer writes, from now on. The
// line after it that isn't theirs is lit.
func (m *Model) hideLog() tea.Cmd {
	name := m.hideable()
	if name == "" {
		if m.logs.source != "" {
			return m.setFlash("Hiding is for "+sourceName("")+", where all logs are together", flashInfo, 4*time.Second)
		}
		return m.setFlash("Select a line to hide who wrote it", flashInfo, 4*time.Second)
	}
	list := m.logLines()
	next := slices.IndexFunc(list[m.logs.sel:], func(l shownLine) bool { return !l.Mark && l.Who != name })
	var on shownLine
	if next >= 0 {
		on = list[m.logs.sel+next]
	}
	cmd := m.saveSetting(health.Fix{Special: "config:add", Args: map[string]string{"key": "logs.hide", "value": name}, Done: name + " is hidden. s shows it again"})
	list = m.logLines()
	if i := slices.IndexFunc(list, on.is); next >= 0 && i >= 0 {
		m.pickLine(i, list)
	} else {
		m.logs.held = false
	}
	return cmd
}

// showLog brings one that's hidden back.
func (m *Model) showLog(name string) tea.Cmd {
	cmd := m.saveSetting(health.Fix{Special: "config:remove", Args: map[string]string{"key": "logs.hide", "value": name}, Done: name + " is shown again"})
	return tea.Batch(cmd, m.fetchLogs())
}

func (m *Model) openLogsList() tea.Cmd {
	m.modal = &modal{key: logsList}
	return m.modalOpened()
}

func (m *Model) logsListDetail(_ *detailBuilder) detail {
	d := detail{title: "Logs", headline: state{text: sourceName(m.logs.source) + " is open"}}
	own := design.Table{Title: "All together", Rows: []design.Line{
		{ID: logRow, Name: sourceName(""), Text: "the system, every container, and opsie"},
		{ID: logRow + ownLog, Name: sourceName(ownLog), Text: "what was done from here"}}}
	if last := m.lastAction(); last != "" {
		own.Rows[1].Text = "what was done from here, " + last
	}
	var ctrs, units design.Table
	ctrs.Title, units.Title = "Containers", "System services"
	list := slices.Clone(m.facts.Containers)
	for _, s := range m.logSources() {
		for _, c := range list {
			if s == "ctr:"+c.Name {
				ctrs.Rows = append(ctrs.Rows, design.Line{ID: logRow + s, Name: c.Name, Text: health.ContainerStatus(c, m.now), Level: levelOf(must(m.containerLook(c)))})
			}
		}
	}
	services := slices.Clone(m.svc.units)
	slices.SortStableFunc(services, func(a, b systemd.Unit) int {
		if bad := func(u systemd.Unit) bool { return u.Active == "failed" }; bad(a) != bad(b) {
			if bad(a) {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Short()), strings.ToLower(b.Short()))
	})
	for _, u := range services {
		row := design.Line{ID: logRow + "unit:" + u.Name, Name: u.Short(), Text: u.Active}
		if u.Active == "failed" {
			row.Level = design.Bad
		}
		units.Rows = append(units.Rows, row)
	}
	hid := design.Table{Title: "Hidden from " + sourceName("")}
	for _, name := range m.hiddenLogs() {
		hid.Rows = append(hid.Rows, design.Line{ID: hiddenRow + name, Name: name, Text: "show it again"})
	}
	for _, t := range []design.Table{own, hid, ctrs, units} {
		if len(t.Rows) > 0 {
			d.tables = append(d.tables, t)
		}
	}
	return d
}

// logTitle says which lines are on the page.
func (m *Model) logTitle() string {
	v := &m.logs
	what := "What it wrote"
	switch {
	case v.source == ownLog, v.source == "" && m.locked():
		what = "What was done from opsie"
	case v.source == "":
		what = "What everything wrote"
		if n := len(m.hiddenLogs()); n > 0 {
			what += fmt.Sprintf(", %d hidden", n)
		}
	}
	if v.errors {
		what = "Only errors"
	}
	if words := strings.TrimSpace(v.input.Value()); words != "" {
		if v.errors {
			return "Errors with “" + words + "”"
		}
		return "Lines with “" + words + "”"
	}
	return what
}

// logNote says where among them you are.
func (m *Model) logNote(list []shownLine) string {
	v := &m.logs
	if v.err != "" && len(v.lines) > 0 {
		return "can't be read now"
	}
	switch {
	case v.source == "" && m.locked():
		return "the rest needs admin access"
	case v.busy && v.more && v.want > max(len(v.lines), logsFirst):
		return "reading further back…"
	case v.missing != "":
		return "can't read " + v.missing
	case len(list) == 0:
		return ""
	case !v.held:
		return "following the newest"
	}
	at, all := 0, 0
	for i, l := range list {
		if l.Mark {
			continue
		}
		all++
		if i <= m.logAt(list) {
			at++
		}
	}
	return fmt.Sprintf("line %d of %d", at, all)
}
