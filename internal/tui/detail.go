package tui

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/backup"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
)

type stage int

const (
	stageView stage = iota
	stageConfirm
	stageCountdown
	stageInput
	// stageJob is an action that was asked for: its steps, and how it went.
	stageJob
)

// modal is the detail view of one item. key says what it shows
// ("result:<id>", "ctr:<name>", "proj:<name>", "prune"); its content is
// rebuilt from current data on every frame, so it stays live.
type modal struct {
	// at is when it was opened from a row.
	at    time.Time
	key   string
	stage stage
	// deep are the details behind its card: see card.go.
	deep bool
	// focus is the choice that's lit, or link the link that is.
	focus int
	link  string
	// arrived is set once a key was pressed in it, or what's lit was chosen
	// some other way: until then the first thing there is stays lit. seek asks for the
	// lit link to be scrolled to.
	arrived, seek bool
	// span is the stretch its charts are of, or none for the page's. was is the
	// time that was shown before you moved through it here.
	span    span
	was     *when
	fix     health.Fix
	count   int
	countID int
	err     string
	// scroll is how far it's scrolled and most how far it goes, and
	// actScroll and actMost are the action's.
	scroll, most       int
	actScroll, actMost int
	// pick is the choice of an action that's lit, or -1 for none; follow
	// keeps what it prints at its end.
	pick   int
	follow bool
	// job is the one whose screen it is, at stageJob, and jobState how that
	// was when what's lit was chosen. record is a run from before, of which
	// only the record is left.
	job      *job
	jobState runState
	record   bool
	// input is the field for a fix that asks for a value.
	input tea.TextInput
	// direct modals went straight to their one action, so backing out of
	// it closes them.
	direct bool
	// prev is the modal this one was opened from, which closing it goes
	// back to. through is set when nobody opened that: it's the section this
	// is in, and closing this one closes both.
	prev    *modal
	through bool
}

// detail is what there is to say about one thing, and what can be done
// with it.
type detail struct {
	title    string
	headline state
	body     content
	fixes    []health.Fix
	// ask is the question its fixes are the answers to, if there's one.
	ask string
	// list is set on what's opened for its rows: see card.go. within is what
	// there is in its details, where their names don't say it well.
	list bool
	// stage and part are set while it's measured, and once that's over.
	stage design.Stage
	part  float64
	// whole is set on a card that has all there is to say on it.
	whole  bool
	within string
	// links are rows that open something else, under the heading
	// linksTitle.
	links      []link
	linksTitle string
	// tables are lists as on a page, whose rows open.
	tables []design.Table
	// section is what it is of its page, if it's one.
	section *design.Section
}

// row is the row of its tables with that item, if there's one.
func (d detail) row(id string) design.Line {
	for _, t := range d.tables {
		for _, r := range t.Rows {
			if r.ID == id && id != "" {
				return r
			}
		}
	}
	return design.Line{}
}

// opens are what opens from it, in order: facts that are links, and then
// the rows.
func (d detail) opens() []string {
	var out []string
	for _, f := range d.body.facts {
		if f.ID != "" && !slices.Contains(out, f.ID) {
			out = append(out, f.ID)
		}
	}
	for _, t := range d.tables {
		for _, r := range t.Rows {
			out = append(out, r.ID)
		}
	}
	for _, l := range d.links {
		out = append(out, l.key)
	}
	return out
}

// state is how something is, in a word or two.
type state struct {
	status health.Status
	text   string
	// tone is On when that's good news, not only calm, and for a setting how
	// it is.
	tone design.Tone
}

// content is the body of a detail, in the order it's drawn: what it's
// about, charts, facts, the rest of its text, and the last lines of a log.
type content struct {
	news   []string // how what was done to it went, over everything else
	about  []string
	charts []design.Chart
	// now are its readings at this moment, for the card. Without them they're
	// those of the charts.
	now      []design.Chart
	off      bool // there's nothing to read now, whatever was recorded
	moment   design.Moment
	span     span // what the charts are of, and can what they can be of
	can      []span
	facts    []design.Fact
	more     []string
	logTitle string
	log      []design.LogLine
}

