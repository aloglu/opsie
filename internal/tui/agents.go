package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// The Agents page: how much the AI coding agents on this server have been
// used, and how much of their plans' limits is left.

// agentsEvery is how often the logs are read while the page is open: only
// what was added to them is. limitsFresh is how often the services behind
// the agents are asked.
const (
	agentsEvery = 10 * time.Second
	limitsFresh = 5 * time.Minute
)

type agentsState struct {
	reader  *agents.Reader
	list    []agents.Agent
	at      time.Time
	loading bool
	gen     int
	// limits holds the last live-fetched plan limits per agent ID, and
	// limitsAsked when each was asked for.
	limits      map[string]liveLimits
	limitsAsked map[string]time.Time
	// services are the pay-as-you-go services with a key, as last asked.
	services   []agents.Service
	servicesAt time.Time
	// asking is set while the services are asked.
	asking bool
}

type liveLimits struct {
	limits  []agents.Window
	plan    string
	version string
	source  string
	err     string
	at      time.Time
}

type (
	agentsMsg    []agents.Agent
	agentsDueMsg int
	limitsMsg    struct {
		id string
		liveLimits
	}
	spendMsg []agents.Service
)

// agentsPoll reads the logs, and asks for the limits and the keys when
// that's due. Each comes in on its own: none waits for a slower one.
//
// It's only for when the page or something from it is open: agents' logs
// can run to gigabytes, so nothing is read for a page that isn't looked at.
func (m *Model) agentsPoll(again bool) tea.Cmd {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var spend tea.Cmd
	if again || time.Since(m.agents.servicesAt) > limitsFresh {
		spend = m.askServices()
	}
	var claude tea.Cmd
	if m.env.Config.Agents.ClaudeLimits {
		claude = m.askLimits("claude", "Anthropic", again, func(ctx context.Context, l *liveLimits) (err error) {
			l.limits, l.plan, err = agents.ClaudeLimits(ctx, filepath.Join(home, ".claude"))
			return err
		})
	}
	return tea.Batch(m.readAgents(again), claude, spend,
		m.askLimits("antigravity", "agy usage", again, func(ctx context.Context, l *liveLimits) (err error) {
			l.limits, l.version, err = agents.AntigravityLimits(ctx, home, time.Now())
			return err
		}))
}

func (m *Model) readAgents(again bool) tea.Cmd {
	a := &m.agents
	home, err := os.UserHomeDir()
	if err != nil || a.loading || (!again && time.Since(a.at) < agentsEvery/2) {
		return nil
	}
	a.loading = true
	if a.reader == nil {
		a.reader = agents.NewReader(filepath.Join(m.env.Paths.State, "agents.cache"))
	}
	reader := a.reader
	return func() tea.Msg { return agentsMsg(reader.Read(home, time.Now())) }
}

// askLimits asks for an agent's plan limits, unless that was done lately.
func (m *Model) askLimits(id, source string, again bool, ask func(context.Context, *liveLimits) error) tea.Cmd {
	a := &m.agents
	if !again && (time.Since(a.limitsAsked[id]) < limitsFresh || time.Since(a.limits[id].at) < limitsFresh) {
		return nil
	}
	if a.limitsAsked == nil {
		a.limitsAsked = map[string]time.Time{}
	}
	a.limitsAsked[id] = time.Now()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		msg := limitsMsg{id: id, liveLimits: liveLimits{source: source}}
		if err := ask(ctx, &msg.liveLimits); err != nil {
			msg.err = err.Error()
		}
		msg.at = time.Now()
		return msg
	}
}

func (m *Model) askServices() tea.Cmd {
	keys := m.env.Config.Agents.Keys()
	if m.agents.asking {
		return nil
	}
	m.agents.asking = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return spendMsg(agents.Services(ctx, keys))
	}
}

// spendPoll asks the services what their keys have left when that hasn't
// been asked lately, whatever tab is open, so the checklist can say when
// one runs low. It rides on the checks' schedule.
func (m *Model) spendPoll() tea.Cmd {
	cfg := m.env.Config.Agents
	if !cfg.Check || !cfg.Keys().Any() || time.Since(m.agents.servicesAt) <= limitsFresh {
		return nil
	}
	return m.askServices()
}

