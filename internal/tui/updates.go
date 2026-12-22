package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// updatesTable is everything that can be brought up to date: opsie, the
// apps' images and the system's packages, and what still runs old code.
func (m *Model) updatesTable() design.Table {
	f := m.facts
	t := design.Table{Title: "Updates", Noted: true}
	add := func(r design.Line) { t.Rows = append(t.Rows, r) }
	version, newer := m.versionWord()
	add(design.Line{ID: "set:version", Name: "opsie", Text: version, New: newer})
	if !m.haveFacts {
		add(design.Line{ID: "apt:lists", Name: "Debian packages", Text: "checking…"})
		return t
	}
	for _, name := range m.newImages() {
		id := "ctr:" + name
		if slices.ContainsFunc(m.projects(), func(p project) bool { return p.name == name }) {
			id = "proj:" + name
		}
		add(design.Line{ID: id, Name: name, Text: "a newer image is out", New: true})
	}
	if !f.Admin.Available {
		add(design.Line{ID: "admin", Name: "System packages", Text: "locked: unlock admin access to check them"})
		return t
	}
	a := f.Apt
	checked := "never checked"
	if !a.ListsAt.IsZero() {
		checked = "checked " + human.Duration(m.now.Sub(a.ListsAt)) + " ago"
	}
	sec := 0
	for _, p := range a.Packages {
		if p.Security {
			sec++
		}
	}
	switch {
	case f.AptErr != "":
		add(design.Line{ID: "apt:lists", Name: "System packages", Text: f.AptErr})
	case len(a.Packages) == 0:
		add(design.Line{ID: "apt:lists", Name: "System packages", Text: "all the newest", Fine: true, Side: checked})
	default:
		row := design.Line{ID: "apt:all", Name: "System packages", Text: human.Plural(len(a.Packages), "update", "updates"), New: true}
		if sec > 0 {
			row.Text += fmt.Sprintf(", %d for security", sec)
			row.Level = design.Warn
		}
		add(row)
		add(design.Line{ID: "apt:lists", Name: "Package lists", Text: checked})
	}
	if f.AptErr == "" {
		row := design.Line{ID: "auto", Name: "Automatic updates", Text: "off", Level: design.Warn}
		if a.AutoOn {
			row.Text, row.Level, row.Fine = "on, security only", design.Calm, true
			if !a.AutoAt.IsZero() {
				row.Side = "ran " + human.Duration(m.now.Sub(a.AutoAt)) + " ago"
			}
		}
		add(row)
	}
	switch {
	case len(f.Stale) == 1:
		st := f.Stale[0]
		add(design.Line{ID: "stale:" + st.Unit, Name: strings.TrimSuffix(st.Unit, ".service"), Text: "runs old code until it's restarted"})
	case len(f.Stale) > 1:
		add(design.Line{ID: "stale:all", Name: human.Plural(len(f.Stale), "service", "services"), Text: "run old code until they're restarted"})
	}
	return t
}

// restartRow is when the server restarts, or why it has to.
func (m *Model) restartRow() design.Line {
	f := m.facts
	row := design.Line{ID: "restart", Name: "Restart", Text: "not scheduled", Tone: design.Unset}
	switch {
	case !f.Scheduled.At.IsZero() && !f.Scheduled.Off():
		row.Text, row.Tone = "at "+f.Scheduled.At.Local().Format("15:04"), design.Own
	case f.RebootRequired:
		row.Text, row.Level, row.Tone = "needed: "+rebootWhy(f.RebootPackages), design.Warn, design.Usual
	}
	if m.haveSnap {
		row.Sub = "up " + human.Duration(m.snap.Host.Uptime)
	}
	return row
}

// shutdownRow is when the server shuts down.
func (m *Model) shutdownRow() design.Line {
	row := design.Line{ID: "shutdown", Name: "Shut down", Text: "not scheduled", Tone: design.Unset}
	if s := m.facts.Scheduled; s.Off() {
		row.Text, row.Tone = "at "+s.At.Local().Format("15:04"), design.Own
	}
	return row
}

