package tui

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// Find is a box to type a few letters in from any page, for doing
// something, going somewhere or changing a setting by its name.

type finder struct {
	input textinput.Model
	sel   int
}

// found is one thing Find knows of. The groups come in the order below.
type found struct {
	group       int
	name, about string
	// also is more it can be found by, that isn't shown.
	also string
	// needed is what needs doing, which Find shows before anything's
	// typed.
	needed bool
	press  func(m *Model) tea.Cmd
	score  int
}

const (
	findDo = iota
	findPages
	findGo
	findSettings
	findChange
)

var findGroups = []string{"Do", "Pages", "Go to", "Settings", "Change"}

func (m *Model) openFind() tea.Cmd {
	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "an app, a service, a setting, something to do"
	in.CharLimit = 80
	m.find = &finder{input: in}
	m.modal, m.logs = nil, nil
	cmds := []tea.Cmd{m.find.input.Focus(), m.pollDocker()}
	if !m.svc.loaded {
		cmds = append(cmds, m.pollServices())
	}
	return tea.Batch(cmds...)
}

func (m *Model) findHints() []hint {
	return []hint{
		{key: "⏎", label: "go", press: func(m *Model) tea.Cmd { return m.findPress(m.find.sel) }},
		{key: "↑↓", label: "choose"},
		{key: "esc", label: "close", press: func(m *Model) tea.Cmd { m.find = nil; return nil }},
	}
}

func (m *Model) findMove(by int) {
	f := m.find
	f.sel = min(max(f.sel+by, 0), max(len(m.search(f.input.Value()))-1, 0))
}

func (m *Model) findPress(i int) tea.Cmd {
	list := m.search(m.find.input.Value())
	if i < 0 || i >= len(list) {
		return nil
	}
	m.find = nil
	return list[i].press(m)
}

func (m *Model) findKey(msg tea.KeyPressMsg) tea.Cmd {
	f := m.find
	switch msg.String() {
	case "esc":
		m.find = nil
		return nil
	case "enter":
		return m.findPress(f.sel)
	case "up", "shift+tab":
		m.findMove(-1)
		return nil
	case "down", "tab":
		m.findMove(1)
		return nil
	case "pgup":
		m.findMove(-5)
		return nil
	case "pgdown":
		m.findMove(5)
		return nil
	}
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	f.sel = 0
	return cmd
}

// goTo shows an item on its own page.
func goTo(tab tabID, id string) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		cmd := m.switchTab(tab)
		return tea.Batch(cmd, m.openItem(tab, id))
	}
}

