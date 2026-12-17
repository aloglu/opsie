package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// The Agents tab: how much the AI coding agents on this server have been
// used, and how much of their plans' limits is left.

// agentsFresh is how long a reading of the logs is reused, and
// limitsFresh how often Anthropic is asked.
const (
	agentsFresh = time.Minute
	limitsFresh = 5 * time.Minute
)

type agentsState struct {
	list    []agents.Agent
	at      time.Time
	loading bool
	// limits holds the last live-fetched plan limits per agent ID.
	limits map[string]liveLimits
	// services are the pay-as-you-go services with a key, as last asked.
	services   []agents.Service
	servicesAt time.Time
	// asking is set while the services are asked for the checklist.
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

type agentsMsg struct {
	list     []agents.Agent
	limits   map[string]liveLimits
	services []agents.Service
	asked    bool
	// only is set when just the services were asked, not the logs read.
	only bool
}

func (m *Model) agentsPoll(again bool) tea.Cmd {
	a := &m.agents
	if a.loading || (!again && !a.at.IsZero() && time.Since(a.at) < agentsFresh) {
		return nil
	}
	a.loading = true
	wantClaude := m.env.Config.Agents.ClaudeLimits && (again || time.Since(a.limits["claude"].at) > limitsFresh)
	wantAntigravity := again || time.Since(a.limits["antigravity"].at) > limitsFresh
	keys := m.env.Config.Agents.Keys()
	askServices := again || time.Since(a.servicesAt) > limitsFresh
	return func() tea.Msg {
		home, err := os.UserHomeDir()
		if err != nil {
			return agentsMsg{}
		}
		now := time.Now()
		msg := agentsMsg{list: agents.Read(home, now)}
		present := map[string]bool{}
		for _, ag := range msg.list {
			present[ag.ID] = true
		}

		var (
			wg sync.WaitGroup
			mu sync.Mutex
		)
		setLimit := func(id string, l liveLimits) {
			mu.Lock()
			if msg.limits == nil {
				msg.limits = map[string]liveLimits{}
			}
			msg.limits[id] = l
			mu.Unlock()
		}

		if wantClaude && present["claude"] {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				l := liveLimits{source: "Anthropic", at: time.Now()}
				var err error
				if l.limits, l.plan, err = agents.ClaudeLimits(ctx, filepath.Join(home, ".claude")); err != nil {
					l.err = err.Error()
				}
				setLimit("claude", l)
			}()
		}
		if wantAntigravity && present["antigravity"] {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				l := liveLimits{source: "agy usage", at: time.Now()}
				var err error
				if l.limits, l.version, err = agents.AntigravityLimits(ctx, home, time.Now()); err != nil {
					l.err = err.Error()
				}
				setLimit("antigravity", l)
			}()
		}
		if askServices {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				s := agents.Services(ctx, keys)
				mu.Lock()
				msg.services, msg.asked = s, true
				mu.Unlock()
			}()
		}
		wg.Wait()
		return msg
	}
}

// spendPoll asks the services what their keys have left when that hasn't
// been asked lately, whatever tab is open, so the checklist can say when
// one runs low. It rides on the checks' schedule.
func (m *Model) spendPoll() tea.Cmd {
	a := &m.agents
	cfg := m.env.Config.Agents
	keys := cfg.Keys()
	if !cfg.Check || !keys.Any() || a.loading || a.asking || time.Since(a.servicesAt) <= limitsFresh {
		return nil
	}
	a.asking = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return agentsMsg{services: agents.Services(ctx, keys), asked: true, only: true}
	}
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
	return health.Spending{Services: list, LowPercent: cfg.LowPercent, LowBalance: cfg.LowBalance}
}

