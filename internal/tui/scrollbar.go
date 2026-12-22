package tui

import (
	"fmt"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
)

// barFor is how long the scroll bar stays after you last scrolled.
const barFor = 3 * time.Second

// scrollBar is when the scroll bar is there: from when something moved
// because of you, not because what's on the page changed, until barFor
// later.
type scrollBar struct {
	until time.Time
	// touched is set by a key or the mouse until the screen is drawn.
	touched bool
	// place is what was drawn last, and at how far that was scrolled.
	place string
	at    [3]int
}

func (b *scrollBar) shown() bool { return time.Now().Before(b.until) }

// drawn takes in what was drawn, and reports whether you scrolled it.
func (b *scrollBar) drawn(place string, out design.Drawing) bool {
	at := [3]int{out.Scroll, out.Inside, out.Act}
	scrolled := b.touched && place == b.place && at != b.at
	if place != b.place {
		b.until = time.Time{} // another page starts without it
	}
	if scrolled {
		b.until = time.Now().Add(barFor)
	}
	b.place, b.at, b.touched = place, at, false
	return scrolled
}

type barMsg struct{}

// hideLater draws the screen again when the bar's time is up. It's asked
// every second, and only answers in the last one.
func (b *scrollBar) hideLater() tea.Cmd {
	left := time.Until(b.until)
	if left <= 0 || left > time.Second {
		return nil
	}
	return tea.Tick(left, func(time.Time) tea.Msg { return barMsg{} })
}

// barPlace names what can be scrolled now.
func (m *Model) barPlace() string {
	s := fmt.Sprint(m.tab, m.menu, m.find != nil, m.width, m.height)
	if m.tab == tabLogs {
		s += m.logs.source
	}
	if m.modal != nil {
		s += fmt.Sprint(m.modal.key, m.modal.stage)
	}
	return s
}
