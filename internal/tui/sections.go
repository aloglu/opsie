package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
)

// Settings is all there is to set, in sections. The page has them side by
// side, each with the first of what's in it, and opens them: see tabs.go.

// section is a part of Settings. As an item it's "sec:" and its id.
type section struct {
	id, name string
	// about is what's in it, for Find, and what it says of itself when there's
	// no more to say.
	about string
	// say is how things are in it, and short that in two or three words, where
	// its rows don't say it. said is the row that says the same as short, for a
	// design that has it among the rows.
	say, short string
	said       design.Line
	tables     []design.Table
	// first are the rows it has on the page.
	first []design.Line
}

// mostFirst is how many rows a section has on the page at most, the one that
// says how things are among them.
const mostFirst = 5

// sections are in the order of their names.
func (m *Model) sections() []section { return once(m, "sections", m.listSections) }

func (m *Model) listSections() []section {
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
	over := m.thresholdsTable()
	saved, newest := m.backupsSay()
	sent, channels := m.alertsSay()
	news, updated := m.updatesSay()
	out := []section{
		{id: "customize", name: "Customize", about: "the design, how it moves, live stats",
			tables: []design.Table{m.customTable(groups["Customize"])},
			first:  firstOf("set:design", "set:motion", "set:graphs", "set:refresh_seconds", "set:motd")},
		{id: "updates", name: "Updates", about: "opsie, images and system packages", say: news, short: updated,
			tables: []design.Table{updates},
			first:  append(m.firstUpdates(), firstOf("set:updates.apps")...)},
		{id: "alerts", name: "Alerts", about: "when, what, and where they go", say: sent, short: channels, said: design.Line{Name: "Channels"},
			tables: []design.Table{over, groups["Rules"], groups["Channels"]},
			first:  append([]design.Line{whatsOver(over)}, firstOf("set:notify.level", "set:notify.logins", "set:notify.weekly")...)},
		{id: "monitoring", name: "Monitoring", about: "how often, and the sites",
			tables: []design.Table{checks, groups["Sites"]},
			first:  firstOf("result:watcher", "set:check_seconds", "set:sites.check", "set:sites.extra", "set:sites.slow_seconds")},
		{id: "backups", name: "Backups", about: "schedule, and copies off the server", say: saved + newest, short: saved, said: design.Line{Name: "Backed up"},
			tables: []design.Table{backups, groups["Remote"], groups["Object storage"], last},
			first:  append(firstOf("set:backup.nightly", "set:backup.keep"), append([]design.Line{m.remoteLine()}, firstOf("set:encryption")...)...)},
		{id: "server", name: "System", about: "apps, ports, the clock, restart, shut down",
			tables: []design.Table{m.serverTable(groups["System"])},
			first:  append(firstOf("set:apps_dir", "set:logs.hide", "set:docker.public_ports", "clock"), m.upLine())},
		{id: "agents", name: "Agents", about: "accounts, and when spending is low",
			tables: []design.Table{groups["Agents"]},
			first:  firstOf("set:agents.check", "set:agents.low_percent", "set:agents.claude_limits", "set:agents.openrouter_key")},
		{id: "mcp", name: "MCP", about: "what AI agents may do here",
			tables: []design.Table{groups["MCP"]},
			first:  firstOf("set:mcp-service", "set:mcp.listen", "set:mcp-secret", "set:mcp.allow_mutate", "set:mcp.allow_destructive")},
	}
	slices.SortFunc(out, func(a, b section) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	for i := range out {
		s := &out[i]
		// Of what's asked for above, what there is.
		var rows []design.Line
		for _, t := range s.tables {
			rows = append(rows, t.Rows...)
		}
		var first []design.Line
		if s.said.Name != "" && s.short != "" {
			s.said.Text, s.said.Said = s.short, true
			first = append(first, s.said)
		}
		for _, r := range s.first {
			if r.ID != "" {
				at := slices.IndexFunc(rows, func(x design.Line) bool { return x.ID == r.ID })
				if at < 0 {
					continue
				}
				r = inShort(rows[at])
			}
			if r.Name != "" {
				first = append(first, r)
			}
		}
		s.first = first[:min(len(first), mostFirst)]
		s.tables = slices.DeleteFunc(s.tables, func(t design.Table) bool { return len(t.Rows) == 0 })
	}
	return out
}

// drawn are the sections as a design has them on the page.
func drawn(list []section) []design.Section {
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = s.name
	}
	out := make([]design.Section, len(list))
	for i, s := range list {
		out[i] = design.Section{ID: "sec:" + s.id, Name: s.name, Say: s.short, Rows: s.first, All: names}
	}
	return out
}

