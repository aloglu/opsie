package tui

import (
	"cmp"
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
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/systemd"
)

// The Logs page: everything that was written on the server in one list,
// newest first, following the newest line, or one log of it. What was done
// from opsie is a log like the rest.

const (
	logsEvery = 2 * time.Second
	// logsFirst is how many lines are read at first, and logsMost how many
	// at most; in between there are logsMore times as many each time you
	// get near the oldest.
	logsFirst = 2000
	logsMore  = 4
	logsMost  = priv.MaxLogEntries
	// logsOverlap is how far back what's new is read again: what's written
	// at the same moment doesn't all get into a log at that moment.
	logsOverlap = 3 * time.Second
	// traceGap is how long after a line the ones that go on with it come at
	// most.
	traceGap = 2 * time.Second
	// ownLog is the source that's what was done from opsie.
	ownLog = "own"
)

// logState is what the page shows. source is whose log it is, as sourceOf
// names them, or "" for everything.
type logState struct {
	source string
	lines  []logLine
	err    string
	// missing says whose lines aren't there, because they can't be read.
	missing string
	loaded  bool
	busy    bool
	// gen is another with every reading, and rev with every one that brought
	// something new.
	gen, rev int
	// want is how many lines are asked for, and more is set when there are
	// older ones than those.
	want int
	more bool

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
	at     time.Time
	run    int64
	source string
	// before is when it was written the other times, if it was.
	before []time.Time
}

// is reports whether it's the same line, in a list made again.
func (l shownLine) is(o shownLine) bool {
	return l.at.Equal(o.at) && l.Say == o.Say && l.Mark == o.Mark && l.Who == o.Who
}

type logLine struct {
	at   time.Time
	text string
	// source is whose log it's in, if any, and who wrote it.
	source, who string
	priority    int
	// drawn is how it's drawn, worked out once, when it was read.
	drawn design.LogLine
}

type (
	logsMsg struct {
		source  string
		lines   []logLine
		missing string
		// since is set when it's only what's new.
		since time.Time
		more  bool
		err   error
	}
	logsDueMsg int
)

// openLog goes to the Logs page with one log on it.
func (m *Model) openLog(source string) tea.Cmd {
	if source != m.logs.source || m.tab != tabLogs {
		m.logs = logState{source: source, gen: m.logs.gen + 1, rev: m.logs.rev + 1}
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

// fetchLogs reads what's on the page, or only what's new if it was read
// before.
func (m *Model) fetchLogs() tea.Cmd {
	v := &m.logs
	if v.source == ownLog || v.busy || m.admin == nil || !m.admin.Alive() {
		return nil
	}
	v.want = max(v.want, logsFirst)
	var since time.Time
	if n := len(v.lines); v.loaded && n > 0 && !v.lines[n-1].at.IsZero() {
		since = v.lines[n-1].at.Add(-logsOverlap).Truncate(time.Second)
	}
	return m.readLogs(since)
}

func (m *Model) readLogs(since time.Time) tea.Cmd {
	v := &m.logs
	v.busy = true
	admin, source := m.admin, v.source
	args := map[string]string{"of": source, "lines": strconv.Itoa(v.want)}
	if !since.IsZero() {
		args["since"] = since.Format(time.RFC3339Nano)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var got priv.LogRead
		err := admin.Call(ctx, "logs.read", args, &got)
		return logsMsg{source: source, lines: logEntries(got.Lines), missing: got.Missing, since: since, more: got.More, err: err}
	}
}

// logEntries are the helper's lines, with how each is drawn.
func logEntries(list []priv.LogEntry) []logLine {
	out := make([]logLine, 0, len(list))
	for _, e := range list {
		if strings.TrimSpace(e.Text) == "" {
			continue
		}
		l := logLine{at: e.At, text: plainText(e.Text), source: e.Of, who: e.Who, priority: e.Priority}
		if who, say, ok := firewallLine(l.text); ok {
			l.who, l.text, l.priority = who, say, 0
		} else if e.Of == "" && strings.Contains(l.text, "COMMAND=") {
			l.text = sudoLine(l.text)
		}
		l.drawn = drawLine(l)
		out = append(out, l)
	}
	return out
}

func (m *Model) logsUpdated(msg logsMsg) tea.Cmd {
	v := &m.logs
	if v.source != msg.source {
		return nil
	}
	v.busy, v.loaded = false, true
	v.gen++
	if msg.err != nil {
		v.err = msg.err.Error()
	} else {
		v.err, v.missing = "", msg.missing
		v.take(msg)
	}
	gen := v.gen
	return tea.Tick(logsEvery, func(time.Time) tea.Msg { return logsDueMsg(gen) })
}

// take puts what was read with what was there.
func (v *logState) take(msg logsMsg) {
	same := func(a, b logLine) bool { return a.at.Equal(b.at) && a.text == b.text && a.who == b.who }
	if msg.since.IsZero() || msg.more {
		// All of it, or so much is new that some of what came in between
		// isn't there: it starts again from the newest.
		v.more = msg.more
		if !slices.EqualFunc(v.lines, msg.lines, same) {
			v.lines = msg.lines
			v.rev++
		}
		return
	}
	from := len(v.lines)
	for from > 0 && !v.lines[from-1].at.Before(msg.since) {
		from--
	}
	if slices.EqualFunc(v.lines[from:], msg.lines, same) {
		return
	}
	v.lines = append(v.lines[:from:from], msg.lines...)
	if over := len(v.lines) - logsMost; over > 0 {
		v.lines, v.more = v.lines[over:], true
	}
	v.rev++
}

// olderLogs reads further back once you're near the oldest line there is,
// which is also when what's looked for leaves few.
func (m *Model) olderLogs() tea.Cmd {
	v := &m.logs
	if m.tab != tabLogs || v.source == ownLog || !v.loaded || !v.more || v.busy || v.err != "" || v.want >= logsMost || m.admin == nil || !m.admin.Alive() {
		return nil
	}
	list := m.logLines()
	at := m.lists[tabLogs].scroll + m.height
	if v.held {
		at = max(at, v.sel)
	}
	if at+m.height < len(list) {
		return nil
	}
	v.want = min(v.want*logsMore, logsMost)
	return m.readLogs(time.Time{})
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
		l.text = plainText(line)
		l.drawn = drawLine(l)
		out = append(out, l)
	}
	return out
}

func plainText(s string) string {
	s = strings.TrimRight(s, "\r")
	if strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x9b }) {
		s = strings.ReplaceAll(ansi.Strip(s), "\t", "    ")
	}
	return s
}

