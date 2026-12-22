package tui

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/systemd"
)

// servicesEvery is how often the Services page refreshes its services while it's open.
const servicesEvery = 10 * time.Second

// systemd only says how much CPU time a service has used in all, so what
// it uses now takes two readings: the second follows soon after the first,
// and one from too long ago says nothing about now.
const (
	servicesAgain = time.Second
	servicesStale = time.Minute
	// servicesWarm is how often while they aren't on the screen. It's under
	// servicesStale, so what they use is known when they are again.
	servicesWarm = 45 * time.Second
)

type svcState struct {
	units  []systemd.Unit
	timers []systemd.Timer
	at     time.Time          // when units were read here; zero for remembered ones
	cpu    map[string]float64 // by name, what each uses now: 100 is one core
	err    string
	loaded bool
	busy   bool
	gen    int

	// What they use is read from the kernel, as often as the server's own
	// use: asking systemd takes many times as long.
	useBusy bool
	useGen  int
	// rank is what they're in order by: see steady.
	rank map[string]float64
}

type (
	servicesMsg struct {
		units  []systemd.Unit
		timers []systemd.Timer
		at     time.Time
		err    error
	}
	servicesDueMsg int
	usesMsg        struct {
		uses map[string]systemd.Use
		at   time.Time
	}
	usesDueMsg int
)

func (m *Model) pollServices() tea.Cmd {
	if m.svc.busy {
		return nil
	}
	m.svc.busy = true
	return tea.Batch(m.loadCron(), func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		units, err := systemd.Services(ctx)
		if err != nil {
			return servicesMsg{err: err}
		}
		at := time.Now()
		timers, err := systemd.Timers(ctx)
		return servicesMsg{units: units, timers: timers, at: at, err: err}
	})
}

func (m *Model) servicesUpdated(msg servicesMsg) tea.Cmd {
	s := &m.svc
	s.busy, s.loaded = false, true
	if msg.err != nil {
		s.err = msg.err.Error()
	} else {
		// The kernel may have been read a moment ago, which is too close to
		// tell, or while systemd was being asked.
		if took := msg.at.Sub(s.at); s.cpu == nil || took > m.refreshEvery()/2 {
			s.use(cpuBetween(s.units, msg.units, took))
			defer m.recordUnits()
		}
		s.err, s.units, s.timers, s.at = "", msg.units, msg.timers, msg.at
	}
	m.syncLists()
	s.gen++
	gen := s.gen
	wait := servicesEvery
	switch {
	case s.err == "" && s.cpu == nil:
		wait = servicesAgain
	case !m.wantsServices():
		wait = servicesWarm
	}
	return tea.Batch(tea.Tick(wait, func(time.Time) tea.Msg { return servicesDueMsg(gen) }), m.usesLater())
}

// use takes in what each uses now.
func (s *svcState) use(cpu map[string]float64) {
	s.cpu, s.rank = cpu, steady(s.rank, cpu)
}

func (m *Model) usesLater() tea.Cmd {
	s := &m.svc
	if s.useBusy || !m.wantsServices() {
		return nil
	}
	s.useGen++
	gen := s.useGen
	return tea.Tick(m.beat(), func(time.Time) tea.Msg { return usesDueMsg(gen) })
}

// pollUses reads what the services use from the kernel.
func (m *Model) pollUses() tea.Cmd {
	if m.svc.useBusy {
		return nil
	}
	m.svc.useBusy = true
	units := m.svc.units
	return func() tea.Msg { return usesMsg{uses: systemd.Uses(units), at: time.Now()} }
}

func (m *Model) usesUpdated(msg usesMsg) tea.Cmd {
	s := &m.svc
	s.useBusy = false
	if took := msg.at.Sub(s.at); len(msg.uses) > 0 && took > m.refreshEvery()/2 {
		units := slices.Clone(s.units)
		for i := range units {
			if u, ok := msg.uses[units[i].Name]; ok {
				units[i].CPU, units[i].Memory = u.CPU, u.Memory
			}
		}
		s.use(cpuBetween(s.units, units, took))
		s.units, s.at = units, msg.at
		m.recordUnits()
		m.syncLists()
	}
	if len(msg.uses) == 0 {
		return nil // this server keeps them elsewhere: systemd says it
	}
	return m.usesLater()
}

