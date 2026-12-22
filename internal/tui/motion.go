package tui

import (
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
)

// Between two readings the screen moves from one to the other: see
// design.Glide. Frames are only drawn while something does, and they draw
// the same content again, so they cost little.

const (
	// frameEvery is how long a frame is shown, and slowEvery one near the
	// end, when things hardly move any more.
	frameEvery = time.Second / 60
	slowEvery  = time.Second / 30
	// readingGlide is how long a new reading takes to get there. It's there
	// well before the next one, so there's time to read it. moveGlide is for
	// what a key or a tap changes, such as the moment shown: an answer can't
	// be late.
	readingGlide = 400 * time.Millisecond
	moveGlide    = 160 * time.Millisecond
	// gather is how long what comes in waits for more of it.
	gather = 12 * time.Millisecond
)

type motion struct {
	// live is off for a screen that's only drawn once, and still is the
	// setting that has nothing glide.
	live, still bool
	glide       design.Glide
	// screen and text are what was drawn last. unfinished is set if
	// something in it was still on its way.
	screen     *design.Screen
	text       string
	drawn      bool
	unfinished bool
	// due is set while a frame is on its way, and waiting while something
	// came in that isn't on the screen yet. again is set when the content is
	// what it was, and took is how long what changed takes to get there.
	due, waiting, again bool
	took                time.Duration
	// dragged is set when a chart is being dragged along: what's shown is
	// where the pointer is, not on its way there.
	dragged bool
}

type frameMsg struct{}

// before is called with every message, before it's handled. It reports
// whether that was only a frame.
func (x *motion) before(msg tea.Msg, every time.Duration) (frame bool) {
	switch msg.(type) {
	case frameMsg:
		x.due, x.again, x.waiting = false, !x.waiting, false
		x.took = min(readingGlide, every*4/5)
		if x.dragged {
			x.took, x.dragged = 0, false
		}
		return true
	case tea.MouseMotionMsg:
		// There can be hundreds a second.
		x.waiting, x.dragged = x.live, x.live
	case tea.KeyPressMsg, tea.MouseMsg, tea.WindowSizeMsg:
		// An answer is drawn at once.
		x.took, x.again, x.waiting = moveGlide, false, false
	default:
		// Readings come in one right after the other. They wait for the next
		// frame, so that the screen is drawn once for all of them.
		x.waiting = x.live
	}
	return false
}

// next asks for a frame, if one is needed and none is on its way.
func (x *motion) next() tea.Cmd {
	// What's drawn after this, when it isn't the same again, may start to move.
	moves := x.unfinished || !x.waiting && !x.again && !x.still
	if !x.live || x.due || !x.waiting && !moves {
		return nil
	}
	x.due = true
	every := frameEvery
	switch {
	case x.dragged:
	case !moves:
		every = gather
	case x.unfinished && x.glide.Slow(time.Now()):
		every = slowEvery
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return frameMsg{} })
}

// draws reports whether there's anything to draw that isn't on the screen.
func (x *motion) draws() bool {
	return !x.drawn || !x.waiting && (!x.again || x.unfinished)
}

// once works something out once for a frame, though the lists, the hints
// and the page itself all ask for it.
func once[T any](m *Model, name string, list func() T) T {
	k := madeKey{name, m.moment, m.modal != nil}
	if v, ok := m.made[k]; ok {
		return v.(T)
	}
	out := list()
	if m.made != nil {
		m.made[k] = out
	}
	return out
}

// madeKey is what was worked out, of which time, and whether for what's open
// over the page.
type madeKey struct {
	name   string
	moment time.Time
	over   bool
}

// content is what to draw now: what make says, on its way from what was
// drawn before. For only another frame it isn't made again.
func (x *motion) content(now time.Time, make func() *design.Screen) *design.Screen {
	if !x.live {
		return make()
	}
	if x.again && x.screen != nil {
		x.glide.Move(now)
	} else {
		x.screen = make()
		took := x.took
		if x.still {
			took = 0
		}
		x.glide.Aim(x.screen, now, took)
	}
	x.unfinished = x.glide.Moving(now)
	return x.screen
}