// spending is what the checklist is told about the keys.
func (m *Model) spending() health.Spending {
	cfg := m.env.Config.Agents
	if !cfg.Check || m.agents.servicesAt.IsZero() {
		return health.Spending{}
	}
	var list []agents.Service
	for _, s := range m.agents.services {
		if s.N < len(m.serviceKeys(s.ID)) {
			list = append(list, s)
		}
	}
	return health.Spending{Services: list, LowPercent: cfg.LowPercent}
}

func (m *Model) agentsUpdated(msg agentsMsg) tea.Cmd {
	a := &m.agents
	a.list, a.at, a.loading = msg, time.Now(), false
	a.gen++
	gen := a.gen
	return tea.Tick(agentsEvery, func(time.Time) tea.Msg { return agentsDueMsg(gen) })
}

func (m *Model) limitsUpdated(msg limitsMsg) {
	a := &m.agents
	if a.limits == nil {
		a.limits = map[string]liveLimits{}
	}
	if was := a.limits[msg.id]; msg.err != "" && len(was.limits) > 0 && time.Since(was.at) < time.Hour {
		return // what it said last still says more; it's asked again later
	}
	a.limits[msg.id] = msg.liveLimits
}

// agent is one agent with whatever else is known about its limits.
func (m *Model) agent(id string) (agents.Agent, bool) {
	for _, a := range m.agents.list {
		if a.ID != id {
			continue
		}
		if id == "claude" && !m.env.Config.Agents.ClaudeLimits {
			a.LimitsNote = "Its plan limits aren't written to disk. opsie can ask Anthropic for them."
			return a, true
		}
		if l, ok := m.agents.limits[id]; ok {
			switch {
			case l.err != "":
				a.LimitsNote = "Plan limits: " + l.err + "."
			case len(l.limits) > 0:
				a.Limits, a.LimitsAt, a.LimitsSource, a.LimitsNote = l.limits, l.at, l.source, ""
			}
			if l.plan != "" {
				a.Plan = l.plan
			}
			if l.version != "" && a.Version == "" {
				a.Version = l.version
			}
		}
		return a, true
	}
	return agents.Agent{}, false
}