// sectionDetail is a section that's open: all that's in it, in its tables.
func (m *Model) sectionDetail(id string, b *detailBuilder) detail {
	list := m.sections()
	i := slices.IndexFunc(list, func(s section) bool { return s.id == id })
	if i < 0 {
		b.text("opsie doesn't have this section.", m.th.subtle)
		return detail{title: goneTitle, body: b.body}
	}
	s := list[i]
	d := detail{title: s.name, headline: state{status: health.Info, text: s.say}, body: b.body, tables: slices.Clone(s.tables), list: true, section: &drawn(list)[i]}
	if s.say == "" {
		d.headline.text = s.about
	}
	for i := range d.tables {
		if t := &d.tables[i]; t.Title == s.name {
			// That's over it already, but every table of several has a title.
			if t.Title = ""; len(d.tables) > 1 {
				t.Title = "General"
			}
		}
	}
	return d
}

// sectionWith is the section, as an item of the page, that has what a detail
// view is about, and the row that's in.
func (m *Model) sectionWith(key string) (id, row string) {
	for _, s := range m.sections() {
		var ids []string
		for _, t := range s.tables {
			for _, r := range t.Rows {
				ids = append(ids, r.ID)
			}
		}
		if row, ok := m.rowAmong(ids, key); ok {
			return "sec:" + s.id, row
		}
	}
	return "", ""
}

// --- what each has on the page ---

// firstOf are rows of a section's tables, by their items: they're filled in
// once it has its tables.
func firstOf(ids ...string) []design.Line {
	out := make([]design.Line, len(ids))
	for i, id := range ids {
		out[i].ID = id
	}
	return out
}

// inShort is a row as a section has it on the page: only what it's called and
// how it is, in as few words as there's room for.
func inShort(r design.Line) design.Line {
	out := design.Line{Name: r.Name, Text: r.Text, Tone: r.Tone, Level: r.Level, Fine: r.Fine, New: r.New}
	out.Text, _, _ = strings.Cut(out.Text, " · ")
	s, _ := settingFor(strings.TrimPrefix(r.ID, "set:"))
	long := design.Width(out.Text) > design.SectionSay
	switch {
	case r.ID == "clock":
		// The city is enough of "America/Argentina/Buenos_Aires".
		out.Text = strings.ReplaceAll(out.Text[strings.LastIndex(out.Text, "/")+1:], "_", " ")
	case r.ID == "result:watcher" && r.Level != design.Calm && long:
		out.Text = "needs a look"
	case r.ID == "result:watcher" && r.Level == design.Calm:
		if long {
			out.Text = "on" // by the opsie that's installed, in a build of your own
		}
		out.Tone = wordTone(out.Text)
	case long && s.each != "":
		out.Text = human.Plural(len(splitList(r.Text)), s.each, s.each+"s")
	case strings.HasPrefix(out.Text, "unix:"):
		out.Text = "unix socket"
	}
	return out
}

// whatsOver is what's over its threshold now.
func whatsOver(t design.Table) design.Line {
	out, n := design.Line{Name: t.Title, Text: "none over"}, 0
	last := ""
	for _, r := range t.Rows {
		if r.Level == design.Calm {
			continue
		}
		// A warning and a problem of the same reading are one, as it is worst.
		of := r.Name[:max(strings.LastIndex(r.Name, " "), 0)]
		if of != last {
			n++
		}
		last = of
		out = design.Line{Name: of, Text: r.Side + ", over " + strings.TrimSuffix(r.Main.Value, " a core"), Level: max(out.Level, r.Level)}
	}
	if n > 1 {
		out.Name, out.Text = t.Title, fmt.Sprintf("%d over", n)
	}
	return out
}

// remoteLine is where backups are copied to.
func (m *Model) remoteLine() design.Line {
	b := m.env.Config.Backup
	s3 := b
	s3.SSH = ""
	switch ssh, s3 := b.SSH != "", offsite.Configured(s3); {
	case ssh && s3:
		return design.Line{Name: "Remote", Text: "SSH and S3", Tone: design.Own}
	case ssh:
		return design.Line{Name: "Remote", Text: "SSH", Tone: design.Own}
	case s3:
		return design.Line{Name: "Remote", Text: "S3", Tone: design.Own}
	}
	return design.Line{Name: "Remote", Text: "not set", Tone: design.Unset}
}

