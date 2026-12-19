package tui

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
)

// The Logs page: one log at a time, newest first, following the newest
// line. What was done from opsie is a log like the rest, and the first one.

const (
	logsEvery = 2 * time.Second
	logsTail  = "1000"
	// ownLog is the source that's what was done from opsie.
	ownLog = "own"
	// tooMany is how many lines have to repeat to be one.
	tooMany = 2
)

// logState is what the page shows. source is whose log it is, as sourceOf
// names them, or "" for opsie's own.
type logState struct {
	source string
	lines  []logLine
	err    string
	loaded bool
	busy   bool
	gen    int

	// typing is set while what's looked for is being typed.
	typing bool
	input  textinput.Model
	errors bool
	// sel is the selected line of those shown, and on what's in it; held
	// stops following the newest. top is the line at the top of the screen.
	sel     int
	on, top shownLine
	held    bool

	// shown are the lines that are left, kept until something changes.
	// within are those that have what's looked for, before all but the
	// errors are left out.
	shown, within []shownLine
	shownFor      string
}

// shownLine is a line of the page. run is the run it tells of, if it's one
// of opsie's own.
type shownLine struct {
	design.LogLine
	at  time.Time
	run int64
	// part is set on a line that goes on with what the one before it says,
	// such as those of a stack trace.
	part bool
}

// is reports whether it's the same line, in a list made again.
func (l shownLine) is(o shownLine) bool {
	return l.at.Equal(o.at) && l.Say == o.Say && l.Mark == o.Mark
}

type logLine struct {
	at   time.Time
	text string
}

type (
	logsMsg struct {
		source string
		text   string
		err    error
	}
	logsDueMsg int
)

// openLog goes to the Logs page with one log on it.
func (m *Model) openLog(source string) tea.Cmd {
	if source == ownLog {
		source = ""
	}
	if source != m.logs.source || m.tab != tabLogs {
		m.logs = logState{source: source, gen: m.logs.gen + 1}
	}
	return m.switchTab(tabLogs)
}

// logOf is how to get to the log of an item, or nil if it has none.
func (m *Model) logOf(id string) func(m *Model) tea.Cmd {
	source := m.sourceOf(id)
	if source == "" {
		return nil
	}
	return func(m *Model) tea.Cmd { return m.openLog(source) }
}

func (m *Model) openLogOf(id string) tea.Cmd {
	if open := m.logOf(id); open != nil {
		return open(m)
	}
	return nil
}

func (m *Model) fetchLogs() tea.Cmd {
	v := &m.logs
	if v.source == "" || v.busy || m.admin == nil || !m.admin.Alive() {
		return nil
	}
	v.busy = true
	admin, source := m.admin, v.source
	op, args := readLog(source, logsTail)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var text string
		err := admin.Call(ctx, op, args, &text)
		return logsMsg{source: source, text: text, err: err}
	}
}

func (m *Model) logsUpdated(msg logsMsg) tea.Cmd {
	v := &m.logs
	if v.source != msg.source {
		return nil
	}
	v.busy, v.loaded = false, true
	if msg.err != nil {
		v.err = msg.err.Error()
	} else {
		v.err, v.lines = "", parseLogs(msg.text)
		v.gen++
	}
	gen := v.gen
	return tea.Tick(logsEvery, func(time.Time) tea.Msg { return logsDueMsg(gen) })
}

// keepPlace keeps what you're reading where it is while new lines come in
// over it. At the very top, following, there's nothing to keep: the newest
// is what you look at.
func (m *Model) keepPlace() {
	v, l := &m.logs, &m.lists[tabLogs]
	list := m.logLines()
	was, on := l.scroll, v.top
	if v.held {
		was, on = v.sel, v.on
	} else if l.scroll == 0 {
		return
	}
	if was < len(list) && list[was].is(on) {
		return
	}
	if i := slices.IndexFunc(list, on.is); i >= 0 {
		l.scroll = max(l.scroll+i-was, 0)
		if v.held {
			v.sel = i
		}
	}
}

