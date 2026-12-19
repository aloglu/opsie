package tui

import (
	tea "charm.land/bubbletea/v2"
)

// pageRows is how far a page key moves the selection.
const pageRows = 15

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch {
	case key == "ctrl+c":
		return m.quit()
	case m.find != nil:
		return m.findKey(msg)
	case m.modal != nil && m.modal.stage != stageView:
		return m.askKey(msg)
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
		if len(m.tiles(m.tab)) > 0 {
			m.alongTiles(step)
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
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return nil
		}
		// What was drawn last is on top.
		for i := len(m.targets) - 1; i >= 0; i-- {
			t := m.targets[i]
			if mouse.X >= t.X && mouse.X < t.X+t.W && mouse.Y >= t.Y && mouse.Y < t.Y+t.H {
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
			m.modal.askScroll = min(max(m.modal.askScroll+delta, 0), m.modal.askMost)
		case m.modal != nil:
			m.modal.scroll = min(max(m.modal.scroll+delta, 0), m.modal.most)
		default:
			m.lists[m.tab].scroll += delta
		}
	}
	return nil
}
