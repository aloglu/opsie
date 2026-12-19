package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/health"
)

type tabID int

const (
	tabNow tabID = iota
	tabApps
	tabSystem
	tabStorage
	tabNetwork
	tabSecurity
	tabAgents
	tabSettings
	tabCount
)

// tabs are the pages, in the order of their keys: 1 to 7, and then 0
// for Settings, which isn't a page you watch. short is the name where the
// full ones don't fit.
var tabs = []struct {
	id               tabID
	key, name, short string
}{
	{tabNow, "1", "Now", "Now"},
	{tabApps, "2", "Apps", "Apps"},
	{tabSystem, "3", "System", "System"},
	{tabStorage, "4", "Storage", "Disk"},
	{tabNetwork, "5", "Network", "Net"},
	{tabSecurity, "6", "Security", "Sec"},
	{tabAgents, "7", "Agents", "AI"},
	{tabSettings, "0", "Settings", "Set"},
}

// tabNamed finds a tab by the name a fix uses for it: the tab's own, or
// what its page was called when there were more of them.
func tabNamed(name string) (tabID, bool) {
	name = strings.ToLower(name)
	switch name {
	case "overview":
		return tabNow, true
	case "docker":
		return tabApps, true
	case "services", "processes":
		return tabSystem, true
	case "updates":
		return tabSecurity, true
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
	// selection stays on the first (on Now, the worst) one.
	moved  bool
	scroll int
	follow bool
}

// sync keeps the same item selected when the list changes under it.
func (l *list) sync(ids []string) {
	l.sel = 0
	if l.moved {
		for i, id := range ids {
			if id == l.id {
				l.sel = i
				break
			}
		}
	}
	if len(ids) > 0 {
		l.id = ids[l.sel]
	}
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
	for i, x := range ids {
		if x == id {
			l.sel, l.id, l.moved, l.follow = i, id, true, true
		}
	}
}

// items are the selectable things on a tab, in order.
func (m *Model) items(tab tabID) []string {
	switch tab {
	case tabNow:
		if _, ok := m.designed(); ok {
			return m.overviewItems()
		}
		return m.nowItems()
	case tabApps:
		return m.appItems()
	}
	return m.sectionItems(tab)
}

func (m *Model) syncLists() {
	m.lists[m.tab].sync(m.items(m.tab))
}

func (m *Model) move(delta int) {
	if m.grouped() {
		// Settings a group at a time: up and down stay in the group, and
		// stop at its ends; ← → go to the next one. On a phone, where
		// they're one list, they run on from one to the next.
		ids := m.groupIDs()
		at := slices.Index(ids, m.selectedID())
		if at < 0 || len(ids) == 0 {
			return
		}
		at = min(max(at+max(min(delta, len(ids)), -len(ids)), 0), len(ids)-1)
		m.lists[m.tab].pick(ids[at], m.items(m.tab))
		return
	}
	m.lists[m.tab].move(delta, m.items(m.tab))
}

// itemKey is what an item's detail view is called.
func itemKey(tab tabID, id string) string {
	if mount, ok := strings.CutPrefix(id, "chart:disk:"); ok {
		return "vol:" + mount
	}
	if chart, ok := strings.CutPrefix(id, "chart:"); ok {
		return map[string]string{"cpu": "result:load", "mem": "result:memory", "net": "history:net", "io": "history:io"}[chart]
	}
	if (tab == tabNow || id == "admin") && !strings.HasPrefix(id, "history:") && id != "events" && id != "fine" && id != "attention" {
		return "result:" + id
	}
	return id
}

// openItem shows an item's detail view.
func (m *Model) openItem(tab tabID, id string) tea.Cmd {
	if tab == tabNow && slices.Contains(m.items(tab), id) {
		if _, ok := m.designed(); ok {
			return m.openOverview(id)
		}
	}
	m.lists[tab].pick(id, m.items(tab))
	switch id {
	case "procs:sort":
		m.setProcSort(!m.procs.byMem)
		return nil
	case "procs:all":
		m.procs.all = !m.procs.all
		m.syncLists()
		return nil
	}
	if tab == tabApps {
		// A container that's one of an app's is found under the app.
		if c, ok := m.container(strings.TrimPrefix(id, "ctr:")); ok && c.Project != "" {
			m.lists[tab].pick("proj:"+c.Project, m.items(tab))
		}
	}
	key := itemKey(tab, id)
	m.modal = &modal{key: key}
	if tab == tabNow && m.isAlert(id) {
		// Something that needs you is in the list of them, and going back
		// from it goes there.
		m.lists[tab].pick("attention", m.items(tab))
		m.modal.prev = &modal{key: "attention"}
	}
	// Rows that only do one thing, like "Add a key", go straight to it.
	if strings.HasPrefix(id, "do:") {
		if fixes := m.detailFor(key, 40).fixes; len(fixes) == 1 {
			m.modal.direct = true
			return m.chooseFix(fixes[0])
		}
	}
	return m.modalOpened()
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
	ids := m.items(m.tab)
	l := &m.lists[m.tab]
	if l.sel < 0 || l.sel >= len(ids) {
		return nil
	}
	return m.openItem(m.tab, ids[l.sel])
}

func (m *Model) switchTab(tab tabID) tea.Cmd {
	if tab != m.tab {
		// Every page starts at its top, whatever was selected on it
		// before: the same place each time you come to it.
		m.lists[tab] = list{}
	}
	m.tab = tab
	m.modal, m.logs, m.find = nil, nil, nil
	m.menu, m.moment = false, time.Time{}
	m.lists[tab].follow = true
	m.lists[tab].sync(m.items(tab))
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

// tabMark is that as a mark next to the tab's name, or "".
func (m *Model) tabMark(tab tabID) string {
	if st := m.tabStatus(tab); st >= health.Warn {
		return m.th.statusIcon(st)
	}
	return ""
}

// resultTab is the tab where a checklist result's subject lives.
func resultTab(id string) tabID {
	kind, _, _ := strings.Cut(id, ":")
	switch kind {
	case "ctr", "containers", "images", "docker":
		return tabApps
	case "tunnel", "site", "sites":
		return tabNetwork
	case "unit", "units", "load", "memory", "swap", "clock", "power":
		return tabSystem
	case "disk":
		return tabStorage
	case "ssh", "keys", "firewall", "sudo", "logins", "ports", "updates", "reboot":
		return tabSecurity
	case "spend":
		return tabAgents
	}
	return tabNow
}

// spot is where the selected item was last drawn, or nil if it wasn't.
func (m *Model) spot() *hit {
	ids := m.items(m.tab)
	l := &m.lists[m.tab]
	if l.sel >= len(ids) {
		return nil
	}
	for i := range m.spots {
		if m.spots[i].id == ids[l.sel] {
			return &m.spots[i]
		}
	}
	return nil
}

// moveAlong selects the item above (dir -1) or below (dir 1) the selected
// one as the page was last drawn, whatever its place in the list. Past the
// end of a column it carries on in the next: from the bottom of one to the
// top of the one on its right, and back the same way. However many columns
// the width gives the page, holding the key walks through all of it in the
// order it reads.
func (m *Model) moveAlong(dir int) {
	if m.grouped() {
		m.move(dir)
		return
	}
	cur := m.spot()
	if cur == nil {
		// Not drawn yet: there's only the list's order to go by.
		m.move(dir)
		return
	}
	order := readingOrder(m.spots)
	at := slices.IndexFunc(order, func(s hit) bool { return s.id == cur.id && s.y == cur.y })
	// The ends are ends: nothing loops round to the other one.
	if next := at + dir; at >= 0 && next >= 0 && next < len(order) {
		m.lists[m.tab].pick(order[next].id, m.items(m.tab))
	}
}

// readingOrder is the items as they're read: rows across the page in
// turn, and between them the columns, left to right, each top to bottom.
// ↓ goes down a column and on to the top of the next, then to the row
// below; ↑ goes back the same way.
func readingOrder(spots []hit) []hit {
	var starts []int
	for _, s := range spots {
		if !slices.Contains(starts, s.x) {
			starts = append(starts, s.x)
		}
	}
	// A row across the page reaches over more than one column.
	across := func(s hit) bool {
		n := 0
		for _, x := range starts {
			if x >= s.x && x < s.x+s.w {
				n++
			}
		}
		return n > 1
	}
	byY := slices.Clone(spots)
	slices.SortStableFunc(byY, func(a, b hit) int { return a.y - b.y })
	var out, band []hit
	flush := func() {
		slices.SortStableFunc(band, func(a, b hit) int {
			if a.x != b.x {
				return a.x - b.x
			}
			return a.y - b.y
		})
		out = append(out, band...)
		band = band[:0]
	}
	for _, s := range byY {
		if across(s) {
			flush()
			out = append(out, s)
			continue
		}
		band = append(band, s)
	}
	flush()
	return out
}

// moveAcross selects the nearest item in the column to the left (dir -1)
// or right (dir 1) of the selected one, as last drawn.
func (m *Model) moveAcross(dir int) {
	if m.grouped() {
		m.moveGroup(dir)
		return
	}
	ids := m.items(m.tab)
	l := &m.lists[m.tab]
	cur := m.spot()
	if cur == nil {
		return
	}
	mid := cur.y + cur.h/2
	best, bestScore := "", 0
	for _, s := range m.spots {
		beside := (dir < 0 && s.x+s.w <= cur.x) || (dir > 0 && s.x >= cur.x+cur.w)
		if !beside {
			continue
		}
		// Prefer the item level with this one, then the nearest column.
		dy := 0
		switch {
		case mid < s.y:
			dy = s.y - mid
		case mid >= s.y+s.h:
			dy = mid - (s.y + s.h - 1)
		}
		dx := s.x - cur.x
		if dx < 0 {
			dx = -dx
		}
		if score := dy*1000 + dx; best == "" || score < bestScore {
			best, bestScore = s.id, score
		}
	}
	if best != "" {
		l.pick(best, ids)
	}
}

// selectKeys is the hint for moving the selection: the arrows across too
// when the page has columns.
func (m *Model) selectKeys() string {
	for _, s := range m.spots {
		if len(m.spots) > 0 && s.x != m.spots[0].x {
			return "↑↓←→"
		}
	}
	return "↑↓"
}
