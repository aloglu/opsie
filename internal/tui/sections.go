package tui

import (
	tea "charm.land/bubbletea/v2"
)

// A section is a card of selectable rows, the building block of most
// pages.
type section struct {
	title, badge string
	// intro and outro are text above and below the rows that can't be
	// selected.
	intro   []string
	entries []entry
	outro   []string
}

// entry is one selectable thing; its lines are already laid out for the
// card's width.
type entry struct {
	id    string
	lines []string
	// block entries are the card's whole subject: a chart, a disk, an
	// agent. Selecting one marks the card's edge rather than covering
	// what it shows with the band.
	block bool
}

// sectionsFor builds a tab's sections for an inner card width.
func (m *Model) sectionsFor(tab tabID, inner int) []section {
	switch tab {
	case tabSecurity:
		return append(m.updatesSections(inner), m.securitySections(inner)...)
	case tabSystem:
		return m.systemSections(inner)
	case tabSettings:
		return m.settingsSections(inner)
	case tabStorage:
		return m.storageSections(inner)
	case tabNetwork:
		return m.networkSections(inner)
	case tabAgents:
		return m.agentsSections(inner)
	}
	return nil
}

func (m *Model) sectionItems(tab tabID) []string {
	var ids []string
	for _, s := range m.sectionsFor(tab, 60) {
		for _, e := range s.entries {
			ids = append(ids, e.id)
		}
	}
	return ids
}

// sectionsPage lays a tab's sections out as cards, leaving out the
// one called skip for a page that draws it itself.
func (m *Model) sectionsPage(tab tabID, w int, skip string) block {
	// Cache sections by column inner width so sectionsFor runs at most
	// once per distinct column width (1-2 times) instead of 2+S times.
	n := columnsFor(w)
	widths := split(w, n, colGap)
	byWidth := map[int][]section{}
	get := func(inner int) []section {
		if s, ok := byWidth[inner]; ok {
			return s
		}
		s := m.sectionsFor(tab, inner)
		byWidth[inner] = s
		return s
	}
	base := get(widths[0] - 4)
	var ids []string
	for _, s := range base {
		for _, e := range s.entries {
			ids = append(ids, e.id)
		}
	}
	l := &m.lists[tab]
	selected := ""
	if l.sel < len(ids) {
		selected = ids[l.sel]
	}
	var builds []func(inner int) cardSpec
	for i := range base {
		if skip != "" && base[i].title == skip {
			continue
		}
		builds = append(builds, func(inner int) cardSpec {
			secs := get(inner)
			if i >= len(secs) {
				return cardSpec{selected: -1, focus: noFocus()}
			}
			return m.sectionCard(tab, secs[i], inner, selected)
		})
	}
	return masonry(m, w, builds)
}

// sectionsSpread is sectionsPage with the sections titled in full across
// the whole width, and the ones between them in columns, in their order.
func (m *Model) sectionsSpread(tab tabID, w int, full map[string]bool) block {
	if columnsFor(w) == 1 {
		return m.sectionsPage(tab, w, "")
	}
	byWidth := map[int][]section{}
	get := func(inner int) []section {
		if s, ok := byWidth[inner]; ok {
			return s
		}
		s := m.sectionsFor(tab, inner)
		byWidth[inner] = s
		return s
	}
	base := get(w - 4)
	selected := m.selectedID()
	var out []block
	var run []func(inner int) cardSpec
	flush := func() {
		if len(run) > 0 {
			out = append(out, masonry(m, w, run))
			run = nil
		}
	}
	for i, sec := range base {
		build := func(inner int) cardSpec {
			secs := get(inner)
			if i >= len(secs) {
				return cardSpec{selected: -1, focus: noFocus()}
			}
			return m.sectionCard(tab, secs[i], inner, selected)
		}
		if full[sec.title] {
			flush()
			out = append(out, m.cardBlock(build(w-4), w, 0))
			continue
		}
		run = append(run, build)
	}
	flush()
	return vstack(w, out...)
}

// colGap is the space between columns.
const colGap = 3

func columnsFor(w int) int {
	switch {
	case w >= 170:
		return 3
	case w >= wideFrom-railW-2:
		return 2
	}
	return 1
}

// masonry lays cards out in columns, each card going to the column that's
// shortest so far.
func masonry(m *Model, w int, builds []func(inner int) cardSpec) block {
	n := columnsFor(w)
	widths := split(w, n, colGap)
	cols := make([][]block, n)
	heights := make([]int, n)
	for _, build := range builds {
		i := 0
		for c := range heights {
			if heights[c] < heights[i] {
				i = c
			}
		}
		b := m.cardBlock(build(widths[i]-4), widths[i], 0)
		cols[i] = append(cols[i], b)
		heights[i] += b.height()
	}
	stacks := make([]block, n)
	for i := range cols {
		stacks[i] = vstack(widths[i], cols[i]...)
	}
	return hstack(colGap, stacks...)
}

func (m *Model) sectionCard(tab tabID, s section, inner int, selected string) cardSpec {
	c := cardSpec{title: s.title, badge: s.badge, selected: -1, focus: noFocus()}
	c.body = append(c.body, s.intro...)
	for _, e := range s.entries {
		start := len(c.body)
		c.body = append(c.body, e.lines...)
		if e.block {
			c.opens = append(c.opens, -1)
		} else {
			c.opens = append(c.opens, start)
		}
		switch {
		case e.id != selected:
		case e.block:
			c.focused = true
			c.focus = [2]int{0, len(c.body)}
		default:
			c.selected, c.selEnd = start, len(c.body)
			c.focus = [2]int{start, len(c.body)}
		}
		id := e.id
		c.hits = append(c.hits, hit{x: -2, y: start, w: inner + 4, h: len(c.body) - start, id: id, click: func(m *Model) tea.Cmd { return m.openItem(tab, id) }})
	}
	c.body = append(c.body, s.outro...)
	if len(c.body) == 0 {
		c.body = []string{""}
	}
	if c.focus[0] >= 0 {
		if c.focused {
			c.focus[1] = len(c.body) // all of the card
		}
		if c.focus[0] == len(s.intro) {
			c.focus[0] = 0 // keep the title in view with the first row
		}
		if c.focus[1] == len(c.body) {
			c.focus[1]++
		}
	}
	return c
}

// itemRow puts left and right on one line when they fit, and right under
// left otherwise.
func (m *Model) itemRow(left, right string, inner int) []string {
	if right == "" {
		return []string{fit(left, inner)}
	}
	if line, ok := spread(left, right, inner); ok {
		return []string{line}
	}
	return []string{fit(left, inner), "  " + fit(right, inner-2)}
}

// action is a row that does something rather than shows something. Like
// every row that opens, the card ends it in a ›.
func (m *Model) action(label string, inner int) []string {
	return []string{fit(m.th.navText.Render(label), inner)}
}

// fact is a row that only tells: its label dim and its value grey, so it
// stands back from the rows that open.
func (m *Model) fact(label, value string, inner int) []string {
	return m.itemRow(m.th.dim.Render(label), m.th.subtle.Render(value), inner)
}
