package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"
)

// The scroll bar is there for three seconds after you scroll, and nothing
// moves for it. Opening a page, or something new on it, doesn't show it.
func TestScrollBarComesAndGoes(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		newTabs(m)
		for _, size := range [][2]int{{100, 24}, {46, 30}} {
			m.width, m.height = size[0], size[1]
			m.switchTab(tabCPU)
			m.switchTab(tabNow)
			wheel := func(b tea.MouseButton) string {
				m.Update(tea.MouseWheelMsg{Button: b})
				return m.render()
			}
			m.render()
			if m.bar.shown() {
				t.Fatalf("%v: it's there before you scroll", size)
			}
			if wheel(tea.MouseWheelUp); m.bar.shown() {
				t.Errorf("%v: it's there at the top, where nothing scrolled", size)
			}
			with := wheel(tea.MouseWheelDown)
			if !m.bar.shown() {
				t.Fatalf("%v: scrolling doesn't show it", size)
			}
			if left := time.Until(m.bar.until); left > 3*time.Second || left < 2*time.Second {
				t.Errorf("%v: it stays for %v", size, left)
			}
			if m.bar.hideLater() != nil {
				t.Errorf("%v: it's hidden early", size)
			}
			m.bar.until = time.Now().Add(time.Millisecond)
			if m.bar.hideLater() == nil {
				t.Errorf("%v: nothing hides it", size)
			}
			m.bar.until = time.Time{}
			without := m.render()
			if with == without {
				t.Errorf("%v: it doesn't show", size)
			}
			// It's over what's in one column, where there's no text.
			a, b := strings.Split(ansi.Strip(with), "\n"), strings.Split(ansi.Strip(without), "\n")
			thumb := 0
			for y := range b {
				is, was := []rune(a[y]), []rune(b[y])
				if n := len(is) - 1; is[n] == '▐' && was[n] != '▐' {
					if was[n] != ' ' && (was[n] < '─' || was[n] > '▟') {
						t.Errorf("%v: it covers %q", size, was[n])
					}
					thumb++
					is[n] = was[n]
				}
				if string(is) != string(was) {
					t.Errorf("%v: something moved for it in row %d", size, y)
				}
			}
			if thumb == 0 {
				t.Errorf("%v: it isn't at the edge", size)
			}

			// What scrolls without you doesn't count.
			m.lists[tabNow].scroll = 0
			if m.render(); m.bar.shown() {
				t.Errorf("%v: it's there though you didn't scroll", size)
			}
			// Nor does another page.
			wheel(tea.MouseWheelDown)
			m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
			if m.render(); m.tab != tabCPU || m.bar.shown() {
				t.Errorf("%v: it came along to another page", size)
			}
		}
	})
}

// A page's name looks the same whatever is wrong there: Overview says that.
func TestTabsStayCalm(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		for _, w := range []int{46, 130} {
			m.width = w
			bar := func() string {
				rows := strings.Split(m.render(), "\n")
				if m.phone() {
					return strings.Join(rows[len(rows)-3:], "\n")
				}
				return rows[0]
			}
			bad := bar()
			was := m.results
			m.results = nil
			if bar() != bad {
				t.Errorf("%d wide: a problem shows on the tabs", w)
			}
			m.results = was
		}
	})
}

// Enter on an app stays on Overview too, and the button goes to its tile.
func TestOpenPage(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.openItem(tabNow, "app:site")
		if m.tab != tabNow || m.modal == nil || m.modal.key != "proj:site" {
			t.Fatalf("it opened %v on %d", m.modal, m.tab)
		}
		for _, b := range openButtons(m) {
			if b.label == "Open Services" {
				b.press(m)
			}
		}
		if m.tab != tabServices || m.modal != nil || m.selectedID() != "proj:site" {
			t.Errorf("the button went to %d, %s", m.tab, m.selectedID())
		}
		for _, f := range m.detailFor("proj:site").fixes {
			if strings.HasPrefix(f.Label, "Open Services") {
				t.Error("on Services there's a button to Services")
			}
		}
	})
}