// cpuBetween is how much CPU each service used between two readings, or
// nil when they're too far apart. One that was started in between isn't in
// it.
func cpuBetween(was, is []systemd.Unit, took time.Duration) map[string]float64 {
	if took <= 0 || took > servicesStale {
		return nil
	}
	before := make(map[string]systemd.Unit, len(was))
	for _, u := range was {
		before[u.Name] = u
	}
	out := map[string]float64{}
	for _, u := range is {
		if b, ok := before[u.Name]; ok && u.Running() && b.Since.Equal(u.Since) && u.CPU >= b.CPU {
			out[u.Name] = float64(u.CPU-b.CPU) / float64(took) * 100
		}
	}
	return out
}

// wantsServices reports whether anything on screen shows service data.
func (m *Model) wantsServices() bool {
	return m.tab == tabServices || (m.modal != nil && (strings.HasPrefix(m.modal.key, "unit:") || strings.HasPrefix(m.modal.key, "cron:")))
}

func (m *Model) unit(name string) (systemd.Unit, bool) {
	for _, u := range m.svc.units {
		if u.Name == name {
			return u, true
		}
	}
	return systemd.Unit{}, false
}

// --- page ---

// scheduled is something that runs at its times, and when it does next.
type scheduled struct {
	design.Line
	next time.Time
}

// servicesTables are the apps, the server's own services, and what runs at
// its times. The room Docker takes is on Storage.
func (m *Model) servicesTables() []design.Table {
	out := m.appsTables() // what there's to say besides the tiles
	out = append(out, m.unitsTables()...)
	if t := m.scheduledTable(); len(t.Rows) > 0 {
		out = append(out, t)
	}
	return out
}

// unitsTables are the services that run, and the ones that should but
// don't. One that failed needs you, so it's over the tables already; it's
// only among these until the checks have seen it as well.
func (m *Model) unitsTables() []design.Table {
	s := &m.svc
	t := design.Table{Title: "System services", Note: m.asItIsNow("none failed"), Empty: "Reading systemd…"}
	if !s.loaded {
		return []design.Table{t}
	}
	if s.err != "" && len(s.units) == 0 {
		t.Empty = "Couldn't read systemd: " + s.err
		return []design.Table{t}
	}
	t.Empty = "None."
	stopped := design.Table{Title: "Enabled, not running"}
	var failed, rows []design.Line
	above := 0
	var cpus, mems []float64
	for _, u := range s.units {
		cpus = append(cpus, s.cpu[u.Name])
		if u.HaveMemory {
			mems = append(mems, float64(u.Memory))
		}
	}
	cpu, mem := scaled(cpuFloor, cpus...), scaled(memFloor, mems...)
	// The busiest first, as processes are. What's shown as alike is by
	// memory, which hardly moves, so that rows don't change places for
	// nothing.
	units := slices.Clone(s.units)
	told := map[string]bool{}
	for _, n := range m.needsOn(tabServices) {
		told[n.ID] = true
	}
	days := m.cpuDays("services", m.hist.services)
	slices.SortStableFunc(units, func(a, b systemd.Unit) int {
		shown := func(u systemd.Unit) int { return int(math.Round(s.rank[u.Name] * 10)) }
		return cmp.Or(cmp.Compare(shown(b), shown(a)), cmp.Compare(b.Memory, a.Memory))
	})
	for _, u := range units {
		row := design.Line{ID: "unit:" + u.Name, Name: u.Short(), Sub: u.Description}
		up := ""
		if !u.Since.IsZero() {
			up = human.Duration(m.now.Sub(u.Since))
		}
		switch {
		case u.Failed() && told["result:"+row.ID]:
			above++
		case u.Failed():
			row.Level, row.Text = design.Bad, "failed"
			if up != "" {
				row.Text += " " + up + " ago"
			}
			failed = append(failed, row)
		case u.Running():
			if u.HaveMemory {
				row.Main, row.Also = &design.Amount{Kind: design.CPU, Value: "…"}, memAmount(u.Memory, mem)
				if v, ok := s.cpu[u.Name]; ok {
					row.Main = cpuAmount(v, cpu)
				}
				row.Day = days.in(u.Short(), max(days.most, cpuFloor))
			} else {
				row.Text = "running"
			}
			if up != "" {
				row.Side = "up " + up
			}
			if u.Restarts >= 3 {
				row.Level, row.Tag = design.Warn, design.Note{Text: fmt.Sprintf("%d restarts", u.Restarts), Level: design.Warn}
			}
			rows = append(rows, row)
		case u.Active == "inactive" && u.FileState == "enabled":
			row.Text = "not running"
			stopped.Rows = append(stopped.Rows, row)
		}
	}
	t.Fine = m.live()
	if n := len(failed) + above; n > 0 {
		t.Note, t.Level = fmt.Sprintf("%d failed", n), design.Bad
	}
	t.Cols = []string{"CPU", "Memory"}
	t.Rows = append(failed, rows...)
	if len(stopped.Rows) == 0 {
		return []design.Table{t}
	}
	stopped.Note = strconv.Itoa(len(stopped.Rows))
	return []design.Table{t, stopped}
}

