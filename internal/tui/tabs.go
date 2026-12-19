package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
)

type tabID int

const (
	tabNow tabID = iota
	tabCPU
	tabMemory
	tabNetwork
	tabStorage
	tabServices
	tabLogs
	tabSecurity
	tabAgents
	tabSettings
	tabCount
)

// tabs are the pages, in the order of their keys. main ones are along the
// bottom of a phone; the rest are in its menu. span is the stretch of time
// the page moves through, or none.
var tabs = []struct {
	id        tabID
	key, name string
	main      bool
	span      span
}{
	{tabNow, "1", "Overview", true, daySpan},
	{tabCPU, "2", "CPU", true, daySpan},
	{tabMemory, "3", "Memory", false, daySpan},
	{tabNetwork, "4", "Network", false, daySpan},
	{tabStorage, "5", "Storage", false, weekSpan},
	{tabServices, "6", "Services", true, daySpan},
	{tabLogs, "7", "Logs", true, span{}},
	{tabSecurity, "8", "Security", false, daySpan},
	{tabAgents, "9", "Agents", false, span{}},
	{tabSettings, "0", "Settings", false, span{}},
}

// tabNamed finds a tab by the name a fix or a preview uses for it: the
// tab's own, or what its page was called before.
func tabNamed(name string) (tabID, bool) {
	name = strings.ToLower(name)
	switch name {
	case "now":
		return tabNow, true
	case "docker", "apps", "units":
		return tabServices, true
	case "system", "processes", "procs":
		return tabCPU, true
	case "updates", "backups":
		return tabSettings, true
	}
	for _, tb := range tabs {
		if strings.ToLower(tb.name) == name {
			return tb.id, true
		}
	}
	return tabNow, false
}

// list is one tab's selection and scroll position.
type list struct {
	sel int
	id  string
	// moved is set once you pick an item yourself; until then the
	// selection stays where the page starts: see firstItem.
	moved  bool
	scroll int
	follow bool
}

// sync keeps the same item selected when the list changes under it, or if
// it's gone, the same place. first is where the selection starts; with
// nothing there, or at -1, nothing is selected until you do.
func (l *list) sync(ids []string, first int) {
	if len(ids) == 0 {
		l.sel = 0
		return
	}
	switch at := slices.Index(ids, l.id); {
	case !l.moved && (first < 0 || first >= len(ids)):
		l.sel, l.id = -1, ""
		return
	case !l.moved:
		l.sel = first
	case at >= 0:
		l.sel = at
	default:
		l.sel = min(max(l.sel, 0), len(ids)-1)
	}
	l.id = ids[l.sel]
}

func (l *list) move(delta int, ids []string) {
	if len(ids) == 0 {
		return
	}
	l.sel = min(max(l.sel+delta, 0), len(ids)-1)
	l.id = ids[l.sel]
	l.moved, l.follow = true, true
}

func (l *list) pick(id string, ids []string) {
	if i := slices.Index(ids, id); i >= 0 {
		l.sel, l.id, l.moved, l.follow = i, id, true, true
	}
}

// firstItem is where the selection starts on a tab: at the first row of its
// lists. Tiles come before them, but are only selected by going there. On a
// phone it's nowhere, -1: you tap what you want, and nothing is lit before.
func (m *Model) firstItem(tab tabID) int {
	if m.phone() {
		return -1
	}
	return len(m.tiles(tab))
}

