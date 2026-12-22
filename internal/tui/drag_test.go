package tui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/history"
)

// charts are the first and last column of each chart that's drawn, and a row.
func charts(m *Model) (out [][3]int) {
	m.render()
	for i, g := range m.targets {
		if at := m.chartAt(i); at != nil && g.X == at.x {
			out = append(out, [3]int{at.x, at.x + len(at.at) - 1, g.Y})
		}
	}
	return out
}

func mouse(m *Model, msg tea.MouseMsg) {
	m.Update(msg)
	m.render()
}

// In every design, with every range, a graph can be dragged along: the moment
// is where the pointer is, also when that has left the graph.
func TestDragThroughTime(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		for _, page := range []tabID{tabNow, tabCPU, tabMemory, tabNetwork} {
			for _, size := range [][2]int{{130, 50}, {45, 44}} {
				for _, r := range graphRanges {
					m.width, m.height, m.env.Config.Graphs = size[0], size[1], r
					m.switchTab(page)
					m.moment = time.Time{}
					at := fmt.Sprintf("%s at %v, %s", tabs[page].name, size, r)
					list := charts(m)
					if len(list) == 0 {
						t.Fatalf("%s: no graph to take", at)
					}
					from, to, y := list[0][0], list[0][1], list[0][2]
					first := m.targets[slices.IndexFunc(m.targets, func(g design.Target) bool { return g.Do == design.Travel })].At
					mid := (from + to) / 2
					mouse(m, tea.MouseClickMsg{X: mid, Y: y, Button: tea.MouseLeft})
					if m.live() {
						t.Errorf("%s: a press goes nowhere", at)
					}
					was := m.moment
					mouse(m, tea.MouseMotionMsg{X: mid + 4, Y: y, Button: tea.MouseLeft})
					if !m.moment.After(was) {
						t.Errorf("%s: dragged to the right it goes from %v to %v", at, was, m.moment)
					}
					mouse(m, tea.MouseMotionMsg{X: from - 5, Y: y + 30, Button: tea.MouseLeft})
					s := m.span()
					start, _ := m.window(s)
					if step, want := int(m.moment.Sub(start)/s.step), int(first*float64(s.steps())); step != want {
						t.Errorf("%s: before its start it's at step %d, not %d", at, step, want)
					}
					mouse(m, tea.MouseMotionMsg{X: to + 5, Y: y, Button: tea.MouseLeft})
					if !m.live() {
						t.Errorf("%s: at its end it isn't now", at)
					}
					mouse(m, tea.MouseReleaseMsg{X: to, Y: y, Button: tea.MouseLeft})
					mouse(m, tea.MouseMotionMsg{X: mid, Y: y, Button: tea.MouseLeft})
					if !m.live() {
						t.Errorf("%s: it's still dragged after letting go", at)
					}
				}
			}
		}
	})
}

// Dragging from anything else does nothing.
func TestOnlyGraphsAreDragged(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		list := charts(m)
		mouse(m, tea.MouseClickMsg{X: 1, Y: m.height - 2, Button: tea.MouseLeft})
		mouse(m, tea.MouseMotionMsg{X: list[0][0] + 5, Y: list[0][2], Button: tea.MouseLeft})
		if !m.live() {
			t.Error("a drag that began elsewhere moves through time")
		}
	})
}

// Every design has the same keys and says them the same, on every page at any
// range. Only where one has tiles do all four arrows go among them.
func TestEveryDesignHasTheSameKeys(t *testing.T) {
	seen := map[string]string{}
	eachDesign(t, func(t *testing.T, m *Model) {
		for _, r := range graphRanges {
			m.env.Config.Graphs = r
			for page := range tabCount {
				m.switchTab(page)
				press(m, "g") // some keys are about what's lit
				got := ""
				for _, h := range m.hints() {
					key := h.key
					if key == "↑↓←→" && m.tileGrid().cols > 1 {
						key = "↑↓"
					}
					got += key + " " + h.label + "\n"
				}
				at := r + " " + tabs[page].name
				if want, ok := seen[at]; ok && got != want {
					t.Errorf("%s:\n%s\nand in another design\n%s", at, got, want)
				}
				seen[at] = got
			}
		}
	})
}

// While a graph is dragged along, what's drawn is where the pointer is.
func TestDraggingDoesntGlide(t *testing.T) {
	m := testModel(t)
	m.motion.live, m.env.Config.Motion = true, true
	m.width, m.height = 130, 44
	m.View()
	m.Update(tea.MouseMotionMsg{X: 5, Y: 5, Button: tea.MouseLeft})
	if !m.motion.due || m.motion.draws() {
		t.Fatal("it doesn't wait for the next frame")
	}
	m.Update(frameMsg{})
	m.View()
	if m.motion.unfinished {
		t.Error("it's still on its way")
	}
	m.Update(clockMsg(m.now))
	m.Update(frameMsg{})
	if m.motion.took == 0 {
		t.Error("readings don't glide any more")
	}
}

// A development build shows the installed copy's history until it has its own.
func TestDevelopmentBuildsHaveAHistory(t *testing.T) {
	m := testModel(t)
	m.env.Paths.Service = t.TempDir()
	t.Setenv("OPSIE_HISTORY", "")
	installed := app.NewPaths(false).Service
	if got := m.historyDir(); got != installed {
		t.Errorf("with none of its own it reads %s", got)
	}
	r := history.Recorder{Dir: m.env.Paths.Service}
	if err := r.Add(history.Sample{At: time.Now(), CPU: 5}); err != nil {
		t.Fatal(err)
	}
	if got := m.historyDir(); got != m.env.Paths.Service {
		t.Errorf("with its own it reads %s", got)
	}
	t.Setenv("OPSIE_HISTORY", "/elsewhere")
	if got := m.historyDir(); got != "/elsewhere" {
		t.Errorf("pointed elsewhere it reads %s", got)
	}
	m.env.Dev = false
	if got := m.historyDir(); got != m.env.Paths.Service {
		t.Errorf("an installed copy reads %s", got)
	}
}

// A design that has the apps as a list has only them, and it's like any other
// list: the first is lit first, ↑ ↓ go through them, and ← → do nothing.
func TestAppsAsAList(t *testing.T) {
	lists := 0
	eachDesign(t, func(t *testing.T, m *Model) {
		m.width, m.height = 130, 50
		m.switchTab(tabServices)
		m.render()
		if m.tileGrid().cols != 1 {
			return
		}
		lists++
		ids := m.items(tabServices)
		for _, a := range m.tiles(tabServices) {
			if a.Sum {
				t.Errorf("%s is in the list", a.ID)
			}
		}
		if got := m.selectedID(); got != ids[0] {
			t.Errorf("%q is lit, not %q", got, ids[0])
		}
		press(m, "j")
		if got := m.selectedID(); got != ids[1] {
			t.Errorf("↓ goes to %q, not %q", got, ids[1])
		}
		arrow(m, "right")
		if got := m.selectedID(); got != ids[1] || design.IsPhone(m.width) {
			t.Errorf("→ goes to %q", got)
		}
		m.width = 45
		m.lists[tabServices] = list{}
		m.syncLists()
		if got := m.selectedID(); got != "" {
			t.Errorf("on a phone %q is lit", got)
		}
	})
	if lists == 0 {
		t.Error("no design has a list")
	}
}
