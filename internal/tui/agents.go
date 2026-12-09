package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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

// limitColor is green until a limit is mostly used.
func (t theme) limitColor(pct float64) colorT {
	switch {
	case pct >= 90:
		return t.danger
	case pct >= 70:
		return t.warn
	}
	return t.ok
}

func (m *Model) agentsSections(inner int) []section {
	t := m.th
	if m.agents.at.IsZero() {
		return []section{{title: "Agents", intro: []string{t.dim.Render("Reading their logs…")}}}
	}
	var out []section
	if len(m.agents.list) == 0 {
		out = append(out, section{title: "Agents", intro: wrap("No AI coding agents found in your home folder. opsie looks for Claude Code (~/.claude), Codex (~/.codex) and Antigravity (~/.gemini/antigravity-cli), and reads the usage they record there.", inner)})
	}
	for _, a := range m.agents.list {
		a, _ = m.agent(a.ID)
		out = append(out, m.agentSection(a, inner))
	}
	// Then the services paid by use, and the ones that could be added.
	cfg := m.env.Config.Agents
	shown := map[string]int{}
	for _, s := range m.agents.services {
		if s.N < len(m.serviceKeys(s.ID)) {
			if shown[s.ID] == 0 {
				if total, ok := m.spendTotal(s.ID, inner); ok {
					out = append(out, total)
				}
			}
			out = append(out, m.serviceSection(s, inner))
			shown[s.ID]++
		}
	}
	more := section{title: "Services"}
	for _, k := range agents.Known {
		have := len(m.serviceKeys(k.ID))
		if shown[k.ID] < have {
			more.intro = append(more.intro, t.dim.Render(fit("Asking "+k.Name+"…", inner)))
		}
		switch {
		case have == 0:
			more.entries = append(more.entries, entry{id: "set:agents." + k.ID + "_key", lines: m.action("Add "+k.Name, inner)})
		case k.Many:
			more.entries = append(more.entries, entry{id: "set:agents." + k.ID + "_key", lines: m.action("Add another "+k.Name+" key", inner)})
		}
	}
	if len(cfg.OpenRouterKey) == 0 && cfg.DeepSeekKey == "" {
		more.intro = wrap("Services paid by use can show what a key has spent, once opsie has the key.", inner)
	}
	if len(more.entries)+len(more.intro) > 0 {
		out = append(out, more)
	}
	return out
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

// spendTotal adds up what a service's keys have spent, when it has more
// than one that answered.
func (m *Model) spendTotal(id string, inner int) (section, bool) {
	t := m.th
	var today, week, month float64
	n, name := 0, ""
	for _, s := range m.agents.services {
		if s.ID == id && s.HaveSpend && s.N < len(m.serviceKeys(id)) {
			today, week, month = today+s.Today, week+s.Week, month+s.Month
			n, name = n+1, s.Name
		}
	}
	if n < 2 {
		return section{}, false
	}
	badge := "all " + strconv.Itoa(n) + " keys"
	if have := len(m.serviceKeys(id)); n < have {
		badge = strconv.Itoa(n) + " of " + strconv.Itoa(have) + " keys"
	}
	sec := section{title: name, badge: t.subtle.Render(badge)}
	for _, p := range []struct {
		label string
		v     float64
	}{{"Today", today}, {"This week", week}, {"This month", month}} {
		right := t.dim.Render("nothing")
		if p.v > 0 {
			right = t.bold.Render(money("", p.v))
		}
		sec.intro = append(sec.intro, m.itemRow(t.subtle.Render(p.label), right, inner)...)
	}
	return sec, true
}

func (m *Model) serviceSection(s agents.Service, inner int) section {
	t := m.th
	sec := section{title: s.Name}
	if name := m.keyName(s); name != "" {
		sec.badge = t.subtle.Render(name)
	}
	if s.Err != "" {
		for _, line := range wrap(s.Name+" couldn't be asked: "+s.Err+".", inner) {
			sec.intro = append(sec.intro, t.warnText.Render(line))
		}
		// With several keys, which one to change is asked in its popup.
		sec.entries = []entry{{id: "set:agents." + s.ID + "_key", lines: m.action("Change the key", inner)}}
		if len(m.serviceKeys(s.ID)) > 1 {
			sec.entries = []entry{{id: "service:" + s.Ref(), lines: m.action("Remove or replace the key", inner)}}
		}
		return sec
	}
	var lines []string
	// What's left comes first, as a bar when there's a whole to be part of.
	left := func(label string, used, whole float64, note string) {
		pct := 0.0
		if whole > 0 {
			pct = min(max(used/whole*100, 0), 100)
		}
		c := t.limitColor(pct)
		const labelW = 8
		text := lipgloss.NewStyle().Foreground(c).Bold(true).Render(money("", whole-used)) + t.subtle.Render(" left of "+money("", whole))
		line := t.subtle.Render(fit(label, labelW)) + " "
		if gw := inner - labelW - 1 - 1 - lipgloss.Width(text); gw >= 4 {
			line += t.gauge(pct, gw, c) + " "
		}
		lines = append(lines, line+text)
		if note != "" {
			lines = append(lines, t.dim.Render(fit(strings.Repeat(" ", labelW+1)+note, inner)))
		}
	}
	if s.HaveCredits {
		left("Credits", s.Used, s.Bought, "")
	}
	if s.HaveLimit {
		note := "the key's own limit"
		if s.Reset != "" {
			note += ", starts over " + s.Reset
		}
		left("Limit", s.Limit-s.Remaining, s.Limit, note)
	}
	for _, b := range s.Balances {
		right := t.bold.Render(money(b.Currency, b.Total))
		if b.Granted > 0 {
			right = t.dim.Render(money(b.Currency, b.Granted)+" of it granted · ") + right
		}
		lines = append(lines, m.itemRow(t.subtle.Render("Balance"), right, inner)...)
	}
	if s.Blocked {
		lines = append(lines, t.dangerText.Render(fit("✗ Nothing left: requests are refused", inner)))
	}
	if s.HaveSpend {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		spent := func(label string, v float64) {
			right := t.dim.Render("nothing")
			if v > 0 {
				right = t.bold.Render(money("", v))
			}
			lines = append(lines, m.itemRow(t.subtle.Render(label), right, inner)...)
		}
		spent("Today", s.Today)
		spent("This week", s.Week)
		spent("This month", s.Month)
	}
	if s.FreeLimit > 0 && s.FreeUsed > 0 {
		lines = append(lines, m.itemRow(t.subtle.Render("Free models"), fmt.Sprintf("%d of %d requests today", s.FreeUsed, s.FreeLimit), inner)...)
	}
	sec.entries = []entry{{id: "service:" + s.Ref(), lines: lines, block: true}}
	return sec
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
			b.share("Credits", pctOf(s.Used, s.Bought), t.limitColor(pctOf(s.Used, s.Bought)), money("", s.Bought-s.Used)+t.dim.Render(" left of "+money("", s.Bought)+" bought"))
		}
		if s.HaveLimit {
			used := s.Limit - s.Remaining
			text := money("", s.Remaining) + t.dim.Render(" left of "+money("", s.Limit))
			if s.Reset != "" {
				text += t.dim.Render(" · starts over " + s.Reset)
			}
			b.share("Key limit", pctOf(used, s.Limit), t.limitColor(pctOf(used, s.Limit)), text)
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
			b.text("Days, weeks (from Monday) and months are counted in UTC, as "+s.Name+" counts them.", t.dim)
		}
		if s.FreeLimit > 0 {
			b.share("Free models", pctOf(float64(s.FreeUsed), float64(s.FreeLimit)), t.limitColor(pctOf(float64(s.FreeUsed), float64(s.FreeLimit))), fmt.Sprintf("%d of %d requests today", s.FreeUsed, s.FreeLimit))
		}
		if id == "openrouter" && !s.HaveCredits {
			b.text("The account's credits only show with a management key; an ordinary key can see its own spending and limit.", t.subtle)
		}
		b.text("Asked of "+host+" "+human.Duration(m.now.Sub(m.agents.servicesAt))+" ago, with the key in Settings. The key is sent nowhere else.", t.dim)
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

func (m *Model) agentSection(a agents.Agent, inner int) section {
	t := m.th
	s := section{title: a.Name}
	if a.Plan != "" {
		s.badge = t.subtle.Render(a.Plan + " plan")
	}
	var lines []string
	// The limits first: they're what runs out.
	nameW := 0
	for _, w := range a.Limits {
		nameW = max(nameW, lipgloss.Width(w.Name))
	}
	nameW = min(nameW, max(inner/3, 7))
	for _, w := range a.Limits {
		c := t.limitColor(w.Used)
		pct := lipgloss.NewStyle().Foreground(c).Bold(true).Render(fmt.Sprintf("%3.0f%%", w.Used))
		line := t.subtle.Render(fit(w.Name, nameW)) + " "
		if gw := inner - nameW - 1 - 1 - 4; gw >= 4 {
			line += t.gauge(w.Used, gw, c) + " "
		}
		lines = append(lines, line+pct)
		if r := m.resetsIn(w); r != "" {
			lines = append(lines, t.dim.Render(fit(strings.Repeat(" ", nameW+1)+r, inner)))
		}
	}
	if len(a.Limits) > 0 && m.now.Sub(a.LimitsAt) > 10*time.Minute {
		when := "as of " + human.Duration(m.now.Sub(a.LimitsAt)) + " ago"
		if a.LimitsSource == "" {
			when += ", when it was last used"
		}
		lines = append(lines, t.dim.Render(fit(when, inner)))
	}
	if a.LimitsNote != "" {
		for _, line := range wrap(a.LimitsNote, inner) {
			lines = append(lines, t.dim.Render(line))
		}
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	count := func(tok agents.Tokens, sessions int) string {
		if tok.Total() == 0 {
			return t.dim.Render("not used")
		}
		return t.bold.Render(tokens(tok.Total())) + t.subtle.Render(" tokens · "+human.Plural(sessions, "session", "sessions"))
	}
	lines = append(lines, m.itemRow(t.subtle.Render("Today"), count(a.Today, a.SessionsToday), inner)...)
	lines = append(lines, m.itemRow(t.subtle.Render("7 days"), count(a.Week, a.SessionsWeek), inner)...)
	if a.Week.Total() > 0 {
		lines = append(lines, m.dailyChart(a, inner, 2)...)
	}
	if a.Model != "" {
		last := a.Model
		if !a.LastActive.IsZero() {
			last += t.dim.Render(" · " + human.Duration(m.now.Sub(a.LastActive)) + " ago")
		}
		lines = append(lines, m.itemRow(t.subtle.Render("Last"), last, inner)...)
	}
	s.entries = []entry{{id: "agent:" + a.ID, lines: lines, block: true}}
	return s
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
		b.text("To show them, opsie would read the login Claude Code keeps in ~/.claude and ask api.anthropic.com with it, every five minutes while this tab is open. The login is only read, never changed or sent anywhere else. It's off until you turn it on.", lipgloss.NewStyle())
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
		b.text("Counted from the session logs in "+a.LogSource+", for your user on this server. Tokens read from cache are most of the count and the cheapest part of it.", t.dim)
	}

	word := "not used today"
	if a.Today.Total() > 0 {
		word = tokens(a.Today.Total()) + " tokens today"
	}
	fixes = append(fixes, health.Fix{Label: "Read again", Special: "agents:refresh"})
	return detail{title: a.Name, headline: headline(t, health.Info, word, a.Plan), body: b.body, fixes: fixes}
}