// readings are what a card has of its charts.
func (c content) readings() []design.Chart {
	switch {
	case c.off:
		return nil
	case len(c.now) > 0:
		return c.now
	}
	return c.charts
}

// link is a row of a detail view that opens another one.
type link struct {
	key, name, say string
	status         health.Status
}

// detailBuilder collects a detail's body. What's said before the first
// fact is what it's about; what comes later is the rest.
type detailBuilder struct {
	t    theme
	body content
	// para is set after a paragraph, which gets an empty row after it.
	para bool
}

func (b *detailBuilder) text(s string, style tea.Style) {
	list := &b.body.about
	if len(b.body.facts)+len(b.body.more) > 0 {
		list = &b.body.more
	}
	if len(*list) > 0 {
		*list = append(*list, "")
	}
	*list = append(*list, style.Render(s))
	b.para = true
}

// kv adds a name and what it is. Without a name it's more of the last one.
func (b *detailBuilder) kv(k, v string) {
	b.body.facts = append(b.body.facts, design.Fact{Name: k, Value: v})
	b.para = false
}

// opens is a fact that opens something.
func (b *detailBuilder) opens(k, v, key string) {
	b.body.facts = append(b.body.facts, design.Fact{Name: k, Value: v, ID: key})
	b.para = false
}

// row adds a line of its own.
func (b *detailBuilder) row(s string) {
	if b.para && len(b.body.more) > 0 {
		b.body.more = append(b.body.more, "")
	}
	b.para = false
	b.body.more = append(b.body.more, s)
}

// heading is a title over the rows after it.
func (b *detailBuilder) heading(s string) {
	if len(b.body.more) > 0 {
		b.body.more = append(b.body.more, "")
	}
	b.para = false
	b.body.more = append(b.body.more, b.t.bold.Render(s))
}

func (b *detailBuilder) chart(c design.Chart) { b.body.charts = append(b.body.charts, c) }

// share is a fact that's part of something, in the color of how near it is
// to too much.
func (b *detailBuilder) share(k string, pct, warn, crit float64, v string) {
	b.kv(k, b.t.levelText(pct, warn, crit).Render(v))
}

func headline(_ theme, s health.Status, word, summary string) state {
	// What runs says so in the same color wherever it does, also an app with a
	// container that's off, as one that only had to run once is.
	running := word == "running"
	if summary != "" {
		word += " · " + summary
	}
	tone := design.Usual
	if s == health.OK || s == health.Info && running {
		tone = design.On
	}
	return state{status: s, text: word, tone: tone}
}

func statusWord(s health.Status) string {
	switch s {
	case health.Crit:
		return "problem"
	case health.Warn:
		return "warning"
	case health.Unknown:
		return "unknown"
	case health.Info:
		return "info"
	}
	return "ok"
}

// detailFor is a detail view's content, with the jobs done to it at the
// top.
func (m *Model) detailFor(key string) detail {
	d := m.withJobs(key, m.withBefore(key, m.detailOf(key)))
	if f, ok := m.homeFix(key); ok && !slices.ContainsFunc(d.fixes, func(g health.Fix) bool { return g.Page() == f.Page() }) {
		d.fixes = append(d.fixes[:len(d.fixes):len(d.fixes)], f)
	}
	d.fixes = health.Arrange(d.fixes, d.headline.status >= health.Warn)
	return d
}

// goneTitle is what the details of something that isn't there are called.
const goneTitle = "Gone"

