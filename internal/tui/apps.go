package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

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
		s.outro = wrap(t.dim.Render("Nothing runs here yet. If this server takes over from another, its apps can be brought back from their backups."), inner)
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

// --- beside the list ---

// peekState is the details beside the list: whose they are, and the last
// lines of its log.
type peekState struct {
	modal *modal
	// logs are the latest lines of logsFor.
	logs    []peekLine
	logsFor string
	busy    bool
}

type peekLine struct {
	who  string
	line logLine
}

type peekMsg struct {
	key   string
	lines []peekLine
}

// pagePane draws the list with the selection's details beside it.
func (m *Model) pagePane(w, h, top int) []string {
	lw := min(max(w*45/100, 40), 66)
	lines := m.page(lw, h, top)
	d, live := m.modal, true
	if d == nil {
		live = false
		if key := itemKey(m.tab, m.selectedID()); m.peek.modal == nil || m.peek.modal.key != key {
			m.peek.modal = &modal{key: key}
		}
		d = m.peek.modal
	}
	m.paneX = railW + lw
	m.hits = append(m.hits, hit{x: lw, y: top, w: w - lw, h: h, click: func(m *Model) tea.Cmd {
		if m.modal == nil {
			return m.openSelected()
		}
		return nil
	}})
	side := m.pane(d, w-lw, h, lw, top, false, live)
	for i := range lines {
		lines[i] += side[i]
	}
	return lines
}

// quickButtons are the actions shown on a view that's only looked at: the
// likeliest ones, as many as fit in a row, and a way to the rest.
func (m *Model) quickButtons(content detail, inner int) []button {
	keys := letters(content.fixes)
	var order []int
	rank := func(f health.Fix) int {
		label := strings.ToLower(f.Label)
		if label == "update" && isUpdate(f) {
			if len(m.newIn(f.Args["project"])) > 0 {
				return 0
			}
			return 5
		}
		for i, want := range []string{"start", "restart", "logs", "backups"} {
			if label == want || label == want+" all" {
				return i + 1
			}
		}
		if f.Danger {
			return 7
		}
		return 6
	}
	for i := range content.fixes {
		order = append(order, i)
	}
	sort.SliceStable(order, func(a, b int) bool { return rank(content.fixes[order[a]]) < rank(content.fixes[order[b]]) })
	var out []button
	used := 0
	more := button{label: "More", key: "m", press: func(m *Model) tea.Cmd { return m.openSelected() }}
	for n, i := range order {
		f := content.fixes[i]
		b := button{label: f.Label, key: keys[i], danger: f.Danger, calm: isUpdate(f), press: func(m *Model) tea.Cmd { return m.quickFix(f) }}
		width := lipgloss.Width(m.th.pill(b.label, b.key, false, false)) + btnGap
		left := lipgloss.Width(m.th.pill(more.label, more.key, false, false))
		if n == len(order)-1 {
			left = 0
		}
		if used+width+left > inner || len(out) == 4 {
			return append(out, more)
		}
		used += width
		out = append(out, b)
	}
	return out
}

// quickKey does what a letter means for the selection, without opening it
// first.
func (m *Model) quickKey(key string) (tea.Cmd, bool) {
	if m.tab == tabNow && m.alertSelected() {
		for _, a := range m.alertActions() {
			if a.key == key {
				return a.press(m), true
			}
		}
		return nil, false
	}
	id := m.selectedID()
	if m.tab != tabApps || id == "" {
		return nil, false
	}
	if key == "m" {
		return m.openSelected(), true
	}
	fixes := m.detailFor(itemKey(m.tab, id), 40).fixes
	for i, k := range letters(fixes) {
		if k == key {
			return m.quickFix(fixes[i]), true
		}
	}
	return nil, false
}

// quickFix chooses an action from the page. A single key is easier to hit
// by accident than a button in a view that had to be opened, so anything
// that changes the server asks first.
func (m *Model) quickFix(f health.Fix) tea.Cmd {
	id := m.selectedID()
	_, name, _ := strings.Cut(id, ":")
	if m.tab == tabNow {
		name = ""
	}
	return m.startFix(itemKey(m.tab, id), tildePath(name), f)
}