// goesOn reports whether a line goes on with the one before it.
func goesOn(text string) bool {
	return strings.HasPrefix(text, " ") || strings.HasPrefix(text, "Caused by: ") || text != "" && strings.Trim(text, ")]};,") == ""
}

// newestFirst turns a log round. What was written over several lines stays
// in the order it's read in.
func newestFirst[T any](list []T, part func(T) bool) []T {
	out := make([]T, 0, len(list))
	for end := len(list); end > 0; {
		from := end - 1
		for from > 0 && part(list[from]) {
			from--
		}
		out = append(out, list[from:end]...)
		end = from
	}
	return out
}

// ownStamp is the time a program starts its lines with itself.
var ownStamp = regexp.MustCompile(`^(?:(time|ts)="?\d{4}-\d{2}-\d{2}T[^\s"]+"?\s+)|^\[?(\d{4}[-/]\d{2}[-/]\d{2}[T ])?\d{2}:\d{2}:\d{2}([.,]\d+)?( ?(Z|UTC|[+-]\d{2}(:?\d{2})?))?\]?\s+`)

// parseLogs splits `docker logs --timestamps` output, dropping escape
// codes so a program's colors or cursor moves can't break the layout.
func parseLogs(text string) []logLine {
	raw := strings.Split(strings.TrimRight(text, "\n"), "\n")
	out := make([]logLine, 0, len(raw))
	for _, line := range raw {
		if line == "" {
			continue
		}
		var l logLine
		if ts, rest, ok := strings.Cut(line, " "); ok {
			if at, err := time.Parse(time.RFC3339Nano, ts); err == nil {
				l.at, line = at, rest
			}
		}
		l.text = strings.ReplaceAll(ansi.Strip(strings.TrimRight(line, "\r")), "\t", "    ")
		out = append(out, l)
	}
	return out
}

// logLevel picks out lines that look like errors or warnings.
func logLevel(text string) design.Level {
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
	}
	switch text = strings.ToLower(text); {
	case has("error", "fatal", "panic", "exception"):
		return design.Bad
	case has("warn"):
		return design.Warn
	}
	return design.Calm
}

// drawnLog is a log as it's drawn: the same line again and again is one,
// and a time isn't said twice.
func drawnLog(lines []logLine) []design.LogLine {
	var out []design.LogLine
	for _, l := range lines {
		d := design.LogLine{Say: l.text, Level: logLevel(l.text), Times: 1}
		if !l.at.IsZero() {
			d.When = l.at.Local().Format("15:04:05")
			if rest := ownStamp.ReplaceAllString(l.text, ""); rest != "" {
				d.Say = rest
			}
		}
		if say, level, leveled, ok := plainJSON(d.Say); ok {
			d.Say, d.Rest = say, len([]rune(say))
			if at := strings.Index(say, "  "); at >= 0 {
				d.Rest = len([]rune(say[:at]))
			}
			if leveled {
				d.Level = level
			}
		}
		if n := len(out); n > 0 && out[n-1].Say == d.Say {
			out[n-1].Times++
			out[n-1].When = d.When
			continue
		}
		out = append(out, d)
	}
	return out
}

// sourceName is what a source is called.
func sourceName(source string) string {
	if source == "" || source == ownLog {
		return "opsie's own"
	}
	_, name, _ := strings.Cut(source, ":")
	return strings.TrimSuffix(name, ".service")
}

