package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/aloglu/opsie/internal/term"
)

// Going from one item's details straight to those of the next: [ and ], or
// the arrows in their head.

// around are the items of the list that details were opened from: the page
// under them, or the details before them.
func (m *Model) around(d *modal) []string {
	var ids []string
	switch {
	case d.prev != nil:
		ids = m.detailFor(d.prev.key).opens()
	case m.tab == tabLogs || d.key == logsList:
		return nil // its lines are read, not gone through
	default:
		ids = m.items(m.tab)
		if !slices.Contains(ids, m.selectedID()) || itemKey(m.selectedID()) != d.key {
			return nil // opened from somewhere else, such as the keys
		}
	}
	// What only does something, or only moves the page, has nothing to show.
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		kind, _, _ := strings.Cut(id, ":")
		return kind == "do" || kind == "event" || kind == "log" || strings.HasPrefix(kind, "app") && m.tab == tabNow || id == "procs:all"
	})
}

// at is where details are among those around them, or -1.
func (m *Model) at(d *modal) (int, []string) {
	ids := m.around(d)
	if d.prev != nil {
		return slices.IndexFunc(ids, func(id string) bool { return id == d.prev.link && itemKey(id) == d.key }), ids
	}
	return slices.Index(ids, m.selectedID()), ids
}

func (m *Model) place(d *modal) string {
	if i, ids := m.at(d); i >= 0 && len(ids) > 1 {
		return fmt.Sprintf("%d of %d", i+1, len(ids))
	}
	return ""
}

// jump opens the next item's details in place of these, or those of the one
// before. Like the arrows on a page, it stops at the ends.
func (m *Model) jump(later bool) tea.Cmd {
	d := m.modal
	if d == nil || d.asking() || d.direct {
		return nil
	}
	i, ids := m.at(d)
	if i < 0 {
		return nil
	}
	if i--; later {
		i += 2
	}
	if i < 0 || i >= len(ids) {
		return nil
	}
	// From the details of one it's the details of the next.
	deep := d.deep
	var cmd tea.Cmd
	if d.prev != nil {
		m.modal = d.prev
		if cmd = m.openLink(ids[i]); m.modal != nil {
			m.modal.through = d.through
		}
	} else {
		from := m.from
		cmd = m.openItem(m.tab, ids[i])
		m.from = from
	}
	if m.modal != nil {
		m.modal.deep, m.modal.was = deep, d.was // at the same time
	}
	return cmd
}