var (
	firewallRe = regexp.MustCompile(`^\[UFW ([A-Z ]+)\] `)
	fieldRe    = regexp.MustCompile(`\b(IN|SRC|DPT|PROTO)=(\S+)`)
)

// firewallLine says what a line of the firewall's does, which is the
// kernel's with everything about a packet in it. It's the firewall at work,
// and not something wrong, whatever the kernel calls it.
func firewallLine(text string) (who, say string, ok bool) {
	did := firewallRe.FindStringSubmatch(text)
	if did == nil {
		return "", "", false
	}
	f := map[string]string{}
	for _, m := range fieldRe.FindAllStringSubmatch(text, -1) {
		f[m[1]] = m[2]
	}
	if f["SRC"] == "" {
		return "", "", false
	}
	verb := map[string]string{"BLOCK": "Blocked", "LIMIT BLOCK": "Blocked, too many tries:", "ALLOW": "Let in", "AUDIT": "Saw"}[did[1]]
	if verb == "" {
		verb = "UFW " + strings.ToLower(did[1]) + ":"
	}
	say = verb + " " + f["SRC"]
	if f["DPT"] != "" {
		say += " on port " + f["DPT"]
	}
	if f["PROTO"] != "" {
		say += ", " + strings.ToLower(f["PROTO"])
	}
	if f["IN"] != "" {
		say += " through " + f["IN"]
	}
	return "firewall", say, true
}

// sudoRe is what sudo writes of a command it ran, and not of one it
// refused, which has the reason before the TTY.
var sudoRe = regexp.MustCompile(`^\s*(\S+) : (?:TTY=\S+ ; )?PWD=.*? ; USER=(\S+) ; (?:\S+=\S* ; )*?COMMAND=(.+)$`)

// sudoLine says who ran what.
func sudoLine(text string) string {
	if f := sudoRe.FindStringSubmatch(text); f != nil {
		return f[1] + " ran " + f[3] + " as " + f[2]
	}
	return strings.TrimSpace(text) // it starts with spaces, as what goes on does
}

// strangerRe is what sshd says of those who didn't get as far as logging
// in. It calls that an error, but anyone on the internet can make it say
// so; who tries to get in is on Security.
var strangerRe = regexp.MustCompile(`\[preauth\]$|^error: kex_|^error: maximum authentication attempts`)