func (m *Model) detailOf(key string) detail {
	b := &detailBuilder{t: m.th}
	switch {
	case strings.HasPrefix(key, "run:"):
		return m.runDetail(strings.TrimPrefix(key, "run:"), b)
	case strings.HasPrefix(key, "result:"):
		return m.resultDetail(strings.TrimPrefix(key, "result:"), b)
	case strings.HasPrefix(key, "ctr:"):
		return m.containerDetail(strings.TrimPrefix(key, "ctr:"), b)
	case strings.HasPrefix(key, "proj:"):
		return m.projectDetail(strings.TrimPrefix(key, "proj:"), b)
	case strings.HasPrefix(key, "sum:"):
		return m.sumDetail(key, b)
	case key == logsList:
		return m.logsListDetail(b)
	case key == "events":
		return m.eventsDetail(b)
	case key == "shutdown", key == "reboot" && m.facts.Scheduled.Off():
		return m.shutdownDetail(b)
	case key == "restart" || key == "reboot":
		return m.restartDetail(b)
	case key == "clock":
		return m.clockDetail(b)
	case key == "stale:all":
		return m.restartAllDetail(b)
	case key == "attention":
		return m.attentionDetail(b)
	case key == "fine":
		return m.fineDetail(b)
	case key == "prune" || strings.HasPrefix(key, "prune:"):
		return m.pruneDetail(b)
	case key == "history:net":
		return m.netHistoryDetail(b)
	case key == "history:io":
		return m.ioHistoryDetail(b)
	case strings.HasPrefix(key, "du:"):
		return m.duDetail(strings.TrimPrefix(key, "du:"), b)
	case key == "clean" || strings.HasPrefix(key, "clean:"):
		return m.cleanDetail(b)
	case strings.HasPrefix(key, "vol:"):
		return m.volumeDetail(strings.TrimPrefix(key, "vol:"), b)
	case key == "addresses":
		return m.addressesDetail(b)
	case key == "speedtest":
		return m.speedDetail(b)
	case key == "do:speedtest":
		return detail{title: "Speed test", fixes: []health.Fix{speedFix}}
	case strings.HasPrefix(key, "service:"):
		return m.serviceDetail(strings.TrimPrefix(key, "service:"), b)
	case strings.HasPrefix(key, "agent:"):
		return m.agentDetail(strings.TrimPrefix(key, "agent:"), b)
	case strings.HasPrefix(key, "tokens:"):
		return m.agentDetail(strings.TrimPrefix(key, "tokens:"), b)
	case strings.HasPrefix(key, "site:"):
		return m.siteDetail(strings.TrimPrefix(key, "site:"), b)
	case strings.HasPrefix(key, "sec:"):
		return m.sectionDetail(strings.TrimPrefix(key, "sec:"), b)
	case strings.HasPrefix(key, "set:"):
		return m.settingDetail(strings.TrimPrefix(key, "set:"), b)
	case strings.HasPrefix(key, "tunnel:"):
		return m.tunnelDetail(strings.TrimPrefix(key, "tunnel:"), b)
	case strings.HasPrefix(key, "route:"):
		return m.routeDetail(key, b)
	case strings.HasPrefix(key, "app:"):
		return m.appDetail(strings.TrimPrefix(key, "app:"), b)
	case strings.HasPrefix(key, "unit:"):
		return m.unitDetail(strings.TrimPrefix(key, "unit:"), b)
	case strings.HasPrefix(key, "timer:"):
		return m.timerDetail(strings.TrimPrefix(key, "timer:"), b)
	case strings.HasPrefix(key, "backup:"):
		return m.backupDetail(strings.TrimPrefix(key, "backup:"), b)
	case strings.HasPrefix(key, "bfile:"):
		return m.backupFileDetail(strings.TrimPrefix(key, "bfile:"), b)
	case key == "audit":
		return m.auditDetail(b)
	case key == "restoreall":
		return m.restoreAllDetail(b)
	case key == "backupkey":
		return m.backupKeyDetail(b)
	case strings.HasPrefix(key, "cron:"):
		return m.cronDetail(strings.TrimPrefix(key, "cron:"), b)
	case strings.HasPrefix(key, "killed:"):
		return m.killedDetail(strings.TrimPrefix(key, "killed:"), b)
	case strings.HasPrefix(key, "pid:"):
		return m.procDetail(strings.TrimPrefix(key, "pid:"), b)
	}
	if d, ok := m.securityDetail(key, b); ok {
		return d
	}
	if d, ok := m.updatesDetail(key, b); ok {
		return d
	}
	b.text("This item isn't there anymore.", m.th.subtle)
	return detail{title: goneTitle, body: b.body}
}