// known is everything that can be found.
func (m *Model) known() []found {
	var out []found
	add := func(group int, name, about string, press func(m *Model) tea.Cmd) {
		out = append(out, found{group: group, name: name, about: about, press: press})
	}
	do := func(key, name string, f health.Fix) {
		label := f.Label
		if f.Special == "logs" {
			label = "Show logs of"
		}
		switch label = strings.TrimSuffix(label, " all"); label {
		case "Backups", "Open folder":
			label += " of"
		case "Free up space":
			label += " in"
		}
		if !strings.Contains(strings.ToLower(label), strings.ToLower(name)) {
			label += " " + name
		}
		about := ""
		if f.Op != "" {
			about = "asks first"
		}
		if isUpdate(f) {
			if list := m.newIn(f.Args["project"]); len(list) > 0 {
				about = "new images for " + strings.Join(list, ", ")
			}
		}
		add(findDo, label, about, func(m *Model) tea.Cmd { return m.startFix(key, name, f) })
	}

	for _, r := range m.alerts() {
		for i, f := range r.Fixes {
			if i == 0 && (f.Op != "" || f.Special == "unlock") {
				add(findDo, f.Label, r.Title+", "+r.Summary, func(m *Model) tea.Cmd { return m.startFix("result:"+r.ID, r.Title, f) })
				out[len(out)-1].needed = true
			}
		}
	}
	for _, p := range m.projects() {
		if p.name == "" {
			for _, c := range p.containers {
				add(findGo, c.Name, "container, "+health.ContainerStatus(c, m.now), goTo(tabApps, "ctr:"+c.Name))
				for _, f := range containerFixes(c) {
					do("ctr:"+c.Name, c.Name, f)
				}
			}
			continue
		}
		add(findGo, p.name, fmt.Sprintf("app, %d of %s up", countUp(p.containers), human.Plural(len(p.containers), "container", "containers")), goTo(tabApps, "proj:"+p.name))
		for _, f := range m.detailFor("proj:"+p.name, 40).fixes {
			do("proj:"+p.name, p.name, f)
		}
		if !p.single() {
			for _, c := range p.containers {
				add(findGo, c.Name, "container of "+p.name, goTo(tabApps, "ctr:"+c.Name))
				do("ctr:"+c.Name, c.Name, health.Fix{Label: "Logs", Special: "logs", Args: map[string]string{"container": c.Name}})
			}
		}
	}
	for _, a := range m.idleApps() {
		add(findGo, a.name, "app that isn't running", goTo(tabApps, "app:"+a.dir))
	}

	for _, tb := range tabs {
		add(findPages, tb.name, "", func(m *Model) tea.Cmd { return m.switchTab(tb.id) })
	}
	open := func(name, about string, tab tabID, id string) { add(findDo, name, about, goTo(tab, id)) }
	open("Free up space", "", tabStorage, "clean")
	open("Run a speed test", "up to 750 MB of traffic", tabNetwork, "do:speedtest")
	open("Clean up Docker", "", tabApps, "prune")
	open("Back up everything", "", tabSettings, "set:packall")
	open("Restore from backups", "asks first", tabSettings, "set:restoreall")
	open("Send a test alert", "", tabSettings, "set:test")
	if m.facts.User != "" {
		open("Add an SSH key", "for "+m.facts.User, tabSecurity, "do:keyadd:"+m.facts.User)
	}
	add(findDo, "Check everything again", "", func(m *Model) tea.Cmd { return m.refresh() })
	// The server itself. Restarting is there once, even when it's needed.
	offered := false
	for _, r := range m.alerts() {
		offered = offered || (len(r.Fixes) > 0 && r.Fixes[0].Op == "system.reboot")
	}
	if !offered {
		add(findDo, "Restart server", "asks first", func(m *Model) tea.Cmd { return m.startFix("power", "", health.RebootFix()) })
	}
	add(findDo, "Shut down server", "asks first", func(m *Model) tea.Cmd { return m.startFix("power", "", health.PoweroffFix()) })
	open("Restart or shut down later", "", tabSystem, "power")
	if m.facts.Time.Known {
		open("Change time zone", m.facts.Time.Timezone, tabSystem, "clock")
	}
	if fixes := health.RestartAllFix(m.facts); len(fixes) > 0 {
		add(findDo, fixes[0].Label, "waiting for a restart", func(m *Model) tea.Cmd { return m.startFix("stale:all", "", fixes[0]) })
	}
	add(findGo, "What happened", "last 24 hours", goTo(tabNow, "events"))
	add(findGo, "Actions taken", "", goTo(tabSettings, "audit"))

	for _, tn := range m.facts.Tunnels {
		for _, r := range tn.Routes {
			add(findGo, r.Host+r.Path, "site", goTo(tabNetwork, routeID(r)))
		}
	}
	for _, s := range m.extraSites() {
		add(findGo, s.Host, "site", goTo(tabNetwork, "site:"+s.URL))
	}
	for _, u := range m.svc.units {
		add(findGo, u.Short(), "service, "+u.Active, goTo(tabSystem, "unit:"+u.Name))
	}
	for _, d := range m.snap.Disks {
		add(findGo, d.Mount, fmt.Sprintf("disk, %.0f%% full", d.Percent), goTo(tabStorage, "vol:"+d.Mount))
	}
	for _, r := range m.results {
		add(findGo, r.Title, "check, "+r.Summary, func(m *Model) tea.Cmd { return m.openItem(tabNow, r.ID) })
	}
	// The sections of the settings, each going to its first setting, as
	// picking it beside them does.
	for _, sec := range m.settingsSections(60) {
		if len(sec.entries) == 0 {
			continue
		}
		first := sec.entries[0].id
		add(findSettings, sec.title, "", func(m *Model) tea.Cmd {
			// The section itself, at its top, with nothing opened.
			cmd := m.switchTab(tabSettings)
			m.lists[tabSettings].pick(first, m.items(tabSettings))
			return cmd
		})
	}
	eff, _ := m.settingValues()
	for _, g := range settingGroups {
		for _, s := range g.settings {
			if s.hidden {
				continue
			}
			v := formatValue(eff[s.key])
			switch {
			case v == "":
				v = "not set"
			case s.secret:
				v = maskSecrets(eff[s.key])
			}
			add(findChange, s.label, v, goTo(tabSettings, "set:"+s.key))
			out[len(out)-1].also = strings.ToLower(g.title)
		}
	}
	return out
}

