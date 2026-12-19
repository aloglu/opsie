package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// Settings is a short list of sections, each with how things are in it. One
// opens with its settings, and those open from there.

// section is a part of Settings. Its item is "sec:" and its id.
type section struct {
	id, name string
	// about is what's in it, when there's more to it than its name says.
	about string
	// say is how things are in it.
	say    string
	tables []design.Table
	// results are the checks about it, by their kind.
	results []string
}

// sectionGroup is the sections under a title.
type sectionGroup struct {
	title    string
	sections []section
}

func (m *Model) sections() []sectionGroup {
	groups := m.settingTables()
	background := m.backgroundRow()
	checks := groups["Checks"]
	if background.ID != "" {
		checks.Rows = append([]design.Line{background}, checks.Rows...)
	}
	return []sectionGroup{
		{"Look after it", []section{
			{id: "updates", name: "Updates", about: "opsie, images and system packages", say: m.updatesSay(),
				tables: []design.Table{m.updatesTable()}, results: []string{"updates", "update"}},
			{id: "backups", name: "Backups", about: "schedule, and copies off the server", say: m.backupsSay(),
				tables: []design.Table{m.backupsTable(), titledTable("Schedule", groups["Backup schedule"]), groups["Off-server copies"]}, results: []string{"backups"}},
			{id: "server", name: "This server", about: "restart, shut down, the clock", say: m.powerRow().Text,
				tables: []design.Table{m.serverTable()}, results: []string{"reboot", "clock", "power"}},
		}},
		{"Keep watch", []section{
			{id: "alerts", name: "Alerts", about: "what's worth one, and where it goes", say: m.alertsSay(),
				tables: []design.Table{m.thresholdsTable(), groups["Where alerts go"]}},
			{id: "checks", name: "Checks", about: "how often, sites and new images", say: m.checksSay(background),
				tables: []design.Table{checks, groups["Sites"], groups["Images"]}, results: []string{"watcher"}},
		}},
		{"Set up", []section{
			{id: "apps", name: "Apps and Docker", about: "where apps are, ports open on purpose", say: formatValue(m.env.Config.Values()["apps_dir"]),
				tables: []design.Table{groups["Apps"], groups["Docker"]}},
			{id: "agents", name: "Agents", about: "accounts, and when spending is low", say: m.accountsSay(),
				tables: []design.Table{groups["Agents"]}},
			{id: "mcp", name: "MCP server", about: "what AI agents may do here", say: m.mcpServiceWord(),
				tables: []design.Table{groups["MCP server"]}},
			{id: "opsie", name: "opsie", about: "its design, its keys, what was done", say: m.design().Name(),
				tables: []design.Table{m.opsieTable(groups["opsie"])}},
		}},
	}
}

func titledTable(title string, t design.Table) design.Table {
	t.Title = title
	return t
}

// settingsTables are the sections as the page lists them.
func (m *Model) settingsTables() []design.Table {
	var out []design.Table
	for _, g := range m.sections() {
		t := design.Table{Title: g.title}
		for _, s := range g.sections {
			t.Rows = append(t.Rows, design.Line{ID: "sec:" + s.id, Name: s.name, Text: s.say, Sub: s.about, Level: m.sectionLevel(s)})
		}
		out = append(out, t)
	}
	return out
}

// sectionLevel is the worst there is in a section.
func (m *Model) sectionLevel(s section) design.Level {
	worst := design.Calm
	for _, r := range m.alerts() {
		if kind, _, _ := strings.Cut(r.ID, ":"); slices.Contains(s.results, kind) {
			worst = max(worst, levelOf(r.Status))
		}
	}
	for _, t := range s.tables {
		for _, r := range t.Rows {
			worst = max(worst, r.Level)
		}
	}
	return worst
}

// sectionOf is the item of the section something is in, or "".
func (m *Model) sectionOf(id string) string {
	for _, g := range m.sections() {
		for _, s := range g.sections {
			for _, t := range s.tables {
				if slices.ContainsFunc(t.Rows, func(r design.Line) bool { return r.ID == id }) {
					return "sec:" + s.id
				}
			}
		}
	}
	return ""
}

func (m *Model) sectionDetail(id string, b *detailBuilder) detail {
	for _, g := range m.sections() {
		for _, s := range g.sections {
			if s.id != id {
				continue
			}
			d := detail{title: s.name, headline: state{text: s.say}}
			switch m.sectionLevel(s) {
			case design.Warn:
				d.headline.status = health.Warn
			case design.Bad:
				d.headline.status = health.Crit
			}
			for _, t := range s.tables {
				if t.Title == s.name {
					t.Title = "" // it's over it already
				}
				d.tables = append(d.tables, t)
			}
			return d
		}
	}
	b.text("Settings doesn't have this section.", m.th.subtle)
	return detail{title: "Settings", body: b.body}
}

// --- how things are in each ---

func (m *Model) updatesSay() string {
	n := len(m.newImages())
	if m.facts.AptErr == "" {
		n += len(m.facts.Apt.Packages)
	}
	if _, newer := m.versionWord(); newer {
		n++
	}
	switch {
	case !m.haveFacts:
		return "checking…"
	case n > 0:
		return human.Plural(n, "update", "updates")
	case !m.facts.Admin.Available:
		return "locked"
	case m.facts.AptErr != "":
		return m.facts.AptErr
	}
	return "everything is up to date"
}

func (m *Model) backupsSay() string {
	switch {
	case m.bk.err != "":
		return "can't be read now"
	case m.bk.at.IsZero():
		return "looking…"
	}
	apps, with := 0, 0
	var newest time.Time
	for _, p := range m.projects() {
		if p.name == "" {
			continue
		}
		apps++
		list := m.projectBackups(p.name)
		if len(list) > 0 {
			with++
		}
		for _, b := range list {
			if b.Created.After(newest) {
				newest = b.Created
			}
		}
	}
	if with == 0 {
		return "none yet"
	}
	return fmt.Sprintf("%d of %s, the last %s ago", with, human.Plural(apps, "app", "apps"), human.Duration(m.now.Sub(newest)))
}

func (m *Model) alertsSay() string {
	if list := health.Targets(m.env.Config.Notify); len(list) > 0 {
		return "sent to " + strings.Join(list, " and ")
	}
	return "only shown here"
}

func (m *Model) checksSay(background design.Line) string {
	say := "every " + formatValue(m.env.Config.Values()["check_seconds"]) + " seconds"
	if background.ID == "" {
		return say
	}
	if m.watcher.Installed {
		return say + ", also while opsie is closed"
	}
	return say + ", only while opsie is open"
}

func (m *Model) accountsSay() string {
	var out []string
	a := m.env.Config.Agents
	if a.ClaudeLimits {
		out = append(out, "Claude")
	}
	if len(a.OpenRouterKey) > 0 {
		out = append(out, "OpenRouter")
	}
	if a.DeepSeekKey != "" {
		out = append(out, "DeepSeek")
	}
	if len(out) == 0 {
		return "no accounts"
	}
	return strings.Join(out, ", ")
}
