package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/metrics"
)

// mainDisk is the disk the system is on, or the first there is.
func mainDisk(disks []metrics.Disk) metrics.Disk {
	for _, d := range disks {
		if d.Mount == "/" {
			return d
		}
	}
	if len(disks) > 0 {
		return disks[0]
	}
	return metrics.Disk{}
}

// row renders cards side by side at the same height. A card shorter than
// the tallest is built again with the difference in pad, for its charts
// to take up.
func (m *Model) row(gap int, widths []int, cards ...func(inner int) cardSpec) block {
	specs := make([]cardSpec, len(cards))
	tallest := 0
	for i, card := range cards {
		specs[i] = card(widths[i] - 4)
		tallest = max(tallest, len(specs[i].body))
	}
	for i, card := range cards {
		if short := tallest - len(specs[i].body); short > 0 {
			m.pad = short
			specs[i] = card(widths[i] - 4)
			m.pad = 0
		}
	}
	blocks := make([]block, len(specs))
	for i, spec := range specs {
		blocks[i] = m.cardBlock(spec, widths[i], tallest)
	}
	return hstack(gap, blocks...)
}

// cardSpec is a card's content before it's boxed. Hits and focus are in
// body coordinates.
type cardSpec struct {
	title, badge string
	body         []string
	selected     int
	// selEnd is the line after the selected item, which can wrap.
	selEnd int
	hits   []hit
	focus  [2]int
	// open is the item a tap on the card opens, on openTab.
	open    string
	openTab tabID
	// focused is a card that is itself the selection: its border and
	// title are drawn in the selection's color.
	focused bool
	// opens are the body lines that open something, -1 for the card as
	// a whole: see theme.card.
	opens []int
}

func (m *Model) cardBlock(s cardSpec, w, minBody int) block {
	b := m.th.card(s.title, s.badge, s.body, w, minBody, s.selected, s.selEnd, s.focused, s.opens)
	if s.open != "" {
		id, tab := s.open, s.openTab
		h := hit{x: 0, y: 0, w: w, h: b.height(), click: func(m *Model) tea.Cmd { return m.openItem(tab, id) }}
		if tab != tabNow {
			// Now's cards open checklist results; they aren't items of
			// their own.
			h.id = id
		}
		b.hits = append(b.hits, h)
	}
	for _, h := range s.hits {
		h.x += 2
		h.y++
		b.hits = append(b.hits, h)
	}
	if s.focus[0] >= 0 {
		b.focus = [2]int{s.focus[0] + 1, s.focus[1] + 1}
		if s.focus[0] == 0 {
			b.focus[0] = 0
		}
		if s.focus[1] >= len(s.body) {
			b.focus[1] = b.height()
		}
	}
	return b
}

func noFocus() [2]int { return [2]int{-1, -1} }
