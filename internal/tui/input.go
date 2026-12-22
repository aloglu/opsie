package tui

import (
	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
)

// pageRows is how far a page key moves the selection.
const pageRows = 15

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	m.held = nil
	m.pressed()
	key := msg.String()
	switch {
	case key == "ctrl+c":
		return m.quit()
	case m.find != nil:
		return m.findKey(msg)
	case m.modal != nil && m.modal.stage != stageView:
		return m.actKey(msg)
	case m.modal != nil:
		return m.modalKey(key)
	case m.tab == tabLogs && m.logs.typing:
		return m.filterKey(msg)
	}
	if m.menu && m.phone() {
		if cmd, done := m.menuKey(key); done {
			return cmd
		}
	}
	if m.tab == tabLogs {
		if cmd, done := m.logsKey(key); done {
			return cmd
		}
	}
	at := m.step()
	switch key {
	case "q":
		return m.quit()
	case "?":
		return m.openKeys()
	case "/":
		return m.openFind()
	case "up", "k":
		m.move(-m.rowOfTiles(false))
	case "down", "j":
		m.move(m.rowOfTiles(true))
	case "home", "g":
		m.move(-1 << 30)
	case "end", "G":
		m.move(1 << 30)
	case "pgup":
		m.move(-pageRows)
	case "pgdown", "space":
		m.move(pageRows)
	case "enter":
		return m.openSelected()
	case "left", "right":
		step := map[string]int{"left": -1, "right": 1}[key]
		if n := m.tileCols(); n > 0 {
			if n > 1 {
				m.alongTiles(step)
			}
			return nil
		}
		if m.tab == tabSettings {
			return m.turn(m.selectedID(), step)
		}
		m.travel(at + 2*step)
	case "[", "]":
		if m.timed() {
			m.nextEvent(key == "]")
		}
	case "h":
		return m.nextRange()
	case "esc":
		m.travel(m.lastStep())
	case "l":
		return m.openLogOf(m.selectedID())
	case "m":
		if m.phone() {
			return m.toggleMenu()
		}
	case "r", "f5":
		return m.refresh()
	case barKey:
		return m.openBar()
	case "tab":
		return m.switchTab((m.tab + 1) % tabCount)
	case "shift+tab":
		return m.switchTab((m.tab + tabCount - 1) % tabCount)
	default:
		for _, tb := range tabs {
			if key == tb.key {
				return m.switchTab(tb.id)
			}
		}
	}
	return nil
}

func (m *Model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	mouse := msg.Mouse()
	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		if msg.Button != tea.MouseLeft {
			m.held = nil
		}
		if h := m.held; h != nil {
			at := float64(mouse.X-h[0]) / float64(max(h[1]-h[0], 1))
			return m.tapped(design.Target{Do: design.Travel, At: design.Clamp(at)})
		}
	case tea.MouseReleaseMsg:
		m.held = nil
	case tea.MouseClickMsg:
		m.held = nil
		if msg.Button != tea.MouseLeft {
			return nil
		}
		m.pressed()
		// What was drawn last is on top.
		for i := len(m.targets) - 1; i >= 0; i-- {
			t := m.targets[i]
			if mouse.X >= t.X && mouse.X < t.X+t.W && mouse.Y >= t.Y && mouse.Y < t.Y+t.H {
				m.held = m.chartAt(i)
				return m.tapped(t)
			}
		}
	case tea.MouseWheelMsg:
		delta := 0
		switch msg.Button {
		case tea.MouseWheelUp:
			delta = -2
		case tea.MouseWheelDown:
			delta = 2
		default:
			return nil
		}
		switch {
		case m.find != nil:
			m.findMove(delta / 2)
		case m.modal != nil && m.modal.stage != stageView:
			m.scrollAct(delta)
		case m.modal != nil:
			m.modal.scroll = min(max(m.modal.scroll+delta, 0), m.modal.most)
		default:
			m.lists[m.tab].scroll += delta
		}
	}
	return nil
}

// chartAt is the first and the last column of the chart a target is in, or
// nil if it's in none. Its columns are targets one after the other.
func (m *Model) chartAt(i int) *[2]int {
	if m.targets[i].Do != design.Travel {
		return nil
	}
	next := func(a, b int) bool {
		if a < 0 || b >= len(m.targets) {
			return false
		}
		l, r := m.targets[a], m.targets[b]
		return l.Do == design.Travel && r.Do == design.Travel && l.Y == r.Y && r.X == l.X+l.W && r.At > l.At
	}
	from, to := i, i
	for next(from-1, from) {
		from--
	}
	for next(to, to+1) {
		to++
	}
	return &[2]int{m.targets[from].X, m.targets[to].X}
}