// lineLevel is how bad a line is: what the program calls it, or if it only
// calls it a message, what's in it.
func lineLevel(l logLine) design.Level {
	switch {
	case l.who == "firewall", strangerRe.MatchString(l.text):
		return design.Calm
	case l.priority >= 1 && l.priority <= 3:
		return design.Bad
	case l.priority == 4:
		return max(design.Warn, logLevel(l.text))
	}
	return logLevel(l.text)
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

// drawLine is a line as it's drawn. A time isn't said twice.
func drawLine(l logLine) design.LogLine {
	d := design.LogLine{Who: l.who, Say: l.text, Level: lineLevel(l), Times: 1}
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
	return d
}

// drawnLog is a log as it's drawn, where the same line again and again is
// one.
func drawnLog(lines []logLine) []design.LogLine {
	var out []design.LogLine
	for _, l := range lines {
		d := l.drawn
		if n := len(out); n > 0 && out[n-1].Say == d.Say {
			out[n-1].Times++
			out[n-1].When = d.When
			continue
		}
		out = append(out, d)
	}
	return out
}

// entry is what was written at once: a line, or one with those that go on
// with it.
type entry struct {
	lines []shownLine
	text  string
	gone  bool
}

// entriesOf puts lines that belong together in one entry, oldest first.
// Others can write in between, so it's per log: a line goes on with the one
// before it in its own log, and the same line again in that log is one.
func entriesOf(lines []logLine, named bool) []*entry {
	out := make([]*entry, 0, len(lines))
	last := map[string]*entry{}
	for _, l := range lines {
		d := shownLine{at: l.at, source: l.source, LogLine: l.drawn}
		if !named {
			d.Who = ""
		}
		whose := l.source + "|" + l.who
		was := last[whose]
		if was != nil {
			end := &was.lines[len(was.lines)-1]
			switch {
			case goesOn(l.text) && l.at.Sub(end.at) <= traceGap:
				was.lines = append(was.lines, d)
				continue
			case was.text == l.text && len(was.lines) == 1:
				// It's where it was written last.
				d.Times = end.Times + 1
				d.before = append(end.before, end.at)
				was.gone = true
			}
		}
		e := &entry{lines: []shownLine{d}, text: l.text}
		last[whose] = e
		out = append(out, e)
	}
	return slices.DeleteFunc(out, func(e *entry) bool { return e.gone })
}

// sourceName is what a source is called.
func sourceName(source string) string {
	switch source {
	case "":
		return "Everything"
	case ownLog:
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
	var own []shownLine
	if v.source == ownLog || v.source == "" && (v.loaded || m.locked()) {
		own = m.ownLines()
	}
	lately := ""
	if n := len(own); n > 0 {
		lately = own[n-1].Say
	}
	key := strings.Join([]string{v.source, strconv.Itoa(v.rev), strconv.Itoa(len(own)), lately, strconv.FormatBool(v.errors), m.now.Local().Format(time.DateOnly), strings.Join(want, " ")}, "|")
	if v.shownFor == key {
		return v.shown
	}
	all := entriesOf(v.lines, v.source == "")
	if v.source == "" && v.more && len(v.lines) > 0 {
		// From before the oldest of the rest, they'd look as if nothing else
		// was written then.
		from := v.lines[0].at
		own = slices.DeleteFunc(own, func(l shownLine) bool { return l.at.Before(from) })
	}
	for _, l := range own {
		if v.source == "" {
			l.Who = "opsie"
		}
		all = append(all, &entry{lines: []shownLine{l}})
	}
	if len(own) > 0 {
		slices.SortStableFunc(all, func(a, b *entry) int { return a.lines[0].at.Compare(b.lines[0].at) })
	}
	var out []shownLine
	v.within = nil
	for _, e := range slices.Backward(all) {
		for _, l := range e.lines {
			text := strings.ToLower(l.Who + " " + l.Say)
			if slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(text, w) }) {
				continue
			}
			v.within = append(v.within, l)
			if !v.errors || l.Level == design.Bad {
				out = append(out, l)
			}
		}
	}
	v.shown, v.shownFor = byDay(out, m.now), key
	return v.shown
}