func (m *Model) agentsUpdated(msg agentsMsg) {
	a := &m.agents
	if msg.only {
		a.asking = false
		a.services, a.servicesAt = msg.services, time.Now()
		return
	}
	a.list, a.at, a.loading = msg.list, time.Now(), false
	if len(msg.limits) > 0 {
		if a.limits == nil {
			a.limits = map[string]liveLimits{}
		}
		for id, l := range msg.limits {
			a.limits[id] = l
		}
	}
	if msg.asked {
		a.services, a.servicesAt = msg.services, time.Now()
	}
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

// limitColor is the color of how much of a limit is used.
// A limit warns at 70% used and is a problem at 90%, colored along the
// range like every reading.
const limitWarn, limitCrit = 70, 90

func (t theme) limitColor(pct float64) colorT { return t.levelColor(pct, limitWarn, limitCrit) }

// The page is three tables: each plan's limits, the week's tokens, and
// what the keys of the services paid by use have spent.
func (m *Model) agentsSections(inner int) []section {
	t := m.th
	if m.agents.at.IsZero() {
		return []section{{title: "Agents", intro: []string{t.dim.Render("Reading their logs…")}}}
	}
	var out []section
	var list []agents.Agent
	for _, a := range m.agents.list {
		a, _ = m.agent(a.ID)
		list = append(list, a)
	}
	if len(list) == 0 {
		out = append(out, section{title: "Agents", intro: wrap("No AI coding agents found. opsie looks for Claude Code, Codex and Antigravity in your home folder.", inner)})
	} else {
		out = append(out, m.limitsSection(list, inner), m.tokensSection(list, inner))
	}
	return append(out, m.moneySection(inner))
}

// limitsSection is every plan's limits in one table: the agent, the
// window, how much of it is used, and when it starts over.
func (m *Model) limitsSection(list []agents.Agent, inner int) section {
	t := m.th
	s := section{title: "Plan limits used, and when it starts over"}
	agentW, windowW := 0, 0
	for _, a := range list {
		agentW = max(agentW, lipgloss.Width(a.Name))
		for _, w := range a.Limits {
			windowW = max(windowW, lipgloss.Width(w.Name))
		}
	}
	const resetW = 18
	// On a narrow screen the agent's name is a line of its own.
	stacked := inner < agentW+windowW+resetW+20
	if stacked {
		agentW = 0
	}
	for _, a := range list {
		var lines []string
		name := t.bold.Render(a.Name)
		if a.Plan != "" {
			name += t.dim.Render(" " + a.Plan)
		}
		if stacked {
			lines = append(lines, fit(name, inner))
		}
		for i, w := range a.Limits {
			c := t.limitColor(w.Used)
			pct := lipgloss.NewStyle().Foreground(c).Bold(true).Render(fmt.Sprintf("%4.0f%%", w.Used))
			reset := strings.TrimPrefix(m.resetsIn(w), "starts over ")
			head := ""
			if !stacked {
				head = fit("", agentW) + "  "
				if i == 0 {
					head = fit(t.bold.Render(a.Name), agentW) + "  "
				}
			}
			head += t.subtle.Render(fit(w.Name, windowW)) + " "
			rw := resetW
			if stacked {
				rw = min(resetW, max(inner/4, 8))
			}
			gw := min(inner-lipgloss.Width(head)-5-2-rw, 48)
			line := head
			if gw >= 4 {
				line += t.rangeGauge(w.Used, gw, limitWarn, limitCrit)
			}
			line += pct + "  " + t.dim.Render(reset)
			lines = append(lines, fit(line, inner))
		}
		indent := strings.Repeat(" ", min(agentW+2, inner/3))
		if stacked {
			indent = ""
		}
		if len(a.Limits) == 0 {
			note := a.LimitsNote
			if note == "" {
				note = "No limits recorded yet."
			}
			for j, line := range wrap(note, inner-len(indent)) {
				head := indent
				if j == 0 && !stacked {
					head = fit(t.bold.Render(a.Name), agentW) + "  "
				}
				lines = append(lines, head+t.dim.Render(line))
			}
		} else if m.now.Sub(a.LimitsAt) > 10*time.Minute {
			when := "as of " + human.Duration(m.now.Sub(a.LimitsAt)) + " ago"
			if a.LimitsSource == "" {
				when += ", when it was last used"
			}
			lines = append(lines, indent+t.dim.Render(fit(when, inner-len(indent))))
		}
		s.entries = append(s.entries, entry{id: "agent:" + a.ID, lines: lines})
	}
	return s
}

// agentShades tell the agents apart in the tokens chart: they're the
// parts of the week's whole.
func (t theme) agentShades() []colorT {
	return []colorT{t.part(0), t.part(1), t.part(2)}
}

// tokensSection is the week's tokens: a bar for each agent on each day,
// side by side, and a line for each agent with its week and what it used
// last.
func (m *Model) tokensSection(list []agents.Agent, inner int) section {
	t := m.th
	var total uint64
	for _, a := range list {
		total += a.Week.Total()
	}
	s := section{title: "Tokens, seven days", badge: t.bold.Render(tokens(total))}
	shades := t.agentShades()
	shade := func(i int) colorT { return shades[i%len(shades)] }
	if total > 0 {
		s.intro = append(m.groupedDays(list, inner, 4, shade), "")
	}
	for i, a := range list {
		mark := lipgloss.NewStyle().Foreground(shade(i)).Render("█")
		left := mark + " " + t.bold.Render(a.Name) + "  " + tokens(a.Week.Total()) + t.dim.Render(" · "+human.Plural(a.SessionsWeek, "session", "sessions"))
		right := ""
		if a.Model != "" {
			right = t.subtle.Render(a.Model)
			if !a.LastActive.IsZero() {
				right += t.dim.Render(", " + human.Duration(m.now.Sub(a.LastActive)) + " ago")
			}
		}
		// The same agent as in the limits above, as an item of its own:
		// two items with one id would be one place to the arrows.
		s.entries = append(s.entries, entry{id: "tokens:" + a.ID, lines: m.itemRow(left, right, inner)})
	}
	return s
}

// groupedDays draws the last days' tokens with a bar for each agent on
// each day, side by side, and the days named under them.
func (m *Model) groupedDays(list []agents.Agent, inner, h int, shade func(int) colorT) []string {
	t := m.th
	n := agents.Days
	// A day needs a column for each agent and a space between them; the
	// days are two apart, or one when that's all the room there is.
	least, space := len(list)*2-1, 2
	if least*n+(n-1)*space > inner {
		space = 1
	}
	// Still too narrow, the oldest days go.
	for n > 1 && least*n+(n-1)*space > inner {
		n--
	}
	first := agents.Days - n
	dayW := max((inner-(n-1)*space)/n, least)
	barW := max((dayW-(len(list)-1))/len(list), 1)
	var top float64
	for _, a := range list {
		for _, v := range a.Daily[first:] {
			top = max(top, float64(v))
		}
	}
	rows := make([]string, h)
	labels := ""
	for d := first; d < agents.Days; d++ {
		gap := ""
		if d > first {
			gap = strings.Repeat(" ", space)
		}
		for r := range rows {
			rows[r] += gap
		}
		used := 0
		for i, a := range list {
			if i > 0 {
				for r := range rows {
					rows[r] += " "
				}
				used++
			}
			c := shade(i)
			col := t.chart(repeat(float64(a.Daily[d]), barW), barW, h, top, func(float64) colorT { return c })
			for r := range rows {
				rows[r] += col[r]
			}
			used += barW
		}
		for r := range rows {
			rows[r] += strings.Repeat(" ", max(dayW-used, 0))
		}
		day := m.now.AddDate(0, 0, d-(agents.Days-1)).Format("Mon")
		labels += gap + fit(day[:min(len(day), dayW)], dayW)
	}
	return append(rows, t.dim.Render(labels))
}

// moneySection is what each key of a service paid by use has spent, and
// what's left on it, in a table when there's room for one; then the
// services that could be added.
func (m *Model) moneySection(inner int) section {
	t := m.th
	s := section{title: "Money"}
	var month float64
	asked := 0
	credits := map[string]bool{}
	table := inner >= 72
	const colW = 10
	cell := func(v float64) string {
		if v <= 0 {
			return t.dim.Render(fmt.Sprintf("%*s", colW, "nothing"))
		}
		return fmt.Sprintf("%*s", colW, money("", v))
	}
	const leftW = 22
	nameW := inner - 3*colW - leftW
	if table {
		s.intro = []string{t.dim.Render(fit("Key", nameW) + fmt.Sprintf("%*s%*s%*s%*s", colW, "Today", colW, "Week", colW, "Month", leftW, "Left on the key"))}
	}
	var after []string
	for _, sv := range m.agents.services {
		if sv.N >= len(m.serviceKeys(sv.ID)) {
			continue
		}
		asked++
		name := sv.Name
		if k := m.keyName(sv); k != "" {
			name += " " + t.subtle.Render(k)
		} else if sv.Tail != "" {
			name += " " + t.subtle.Render("••••"+sv.Tail)
		}
		left := ""
		switch {
		case sv.Err != "":
			left = t.warnText.Render("couldn't ask")
		case sv.HaveLimit:
			c := t.limitColor(pctOf(sv.Limit-sv.Remaining, sv.Limit))
			left = lipgloss.NewStyle().Foreground(c).Render(money("", sv.Remaining)) + t.dim.Render(" left of "+money("", sv.Limit))
		case len(sv.Balances) > 0:
			left = money(sv.Balances[0].Currency, sv.Balances[0].Total)
		}
		month += sv.Month
		var lines []string
		if table {
			line := fit(name, nameW)
			if sv.HaveSpend {
				line += cell(sv.Today) + cell(sv.Week) + cell(sv.Month)
			}
			lines = []string{fit(line, inner-lipgloss.Width(left)) + left}
		} else {
			lines = m.itemRow(name, left, inner)
			if sv.HaveSpend {
				for _, l := range wrap(fmt.Sprintf("today %s · week %s · month %s", money("", sv.Today), money("", sv.Week), money("", sv.Month)), inner-2) {
					lines = append(lines, "  "+t.subtle.Render(l))
				}
			}
		}
		var notes []string
		if sv.HaveLimit && sv.Reset != "" {
			notes = append(notes, t.dim.Render("the key's limit starts over "+sv.Reset))
		}
		if sv.Blocked {
			notes = append(notes, t.dangerText.Render("✗ Nothing left: requests are refused"))
		}
		for _, n := range notes {
			lines = append(lines, "  "+fit(n, inner-2))
		}
		if sv.Err != "" {
			for _, l := range wrap(sv.Err, inner-2) {
				lines = append(lines, "  "+t.dim.Render(l))
			}
		}
		if sv.FreeLimit > 0 && sv.FreeUsed > 0 {
			lines = append(lines, "  "+t.dim.Render(fit(fmt.Sprintf("free models: %d of %d requests today", sv.FreeUsed, sv.FreeLimit), inner-2)))
		}
		s.entries = append(s.entries, entry{id: "service:" + sv.Ref(), lines: lines})
		if sv.HaveCredits && !credits[sv.ID] {
			credits[sv.ID] = true
			after = append(after, wrap(t.subtle.Render(sv.Name+" account credit: ")+t.bold.Render(money("", sv.Bought-sv.Used))+t.subtle.Render(" left of "+money("", sv.Bought)), inner)...)
		}
	}
	if asked > 0 {
		s.badge = t.subtle.Render("about " + money("", month) + " this month")
	} else {
		s.intro = wrap(t.dim.Render("Add a key in Settings to see what it has spent."), inner)
	}
	for _, k := range agents.Known {
		have := len(m.serviceKeys(k.ID))
		switch {
		case have == 0:
			s.entries = append(s.entries, entry{id: "set:agents." + k.ID + "_key", lines: m.action("Add "+k.Name, inner)})
		case k.Many:
			s.entries = append(s.entries, entry{id: "set:agents." + k.ID + "_key", lines: m.action("Add another "+k.Name+" key", inner)})
		}
	}
	if len(after) > 0 {
		s.outro = append([]string{""}, after...)
	}
	return s
}

// money writes an amount of a currency; small ones keep their cents'
// cents, since a day of a cheap model is a fraction of one.
func money(currency string, v float64) string {
	sign := map[string]string{"USD": "$", "": "$", "CNY": "¥", "EUR": "€"}[currency]
	if sign == "" {
		sign = currency + " "
	}
	if v > 0 && v < 0.1 {
		return fmt.Sprintf("%s%.4f", sign, v)
	}
	return fmt.Sprintf("%s%.2f", sign, v)
}

// serviceKeys are the keys opsie has for a service.
func (m *Model) serviceKeys(id string) []string {
	cfg := m.env.Config.Agents
	switch {
	case id == "openrouter":
		var out []string
		for _, k := range cfg.OpenRouterKey {
			out = append(out, k.String())
		}
		return out
	case id == "deepseek" && cfg.DeepSeekKey != "":
		return []string{cfg.DeepSeekKey}
	}
	return nil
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
		host, many := "", false
		for _, k := range agents.Known {
			if k.ID == id {
				host, many = k.Host, k.Many
			}
		}
		// A service with one key has it changed; one that can have several
		// has them added and removed.
		manage := []health.Fix{{Label: "Change the key", Special: "open:settings:set:agents." + id + "_key"}}
		if many {
			name := health.Fix{Label: "Name this key", Special: "config:name", Args: map[string]string{"key": "agents." + id + "_key", "entry": keys[s.N]}, Done: "Named the key {value}",
				Input: &health.Input{Prompt: "A name for this key", Arg: "value", Placeholder: "work", Kind: "text", Value: s.KeyName}}
			if s.KeyName != "" {
				name.Label = "Rename"
			}
			manage = []health.Fix{
				name,
				{Label: "Add another key", Special: "open:settings:set:agents." + id + "_key"},
				{Label: "Remove this key", Special: "config:remove", Args: map[string]string{"key": "agents." + id + "_key", "value": keys[s.N]},
					Danger: true, Confirm: "Stop showing this " + s.Name + " key? opsie forgets it; the key itself keeps working.", Done: "Removed the key"},
			}
		}
		if s.Err != "" {
			b.text(s.Name+" couldn't be asked about this key: "+s.Err+".", t.warnText)
			return detail{title: s.Name, headline: headline(t, health.Warn, "not answering", m.keyName(s)), body: b.body,
				fixes: append([]health.Fix{{Label: "Ask again", Special: "agents:refresh"}}, manage...)}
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
			b.shareRange("Credits", pctOf(s.Used, s.Bought), limitWarn, limitCrit, money("", s.Bought-s.Used)+t.dim.Render(" left of "+money("", s.Bought)+" bought"))
		}
		if s.HaveLimit {
			used := s.Limit - s.Remaining
			text := money("", s.Remaining) + t.dim.Render(" left of "+money("", s.Limit))
			if s.Reset != "" {
				text += t.dim.Render(" · starts over " + s.Reset)
			}
			b.shareRange("Key limit", pctOf(used, s.Limit), limitWarn, limitCrit, text)
		} else if s.HaveSpend {
			b.kv("Key limit", t.dim.Render("none: the key can spend all of the account's credits"))
		}
		for _, bal := range s.Balances {
			v := money(bal.Currency, bal.Total)
			if bal.Granted > 0 {
				v += t.dim.Render(" · " + money(bal.Currency, bal.Granted) + " of it granted rather than paid for")
			}
			b.kv("Balance", v)
		}
		if s.HaveSpend {
			b.para = true
			b.row(t.bold.Render("Spent with this key"))
			// Each period as its share of the month's spending.
			for _, p := range []struct {
				label string
				v     float64
			}{{"Today", s.Today}, {"This week", s.Week}, {"This month", s.Month}} {
				b.share(p.label, pctOf(p.v, s.Month), t.nav, money("", p.v))
			}
			b.kv("Ever", money("", s.AllTime))
			b.text("In UTC, weeks from Monday, as "+s.Name+" counts them.", t.dim)
		}
		if s.FreeLimit > 0 {
			b.shareRange("Free models", pctOf(float64(s.FreeUsed), float64(s.FreeLimit)), limitWarn, limitCrit, fmt.Sprintf("%d of %d requests today", s.FreeUsed, s.FreeLimit))
		}
		if id == "openrouter" && !s.HaveCredits {
			b.text("Credits show only with a management key.", t.subtle)
		}
		b.text("Asked of "+host+" "+human.Duration(m.now.Sub(m.agents.servicesAt))+" ago.", t.dim)
		return detail{title: s.Name, headline: headline(t, st, word, m.keyName(s)), body: b.body,
			fixes: append([]health.Fix{{Label: "Ask again", Special: "agents:refresh"}}, manage...)}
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

// dailyChart draws the last days' tokens as one wide bar a day, with the
// days named underneath.
func (m *Model) dailyChart(a agents.Agent, inner, h int) []string {
	t := m.th
	n := len(a.Daily)
	colW := max((inner-(n-1))/n, 1)
	var top float64
	for _, v := range a.Daily {
		top = max(top, float64(v))
	}
	rows := make([]string, h)
	labels := ""
	today := m.now
	for i, v := range a.Daily {
		col := t.chart(repeat(float64(v), colW), colW, h, top, func(float64) colorT { return t.nav })
		gap := ""
		if i > 0 {
			gap = " "
		}
		for r := range rows {
			rows[r] += gap + col[r]
		}
		day := today.AddDate(0, 0, i-(n-1)).Format("Mon")
		labels += gap + fit(day[:min(len(day), colW)], colW)
	}
	return append(rows, t.dim.Render(labels))
}

func repeat(v float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func (m *Model) agentDetail(id string, b *detailBuilder) detail {
	t := m.th
	a, ok := m.agent(id)
	if !ok {
		b.text("This agent's folder isn't there anymore.", t.subtle)
		return detail{title: "Agent", body: b.body}
	}
	var fixes []health.Fix
	for _, w := range a.Limits {
		v := fmt.Sprintf("%.0f%% used", w.Used)
		if r := m.resetsIn(w); r != "" {
			v += t.dim.Render(" · " + r)
		}
		b.kv(w.Name, lipgloss.NewStyle().Foreground(t.limitColor(w.Used)).Render(v))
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
		b.text("Turned on, opsie reads Claude Code's login in ~/.claude to ask Anthropic, every five minutes while this page is open. The login is only read.", lipgloss.NewStyle())
		fixes = append(fixes, health.Fix{Label: "Show plan limits", Special: "open:settings:set:agents.claude_limits"})
	}

	b.para = true
	b.row(t.bold.Render("Tokens"))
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
		b.body = append(b.body, "")
		b.body = append(b.body, m.dailyChart(a, b.inner, 3)...)
		b.para = true
	}
	if len(a.Models) > 0 {
		names := make([]string, 0, len(a.Models))
		for name := range a.Models {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool { return a.Models[names[i]] > a.Models[names[j]] })
		b.row(t.bold.Render("By model, 7 days"))
		for _, name := range names {
			b.kv("", fmt.Sprintf("%6s  %s", tokens(a.Models[name]), name))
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
	fixes = append(fixes, health.Fix{Label: "Read again", Special: "agents:refresh"})
	return detail{title: a.Name, headline: headline(t, health.Info, word, a.Plan), body: b.body, fixes: fixes}
}