// scheduledTable is the timers and cron's jobs, by when they run next.
func (m *Model) scheduledTable() design.Table {
	t := design.Table{Title: "Scheduled jobs", Note: m.asItIsNow("by when they run next")}
	var list []scheduled
	for _, tm := range m.svc.timers {
		list = append(list, scheduled{Line: design.Line{ID: "timer:" + tm.Name, Name: strings.TrimSuffix(tm.Name, ".timer"), Text: "not scheduled", Side: "timer", Sub: "runs " + tm.Activates}, next: tm.Next})
	}
	list = append(list, m.cronRows()...)
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i].next, list[j].next
		return !a.IsZero() && (b.IsZero() || a.Before(b))
	})
	for _, s := range list {
		if !s.next.IsZero() {
			s.Text = "in " + human.Duration(max(s.next.Sub(m.now), 0))
		}
		t.Rows = append(t.Rows, s.Line)
	}
	switch c := m.cron; {
	case c.at.IsZero() || len(c.tab.Jobs)+len(c.tab.Periodic) == 0:
	case !c.tab.Installed:
		t.Note = "cron isn't installed"
	case m.cronOff():
		t.Note = "cron isn't running"
	}
	return t
}

// --- details ---

func (m *Model) unitDetail(name string, b *detailBuilder) detail {
	t := m.th
	u, ok := m.unit(name)
	if !ok {
		if !m.svc.loaded {
			b.text("Reading systemd…", t.dim)
		} else {
			b.text("This service isn't loaded anymore.", t.subtle)
		}
		return detail{title: strings.TrimSuffix(name, ".service"), body: b.body}
	}
	st, word := health.Info, u.Active
	switch {
	case u.Failed():
		st, word = health.Crit, "failed"
	case u.Running():
		st, word = health.OK, "running"
	case u.Active == "active":
		st, word = health.OK, u.Sub
	}
	summary := ""
	if !u.Since.IsZero() && u.Active != "inactive" {
		summary = "for " + human.Duration(m.now.Sub(u.Since))
	}
	if u.Description != "" && u.Description != u.Name {
		b.text(u.Description, tea.NewStyle())
	}
	if u.Failed() {
		b.text("It stopped with an error ("+orDash(u.Result)+"). The log usually says why.", t.dangerText)
	}
	b.kv("Starts", fileStateWord(u.FileState))
	if u.MainPID > 0 {
		b.kv("PID", strconv.Itoa(u.MainPID))
	}
	if u.HaveMemory {
		b.kv("Memory", human.Bytes(u.Memory))
	}
	if v, ok := m.svc.cpu[u.Name]; ok {
		b.kv("CPU", fmt.Sprintf("%.1f%%", v)+t.dim.Render(" · 100% is one core"))
	}
	if u.CPU > 0 {
		b.kv("CPU time", human.Duration(u.CPU))
	}
	if u.Tasks > 0 {
		b.kv("Tasks", strconv.Itoa(u.Tasks))
	}
	if u.Restarts > 0 {
		b.kv("Restarts", strconv.Itoa(u.Restarts))
	}
	if u.TriggeredBy != "" {
		b.kv("Started by", u.TriggeredBy)
	}
	if u.Fragment != "" {
		b.kv("File", u.Fragment)
	}
	if priv.Vital(u.Name) {
		b.text("The server needs this to stay reachable, so opsie only offers to restart it.", t.subtle)
	}
	fixes := unitFixes(u)
	if u.Running() {
		fixes = append(fixes, m.usedCharts(unitTape, m.hist.services, u.Short(), b)...)
	}
	m.tail("unit:"+u.Name, b)
	return detail{title: u.Short(), headline: headline(t, st, word, summary), body: b.body, fixes: fixes}
}