func (m *Model) resultDetail(id string, b *detailBuilder) detail {
	if list := m.alikeTo(id); len(list) == 1 {
		id = list[0].ID // the others are fine by now
	} else if len(list) > 1 {
		return m.alikeDetail(id, list, b)
	}
	// A service opens as itself wherever it's opened from, as the restart
	// and the clock below, once systemd has been read.
	if name, ok := strings.CutPrefix(id, "unit:"); ok {
		if _, ok := m.unit(name); ok {
			return m.unitDetail(name, b)
		}
	}
	for _, r := range m.results {
		if r.ID != id {
			continue
		}
		// The restart and the clock open as themselves, wherever they're
		// opened from, with what can be done about them.
		if id == "reboot" || id == "clock" {
			var d detail
			switch {
			case id == "clock":
				d = m.clockDetail(b)
			case m.facts.Scheduled.Off():
				d = m.shutdownDetail(b)
			default:
				d = m.restartDetail(b)
			}
			if m.snoozed(r) {
				d.fixes = append(d.fixes, health.Fix{Label: "Unsnooze", Special: "unsnooze:" + r.ID})
			} else if r.Status == health.Warn {
				d.fixes = append(d.fixes, health.Fix{Label: "Snooze", Special: "snooze:" + r.ID})
			}
			return d
		}
		for _, p := range r.Detail {
			b.text(p, tea.NewStyle())
		}
		within := ""
		if r.ID == "watcher" {
			m.historyLines(b)
			within = "alerts, and what happened lately"
		}
		if name, ok := strings.CutPrefix(r.ID, "ports:"); ok {
			m.portFacts(name, r, b)
		}
		if r.ID == "memory" {
			m.memDetail(b)
		}
		apps := m.unsavedLinks(r)
		fixes := r.Fixes
		if kind := historyKind("result:" + r.ID); kind != "" {
			fixes = append(fixes[:len(fixes):len(fixes)], m.historyCharts(kind, b)...)
		}
		if m.snoozed(r) {
			b.body.news = []string{m.th.subtle.Render("You put this off " + m.offUntil(r) + ". It comes back sooner if it turns into a problem."), ""}
			fixes = append(fixes[:len(fixes):len(fixes)], health.Fix{Label: "Unsnooze", Special: "unsnooze:" + r.ID})
		} else if r.Status == health.Warn {
			off := health.Fix{Label: "Snooze", Special: "snooze:" + r.ID}
			if r.Ask != "" {
				off.Answer, off.Say = "Ask me tomorrow", "snoozes it"
			}
			fixes = append(fixes[:len(fixes):len(fixes)], off)
		}
		return detail{title: r.Title, headline: headline(m.th, r.Status, statusWord(r.Status), r.Summary), body: b.body, fixes: fixes, ask: r.Ask, within: within, links: apps, linksTitle: "Apps", list: len(apps) > 0}
	}
	b.text("Fine now.", m.th.subtle)
	return detail{title: "All clear", headline: headline(m.th, health.OK, "ok", ""), body: b.body}
}

// modalOpened starts anything the new modal needs, like fresh numbers.
func (m *Model) modalOpened() tea.Cmd {
	if m.modal == nil {
		return nil
	}
	if historyKind(m.modal.key) != "" {
		return m.loadHistory()
	}
	return m.loadFor(m.modal.key)
}