// findMost is how many of each group are shown.
const findMost = 7

// search is what matches, the best of each group first. With nothing
// typed yet it's what needs doing, and the pages.
func (m *Model) search(query string) []found {
	words := strings.Fields(strings.ToLower(query))
	var out []found
	for _, f := range m.known() {
		name, about := strings.ToLower(f.name), strings.ToLower(f.about+" "+f.also)
		if len(words) == 0 {
			if f.group != findPages && !f.needed {
				continue
			}
			out = append(out, f)
			continue
		}
		hits := true
		for _, w := range words {
			switch {
			case name == w:
				f.score += 100
			case strings.HasPrefix(name, w):
				f.score += 50
			case strings.Contains(" "+name, " "+w):
				f.score += 40
			case strings.Contains(name, w):
				f.score += 15
			case strings.Contains(about, w):
				f.score += 5
			default:
				hits = false
			}
		}
		if hits {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].group != out[j].group {
			return out[i].group < out[j].group
		}
		return out[i].score > out[j].score
	})
	// The same name twice is the same thing found twice, like an app and
	// its only container.
	seen, count := map[string]bool{}, map[int]int{}
	var kept []found
	for _, f := range out {
		key := fmt.Sprint(f.group, f.name, "|", f.about)
		if seen[key] || (len(words) > 0 && count[f.group] == findMost) {
			continue
		}
		seen[key] = true
		count[f.group]++
		kept = append(kept, f)
	}
	return kept
}

// findBody draws the box over bg, the page behind it.
func (m *Model) findBody(bg []string, w, h, top int) []string {
	t := m.th
	f := m.find
	cw := min(w-2, 74)
	inner := cw - 4
	list := m.search(f.input.Value())
	f.sel = min(max(f.sel, 0), max(len(list)-1, 0))

	// Rows, with a heading over each group; at is where each one is.
	var rows []string
	at := make([]int, len(list))
	nameW := min(max(inner*2/5, 14), inner)
	last := -1
	for i, it := range list {
		if it.group != last {
			if last >= 0 {
				rows = append(rows, "")
			}
			rows = append(rows, t.dim.Render(fit(findGroups[it.group], inner)))
			last = it.group
		}
		at[i] = len(rows)
		name := ansi.Truncate(it.name, inner-3, "…")
		line := "  " + name
		if pad := nameW + 2 - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		line = fit(line+"  "+t.subtle.Render(it.about), inner)
		if i == f.sel {
			line = t.highlight(line)
		}
		rows = append(rows, line)
	}
	if len(list) == 0 {
		rows = append(rows, t.subtle.Render(fit("Nothing by that name.", inner)))
	}
	// The box is the same height whatever is found, so it doesn't jump
	// around while you type.
	room := max(min(h-5, 22), 1)
	scroll := 0
	if len(list) > 0 && len(rows) > room {
		scroll = min(max(at[f.sel]-room/2, 0), len(rows)-room)
	}
	f.input.SetWidth(max(inner-4, 4))
	body := []string{f.input.View(), t.borderText.Render(strings.Repeat("─", inner))}
	for i := 0; i < room; i++ {
		line := ""
		if scroll+i < len(rows) {
			line = rows[scroll+i]
		}
		body = append(body, line)
	}
	var hits []hit
	for i := range list {
		if y := at[i] - scroll; y >= 0 && y < room {
			hits = append(hits, hit{x: 0, y: 2 + y, w: inner, h: 1, click: func(m *Model) tea.Cmd { return m.findPress(i) }})
		}
	}
	return m.float(bg, t.frame("Find", "", body, cw), hits, w, h, top, func(m *Model) tea.Cmd { m.find = nil; return nil })
}