func fileStateWord(s string) string {
	switch s {
	case "enabled":
		return "at boot"
	case "disabled":
		return "only when asked (disabled)"
	case "static":
		return "when something needs it"
	case "masked":
		return "never (masked)"
	case "generated", "transient":
		return "set up by systemd"
	}
	return orDash(s)
}

// unitFixes are the actions that fit a service's state.
func unitFixes(u systemd.Unit) []health.Fix {
	args := map[string]string{"unit": u.Name}
	short := u.Short()
	var out []health.Fix
	restart := health.Fix{Label: "Restart", Op: "unit.restart", Args: args, Done: "Restarted " + short}
	if u.Name == "docker.service" || u.Name == "containerd.service" {
		restart.Danger = true
		restart.Confirm = "Restarting " + short + " stops every container for a moment; ones set to restart come back on their own."
	}
	noRestart := u.Name == "dbus.service" || u.Name == "dbus-broker.service"
	logs := health.Fix{Label: "Logs", Special: "logs", Args: map[string]string{"unit": u.Name}}
	switch {
	case u.Failed():
		out = append(out, restart, logs, health.Fix{Label: "Reset", Full: "Clear the failure of " + short, Op: "unit.reset-failed", Args: args, Done: "Cleared " + short})
	case u.Active == "active" || u.Active == "reloading" || u.Active == "activating":
		if !noRestart {
			out = append(out, restart)
		}
		if u.CanReload {
			out = append(out, health.Fix{Label: "Reload", Op: "unit.reload", Args: args, Done: "Reloaded " + short})
		}
		out = append(out, logs)
		if u.CanStop && !u.RefuseStop && !priv.Vital(u.Name) {
			out = append(out, health.Fix{Label: "Stop", Op: "unit.stop", Args: args, Danger: true,
				Confirm: "Stop " + short + "? Anything that depends on it stops working until it's started again.", Done: "Stopped " + short})
		}
	default:
		out = append(out, health.Fix{Label: "Start", Op: "unit.start", Args: args, Done: "Started " + short}, logs)
	}
	switch u.FileState {
	case "enabled":
		if !priv.Vital(u.Name) {
			out = append(out, health.Fix{Label: "Disable", Full: "Keep " + short + " from starting at boot", Op: "unit.disable", Args: args, Danger: true,
				Confirm: short + " won't start when the server boots anymore. It keeps running now.", Done: short + " won't start at boot"})
		}
	case "disabled":
		out = append(out, health.Fix{Label: "Enable", Full: "Start " + short + " at boot", Op: "unit.enable", Args: args, Done: short + " starts at boot"})
	}
	return out
}

func (m *Model) timerDetail(name string, b *detailBuilder) detail {
	t := m.th
	for _, tm := range m.svc.timers {
		if tm.Name != name {
			continue
		}
		when := func(at time.Time, future bool) string {
			if at.IsZero() {
				return "—"
			}
			rel := human.Duration(at.Sub(m.now)) + " from now"
			if !future {
				rel = human.Duration(m.now.Sub(at)) + " ago"
			}
			return at.Local().Format("Mon 2 Jan 15:04") + " · " + rel
		}
		b.kv("Next", when(tm.Next, true))
		b.kv("Last", when(tm.Last, false))
		var fixes []health.Fix
		if _, ok := m.unit(tm.Activates); ok {
			b.opens("Runs", tm.Activates, "unit:"+tm.Activates)
		} else {
			b.kv("Runs", tm.Activates)
		}
		if priv.ValidUnit(tm.Activates) {
			short := strings.TrimSuffix(tm.Activates, ".service")
			fixes = []health.Fix{
				{Label: "Run now", Say: "without waiting for its time", Aside: true, Op: "unit.start", Args: map[string]string{"unit": tm.Activates}, Done: "Started " + short},
				{Label: "Logs", Special: "logs", Args: map[string]string{"unit": tm.Activates}},
			}
		}
		return detail{title: strings.TrimSuffix(tm.Name, ".timer"), headline: headline(t, health.Info, "timer", ""), body: b.body, fixes: fixes}
	}
	b.text("This timer isn't there anymore.", t.subtle)
	return detail{title: "Timer", body: b.body}
}