// loadFor starts reading what a detail view shows.
func (m *Model) loadFor(k string) tea.Cmd {
	switch {
	case k == logsList:
		return m.pollServices()
	case strings.HasPrefix(k, "proj:"):
		return tea.Batch(m.pollDocker(), m.preflight(strings.TrimPrefix(k, "proj:")), m.loadTail(k))
	case strings.HasPrefix(k, "ctr:"):
		return tea.Batch(m.pollDocker(), m.loadTail(k))
	case k == "prune", strings.HasPrefix(k, "prune:"), strings.HasPrefix(k, "app:"):
		return m.pollDocker()
	case strings.HasPrefix(k, "unit:"), strings.HasPrefix(k, "result:unit:"):
		return tea.Batch(m.pollServices(), m.loadTail(strings.TrimPrefix(k, "result:")))
	case strings.HasPrefix(k, "timer:"), strings.HasPrefix(k, "cron:"):
		return m.pollServices()
	case k == "clock" || k == "result:clock":
		// The time zones are read now, so typing one doesn't wait for them.
		return func() tea.Msg { zones(); return nil }
	case strings.HasPrefix(k, "du:"):
		return m.loadDu(strings.TrimPrefix(k, "du:"))
	case k == "clean" || strings.HasPrefix(k, "clean:"):
		return m.loadClean()
	case strings.HasPrefix(k, "backup:"):
		return tea.Batch(m.loadBackups(false), m.pollDocker(), m.measureApp(strings.TrimPrefix(k, "backup:")))
	case strings.HasPrefix(k, "bfile:"), k == "restoreall", k == "set:restoreall", k == "set:packall":
		return tea.Batch(m.loadBackups(false), m.pollDocker())
	}
	return nil
}

type button struct {
	label string
	// say is what comes of it, and tag why to choose it, if there's a reason.
	say, tag string
	// key is the letter that presses it.
	key    string
	tone   design.Tone
	group  health.Group
	danger bool
	press  func(m *Model) tea.Cmd
}

// closeModal goes back to where the open detail view came from, which may
// be another page.
func (m *Model) closeModal() {
	if m.modal == nil {
		return
	}
	m.rejoin(m.modal)
	if m.modal.through {
		m.modal = m.modal.prev
	}
	if m.modal = m.modal.prev; m.modal == nil {
		m.uncovered()
		if m.tab == tabServices {
			m.moment = time.Time{}
		}
		m.goBack()
	}
}

// goesBack reports whether closing it goes back to something else, and not to
// the page it's on.
func (m *Model) goesBack(d *modal) bool {
	if d.through {
		d = d.prev
	}
	return d.prev != nil || m.from != nil
}

// openLink opens a detail view from the one that's open.
func (m *Model) openLink(key string) tea.Cmd {
	if source, ok := strings.CutPrefix(key, logRow); ok {
		return m.openLog(source)
	}
	if name, ok := strings.CutPrefix(key, hiddenRow); ok {
		return m.showLog(name)
	}
	if rest, ok := strings.CutPrefix(key, pickRow); ok {
		return m.pick(key, rest)
	}
	if m.modal != nil {
		// Coming back, it's the one that's lit.
		m.modal.link, m.modal.seek, m.modal.arrived = key, true, true
	}
	m.modal = &modal{key: itemKey(key), prev: m.modal}
	return m.entered()
}

// buttonsOf are the actions of a detail view, and the way out of it, which
// is last.
func (m *Model) buttonsOf(content detail) []button {
	var out []button
	keys := letters(content.fixes)
	for i, f := range content.fixes {
		// An action that changes the server asks first, however it's chosen.
		asked := askFirst(f, content.title)
		b := button{label: f.Label, say: health.Saying(f), key: keys[i], tone: toneOf(f), group: health.GroupOf(f), danger: asked.Danger,
			press: func(m *Model) tea.Cmd { return m.chooseFix(asked) }}
		if content.ask != "" && f.Answer != "" {
			b.label = f.Answer
		}
		if f.Wanted {
			b.tag = "suggested"
		}
		if f.Current {
			b.tag = "now"
		}
		out = append(out, b)
	}
	return append(out, button{key: design.CloseKey, press: func(m *Model) tea.Cmd { m.stepBack(); return nil }})
}

// leaveStage backs out of a question: to the detail view, or to the page
// when the action was chosen there.
func (m *Model) leaveStage() {
	m.modal.err = ""
	if m.modal.fix.Special == quitSpecial {
		m.modal = m.modal.prev // back to what was open, on the same page
		return
	}
	if m.modal.direct {
		m.closeModal()
		return
	}
	m.modal.stage = stageView
}

