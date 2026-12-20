package tui

import (
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
)

// A reading glides in, frame by frame, and then the frames stop: an opsie
// nobody touches does nothing between two readings.
func TestFramesOnlyWhileSomethingMoves(t *testing.T) {
	m := testModel(t)
	m.motion.live = true
	m.width, m.height = 130, 44
	m.View()
	s := m.snap
	s.CPU, s.Net.RxRate = 91, 9e6
	before := m.View().Content
	m.Update(sampleMsg(s))
	m.Update(clockMsg(m.now))
	if m.View().Content != before || !m.motion.due {
		t.Error("what comes in doesn't wait for the next frame")
	}
	m.Update(frameMsg{})
	m.View()
	if !m.motion.due || !m.motion.unfinished {
		t.Fatal("a new reading doesn't move")
	}
	if m.motion.next() != nil {
		t.Error("two frames are on their way")
	}
	was := m.View().Content
	time.Sleep(2 * frameEvery)
	m.Update(frameMsg{})
	if m.View().Content == was || !m.motion.due {
		t.Error("the next frame is the same")
	}
	time.Sleep(readingGlide)
	m.Update(frameMsg{}) // the last one, which is where it was going
	last := m.View().Content
	m.Update(frameMsg{})
	if m.motion.due || m.motion.unfinished {
		t.Error("frames go on when nothing moves")
	}
	m.motion.live = false
	m.Update(clockMsg(m.now))
	m.Update(frameMsg{})
	if m.View().Content != last {
		t.Error("it ended somewhere else than where it was going")
	}
}

// With the setting off a reading is there with its first frame, and there are
// no others.
func TestMotionCanBeOff(t *testing.T) {
	m := testModel(t)
	m.motion.live, m.env.Config.Motion = true, false
	m.width, m.height = 130, 44
	before := m.View().Content
	s := m.snap
	s.CPU = 91
	m.Update(sampleMsg(s))
	m.Update(frameMsg{})
	if m.View().Content == before || m.motion.unfinished || m.motion.due {
		t.Error("it doesn't jump to the new reading")
	}
}

// Only the gliding stops: charts still move on with every reading.
func TestChartsMoveOnWithoutMotion(t *testing.T) {
	m := testModel(t)
	m.motion.live, m.env.Config.Motion = true, false
	m.hist = histState{}
	m.tab, m.width, m.height = tabCPU, 130, 44
	m.View()
	for i := range 5 {
		before := m.View().Content
		s := m.snap
		s.CPU = float64(20 + 15*i)
		m.Update(sampleMsg(s))
		if !m.motion.due {
			t.Fatalf("no frame is on its way after reading %d", i+1)
		}
		m.Update(frameMsg{})
		if m.View().Content == before {
			t.Errorf("reading %d isn't drawn", i+1)
		}
		c := m.motion.screen.Sheet.Charts[0]
		if got := c.Values[len(c.Values)-1]; !c.Rolling || got != s.CPU/100 {
			t.Errorf("after reading %d the chart ends at %v, want %v", i+1, got, s.CPU/100)
		}
	}
}

// Another page is whole and still with its first frame.
func TestSwitchingDoesntMove(t *testing.T) {
	m := testModel(t)
	m.motion.live = true
	m.width, m.height = 130, 44
	m.View()
	for _, key := range []rune{'2', '3', '4', '1'} {
		m.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
		if m.View(); m.motion.unfinished {
			t.Errorf("something moves on page %c", key)
		}
	}
}

// What isn't on the screen is kept current, so its page is when it's opened.
func TestPagesAreKeptWarm(t *testing.T) {
	m := testModel(t)
	m.tab = tabNow
	if got := m.nextReading(m.wantsProcs()); got != warmEvery {
		t.Errorf("processes are read again in %s", got)
	}
	m.tab = tabCPU
	if got := m.nextReading(m.wantsProcs()); got > m.refreshEvery()*5/4 {
		t.Errorf("on their page they're read again in %s", got)
	}
	for _, cmd := range []tea.Cmd{m.procsUpdated(nil), m.statsUpdated(statsMsg{}), m.dockerUpdated(dockerMsg{}), m.servicesUpdated(servicesMsg{at: m.now})} {
		if cmd == nil {
			t.Error("something isn't read again")
		}
	}
}

// Rows don't trade places for next to nothing.
func TestOrderIsSteady(t *testing.T) {
	was := steady(nil, map[string]float64{"a": 10, "b": 9, "idle": 0})
	is := steady(was, map[string]float64{"a": 9, "b": 10.5, "idle": .3, "new": 4})
	if is["a"] != 10 || is["b"] != 9 || is["idle"] != .3 || is["new"] != 4 {
		t.Errorf("placed by %v", is)
	}
	if is = steady(is, map[string]float64{"a": 9, "b": 14}); is["b"] != 14 || len(is) != 2 {
		t.Errorf("a real change is placed by %v", is)
	}
}

// Losing terminal focus slows background polling and pauses animations;
// regaining focus restores live cadence immediately.
func TestBlurThrottlesRefreshAndMotion(t *testing.T) {
	m := testModel(t)
	m.motion.live = true
	normal := m.refreshEvery()
	m.Update(tea.BlurMsg{})
	if !m.blurred || m.refreshEvery() < 10*time.Second {
		t.Fatalf("blurred=%v refreshEvery=%s", m.blurred, m.refreshEvery())
	}
	// While blurred, readings jump straight without animation frames.
	m.width, m.height = 130, 44
	m.View()
	s := m.snap
	s.CPU = 88
	m.Update(sampleMsg(s))
	m.Update(frameMsg{})
	m.View()
	if m.motion.unfinished {
		t.Error("animations kept running while terminal is blurred")
	}
	_, cmd := m.Update(tea.FocusMsg{})
	if m.blurred || m.refreshEvery() != normal || cmd == nil {
		t.Fatalf("after focus: blurred=%v refresh=%s cmd=%v", m.blurred, m.refreshEvery(), cmd != nil)
	}
	// A stale sampleDueMsg from before focus must be ignored so focus cycles
	// never leak duplicate polling loops.
	staleGen := m.sampleGen - 1
	_, staleCmd := m.Update(sampleDueMsg(staleGen))
	if staleCmd != nil {
		t.Fatalf("stale sampleDueMsg(%d) scheduled a duplicate sample", staleGen)
	}
	_, liveCmd := m.Update(sampleDueMsg(m.sampleGen))
	if liveCmd == nil {
		t.Fatalf("current sampleDueMsg(%d) did not schedule a sample", m.sampleGen)
	}
}