// ownLines is what was done from opsie, oldest first. What isn't of today
// comes after a line with its day.
func (m *Model) ownLines() []shownLine {
	m.loadRuns()
	var out []shownLine
	say := func(at time.Time, text string, level design.Level, run int64) {
		out = append(out, shownLine{at: at, run: run, LogLine: design.LogLine{When: at.Local().Format("15:04:05"), Say: text, Level: level, Times: 1}})
	}
	for _, r := range m.runs {
		switch {
		case r.failed():
			text := r.Title + ": failed"
			if r.Err != "" {
				text += ", " + firstLine(strings.Split(r.Err, "\n"))
			}
			say(r.Ended, text, design.Bad, r.ID)
		case r.State == "stopped":
			say(r.Ended, r.Title+": stopped", design.Warn, r.ID)
		case r.Partly:
			say(r.Ended, r.Done, design.Warn, r.ID)
		default:
			say(r.Ended, r.Done, design.Calm, r.ID)
		}
	}
	for _, a := range m.auditList() {
		if slices.ContainsFunc(m.runs, func(r runRecord) bool { return r.covers(a.Time) }) {
			continue
		}
		switch {
		case a.Unfinished:
			say(a.Time, describeAction(a.Entry)+": no result, opsie closed while it ran", design.Warn, 0)
		case a.Result == "failed":
			say(a.Time, describeAction(a.Entry)+": failed, "+a.Error, design.Bad, 0)
		default:
			say(a.Time, describeAction(a.Entry), design.Calm, 0)
		}
	}
	slices.SortStableFunc(out, func(a, b shownLine) int { return a.at.Compare(b.at) })
	return out
}

// byDay puts the day before the first line of each, with an empty row over
// it.
func byDay(list []shownLine, now time.Time) []shownLine {
	var out []shownLine
	day := ""
	mark := func(at time.Time, say string) {
		out = append(out, shownLine{at: at, LogLine: design.LogLine{Say: say, Mark: true, Times: 1}})
	}
	const format = "Monday 2 January"
	today, yesterday := now.Local().Format(format), now.Local().AddDate(0, 0, -1).Format(format)
	for _, l := range list {
		if !l.at.IsZero() {
			if d := l.at.Local().Format("Monday 2 January"); d != day {
				if day = d; len(out) > 0 {
					mark(l.at, "")
				}
				switch d {
				case today:
					d = "Today"
				case yesterday:
					d = "Yesterday"
				}
				mark(l.at, d)
			}
		}
		out = append(out, l)
	}
	return out
}

// logLines are the lines on the page: the log's, less what was narrowed
// away.
func (m *Model) logLines() []shownLine {
	v := &m.logs
	want := strings.Fields(strings.ToLower(v.input.Value()))
	key := strings.Join([]string{v.source, strconv.Itoa(v.gen), strconv.Itoa(len(v.lines)), strconv.FormatBool(v.errors), strings.Join(want, " ")}, "|")
	if v.source != "" && v.shownFor == key {
		return v.shown
	}
	var all []shownLine
	if v.source == "" {
		all = m.ownLines()
	} else {
		lines := v.lines
		for i := 0; i < len(lines); {
			// The same thing again and again is one line.
			n := i + 1
			for n < len(lines) && lines[n].text == lines[i].text {
				n++
			}
			if n-i < tooMany {
				n = i + 1
			}
			d := drawnLog(lines[i:n])[0]
			all = append(all, shownLine{at: lines[n-1].at, LogLine: d, part: goesOn(lines[i].text)})
			i = n
		}
	}
	var out []shownLine
	v.within = nil
	for _, l := range newestFirst(all, func(l shownLine) bool { return l.part }) {
		text := strings.ToLower(l.Say)
		if slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(text, w) }) {
			continue
		}
		v.within = append(v.within, l)
		if !v.errors || l.Level == design.Bad {
			out = append(out, l)
		}
	}
	v.shown, v.shownFor = byDay(out, m.now), key
	return v.shown
}

// newestOf is the first line that isn't a day's name.
func newestOf(list []shownLine) int {
	return max(slices.IndexFunc(list, func(l shownLine) bool { return !l.Mark }), 0)
}

// logAt is the selected line: the newest while the page follows.
func (m *Model) logAt(list []shownLine) int {
	if !m.logs.held {
		return newestOf(list)
	}
	return min(max(m.logs.sel, 0), max(len(list)-1, 0))
}

func (m *Model) logLine() (shownLine, bool) {
	list := m.logLines()
	if len(list) == 0 {
		return shownLine{}, false
	}
	return list[m.logAt(list)], true
}