// toneOf is what a button's color says: what's called for, what to be
// careful with, and what ends or destroys something.
func toneOf(f health.Fix) design.Tone {
	if f.Wanted {
		return design.Main
	}
	if t := optionTone(f); t != design.Usual && toneOfDoing(f) == design.Usual {
		return t
	}
	return toneOfDoing(f)
}

// toneOfDoing is the same of what it does, whether it's called for or not:
// in a question, that's what matters.
func toneOfDoing(f health.Fix) design.Tone {
	switch e, _ := health.EffectOf(f); {
	case e >= health.Ends:
		return design.Drastic
	case e == health.Interrupts:
		return design.Careful
	}
	return design.Usual
}

// arrive lights the first thing in a detail view, as long as no key was
// pressed in it: the first choice of a card, which only shows something, or
// the first row of a list and of details. What it shows may still be coming
// in, so what's first may change.
//
// On a phone (bare) nothing is lit, which is choice -1, until you choose.
func (d *modal) arrive(s opened, bare bool) {
	opens := s.opens()
	switch {
	case d.arrived:
	case bare:
		d.focus, d.link = -1, ""
	default:
		d.lightFirst(s, opens)
	}
	d.focus = min(max(d.focus, -1), len(s.btns)-1)
	if d.link != "" && !slices.Contains(opens, d.link) {
		d.link = ""
	}
}

// lightFirst lights the first thing there. Of a setting's options that's the
// one it has now.
func (d *modal) lightFirst(s opened, opens []string) {
	d.focus, d.link = 0, ""
	if !s.brief && len(opens) > 0 {
		d.link = opens[0]
		return
	}
	if i := slices.IndexFunc(s.fixes, func(f health.Fix) bool { return f.Current }); i >= 0 {
		d.focus = i
	}
}

func (m *Model) chooseFix(f health.Fix) tea.Cmd {
	if f.Special == "span" {
		// Only now can be live, as on a page.
		if m.modal.span = spans[slices.Index(graphRanges, f.Args["to"])]; m.modal.span == liveSpan {
			m.toNow()
		}
		return m.loadHistory()
	}
	m.modal.err, m.modal.actScroll, m.modal.follow, m.modal.pick = "", 0, false, m.firstPick()
	if f.Input != nil {
		in := tea.NewTextInput()
		in.Placeholder = f.Input.Placeholder
		in.CharLimit = 16 << 10
		in.SetValue(f.Input.Value)
		if f.Input.Secret {
			in.EchoMode = tea.EchoPassword
		}
		m.modal.stage, m.modal.fix, m.modal.input = stageInput, f, in
		if !m.phone() {
			m.modal.pick = 1 // typing it is the first half of the answer
		}
		return m.modal.input.Focus()
	}
	if f.Danger {
		// Cancel is lit, so a stray Enter doesn't do anything drastic.
		m.modal.stage, m.modal.fix = stageConfirm, f
		return nil
	}
	m.modal.fix = f
	return m.runFix(f)
}

// submitInput checks the typed value and runs the fix with it.
func (m *Model) submitInput() tea.Cmd {
	d := m.modal
	value := strings.TrimSpace(d.input.Value())
	if _, problem := checkInput(d.fix.Input.Kind, value); problem != "" {
		d.err = problem
		return nil
	}
	if d.fix.Input.Kind == "timezone" {
		value, _ = findZone(value, zones())
	}
	f := d.fix
	args := map[string]string{}
	for k, v := range f.Args {
		args[k] = v
	}
	args[f.Input.Arg] = value
	if !f.Input.Secret {
		f.Full = strings.ReplaceAll(f.Full, "{"+f.Input.Arg+"}", value)
		f.Confirm = strings.ReplaceAll(f.Confirm, "{"+f.Input.Arg+"}", value)
		f.Done = strings.ReplaceAll(f.Done, "{"+f.Input.Arg+"}", value)
	}
	f.Args, f.Input = args, nil
	d.err = ""
	return m.chooseFix(f)
}