func rebootWhy(pkgs []string) string {
	for _, p := range pkgs {
		if strings.HasPrefix(p, "linux-image") {
			return "new kernel"
		}
	}
	if len(pkgs) > 0 {
		return human.Plural(len(pkgs), "package", "packages")
	}
	return "needed"
}

func (m *Model) updatesDetail(key string, b *detailBuilder) (detail, bool) {
	t := m.th
	f := m.facts
	plain := tea.NewStyle()
	kind, arg, _ := strings.Cut(key, ":")
	switch kind {
	case "apt":
		if arg == "lists" {
			b.text("apt only knows of updates after refreshing its lists.", plain)
			if !f.Apt.ListsAt.IsZero() {
				b.kv("Checked", f.Apt.ListsAt.Local().Format("Mon 2 Jan 15:04")+" · "+human.Duration(m.now.Sub(f.Apt.ListsAt))+" ago")
			}
			if f.Apt.AutoOn {
				b.text("Automatic updates check every day on their own.", t.subtle)
			}
			return detail{title: "Package lists", body: b.body, fixes: []health.Fix{health.CheckFix()}}, true
		}
		var links []link
		for _, p := range f.Apt.Packages {
			l := link{key: "pkg:" + p.Name, name: p.Name, say: p.To}
			if p.Security {
				l.status = health.Warn
			}
			links = append(links, l)
		}
		sort.SliceStable(links, func(i, j int) bool { return links[i].status > links[j].status })
		b.text("Installs every update with apt-get upgrade. Your config changes are kept; nothing is removed.", plain)
		if f.Apt.Free > 0 {
			b.kv("Free", human.Bytes(f.Apt.Free)+" for downloads")
		}
		return detail{list: true, title: "Install updates", body: b.body, fixes: health.InstallAllFix(f), links: links, linksTitle: "What's new"}, true

	case "pkg":
		for _, p := range f.Apt.Packages {
			if p.Name != arg {
				continue
			}
			st, word := health.Info, "update"
			if p.Security {
				st, word = health.Warn, "security update"
			}
			b.kv("Installed", p.From)
			b.kv("New", p.To)
			b.kv("From", p.Suite)
			if strings.HasPrefix(p.Name, "linux-image") || p.Name == "libc6" || strings.HasPrefix(p.Name, "systemd") {
				b.text("This one takes full effect after restarting the server.", t.subtle)
			}
			return detail{title: p.Name, headline: headline(t, st, word, ""), body: b.body, fixes: []health.Fix{{
				Label: "Install", Full: "Install " + p.Name, Op: "apt.upgrade", Args: map[string]string{"package": p.Name}, Done: "Installed " + p.Name,
			}}}, true
		}

	case "auto":
		a := f.Apt
		st, word := health.Warn, "off"
		if a.AutoOn {
			st, word = health.OK, "on"
			b.text("Security updates install every day on their own, without restarting the server.", plain)
			if !a.AutoAt.IsZero() {
				b.kv("Last ran", a.AutoAt.Local().Format("Mon 2 Jan 15:04"))
			}
		} else {
			b.text("Security fixes only install when you do it. Turned on, they install every day on their own, without restarting the server.", plain)
			if !a.AutoInstalled {
				b.text("It isn't installed yet; turning it on installs it.", t.subtle)
			}
		}
		return detail{title: "Automatic updates", headline: headline(t, st, word, ""), body: b.body, fixes: health.AutoFixes(f)}, true

	case "stale":
		for _, st := range f.Stale {
			if st.Unit != arg {
				continue
			}
			b.text("This still runs code an update replaced. Restarting it loads the new version.", plain)
			for i, lib := range st.Libs {
				label := ""
				if i == 0 {
					label = "Replaced"
				}
				b.kv(label, lib)
			}
			fixes := health.StaleFixes(st.Unit)
			if len(fixes) == 0 {
				b.text("Restarting this one would disrupt the whole system; restart the server instead when it suits you.", t.subtle)
			}
			return detail{title: strings.TrimSuffix(st.Unit, ".service"), headline: headline(t, health.Info, "restart to update", ""), body: b.body, fixes: fixes}, true
		}
	}
	return detail{}, false
}