// locked reports whether logs can't be read, for want of admin access.
func (m *Model) locked() bool {
	return !m.logs.loaded && (m.admin == nil && m.adminErr != nil || m.admin != nil && !m.admin.Alive())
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
	case v.source != ownLog && m.locked():
		out.Empty = "Logs can only be read with admin access."
	case v.source != ownLog && !v.loaded:
		out.Empty = "Reading the log…"
	case v.err != "" && len(v.lines) == 0:
		out.Empty = "Couldn't read the log: " + v.err
	case v.input.Value() != "":
		out.Empty = "No line has that in it."
	case v.errors:
		out.Empty = "No errors here."
	case v.source == ownLog:
		out.Empty = "Nothing was done from opsie yet."
	default:
		out.Empty = "The log is empty."
	}
	return out
}

func (m *Model) logsHints() []hint {
	v := &m.logs
	if v.typing {
		return []hint{{key: "f", input: v.field()}, {key: "⏎", label: "keep", press: func(m *Model) tea.Cmd { m.logs.typing = false; return nil }},
			{key: "esc", label: "clear", press: func(m *Model) tea.Cmd { m.stopTyping(); return nil }}}
	}
	press := func(key string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd { cmd, _ := m.logsKey(key); return cmd }
	}
	filter := "filter"
	if words := strings.TrimSpace(v.input.Value()); words != "" {
		filter = words
	}
	out := []hint{{key: "f", label: filter, press: press("f")}, {key: "s", label: "another log", press: press("s")},
		{key: "v", label: map[bool]string{true: "all lines", false: "only errors"}[v.errors], press: press("v")},
		{key: "e E", label: "next error"}, {key: "←→", label: "move in time"}}
	if v.held {
		out = append(out, hint{key: "⏎", label: "open", press: func(m *Model) tea.Cmd { return m.openLogLine() }},
			hint{key: "g", label: "follow", press: func(m *Model) tea.Cmd { m.logs.held = false; m.lists[tabLogs].follow = true; return nil }})
	}
	if v.input.Value() != "" || v.errors {
		out = append(out, hint{key: "esc", label: "show all", press: press("esc")})
	} else if v.source != "" && !v.held {
		out = append(out, hint{key: "esc", label: "everything", press: press("esc")})
	}
	return out
}

// logsKey handles the keys that are the page's own; done is false for the
// rest.
func (m *Model) logsKey(key string) (cmd tea.Cmd, done bool) {
	v := &m.logs
	switch key {
	case "f":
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
		case !v.held && v.source != "":
			return m.openLog(""), true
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

// logsMove selects another line. While the page follows the newest nothing
// is lit, so the first step down lights that one, and a step up from it
// follows again.
func (m *Model) logsMove(delta int) {
	list := m.logLines()
	newest := newestOf(list)
	i := newest - 1
	if m.logs.held {
		i = m.logAt(list)
	}
	if i += delta; i < newest {
		m.logs.held = false
		m.lists[tabLogs].follow = true
		return
	}
	// A day isn't something to select.
	by := 1
	if delta < 0 {
		by = -1
	}
	for i < len(list) && list[i].Mark {
		i += by
	}
	m.pickLine(i, list)
}

// pickLine lights a line, which stops following.
func (m *Model) pickLine(i int, list []shownLine) {
	v := &m.logs
	if len(list) == 0 {
		return
	}
	v.sel, v.held = min(max(i, 0), len(list)-1), true
	v.on = list[v.sel]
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
	l.source = cmp.Or(l.source, m.logs.source)
	switch {
	case !ok || l.Mark:
		return nil
	case !m.logs.held:
		// Nothing is lit while it follows: the newest is first.
		m.pickLine(newestOf(m.logLines()), m.logLines())
		m.logs.held = true
		return nil
	case l.run != 0:
		m.modal = &modal{key: runKey(l.run)}
	case l.Who == "opsie" || m.logs.source == ownLog:
		m.modal = &modal{key: "audit"}
	case !m.hasLogOf(l.source):
		return m.setFlash("There's nothing more about "+cmp.Or(l.Who, "it"), flashInfo, 4*time.Second)
	default:
		m.modal = &modal{key: l.source}
	}
	return m.entered()
}

// hasLogOf reports whether what writes a log can be opened.
func (m *Model) hasLogOf(source string) bool {
	if name, ok := strings.CutPrefix(source, "ctr:"); ok {
		_, there := m.container(name)
		return there
	}
	name, ok := strings.CutPrefix(source, "unit:")
	return ok && slices.ContainsFunc(m.svc.units, func(u systemd.Unit) bool { return u.Name == name })
}
