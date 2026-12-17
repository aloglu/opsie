package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
)

// pageTitle is what a page is called, or what it comes down to, with more
// about it and what goes at the far end.
func (m *Model) pageTitle() (title, sub, right string) {
	t := m.th
	switch m.tab {
	case tabNow:
		if m.haveFacts && !m.facts.At.IsZero() {
			right = t.dim.Render("checked " + human.Duration(max(m.now.Sub(m.facts.At), 0)) + " ago")
		}
		return m.nowTitle(), "", right
	case tabApps:
		n := 0
		for _, p := range m.projects() {
			if p.name != "" {
				n++
			} else {
				n += len(p.containers)
			}
		}
		if n == 0 {
			return "Apps", "", ""
		}
		return "Apps", fmt.Sprintf("%s, %s up", human.Plural(n, "app", "apps"), human.Plural(countUp(m.facts.Containers), "container", "containers")), ""
	case tabSystem:
		running, failed := 0, 0
		for _, u := range m.svc.units {
			switch {
			case u.Failed():
				failed++
			case u.Running():
				running++
			}
		}
		if !m.svc.loaded {
			return "System", "", ""
		}
		word := "none failed"
		if failed > 0 {
			word = fmt.Sprintf("%d failed", failed)
		}
		return "System", human.Plural(running, "service", "services") + " running, " + word, ""
	case tabStorage:
		d := mainDisk(m.snap.Disks)
		if d.Mount == "" {
			return "Storage", "", ""
		}
		return human.Bytes(d.Free) + " free on " + d.Mount, m.diskPace(d.Mount, d.Free, d.Total), ""
	case tabNetwork:
		down := 0
		for _, s := range m.facts.Sites {
			if !s.Up() {
				down++
			}
		}
		if n := m.snap.Net; n.Ready {
			sub = "↓ " + human.Rate(n.RxRate) + "  ↑ " + human.Rate(n.TxRate)
		}
		switch n := len(m.facts.Sites); {
		case n == 0:
			return "Network", sub, ""
		case down == 0 && n == 1:
			return "The site answers", sub, ""
		case down == 0:
			return fmt.Sprintf("All %d sites answer", n), sub, ""
		case down == 1:
			return fmt.Sprintf("1 of %d sites doesn't answer", n), sub, ""
		default:
			return fmt.Sprintf("%d of %d sites don't answer", down, n), sub, ""
		}
	case tabSecurity:
		n, sec := len(m.facts.Apt.Packages), 0
		for _, p := range m.facts.Apt.Packages {
			if p.Security {
				sec++
			}
		}
		switch {
		case !m.haveFacts || m.facts.AptErr != "":
		case sec > 0:
			sub = human.Plural(sec, "security update", "security updates") + " waiting"
		case n > 0:
			sub = human.Plural(n, "update", "updates") + " waiting, none for security"
		default:
			sub = "every package is up to date"
		}
		return "Security", sub, ""
	case tabAgents:
		if name, pct, ok := m.tightestLimit(); ok {
			sub = fmt.Sprintf("%s has %.0f%% of a limit left", name, max(100-pct, 0))
		}
		return "Agents", sub, ""
	case tabSettings:
		_, file := m.settingValues()
		n := 0
		for k := range file {
			if s, ok := settingFor(k); ok && !s.hidden {
				n++
			}
		}
		return "Settings", fmt.Sprintf("%d you changed, the rest are defaults", n), ""
	}
	return tabs[m.tab].name, "", ""
}