// tokens writes a count of tokens short: 950, 12K, 3.4M.
func tokens(n uint64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1e7:
		return fmt.Sprintf("%.0fM", float64(n)/1e6)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e4:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	case n >= 1e3:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

// resetsIn says when a limit starts over.
func (m *Model) resetsIn(w agents.Window) string {
	if w.Resets.IsZero() {
		return ""
	}
	left := w.Resets.Sub(m.now)
	switch {
	case left <= 0:
		return "starts over now"
	case left < 24*time.Hour:
		return "starts over in " + human.Duration(left)
	}
	return "starts over " + w.Resets.Local().Format("Mon 15:04")
}

// A limit warns at 70% used and is a problem at 90%.
const limitWarn, limitCrit = 70, 90

func limitLevel(pct float64) design.Level {
	switch {
	case pct >= limitCrit:
		return design.Bad
	case pct >= limitWarn:
		return design.Warn
	}
	return design.Calm
}

// agentsHere are the agents with whatever else is known about them.
func (m *Model) agentsHere() []agents.Agent {
	var out []agents.Agent
	for _, a := range m.agents.list {
		a, _ = m.agent(a.ID)
		out = append(out, a)
	}
	return out
}

// agentsShown is how many of them have a chart.
const agentsShown = 3

// agentsCharts are the week's tokens of Claude Code, Codex and Antigravity,
// a bar a day, always in that order. Where one of them isn't there, or
// wasn't used, what OpenRouter's keys spent takes its place.
func (m *Model) agentsCharts() []design.Chart {
	var out, idle []design.Chart
	for _, a := range m.agentsHere() {
		if a.Week.Total() > 0 {
			out = append(out, m.dailyChart(a))
		} else {
			idle = append(idle, m.dailyChart(a))
		}
	}
	if c, ok := m.spentChart(); ok {
		out = append(out, c)
	}
	out = append(out, idle...)
	return out[:min(len(out), agentsShown)]
}

// spentChart is what OpenRouter's keys spent between them.
func (m *Model) spentChart() (design.Chart, bool) {
	var day, week, month float64
	have := false
	for _, s := range m.agents.services {
		if s.HaveSpend && s.Err == "" && s.N < len(m.serviceKeys(s.ID)) {
			day, week, month, have = day+s.Today, week+s.Week, month+s.Month, true
		}
	}
	c := design.Chart{Kind: design.OpenRouter, Name: "OpenRouter", Figure: money(month), Note: "this month"}
	part := scaled(0, day, week, month)
	for _, p := range []struct {
		name string
		v    float64
	}{{"Today", day}, {"Week", week}, {"Month", month}} {
		c.Parts = append(c.Parts, design.Part{Name: p.name, Value: money(p.v), Part: part(p.v)})
	}
	return c, have
}

// dailyChart is an agent's tokens on each of the last days.
func (m *Model) dailyChart(a agents.Agent) design.Chart {
	c := design.Chart{Kind: agentKind(a.ID), Name: a.Name, Note: "tokens in 7 days"}
	c.Figure, c.Unit = figure(tokens(a.Week.Total()))
	var top uint64
	for _, v := range a.Daily {
		top = max(top, v)
	}
	for i, v := range a.Daily {
		part := float64(v) / float64(max(top, 1))
		c.Parts = append(c.Parts, design.Part{Name: m.now.AddDate(0, 0, i-(len(a.Daily)-1)).Format("Mon"), Value: tokens(v), Part: part})
	}
	return c
}

// agentKind is whose an agent or a service paid by use is, which is what
// it's colored by.
func agentKind(id string) design.Kind {
	switch id {
	case "claude":
		return design.Claude
	case "codex":
		return design.OpenAI
	case "antigravity":
		return design.Google
	case "openrouter":
		return design.OpenRouter
	}
	return design.Tokens
}

// allTokens is what all agents used together in the last days.
func (m *Model) allTokens() uint64 {
	var n uint64
	for _, a := range m.agents.list {
		n += a.Week.Total()
	}
	return n
}

// agentsNote is the limit that's nearly used up, if one is.
func (m *Model) agentsNote() design.Note {
	name, pct, ok := m.tightestLimit()
	if !ok || pct < limitWarn {
		return design.Note{}
	}
	return design.Note{Text: fmt.Sprintf("%s has %.0f%% of a limit left", name, max(100-pct, 0)), Level: limitLevel(pct)}
}

// tightestLimit is the plan limit that's used up the most.
func (m *Model) tightestLimit() (name string, pct float64, ok bool) {
	for _, a := range m.agents.list {
		a, _ = m.agent(a.ID)
		for _, l := range a.Limits {
			if !ok || l.Used > pct {
				name, pct, ok = a.Name, l.Used, true
			}
		}
	}
	return name, pct, ok
}

// agentsTables are each plan's limits, the week's tokens, and what the
// keys of the services paid by use have spent.
func (m *Model) agentsTables() []design.Table {
	if m.agents.at.IsZero() {
		return []design.Table{{Title: "Limits", Empty: "Reading their logs…"}}
	}
	list := m.agentsHere()
	if len(list) == 0 {
		return []design.Table{{Title: "Agents", Empty: "None found. opsie looks for Claude Code, Codex and Antigravity in your home folder."}, m.moneyTable()}
	}
	week := design.Table{Title: "This week", Note: "tokens in 7 days", Cols: []string{"Tokens", "", "Model"}}
	var totals []float64
	for _, a := range list {
		totals = append(totals, float64(a.Week.Total()))
	}
	part := scaled(1, totals...)
	for _, a := range list {
		row := design.Line{ID: "tokens:" + a.ID, Name: a.Name, Wide: true, Main: &design.Amount{Kind: agentKind(a.ID), Value: tokens(a.Week.Total()), Part: part(float64(a.Week.Total()))},
			Side: a.Model, Sub: human.Plural(a.SessionsWeek, "session", "sessions")}
		if !a.LastActive.IsZero() {
			row.Sub += ", the last " + human.Duration(m.now.Sub(a.LastActive)) + " ago"
		}
		week.Rows = append(week.Rows, row)
	}
	return []design.Table{m.limitsTable(list), week, m.moneyTable()}
}

// period is what a limit's name says it is of, such as "Week", and which
// models it's for, if it isn't for all of them: the agents write that as
// "Week, Opus" or "Gemini, 5h".
func period(name string) (of, models string) {
	of, models, _ = strings.Cut(name, ", ")
	if strings.HasSuffix(models, "5h") || models == "Week" {
		of, models = models, of
	}
	if of == "5h" {
		of = "5 hours"
	}
	return of, models
}

// limitsTable is a row for each agent, or for each group of its models that
// has limits of its own, and a column for each time a limit is of.
func (m *Model) limitsTable(list []agents.Agent) design.Table {
	t := design.Table{Title: "Limits", Note: "used, and when it starts over"}
	for _, want := range []string{"5 hours", "Week"} {
		if slices.ContainsFunc(list, func(a agents.Agent) bool {
			return slices.ContainsFunc(a.Limits, func(w agents.Window) bool { of, _ := period(w.Name); return of == want })
		}) {
			t.Cols = append(t.Cols, want)
		}
	}
	for _, a := range list {
		for _, w := range a.Limits {
			if of, _ := period(w.Name); !slices.Contains(t.Cols, of) {
				t.Cols = append(t.Cols, of)
			}
		}
	}
	for _, a := range list {
		if len(a.Limits) == 0 {
			note := "none recorded yet"
			if a.ID == "claude" && !m.env.Config.Agents.ClaudeLimits {
				note = "opsie can ask Anthropic"
			} else if a.LimitsNote != "" {
				note = strings.TrimSuffix(a.LimitsNote, ".")
			}
			t.Rows = append(t.Rows, design.Line{ID: "agent:" + a.ID, Name: a.Name, Text: note})
			continue
		}
		rows := map[string]int{}
		for _, w := range a.Limits {
			of, models := period(w.Name)
			i, ok := rows[models]
			if !ok {
				i = len(t.Rows)
				row := design.Line{ID: "agent:" + a.ID, Name: a.Name, Limits: make([]design.Limit, len(t.Cols))}
				if n := len(rows); n > 0 {
					row.ID += fmt.Sprintf(":%d", n)
				}
				if models != "" {
					row.Name += ", " + models
				}
				if old := m.now.Sub(a.LimitsAt); old > 10*time.Minute {
					row.Sub = "as of " + human.Duration(old) + " ago"
				}
				rows[models] = i
				t.Rows = append(t.Rows, row)
			}
			t.Rows[i].Limits[slices.Index(t.Cols, of)] = design.Limit{Kind: agentKind(a.ID), Name: of, Value: fmt.Sprintf("%.0f%%", w.Used),
				Part: design.Clamp(w.Used / 100), Level: limitLevel(w.Used), Till: strings.TrimPrefix(m.resetsIn(w), "starts over ")}
		}
	}
	return t
}

// moneyTable is what each key of a service paid by use has spent and what's
// left on it, then the services that could be added.
func (m *Model) moneyTable() design.Table {
	t := design.Table{Title: "Money"}
	var month float64
	asked := 0
	for _, sv := range m.agents.services {
		if sv.N >= len(m.serviceKeys(sv.ID)) {
			continue
		}
		asked++
		month += sv.Month
		row := design.Line{ID: "service:" + sv.Ref(), Name: sv.Name}
		if k := m.keyName(sv); k != "" {
			row.Name += " " + k
		}
		if sv.HaveSpend {
			row.Side = money(sv.Month) + " this month"
			row.Sub = fmt.Sprintf("today %s, this week %s", money(sv.Today), money(sv.Week))
		}
		spent := func(left, of float64) {
			pct := pctOf(of-left, of)
			row.Main, row.Wide, row.Level = &design.Amount{Kind: agentKind(sv.ID), Value: money(left) + " left of " + money(of), Part: design.Clamp(pct / 100)}, true, limitLevel(pct)
		}
		switch {
		case sv.Err != "":
			row.Text, row.Level, row.Sub = "couldn't ask", design.Warn, sv.Err
		case sv.Blocked:
			row.Text, row.Level = "nothing left: requests are refused", design.Bad
		case sv.HaveLimit:
			spent(sv.Remaining, sv.Limit)
		case sv.HaveCredits:
			spent(sv.Bought-sv.Used, sv.Bought)
		default:
			row.Text = "in use"
		}
		t.Rows = append(t.Rows, row)
	}
	if asked > 0 {
		t.Note = "about " + money(month) + " this month"
	}
	for _, k := range agents.Known {
		have := len(m.serviceKeys(k.ID))
		switch {
		case have == 0:
			t.Rows = append(t.Rows, adding("set:agents."+k.ID+"_key", "Add "+k.Name+" key"))
		default:
			t.Rows = append(t.Rows, adding("set:agents."+k.ID+"_key", "Add "+k.Name+" key"))
		}
	}
	return t
}

// money writes an amount of dollars; small ones keep their cents'
// cents, since a day of a cheap model is a fraction of one.
func money(v float64) string {
	if v > 0 && v < 0.1 {
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

// serviceKeys are the keys opsie has for a service.
func (m *Model) serviceKeys(id string) []string {
	if id != "openrouter" {
		return nil
	}
	var out []string
	for _, k := range m.env.Config.Agents.OpenRouterKey {
		out = append(out, k.String())
	}
	return out
}

// keyName tells a service's keys apart: by the name you gave the key, the
// one the service gave it, or else by the key's last characters.
func (m *Model) keyName(s agents.Service) string {
	switch {
	case s.KeyName != "":
		return s.KeyName
	case s.Label != "":
		return s.Label
	case len(m.serviceKeys(s.ID)) > 1 && s.Tail != "":
		return "••••" + s.Tail
	}
	return ""
}

func (m *Model) serviceDetail(ref string, b *detailBuilder) detail {
	t := m.th
	for _, s := range m.agents.services {
		keys := m.serviceKeys(s.ID)
		if s.Ref() != ref || s.N >= len(keys) {
			continue
		}
		id := s.ID
		host := ""
		for _, k := range agents.Known {
			if k.ID == id {
				host = k.Host
			}
		}
		name := health.Fix{Label: "Rename", Say: "what the key is called here", Special: "config:name", Args: map[string]string{"key": "agents." + id + "_key", "entry": keys[s.N]}, Done: "Named the key {value}",
			Input: &health.Input{Prompt: "A name for this key", Arg: "value", Placeholder: "work", Kind: "text", Value: s.KeyName}}
		if s.KeyName != "" {
			name.Label = "Rename"
		}
		manage := []health.Fix{
			name,
			{Label: "Add key", Say: "another one to show", Special: "link:set:agents." + id + "_key"},
			{Label: "Remove", Say: "the key itself keeps working", Special: "config:remove", Args: map[string]string{"key": "agents." + id + "_key", "value": keys[s.N]},
				Danger: true, Confirm: "Stop showing this " + s.Name + " key? opsie forgets it; the key itself keeps working.", Done: "Removed the key"},
		}
		if s.Err != "" {
			b.text(s.Name+" couldn't be asked about this key: "+s.Err+".", t.warnText)
			return detail{title: s.Name, headline: headline(t, health.Warn, "not answering", m.keyName(s)), body: b.body,
				fixes: append([]health.Fix{{Label: "Refresh", Say: "asks for the figures once more", Special: "agents:refresh"}}, manage...)}
		}
		word := "in use"
		st := health.Info
		if s.Blocked {
			st, word = health.Crit, "nothing left"
		}
		if s.KeyName != "" {
			b.kv("Name", s.KeyName)
		}
		if s.Label != "" {
			b.kv("Key", s.Label)
		}
		if s.HaveCredits {
			b.share("Credits", pctOf(s.Used, s.Bought), limitWarn, limitCrit, money(s.Bought-s.Used)+t.dim.Render(" left of "+money(s.Bought)+" bought"))
		}
		if s.HaveLimit {
			used := s.Limit - s.Remaining
			text := money(s.Remaining) + t.dim.Render(" left of "+money(s.Limit))
			if s.Reset != "" {
				text += t.dim.Render(" · starts over " + s.Reset)
			}
			b.share("Key limit", pctOf(used, s.Limit), limitWarn, limitCrit, text)
		} else if s.HaveSpend {
			b.kv("Key limit", t.dim.Render("none: the key can spend all of the account's credits"))
		}
		if s.HaveSpend {
			b.kv("Spent today", money(s.Today))
			b.kv("This week", money(s.Week))
			b.kv("This month", money(s.Month))
			b.kv("Ever", money(s.AllTime))
			b.text("In UTC, weeks from Monday, as "+s.Name+" counts them.", t.dim)
		}
		if s.FreeLimit > 0 {
			b.share("Free models", pctOf(float64(s.FreeUsed), float64(s.FreeLimit)), limitWarn, limitCrit, fmt.Sprintf("%d of %d requests today", s.FreeUsed, s.FreeLimit))
		}
		if id == "openrouter" && !s.HaveCredits {
			b.text("Credits show only with a management key.", t.subtle)
		}
		b.text("Asked of "+host+" "+human.Duration(m.now.Sub(m.agents.servicesAt))+" ago.", t.dim)
		return detail{title: s.Name, headline: headline(t, st, word, m.keyName(s)), body: b.body,
			fixes: append([]health.Fix{{Label: "Refresh", Say: "asks for the figures once more", Special: "agents:refresh"}}, manage...)}
	}
	b.text("This service has no key anymore.", t.subtle)
	return detail{title: "Service", body: b.body}
}

func pctOf(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return min(max(part/whole*100, 0), 100)
}

func (m *Model) agentDetail(id string, b *detailBuilder) detail {
	t := m.th
	id, _, _ = strings.Cut(id, ":")
	a, ok := m.agent(id)
	if !ok {
		b.text("This agent's folder isn't there anymore.", t.subtle)
		return detail{title: "Agent", body: b.body}
	}
	var fixes []health.Fix
	for _, w := range a.Limits {
		v := fmt.Sprintf("%.0f%% used", w.Used)
		if r := m.resetsIn(w); r != "" {
			v += " · " + r
		}
		b.share(w.Name, w.Used, limitWarn, limitCrit, v)
	}
	if len(a.Limits) > 0 {
		from := "what " + a.Name + " wrote down when it was last used, " + human.Duration(m.now.Sub(a.LimitsAt)) + " ago"
		if a.LimitsSource != "" {
			from = "what " + a.LimitsSource + " said " + human.Duration(m.now.Sub(a.LimitsAt)) + " ago"
		}
		b.text("These are the plan's limits, the ones its own usage screen shows: "+from+".", t.subtle)
	}
	if a.LimitsNote != "" {
		b.text(a.LimitsNote, t.subtle)
	}
	if id == "claude" && !m.env.Config.Agents.ClaudeLimits {
		b.text("Turned on, opsie reads Claude Code's login in ~/.claude to ask Anthropic, every five minutes while this page is open. The login is only read.", tea.NewStyle())
		fixes = append(fixes, health.Fix{Label: "Show limits", Say: "opsie asks Anthropic for them", Special: "link:set:agents.claude_limits"})
	}

	split := func(label string, tok agents.Tokens, sessions int) {
		if tok.Total() == 0 {
			b.kv(label, t.dim.Render("not used"))
			return
		}
		b.kv(label, tokens(tok.Total())+t.dim.Render(" in "+human.Plural(sessions, "session", "sessions")))
		b.kv("", t.subtle.Render(fmt.Sprintf("%s sent · %s written · %s read from cache · %s cached", tokens(tok.Input), tokens(tok.Output), tokens(tok.CacheRead), tokens(tok.CacheWrite))))
	}
	split("Today", a.Today, a.SessionsToday)
	split("7 days", a.Week, a.SessionsWeek)
	if a.Week.Total() > 0 {
		c := m.dailyChart(a)
		b.chart(c)
		c.Name, c.Note = "Tokens", "in 7 days" // the card is about nobody else
		b.body.now = []design.Chart{c}
	}
	if len(a.Models) > 0 {
		names := make([]string, 0, len(a.Models))
		for name := range a.Models {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool { return a.Models[names[i]] > a.Models[names[j]] })
		b.heading("By model, 7 days")
		for _, name := range names {
			b.row(fmt.Sprintf("%6s  %s", tokens(a.Models[name]), name))
		}
	}
	if a.Version != "" {
		b.kv("Version", a.Version)
	}
	if !a.LastActive.IsZero() {
		b.kv("Last used", human.Duration(m.now.Sub(a.LastActive))+" ago"+t.dim.Render(" · "+a.LastActive.Local().Format("2 Jan 15:04")))
	}
	if a.LogSource != "" {
		b.text("From the session logs in "+a.LogSource+". Cached tokens are most of it, and the cheapest.", t.dim)
	}

	word := "not used today"
	if a.Today.Total() > 0 {
		word = tokens(a.Today.Total()) + " tokens today"
	}
	fixes = append(fixes, health.Fix{Label: "Refresh", Say: "reads the logs once more", Special: "agents:refresh"})
	return detail{title: a.Name, headline: headline(t, health.Info, word, a.Plan), body: b.body, fixes: fixes, within: "limits, models, tokens by day"}
}