// logSources are the logs a chip leads to: those of the containers, the
// ones in trouble first.
func (m *Model) logSources() []string {
	var bad, rest []string
	for _, c := range m.facts.Containers {
		if levelOf(must(m.containerLook(c))) != design.Calm {
			bad = append(bad, "ctr:"+c.Name)
		} else {
			rest = append(rest, "ctr:"+c.Name)
		}
	}
	slices.Sort(bad)
	slices.Sort(rest)
	return append(bad, rest...)
}

func (m *Model) logPage() *design.Log {
	v := &m.logs
	list := m.logLines()
	out := &design.Log{Selected: m.logAt(list), Filter: v.input.Value(), Following: !v.held, Title: m.logTitle(), Note: m.logNote(list)}
	for _, l := range list {
		out.Lines = append(out.Lines, l.LogLine)
	}
	line, _ := m.logLine()
	out.Chart, out.Moment = m.logChart(line)
	if v.typing {
		out.Input = v.field()
	}
	out.Chips = []design.Chip{{ID: "more", Label: "Logs"}, {ID: "errors", Label: "Errors", On: v.errors}, {ID: "filter", Label: "Filter"}}
	if words := strings.TrimSpace(v.input.Value()); words != "" {
		out.Chips[2] = design.Chip{ID: "filter", Label: words, On: true}
	}
	if v.held {
		out.Chips = append(out.Chips, design.Chip{ID: "follow", Label: "Newest"})
	}

	switch {
	case v.source != "" && (m.admin == nil || !m.admin.Alive()) && !v.loaded:
		out.Empty = "Logs can only be read with admin access."
	case v.source != "" && !v.loaded:
		out.Empty = "Reading the log…"
	case v.err != "" && len(v.lines) == 0:
		out.Empty = "Couldn't read the log: " + v.err
	case v.input.Value() != "":
		out.Empty = "No line has that in it."
	case v.errors:
		out.Empty = "No errors here."
	case v.source == "":
		out.Empty = "Nothing was done from opsie yet."
	default:
		out.Empty = "The log is empty."
	}
	return out
}

func (m *Model) logsHints() []hint {
	v := &m.logs
	if v.typing {
		return []hint{{key: "/", input: v.field()}, {key: "⏎", label: "keep", press: func(m *Model) tea.Cmd { m.logs.typing = false; return nil }},
			{key: "esc", label: "clear", press: func(m *Model) tea.Cmd { m.stopTyping(); return nil }}}
	}
	press := func(key string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd { cmd, _ := m.logsKey(key); return cmd }
	}
	filter := "filter"
	if words := strings.TrimSpace(v.input.Value()); words != "" {
		filter = words
	}
	out := []hint{{key: "/", label: filter, press: press("/")}, {key: "s", label: "another log", press: press("s")},
		{key: "v", label: map[bool]string{true: "all lines", false: "only errors"}[v.errors], press: press("v")},
		{key: "e E", label: "next error"}, {key: "←→", label: "move in time"}}
	if v.held {
		out = append(out, hint{key: "⏎", label: "open", press: func(m *Model) tea.Cmd { return m.openLogLine() }},
			hint{key: "g", label: "follow", press: func(m *Model) tea.Cmd { m.logs.held = false; m.lists[tabLogs].follow = true; return nil }})
	}
	if v.input.Value() != "" || v.errors {
		out = append(out, hint{key: "esc", label: "show all", press: press("esc")})
	}
	return append(out, hint{key: "ctrl+k", label: "find", press: func(m *Model) tea.Cmd { return m.openFind() }})
}

// logsKey handles the keys that are the page's own; done is false for the
// rest.
func (m *Model) logsKey(key string) (cmd tea.Cmd, done bool) {
	v := &m.logs
	switch key {
	case "/":
		return m.startTyping(), true
	case "v":
		return m.logsNarrow("errors"), true
	case "o":
		return m.logsNarrow(ownLog), true
	case "s":
		return m.logsNarrow("more"), true
	case "e", "E", "]", "[":
		// [ is earlier and ] later, as on every page, and earlier is down.
		m.nextError(key == "e" || key == "[")
		return nil, true
	case "left", "right":
		m.logStep(map[string]int{"left": -1, "right": 1}[key])
		return nil, true
	case "esc":
		switch {
		case v.input.Value() != "":
			m.stopTyping()
		case v.errors:
			return m.logsNarrow("errors"), true
		default:
			v.held = false
			m.lists[tabLogs].follow = true
		}
		return nil, true
	}
	return nil, false
}

