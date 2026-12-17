package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// The Apps page: a line for each Compose project, whatever number of
// containers it has, and for each container that isn't part of one. On a
// wide screen the selected one's details are beside the list.

func (m *Model) appItems() []string {
	switch {
	case m.facts.NoDocker:
		return nil
	case m.facts.DockerErr != "" && len(m.facts.Containers) == 0:
		return []string{"admin"}
	}
	var ids []string
	for _, p := range m.projects() {
		if p.name != "" {
			ids = append(ids, "proj:"+p.name)
			continue
		}
		for _, c := range p.containers {
			ids = append(ids, "ctr:"+c.Name)
		}
	}
	for _, a := range m.idleApps() {
		ids = append(ids, "app:"+a.dir)
	}
	if len(m.facts.Containers) == 0 {
		// Nothing runs here: a new server, perhaps, with backups to bring
		// its apps back from.
		ids = append(ids, "restoreall")
	}
	return append(ids, "prune")
}

// newIn are an app's services with a newer image out.
func (m *Model) newIn(project string) []string {
	var out []string
	for _, c := range m.facts.Containers {
		if c.Project != project {
			continue
		}
		if _, ok := m.newImage(c.Name); ok {
			name := c.Service
			if name == "" {
				name = c.Name
			}
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// newImages are the apps, and the containers on their own, with a newer
// image out.
func (m *Model) newImages() []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range m.facts.Containers {
		if _, ok := m.newImage(c.Name); !ok {
			continue
		}
		name := c.Project
		if name == "" {
			name = c.Name
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// projectDir is the folder an app's compose file is in, or "".
func (m *Model) projectDir(name string) string {
	for _, c := range m.facts.Containers {
		if c.Project == name && c.ConfigFiles != "" && c.WorkingDir != "" {
			return c.WorkingDir
		}
	}
	return ""
}

// --- the list ---

// rowFrom is the narrowest a list can be and have an app on one line.
const rowFrom = 56

func (m *Model) appsPage(w int) block {
	t := m.th
	inner := w - 4
	selected := m.selectedID()
	say := func(body ...string) block {
		return m.cardBlock(cardSpec{title: "Apps", body: body, selected: -1, focus: noFocus()}, w, 0)
	}
	switch {
	case m.facts.NoDocker:
		return say(t.subtle.Render("Docker isn't installed on this server."))
	case !m.haveFacts:
		return say(t.dim.Render("Looking for containers…"))
	case m.facts.DockerErr != "" && len(m.facts.Containers) == 0:
		s := section{title: "Apps", intro: wrap("Docker can only be read with admin access, which is locked.", inner),
			entries: []entry{{id: "admin", lines: m.action("Unlock admin access", inner)}}}
		return m.cardBlock(m.sectionCard(tabApps, s, inner, selected), w, 0)
	}

	apps := section{title: "Running here"}
	var alone []priv.Container
	for _, p := range m.projects() {
		if p.name == "" {
			alone = p.containers
			continue
		}
		apps.entries = append(apps.entries, entry{id: "proj:" + p.name, lines: m.appRow(p.name, p.containers, inner)})
	}
	for _, c := range alone {
		apps.entries = append(apps.entries, entry{id: "ctr:" + c.Name, lines: m.appRow(c.Name, []priv.Container{c}, inner)})
	}
	if inner >= rowFrom {
		apps.badge = t.dim.Render(fmt.Sprintf("%6s %6s", "CPU", "Memory")) + "  "
	}
	var blocks []block
	add := func(s section) {
		blocks = append(blocks, m.cardBlock(m.sectionCard(tabApps, s, inner, selected), w, 0))
	}
	if len(apps.entries) > 0 {
		add(apps)
	}
	if idle := m.idleApps(); len(idle) > 0 {
		add(m.idleSection(idle, inner))
	}
	if len(m.facts.Containers) == 0 {
		s := section{title: "Starting over", entries: []entry{{id: "restoreall", lines: m.action("Restore apps from backups", inner)}}}
		s.outro = wrap(t.dim.Render("Nothing runs here yet. Apps can be restored from backups in Settings."), inner)
		add(s)
	}
	add(m.dockerUse(inner))
	return vstack(w, blocks...)
}

// appRow is one app: its name, a dot for each container, and what it
// uses. On a narrow list that takes two lines.
func (m *Model) appRow(name string, list []priv.Container, inner int) []string {
	t := m.th
	var cpu float64
	var mem uint64
	have := false
	var dots strings.Builder
	worst, trouble := health.OK, ""
	order := append([]priv.Container{}, list...)
	// The ones that run come first, so the dots read as how many do.
	sort.SliceStable(order, func(i, j int) bool { return order[i].State == "running" && order[j].State != "running" })
	for _, c := range order {
		lvl, icon := m.containerLook(c)
		dots.WriteString(icon)
		if lvl > worst && lvl >= health.Warn {
			worst = lvl
			trouble = health.ContainerStatus(c, m.now)
			if c.Health == "unhealthy" {
				trouble = "unhealthy"
			}
		}
		if st, ok := m.dock.stats[c.Name]; ok {
			cpu, mem, have = cpu+st.CPU, mem+st.MemUsed, true
		}
	}
	isNew := false
	for _, c := range list {
		if _, ok := m.newImage(c.Name); ok {
			isNew = true
		}
	}
	note := ""
	switch {
	case trouble != "":
		note = lipgloss.NewStyle().Foreground(t.statusColor(worst)).Render(trouble)
	case isNew:
		note = t.infoText.Render("new image")
	}
	cpuText, memText := "", ""
	if have {
		cpuText, memText = fmt.Sprintf("%.1f%%", cpu), human.Bytes(mem)
	}
	marks := func(room int) string {
		s := dots.String()
		if lipgloss.Width(s) > room {
			s = fmt.Sprintf("%d of %d up", countUp(list), len(list))
		}
		if note != "" {
			s += " " + note
		}
		return fit(s, room)
	}
	if inner < rowFrom {
		first, ok := spread(t.bold.Render(name), memText, inner)
		if !ok {
			first = fit(t.bold.Render(name), inner)
		}
		return []string{first, marks(inner-8) + t.subtle.Render(fmt.Sprintf("%8s", cpuText))}
	}
	nameW := min(inner/3, 24)
	return []string{t.bold.Render(fit(name, nameW)) + " " + marks(inner-nameW-15) + " " +
		t.subtle.Render(fmt.Sprintf("%6s", cpuText)) + " " + fmt.Sprintf("%6s", memText)}
}

func countUp(list []priv.Container) int {
	n := 0
	for _, c := range list {
		if c.State == "running" {
			n++
		}
	}
	return n
}

// dockerUse is the room Docker takes, as one item.
func (m *Model) dockerUse(inner int) section {
	t := m.th
	s := section{title: "Room Docker takes"}
	if len(m.dock.df) == 0 {
		s.entries = []entry{{id: "prune", lines: []string{t.dim.Render(fit("Measuring…", inner))}}}
		return s
	}
	var total, free uint64
	var parts []string
	for _, u := range m.dock.df {
		size := priv.ParseSize(u.Size)
		total += size
		if u.Type != "Local Volumes" {
			free += priv.ParseSize(strings.Fields(u.Reclaimable + " 0")[0])
		}
		if size > 0 {
			parts = append(parts, t.subtle.Render(strings.ReplaceAll(dfName(u.Type), " ", "\u00a0")+"\u00a0")+human.Bytes(size))
		}
	}
	s.badge = t.subtle.Render(human.Bytes(total))
	var lines []string
	for _, line := range wrap(strings.Join(parts, "  "), inner) {
		lines = append(lines, fit(line, inner))
	}
	if free > 0 {
		lines = append(lines, fit(t.dim.Render(human.Bytes(free)+" isn't in use"), inner))
	}
	s.entries = []entry{{id: "prune", lines: lines}}
	return s
}

// dfName is Docker's name for a kind of thing as opsie writes it.
func dfName(kind string) string {
	switch kind {
	case "Local Volumes":
		return "Volumes"
	case "Build Cache":
		return "Build cache"
	}
	return kind
}

// startFix goes straight to an action of a detail view, asking first if
// it changes the server. name is what it's done to, for the question.
func (m *Model) startFix(key, name string, f health.Fix) tea.Cmd {
	m.modal = &modal{key: key, direct: true}
	return m.chooseFix(askFirst(f, name))
}

// askFirst is f made to ask before it goes ahead, when it changes the
// server and would otherwise just do it. name is what it's done to, for
// the question.
func askFirst(f health.Fix, name string) health.Fix {
	if f.Op == "" || f.Danger || f.Input != nil {
		return f
	}
	f.Danger = true
	if f.Confirm == "" {
		f.Confirm = f.Label
		if name != "" && !strings.Contains(strings.ToLower(f.Label), strings.ToLower(name)) {
			f.Confirm = strings.TrimSuffix(f.Label, " all") + " " + name
		}
		f.Confirm += "?"
	}
	return f
}

// --- in the details ---

// containerLinks are an app's containers, each opening its own details.
func (m *Model) containerLinks(p project, inner int) []link {
	t := m.th
	longest := 0
	for _, c := range p.containers {
		longest = max(longest, lipgloss.Width(c.Name))
	}
	nameW := min(longest, inner/2)
	var out []link
	for _, c := range p.containers {
		lvl, icon := m.containerLook(c)
		status := health.ContainerStatus(c, m.now)
		style := t.subtle
		if lvl >= health.Warn {
			style = lipgloss.NewStyle().Foreground(t.statusColor(lvl))
		}
		if c.Health == "unhealthy" {
			status = c.Health
		}
		if _, ok := m.newImage(c.Name); ok {
			status, style = "new image", t.infoText
		}
		right := ""
		if st, ok := m.dock.stats[c.Name]; ok {
			right = t.subtle.Render(fmt.Sprintf("%6s", fmt.Sprintf("%.1f%%", st.CPU))) + fmt.Sprintf(" %6s", human.Bytes(st.MemUsed))
		}
		left := icon + " " + fit(c.Name, nameW) + "  "
		room := inner - lipgloss.Width(left) - lipgloss.Width(right) - 1
		out = append(out, link{key: "ctr:" + c.Name, line: left + fit(style.Render(status), max(room, 0)) + " " + right})
	}
	return out
}

// appExtras is what comes after an app's containers: its backups.
func (m *Model) appExtras(name string, inner int) []string {
	t := m.th
	var out []string
	if list := m.projectBackups(name); len(list) > 0 {
		last := list[0]
		out = append(out, t.heading("Backups", "", inner, false),
			fit(t.okText.Render("✓")+" "+m.backupWhen(last.Created)+"  "+t.subtle.Render(human.Bytes(last.Size)), inner))
		if len(list) > 1 {
			out = append(out, fit(t.dim.Render(fmt.Sprintf("  %d kept, the oldest from %s", len(list), list[len(list)-1].Created.Local().Format("2 Jan"))), inner))
		}
	}
	return out
}