// startFix goes straight to an action of a detail view, asking first if
// it changes the server. name is what it's done to, for the question.
func (m *Model) startFix(key, name string, f health.Fix) tea.Cmd {
	m.modal = &modal{key: key, direct: true}
	if f.Op != "" && !f.Danger && f.Input == nil {
		f.Danger = true
		if f.Confirm == "" {
			f.Confirm = f.Label
			if name != "" && !strings.Contains(strings.ToLower(f.Label), strings.ToLower(name)) {
				f.Confirm = strings.TrimSuffix(f.Label, " all") + " " + name
			}
			f.Confirm += "?"
		}
	}
	return m.chooseFix(f)
}

// looked reads what the details beside the list need, when the selection
// moves.
func (m *Model) looked() tea.Cmd {
	if !m.paned() || m.admin == nil || !m.admin.Alive() {
		return nil
	}
	name, ok := strings.CutPrefix(m.selectedID(), "proj:")
	cmds := []tea.Cmd{m.peekLogs()}
	if ok {
		if _, known := m.dock.preflight[name]; !known {
			cmds = append(cmds, m.preflight(name))
		}
		if m.bk.at.IsZero() {
			cmds = append(cmds, m.loadBackups(false))
		}
	}
	return tea.Batch(cmds...)
}

// peekMost is how many containers' logs are read for the few lines beside
// the list.
const peekMost = 6

func (m *Model) peekLogs() tea.Cmd {
	if m.peek.busy {
		return nil // the answer asks again if the selection moved on
	}
	key := m.selectedID()
	kind, name, _ := strings.Cut(key, ":")
	type one struct{ who, container string }
	var from []one
	for _, c := range m.facts.Containers {
		mine := (kind == "proj" && c.Project == name) || (kind == "ctr" && c.Name == name)
		if !mine || c.State != "running" || len(from) == peekMost {
			continue
		}
		who := c.Service
		if who == "" {
			who = c.Name
		}
		from = append(from, one{who, c.Name})
	}
	if len(from) == 0 {
		return nil
	}
	m.peek.busy = true
	admin := m.admin
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		msg := peekMsg{key: key}
		for _, o := range from {
			var text string
			if admin.Call(ctx, "docker.logs", map[string]string{"container": o.container, "tail": "8"}, &text) != nil {
				continue
			}
			for _, l := range parseLogs(text) {
				msg.lines = append(msg.lines, peekLine{who: o.who, line: l})
			}
		}
		sort.SliceStable(msg.lines, func(i, j int) bool { return msg.lines[i].line.at.After(msg.lines[j].line.at) })
		if len(msg.lines) > 10 {
			msg.lines = msg.lines[:10]
		}
		return msg
	}
}

func (m *Model) peeked(msg peekMsg) tea.Cmd {
	m.peek.busy, m.peek.logs, m.peek.logsFor = false, msg.lines, msg.key
	if m.paned() && msg.key != m.selectedID() {
		return m.peekLogs()
	}
	return nil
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

// appExtras is what comes after an app's containers: its backups, and
// beside the list the latest lines of its log.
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
	if m.peek.logsFor != "proj:"+name || len(m.peek.logs) == 0 || !m.paned() {
		return out
	}
	if len(out) > 0 {
		out = append(out, "")
	}
	out = append(out, t.heading("Latest log lines", "", inner, false))
	many := false
	whoW := 0
	for _, l := range m.peek.logs {
		many = many || l.who != m.peek.logs[0].who
		whoW = max(whoW, min(lipgloss.Width(l.who), 12))
	}
	for _, l := range m.peek.logs {
		head := ""
		if !l.line.at.IsZero() {
			head = t.dim.Render(l.line.at.Local().Format("15:04:05")) + " "
		}
		if many {
			head += t.subtle.Render(fit(l.who, whoW)) + " "
		}
		out = append(out, fit(head+m.logStyle(l.line.text).Render(l.line.text), inner))
	}
	return out
}