// field is what's being typed.
func (v *logState) field() *design.Input {
	return &design.Input{Value: v.input.Value(), Hint: "only lines with…", At: v.input.Position()}
}

func (m *Model) startTyping() tea.Cmd {
	v := &m.logs
	text := v.input.Value()
	v.input = textinput.New()
	v.input.CharLimit = 80
	v.input.SetValue(text)
	v.typing = true
	return v.input.Focus()
}

func (m *Model) stopTyping() {
	m.logs.typing = false
	m.logs.input.SetValue("")
	m.lists[tabLogs].follow = true
}

func (m *Model) filterKey(msg tea.KeyPressMsg) tea.Cmd {
	v := &m.logs
	switch msg.String() {
	case "enter":
		v.typing = false
	case "esc":
		m.stopTyping()
	case "up":
		m.logsMove(-1)
	case "down":
		m.logsMove(1)
	default:
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(msg)
		v.held = false
		m.lists[tabLogs].follow = true
		return cmd
	}
	return nil
}

// logsMove selects another line. The newest is followed again.
func (m *Model) logsMove(delta int) {
	list := m.logLines()
	i := m.logAt(list) + delta
	// A day isn't something to select.
	by := 1
	if delta < 0 {
		by = -1
	}
	for i = max(i, 0); i < len(list) && list[i].Mark; i += by {
		if i == 0 {
			by = 1
		}
	}
	m.pickLine(i, list)
}

func (m *Model) pickLine(i int, list []shownLine) {
	v := &m.logs
	v.sel = min(max(i, 0), max(len(list)-1, 0))
	v.held = v.sel > newestOf(list)
	if v.sel < len(list) {
		v.on = list[v.sel]
	}
	m.lists[tabLogs].follow = true
}

// nextError goes to the next error down the list, or up it. From the newest
// line, while it isn't lit, that can be the line itself.
func (m *Model) nextError(down bool) {
	list := m.logLines()
	by, from := 1, m.logAt(list)
	if !down {
		by = -1
	}
	if m.logs.held || !down {
		from += by
	}
	for i := from; i >= 0 && i < len(list); i += by {
		if list[i].Level == design.Bad {
			m.pickLine(i, list)
			m.logs.held = true
			return
		}
	}
}

// logsNarrow does what a chip does.
func (m *Model) logsNarrow(id string) tea.Cmd {
	switch id {
	case "errors":
		m.logs.errors, m.logs.held = !m.logs.errors, false
		m.lists[tabLogs].follow = true
		return nil
	case "more":
		return m.openLogsList()
	case "filter":
		return m.startTyping()
	case "follow":
		m.logs.held = false
		m.lists[tabLogs].follow = true
		return nil
	}
	return m.openLog(id)
}

// tapLogLine selects a line, which shows all of it, and opens the one
// that's selected already.
func (m *Model) tapLogLine(i int) tea.Cmd {
	list := m.logLines()
	if i < len(list) && list[i].Mark {
		return nil
	}
	if m.logs.held && i == m.logAt(list) {
		return m.openLogLine()
	}
	m.pickLine(i, list)
	m.logs.held = true
	return nil
}

// openLogLine opens what a line is about: what was done, with its steps,
// or whatever wrote it.
func (m *Model) openLogLine() tea.Cmd {
	l, ok := m.logLine()
	switch {
	case !ok || l.Mark:
		return nil
	case !m.logs.held:
		// Nothing is lit while it follows: the newest is first.
		m.pickLine(newestOf(m.logLines()), m.logLines())
		m.logs.held = true
		return nil
	case m.logs.source != "":
		return m.visit(tabServices, m.logs.source)
	case l.run != 0:
		m.modal = &modal{key: runKey(l.run)}
	default:
		m.modal = &modal{key: "audit"}
	}
	return nil
}