// checkInput describes a value as it's typed, or says what's wrong with it.
func checkInput(kind, value string) (note, problem string) {
	if value == "" {
		return "", "Type something first."
	}
	switch kind {
	case "sshdest":
		if !offsite.ValidSSH(value) {
			return "", "Write it as user@host:/folder, like backup@nas.example:/srv/backups/harbor."
		}
		return "", ""
	case "weekly":
		if _, _, _, ok := daemon.ParseWeekly(value); !ok {
			return "", "Write a day and a time, like sun 18:00 or mon 09:30."
		}
		return "", ""
	case "list":
		return human.Plural(len(splitList(value)), "item", "items"), ""
	case "agepub":
		if _, err := backup.ParseRecipient(value); err != nil {
			return "", "That isn't an age public key. It's one word starting with age1; the secret key (AGE-SECRET-KEY-…) stays private."
		}
		return "age public key", ""
	case "agekey":
		ids, err := backup.ParseIdentities(value)
		if err != nil {
			return "", "That isn't an age secret key. It starts with AGE-SECRET-KEY-1."
		}
		return human.Plural(len(ids), "secret key", "secret keys"), ""
	case "key":
		if strings.HasPrefix(value, "-----") || strings.Contains(value, "PRIVATE KEY") {
			return "", "That's a private key. Paste the public one (the .pub file) instead."
		}
		k, ok := priv.ParseKey(value)
		if !ok {
			return "", "That isn't an SSH public key. It's one line starting with ssh-ed25519, ssh-rsa or ecdsa-sha2-, usually from a .pub file."
		}
		note = k.Type + " " + k.Fingerprint
		if k.Comment != "" {
			note += " · " + k.Comment
		}
		return note, ""
	case "ip":
		if net.ParseIP(value) == nil {
			if _, _, err := net.ParseCIDR(value); err != nil {
				return "", "That isn't an IP address or a range like 203.0.113.0/24."
			}
		}
	case "port":
		if !portInputRe.MatchString(strings.ToLower(value)) {
			return "", "Use a port number like 443, or add tcp or udp: 443/tcp, 6000:6010/udp."
		}
	case "url":
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "", "Use a full address starting with https://"
		}
		if u.Scheme == "http" {
			return "Not encrypted: anyone along the way can read what's sent.", ""
		}
	case "timezone":
		return checkZone(value)
	case "clock":
		if !priv.ValidClock(value) {
			return "", "Use a time of day like 04:00 or 23:30."
		}
	case "urls":
		for _, one := range splitList(value) {
			if _, problem := checkInput("url", one); problem != "" {
				return "", one + ": " + problem
			}
		}
	case "hours":
		if !config.ValidHours(value) {
			return "", "Use a range like 23:00-08:00."
		}
	case "chat":
		if !chatRe.MatchString(value) {
			return "", "Use the chat's number, like 123456789 or -1001234567890, or @channelname."
		}
	case "loopback":
		if !mcp.IsValidListenAddr(value) {
			return "", "Use 127.0.0.1:7337, unix:/run/opsie-mcp/mcp.sock, or a private interface IP:port."
		}
	case "webaddress":
		if !config.ValidPublicURL(value) {
			return "", "Use an address like https://mcp.example.com, with nothing after it."
		}
	}
	if lo, hi, ok := numberRange(kind); ok {
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "", "Use a number."
		}
		if _, err := strconv.ParseInt(value, 10, 64); err != nil && strings.HasPrefix(kind, "whole:") {
			return "", "Use a whole number."
		}
		if !(n >= lo && n <= hi) { // nor is "nan" one
			return "", fmt.Sprintf("Use a number from %s to %s.", trimFloat(lo), trimFloat(hi))
		}
	}
	return "", ""
}