// diskPace is how long a disk lasts at the rate it filled up in the last
// week, when there's enough of a week to tell and it was filling up all
// along: one big download says nothing about the days to come.
func (m *Model) diskPace(mount string, free, total uint64) string {
	var with []history.Sample
	for _, s := range m.hist.samples {
		if _, ok := s.Disks[mount]; ok {
			with = append(with, s)
		}
	}
	if len(with) < 3 {
		return ""
	}
	first, last := with[0], with[len(with)-1]
	days := last.At.Sub(first.At).Hours() / 24
	if days < 3 {
		return ""
	}
	half := first.At.Add(last.At.Sub(first.At) / 2)
	middle := with[sort.Search(len(with), func(i int) bool { return !with[i].At.Before(half) })]
	between := func(a, b history.Sample) float64 { return (b.Disks[mount] - a.Disks[mount]) / 100 * float64(total) }
	grew := between(first, last)
	if grew < 1<<28 {
		return "hardly changing"
	}
	// Each half of the week has to bear it out.
	if min(between(first, middle), between(middle, last)) < grew/4 {
		return ""
	}
	left := float64(free) / (grew / days)
	switch {
	case left > 730:
		return "room for years at this pace"
	case left > 60:
		return fmt.Sprintf("room for about %.0f months at this pace", left/30)
	case left > 1:
		return fmt.Sprintf("room for about %.0f days at this pace", left)
	}
	return "full within a day at this pace"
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

// --- System ---

// systemSections are the busiest processes and the server itself, around
// the services.
func (m *Model) systemSections(inner int) []section {
	var out []section
	svc := m.servicesSections(inner)
	if len(svc) > 0 && svc[0].title == "Failed" {
		out, svc = append(out, svc[0]), svc[1:]
	}
	out = append(out, m.procsSection(inner))
	out = append(out, svc...)
	return append(out, m.serverSection(inner))
}

func (m *Model) serverSection(inner int) section {
	t := m.th
	s := section{title: "This server"}
	if !m.haveSnap {
		s.intro = []string{t.dim.Render("Sampling…")}
		return s
	}
	snap := m.snap
	kv := func(k, v string) {
		s.intro = append(s.intro, m.itemRow(t.subtle.Render(k), v, inner)...)
	}
	clock := m.now.Format("Mon 2 Jan 15:04:05")
	if tz := m.facts.Time.Timezone; m.haveFacts && tz != "" {
		clock += " " + t.dim.Render(tz)
	}
	kv("Time", clock)
	kv("Started", snap.Host.Boot.Format("2 Jan 15:04")+t.dim.Render(" · up "+human.Duration(snap.Host.Uptime)))
	kv("System", snap.Host.OS)
	kv("Kernel", snap.Host.Kernel)
	kv("Cores", fmt.Sprint(snap.Cores)+t.dim.Render(fmt.Sprintf(" · load %.2f %.2f %.2f", snap.Load[0], snap.Load[1], snap.Load[2])))
	mem := human.Bytes(snap.Mem.Total)
	if snap.Swap.Total > 0 {
		mem += t.dim.Render(" · swap " + human.Bytes(snap.Swap.Used) + " of " + human.Bytes(snap.Swap.Total))
	} else {
		mem += t.dim.Render(" · no swap")
	}
	kv("Memory", mem)
	kv("Logged in", human.Plural(len(snap.Sessions), "session", "sessions"))
	return s
}

// --- Network and Storage ---

// flows are a pair of rates drawn over the last day, in and out or read
// and written, which open the same history.
func (m *Model) flows(tab tabID) []reading {
	t, s := m.th, m.snap
	if tab == tabNetwork {
		return []reading{
			{item: "history:net", name: "In", style: "network", now: human.Rate(s.Net.RxRate), under: human.Bytes(s.Net.RxTotal) + " since boot", live: m.rx, last: s.Net.RxRate, c: t.rx,
				pick: func(h history.Sample) (float64, bool) { return h.Rx, true }},
			{item: "history:net", name: "Out", style: "network", now: human.Rate(s.Net.TxRate), under: human.Bytes(s.Net.TxTotal) + " since boot", live: m.tx, last: s.Net.TxRate, c: t.rx,
				pick: func(h history.Sample) (float64, bool) { return h.Tx, true }},
		}
	}
	side := func(i int) func(history.Sample) (float64, bool) {
		return func(h history.Sample) (float64, bool) {
			if len(h.IO) != 2 {
				return 0, false
			}
			return h.IO[i], true
		}
	}
	return []reading{
		{item: "history:io", name: "Read", style: "disk", now: human.Rate(s.IO.ReadRate), under: human.Bytes(s.IO.ReadTotal) + " since boot", live: m.rd, last: s.IO.ReadRate, c: t.disk, pick: side(0)},
		{item: "history:io", name: "Written", style: "disk", now: human.Rate(s.IO.WriteRate), under: human.Bytes(s.IO.WriteTotal) + " since boot", live: m.wr, last: s.IO.WriteRate, c: t.disk, pick: side(1)},
	}
}

// networkPage puts the day's traffic above the rest.
func (m *Model) networkPage(w int) block {
	if !m.haveSnap || !m.snap.Net.Ready {
		return m.sectionsPage(tabNetwork, w, "Traffic")
	}
	m.grow = 0
	b := m.dayCharts(w, "Traffic", strings.Join(m.snap.Net.Interfaces, " "), tabNetwork, m.flows(tabNetwork))
	b.lines = append(b.lines, "")
	return vstack(w, b, m.sectionsPage(tabNetwork, w, "Traffic"))
}

// storagePage puts what the disks have been doing under what's on them.
func (m *Model) storagePage(w int) block {
	if !m.haveSnap || !m.snap.IO.Ready || len(m.snap.IO.Devices) == 0 {
		return m.sectionsPage(tabStorage, w, "Activity")
	}
	m.grow = 0
	b := m.dayCharts(w, "Activity", fmt.Sprintf("%s, %.0f%% busy", strings.Join(m.snap.IO.Devices, " "), m.snap.IO.Busy), tabStorage, m.flows(tabStorage))
	b.lines = append(b.lines, "")
	return vstack(w, m.sectionsPage(tabStorage, w, "Activity"), b)
}

// --- Settings ---

// settingsPage is every group of settings one after the other, or on a
// wide screen the groups on the left and the selected one's settings
// beside them, with what each is for.
func (m *Model) settingsPage(w int) block {
	if !m.wide() {
		return m.sectionsPage(tabSettings, w, "")
	}
	t := m.th
	const groupW = 24
	selected := m.selectedID()
	rest := w - groupW - 2
	secs := m.settingsSections(rest - 4)
	on := 0
	for i, s := range secs {
		for _, e := range s.entries {
			if e.id == selected {
				on = i
			}
		}
	}
	left := newBlock(groupW)
	for i, s := range secs {
		line, _ := spread("  "+t.subtle.Render(s.title), t.dim.Render(fmt.Sprint(len(s.entries)))+" ", groupW)
		if i == on {
			line, _ = spread("  "+t.bold.Render(s.title), t.dim.Render(fmt.Sprint(len(s.entries)))+" ", groupW)
			line = t.highlight(line)
		}
		left.lines = append(left.lines, line)
		if len(s.entries) == 0 {
			continue
		}
		first := s.entries[0].id
		left.hits = append(left.hits, hit{x: 0, y: i, w: groupW, h: 1, click: func(m *Model) tea.Cmd {
			m.lists[tabSettings].pick(first, m.items(tabSettings))
			return nil
		}})
	}
	if len(secs) == 0 {
		return left
	}
	sec := secs[on]
	for i, e := range sec.entries {
		key := strings.TrimPrefix(strings.TrimPrefix(e.id, "my:"), "set:")
		s, ok := settingFor(key)
		if !ok {
			continue
		}
		about, _, _ := strings.Cut(s.help, ". ")
		about = strings.TrimSuffix(about, ".")
		sec.entries[i].lines = append(e.lines, t.dim.Render(fit(about, rest-4)))
	}
	sec.outro = append(sec.outro, "", t.dim.Render(fit("Dim values are defaults. They're all in "+tildePath(m.env.Paths.ConfigFile()), rest-4)))
	return hstack(2, left, m.cardBlock(m.sectionCard(tabSettings, sec, rest-4, selected), rest, 0))
}

// moveGroup selects the first setting of the next group, or the one
// before.
func (m *Model) moveGroup(dir int) {
	secs := m.settingsSections(60)
	selected, on := m.selectedID(), 0
	for i, s := range secs {
		for _, e := range s.entries {
			if e.id == selected {
				on = i
			}
		}
	}
	for i := on + dir; i >= 0 && i < len(secs); i += dir {
		if len(secs[i].entries) > 0 {
			m.lists[tabSettings].pick(secs[i].entries[0].id, m.items(tabSettings))
			return
		}
	}
}

// grouped reports whether the settings are a group at a time.
func (m *Model) grouped() bool { return m.wide() && m.tab == tabSettings }