// items are the selectable things on a tab, in order.
func (m *Model) items(tab tabID) []string {
	switch tab {
	case tabNow:
		return m.overviewItems()
	case tabLogs:
		return nil // its lines are its own: see logs.go
	}
	var ids []string
	for _, t := range m.tiles(tab) {
		ids = append(ids, t.ID)
	}
	for _, t := range m.tables(tab) {
		for _, r := range t.Rows {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// tables are what's on a page made of them: first what needs you there, so
// that the color of its name is explained, and then what it's about.
func (m *Model) tables(tab tabID) []design.Table {
	var out []design.Table
	if t := m.needsTable(tab); len(t.Rows) > 0 {
		out = append(out, t)
	}
	var rest []design.Table
	switch tab {
	case tabCPU:
		rest = m.cpuTables()
	case tabMemory:
		rest = m.memoryTables()
	case tabNetwork:
		rest = m.networkTables()
	case tabStorage:
		rest = m.storageTables()
	case tabServices:
		rest = m.servicesTables()
	case tabSecurity:
		rest = m.securityTables()
	case tabAgents:
		rest = m.agentsTables()
	case tabSettings:
		rest = m.settingsTables()
	}
	return append(out, rest...)
}

func (m *Model) needsTable(tab tabID) design.Table {
	t := design.Table{Title: "Needs you"}
	if !m.haveFacts {
		return t
	}
	for _, r := range m.alerts() {
		if resultTab(r.ID) == tab {
			t.Rows = append(t.Rows, design.Line{ID: "result:" + r.ID, Name: r.Title, Level: levelOf(r.Status), Text: r.Summary, Sub: firstLine(r.Detail)})
		}
	}
	return t
}

func firstLine(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func (m *Model) syncLists() {
	m.lists[m.tab].sync(m.items(m.tab), m.firstItem(m.tab))
}

func (m *Model) move(delta int) {
	if m.tab == tabLogs {
		m.logsMove(delta)
		return
	}
	m.lists[m.tab].move(delta, m.items(m.tab))
}

// itemKey is what an item's detail view is called.
func itemKey(id string) string {
	kind, name, _ := strings.Cut(id, ":")
	switch {
	case kind == "need" && name == "attention", kind == "also" && (name == "events" || name == "fine"):
		return name
	case kind == "need", kind == "also":
		return "result:" + name
	case id == "admin":
		return "result:admin"
	}
	return id
}

// openItem shows an item's detail view, on the tab it's on.
func (m *Model) openItem(tab tabID, id string) tea.Cmd {
	if tab == tabNow {
		return m.openOverview(id)
	}
	m.lists[tab].pick(id, m.items(tab))
	if id == "procs:all" {
		m.procs.all = !m.procs.all
		m.syncLists()
		return nil
	}
	if c, ok := m.container(strings.TrimPrefix(id, "ctr:")); ok && tab == tabServices && c.Project != "" {
		// A container that's one of an app's is found under the app.
		m.lists[tab].pick("proj:"+c.Project, m.items(tab))
	}
	if s := m.sectionOf(id); tab == tabSettings && s != "" {
		// And a setting under its section.
		m.lists[tab].pick(s, m.items(tab))
	}
	m.modal = &modal{key: itemKey(id)}
	return m.entered()
}

// entered is what follows when something was opened.
func (m *Model) entered() tea.Cmd {
	// Rows that only do one thing, like "Add a key", go straight to it.
	if strings.HasPrefix(m.modal.key, "do:") {
		if fixes := m.detailFor(m.modal.key).fixes; len(fixes) == 1 {
			m.modal.direct = true
			return m.chooseFix(fixes[0])
		}
	}
	return m.modalOpened()
}

// origin is where you were before you were taken to another page.
type origin struct {
	tab    tabID
	id     string
	moment time.Time
	scroll int
}

// visit opens something on its own page, at the same time of day. Closing
// it comes back to where you were.
func (m *Model) visit(tab tabID, id string) tea.Cmd {
	if tab == m.tab {
		if m.modal != nil {
			return m.openLink(itemKey(id))
		}
		return m.openItem(tab, id)
	}
	from := origin{tab: m.tab, id: m.selectedID(), moment: m.moment, scroll: m.lists[m.tab].scroll}
	was := m.span()
	cmd := m.switchTab(tab)
	if m.span() == was {
		m.moment = from.moment
	}
	open := m.openItem(tab, id)
	if m.modal != nil {
		m.from = &from
	}
	return tea.Batch(cmd, open)
}

// goBack returns from a visit.
func (m *Model) goBack() {
	from := m.from
	m.from = nil
	if from == nil {
		return
	}
	m.tab, m.moment = from.tab, from.moment
	l := &m.lists[m.tab]
	l.pick(from.id, m.items(m.tab))
	l.scroll = from.scroll
	m.syncLists()
}

// selectedID is the selected item on the tab you're on, or "".
func (m *Model) selectedID() string {
	ids := m.items(m.tab)
	if l := &m.lists[m.tab]; l.sel >= 0 && l.sel < len(ids) {
		return ids[l.sel]
	}
	return ""
}

func (m *Model) openSelected() tea.Cmd {
	if m.tab == tabLogs {
		return m.openLogLine()
	}
	if id := m.selectedID(); id != "" {
		return m.openItem(m.tab, id)
	}
	return nil
}

func (m *Model) switchTab(tab tabID) tea.Cmd {
	if tab != m.tab {
		// Every page starts at its top, whatever was selected on it
		// before: the same place each time you come to it.
		m.lists[tab] = list{}
	}
	m.tab = tab
	m.modal, m.find, m.from = nil, nil, nil
	m.menu, m.moment = false, time.Time{}
	m.lists[tab].follow = true
	m.lists[tab].sync(m.items(tab), m.firstItem(tab))
	return m.tabPoll()
}

// tabStatus is the worst thing the checks found on a tab, so trouble shows
// from any of them.
func (m *Model) tabStatus(tab tabID) health.Status {
	worst := health.OK
	if tab == tabNow || !m.haveFacts {
		return worst
	}
	for _, r := range m.results {
		if resultTab(r.ID) == tab && r.Status > worst && !m.snoozed(r) {
			worst = r.Status
		}
	}
	return worst
}

// resultTab is the tab where a checklist result's subject lives, or
// Overview if it has none.
func resultTab(id string) tabID {
	kind, _, _ := strings.Cut(id, ":")
	switch kind {
	case "load":
		return tabCPU
	case "memory", "swap":
		return tabMemory
	case "tunnel", "site", "sites":
		return tabNetwork
	case "disk":
		return tabStorage
	case "ctr", "containers", "images", "docker", "docker-logs", "unit", "units":
		return tabServices
	case "ports", "ssh", "keys", "firewall", "sudo", "logins", "admin":
		return tabSecurity
	case "spend":
		return tabAgents
	case "updates", "reboot", "update", "watcher", "backups", "clock", "power":
		return tabSettings
	}
	return tabNow
}