var chatRe = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z0-9_]{4,64})$`)

// numberRange reads "number:MIN:MAX", or "whole:MIN:MAX" where only whole ones
// will do.
func numberRange(kind string) (lo, hi float64, ok bool) {
	parts := strings.Split(kind, ":")
	if len(parts) != 3 || parts[0] != "number" && parts[0] != "whole" {
		return 0, 0, false
	}
	lo, err1 := strconv.ParseFloat(parts[1], 64)
	hi, err2 := strconv.ParseFloat(parts[2], 64)
	return lo, hi, err1 == nil && err2 == nil
}

func trimFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

var portInputRe = regexp.MustCompile(`^\d{1,5}(:\d{1,5})?(/(tcp|udp)| (tcp|udp))?$`)

func (m *Model) confirmFix() tea.Cmd {
	d := m.modal
	if d.fix.Countdown > 0 {
		d.stage, d.count, d.pick = stageCountdown, d.fix.Countdown, m.firstPick()
		d.countID++
		return countdown(d.countID)
	}
	return m.runFix(d.fix)
}

func countdown(id int) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return countdownMsg(id) })
}

func (m *Model) countdownTick(id int) tea.Cmd {
	d := m.modal
	if d == nil || d.stage != stageCountdown || id != d.countID {
		return nil
	}
	d.count--
	if d.count <= 0 {
		return m.runFix(d.fix)
	}
	return countdown(id)
}

// turnsTime reports whether what's open has charts to move through with ← and
// →, as a page's are. A card has only its readings.
func (m *Model) turnsTime(s opened) bool {
	return !s.brief && len(s.body.charts) > 0 && s.body.span != (span{}) && m.timed()
}

// modalKey handles the keys of an open detail view.
func (m *Model) modalKey(key string) tea.Cmd {
	d := m.modal
	s := m.opened(d)
	d.arrive(s, m.phone())
	d.arrived = true
	if len(key) == 1 {
		for i, b := range s.btns {
			if b.key == key {
				d.focus, d.link = i, ""
				return b.press(m)
			}
		}
		if key == design.SpanKey && s.span != nil {
			return m.chooseFix(*s.span)
		}
	}
	if by := map[string]int{"left": -1, "right": 1}[key]; by != 0 {
		switch {
		case m.turnsTime(s):
			m.travelBy(by)
			return nil
		case s.row(d.link).Turns:
			return m.turn(d.link, by)
		case s.section != nil:
			return nil // they change what's selected there, and never move it
		}
	}
	opens := s.opens()
	// Everything there is to light, from the top down: what opens, what can
	// be done, and the way out.
	at := slices.Index(opens, d.link)
	if at < 0 {
		at = -1
		if d.focus >= 0 {
			at = len(opens) + d.focus
		}
	}
	all := len(opens) + len(s.btns)
	light := func(i int) {
		d.link, d.focus, d.seek = "", i-len(opens), true
		if i < len(opens) {
			d.link, d.focus = opens[i], 0
		}
	}
	if at < 0 {
		// Nothing is lit yet: the first key that moves lights the first.
		switch key {
		case "tab", "shift+tab", "up", "down", "left", "right", "j", "k":
			d.lightFirst(s, opens)
			d.seek = true
			return nil
		case "enter", "space":
			return nil
		}
	}
	switch key {
	case "esc", "q", "backspace":
		m.stepBack()
	case "tab":
		light((at + 1) % all)
	case "shift+tab":
		light((at + all - 1) % all)
	// The arrows go through what opens and what can be done, and scroll past
	// the first and the last. Only tab goes to the way out: it has its key.
	case "up", "k", "left":
		if at > 0 {
			light(at - 1)
		} else {
			d.scroll = max(d.scroll-1, 0)
		}
	case "down", "j", "right":
		if at < all-2 {
			light(at + 1)
		} else {
			d.scroll = min(d.scroll+1, d.most)
		}
	// In a list they move along it, as on a page.
	case "pgup":
		if at > 0 && at < len(opens) {
			light(max(at-15, 0))
			break
		}
		d.scroll = max(d.scroll-5, 0)
	case "pgdown":
		if at >= 0 && at < len(opens)-1 {
			light(min(at+15, len(opens)-1))
			break
		}
		d.scroll = min(d.scroll+5, d.most)
	case "[", "]":
		return m.jump(key == "]")
	case "home":
		d.scroll = 0
	case "end":
		d.scroll = d.most
	case "enter", "space":
		if d.link != "" {
			return m.openLink(d.link)
		}
		return s.btns[d.focus].press(m)
	default:
		return m.anywhere(key)
	}
	return nil
}
