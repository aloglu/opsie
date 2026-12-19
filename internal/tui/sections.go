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

// Settings is all there is to set, on one page, in sections.

// section is a part of Settings. Find goes to it as "sec:" and its id.
type section struct {
	id, name string
	// about is what's in it, for Find.
	about string
	// say is how things are in it, where its rows don't say that.
	say    string
	tables []design.Table
}

// sections are in the order of their names.
func (m *Model) sections() []section {
	groups := m.settingTables()
	background := m.backgroundRow()
	checks := groups["Monitoring"]
	if background.ID != "" {
		checks.Rows = append([]design.Line{background}, checks.Rows...)
	}
	updates := m.updatesTable()
	updates.Rows = append(updates.Rows, groups["Updates"].Rows...)
	last := m.lastBackups()
	backups := groups["Backups"]
	backups.Note, last.Note = last.Note, ""
	out := []section{
		{id: "customize", name: "Customize", about: "the design, how it moves, live stats",
			tables: []design.Table{m.customTable(groups["Customize"])}},
		{id: "updates", name: "Updates", about: "opsie, images and system packages", say: m.updatesSay(),
			tables: []design.Table{updates}},
		{id: "alerts", name: "Alerts", about: "when, what, and where they go", say: m.alertsSay(),
			tables: []design.Table{m.thresholdsTable(), groups["Rules"], groups["Channels"]}},
		{id: "monitoring", name: "Monitoring", about: "how often, and the sites",
			tables: []design.Table{checks, groups["Sites"]}},
		{id: "backups", name: "Backups", about: "schedule, and copies off the server", say: m.backupsSay(),
			tables: []design.Table{backups, groups["Remote"], groups["Object storage"], last}},
		{id: "server", name: "System", about: "apps, ports, the clock, restart, shut down",
			tables: []design.Table{m.serverTable(groups["System"])}},
		{id: "agents", name: "Agents", about: "accounts, and when spending is low",
			tables: []design.Table{groups["Agents"]}},
		{id: "mcp", name: "MCP", about: "what AI agents may do here",
			tables: []design.Table{groups["MCP"]}},
	}
	slices.SortFunc(out, func(a, b section) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	return out
}

// settingsTables are the sections as the page has them: each one's name, and
// its tables under that.
func (m *Model) settingsTables() []design.Table {
	var out []design.Table
	for _, s := range m.sections() {
		part := &design.Section{Name: s.name, Say: s.say}
		for _, t := range s.tables {
			if len(t.Rows) == 0 {
				continue
			}
			if t.Title == s.name {
				// That's over it already, but every table of several has a title.
				if t.Title = ""; len(s.tables) > 1 {
					t.Title = "General"
				}
			}
			t.Section, part = part, nil
			out = append(out, t)
		}
	}
	return out
}

// firstOf is the first item of a section, or "".
func (m *Model) firstOf(id string) string {
	for _, s := range m.sections() {
		for _, t := range s.tables {
			if s.id == id && len(t.Rows) > 0 {
				return t.Rows[0].ID
			}
		}
	}
	return ""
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