// upLine is how long the server has been up, or when it goes down.
func (m *Model) upLine() design.Line {
	f := m.facts
	switch {
	case !f.Scheduled.At.IsZero():
		return design.Line{Name: map[bool]string{true: "Shutdown", false: "Restart"}[f.Scheduled.Mode == "poweroff"], Text: "at " + f.Scheduled.At.Local().Format("15:04"), Tone: design.Own}
	case f.RebootRequired:
		return design.Line{Name: "Restart", Text: "needed", Level: design.Warn}
	case m.haveSnap:
		return design.Line{Name: "Uptime", Text: human.Duration(m.snap.Host.Uptime)}
	}
	return design.Line{}
}

// firstUpdates is how new opsie, the images and the system are.
func (m *Model) firstUpdates() []design.Line {
	version, newer := m.versionWord()
	is, what, _ := strings.Cut(version, ", ")
	opsie := design.Line{Name: "opsie", Text: is, New: newer}
	switch {
	case m.env.Dev:
		opsie.Text = "dev build"
	case newer:
		opsie.Text = what
	}
	f := m.facts
	if !m.haveFacts {
		return []design.Line{opsie, {Name: "Images", Text: "checking…"}, {Name: "System packages", Text: "checking…"}}
	}
	images := design.Line{Name: "Images", Text: "all the newest", Fine: true}
	if n := len(m.newImages()); n > 0 {
		images = design.Line{Name: "Images", Text: fmt.Sprintf("%d newer", n), New: true}
	} else if !m.env.Config.Images.Check {
		images = design.Line{Name: "Images", Text: "not checked", Tone: design.Unset}
	}
	system := design.Line{Name: "System packages", Text: "all the newest", Fine: true}
	switch n := len(f.Apt.Packages); {
	case !f.Admin.Available:
		return []design.Line{opsie, images, {Name: "System packages", Text: "locked", Tone: design.Unset}}
	case f.AptErr != "":
		return []design.Line{opsie, images, {Name: "System packages", Text: "can't be read", Tone: design.Unset}}
	case n > 0:
		system = design.Line{Name: "System packages", Text: human.Plural(n, "update", "updates"), New: true}
		if slices.ContainsFunc(f.Apt.Packages, func(p priv.Package) bool { return p.Security }) {
			system.Level = design.Warn
		}
	}
	auto := design.Line{Name: "Automatic updates", Text: "off", Level: design.Warn}
	if f.Apt.AutoOn {
		auto = design.Line{Name: "Automatic updates", Text: "on", Tone: design.On}
	}
	return []design.Line{opsie, images, system, auto}
}

// --- how things are in each ---

// updatesSay is how many updates there are, and that in short: why the system's
// can't be read is a whole sentence.
func (m *Model) updatesSay() (say, short string) {
	n := len(m.newImages())
	if m.facts.AptErr == "" {
		n += len(m.facts.Apt.Packages)
	}
	if _, newer := m.versionWord(); newer {
		n++
	}
	switch {
	case !m.haveFacts:
		return "checking…", "checking…"
	case n > 0:
		say = human.Plural(n, "update", "updates")
		return say, say
	case !m.facts.Admin.Available:
		return "locked", "locked"
	case m.facts.AptErr != "":
		return m.facts.AptErr, "can't be read"
	}
	return "up to date", "up to date"
}

// backupsSay is how many apps have a backup, and how old the newest is.
func (m *Model) backupsSay() (say, newestOf string) {
	switch {
	case m.bk.err != "":
		return "can't be read", ""
	case m.bk.at.IsZero():
		return "looking…", ""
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
		return "none yet", ""
	}
	return fmt.Sprintf("%d of %s", with, human.Plural(apps, "app", "apps")), ", the last " + human.Duration(m.now.Sub(newest)) + " ago"
}

// alertsSay is where they go, and that in short.
func (m *Model) alertsSay() (say, short string) {
	list := health.Targets(m.env.Config.Notify)
	if len(list) == 0 {
		return "only in opsie", "only in opsie"
	}
	if short = strings.Join(list, ", "); design.Width(short) > design.SectionSay {
		short = fmt.Sprintf("%d channels", len(list))
	}
	return "sent to " + strings.Join(list, " and "), short
}
