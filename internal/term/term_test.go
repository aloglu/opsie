package term

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestParserKeysMousePasteFocus(t *testing.T) {
	var p parser

	// Standard arrows, shift+tab, F5, ctrl+c, UTF-8, space.
	msgs := p.feed([]byte("\x1b[A\x1b[B\x1b[C\x1b[D\x1b[Z\x1b[15~\x03é "), false)
	want := []string{"up", "down", "right", "left", "shift+tab", "f5", "ctrl+c", "é", "space"}
	if len(msgs) != len(want) {
		t.Fatalf("got %d msgs (%+v), want %d", len(msgs), msgs, len(want))
	}
	for i, w := range want {
		k, ok := msgs[i].(KeyPressMsg)
		if !ok || k.String() != w {
			t.Errorf("msg[%d] = %#v (%q), want %q", i, msgs[i], k.String(), w)
		}
	}

	// Lone ESC waits for flushEsc=true.
	if m := p.feed([]byte{0x1b}, false); len(m) != 0 || !p.hasPendingEsc() {
		t.Fatalf("expected pending ESC, got %+v", m)
	}
	if m := p.feed(nil, true); len(m) != 1 || m[0].(KeyPressMsg).String() != "esc" {
		t.Fatalf("flushed ESC = %+v", m)
	}

	// SGR mouse click, drag, release, wheel.
	m := p.feed([]byte("\x1b[<0;10;5M\x1b[<32;12;5M\x1b[<0;12;5m\x1b[<64;1;1M\x1b[<65;1;1M"), false)
	if len(m) != 5 {
		t.Fatalf("mouse msgs = %+v", m)
	}
	if c, ok := m[0].(MouseClickMsg); !ok || c.X != 9 || c.Y != 4 || c.Button != MouseLeft {
		t.Errorf("click = %#v", m[0])
	}
	if d, ok := m[1].(MouseMotionMsg); !ok || d.X != 11 || d.Y != 4 || d.Button != MouseLeft {
		t.Errorf("motion = %#v", m[1])
	}
	if r, ok := m[2].(MouseReleaseMsg); !ok || r.Button != MouseLeft {
		t.Errorf("release = %#v", m[2])
	}
	if w, ok := m[3].(MouseWheelMsg); !ok || w.Button != MouseWheelUp {
		t.Errorf("wheel up = %#v", m[3])
	}
	if w, ok := m[4].(MouseWheelMsg); !ok || w.Button != MouseWheelDown {
		t.Errorf("wheel down = %#v", m[4])
	}

	// Focus & DEC 2026 mode report.
	m = p.feed([]byte("\x1b[O\x1b[I\x1b[?2026;2$y"), false)
	if len(m) != 3 {
		t.Fatalf("focus/mode = %+v", m)
	}
	if _, ok := m[0].(BlurMsg); !ok {
		t.Errorf("expected BlurMsg, got %#v", m[0])
	}
	if _, ok := m[1].(FocusMsg); !ok {
		t.Errorf("expected FocusMsg, got %#v", m[1])
	}
	if mr, ok := m[2].(ModeReportMsg); !ok || mr.Mode != ansi.ModeSynchronizedOutput || mr.Value != ansi.ModeReset {
		t.Errorf("mode report = %#v", m[2])
	}

	// Split bracketed paste across chunks.
	if m := p.feed([]byte("\x1b[200~hello "), false); len(m) != 0 {
		t.Fatalf("mid-paste emitted %+v", m)
	}
	m = p.feed([]byte("world\x1b[201~"), false)
	if len(m) != 1 || m[0].(PasteMsg).Content != "hello world" {
		t.Fatalf("paste = %+v", m)
	}

	// Kitty keyboard: ctrl+c, modifyOtherKeys shift+tab, shifted codepoint, and
	// key-release (event_type=3) which must be ignored.
	m = p.feed([]byte("\x1b[99;5u\x1b[27;2;9~\x1b[97:65;2u\x1b[47:63;2u\x1b[97;1:3u"), false)
	if len(m) != 4 || m[0].(KeyPressMsg).String() != "ctrl+c" || m[1].(KeyPressMsg).String() != "shift+tab" ||
		m[2].(KeyPressMsg).String() != "A" || m[3].(KeyPressMsg).String() != "?" {
		t.Fatalf("kitty/modOther = %+v", m)
	}

	// Negative/zero SGR mouse coordinates clamp to 0.
	m = p.feed([]byte("\x1b[<0;0;0M"), false)
	if len(m) != 1 || m[0].(MouseClickMsg).X != 0 || m[0].(MouseClickMsg).Y != 0 {
		t.Fatalf("clamped mouse = %+v", m)
	}
}

func TestTextInput(t *testing.T) {
	in := NewTextInput()
	in.CharLimit = 10
	in, _ = in.Update(KeyPressMsg{Code: 'a', Text: "a"})
	in, _ = in.Update(KeyPressMsg{Code: 'b', Text: "b"})
	in, _ = in.Update(KeyPressMsg{Code: KeyLeft})
	in, _ = in.Update(KeyPressMsg{Code: 'é', Text: "é"})
	if in.Value() != "aéb" || in.Position() != 2 {
		t.Fatalf("got %q pos %d", in.Value(), in.Position())
	}
	in, _ = in.Update(KeyPressMsg{Code: KeyBackspace})
	if in.Value() != "ab" || in.Position() != 1 {
		t.Fatalf("after backspace: %q pos %d", in.Value(), in.Position())
	}
	in, _ = in.Update(PasteMsg{Content: "1234567890"})
	if len([]rune(in.Value())) != 10 {
		t.Fatalf("CharLimit ignored: %q", in.Value())
	}
}

type tickTestMsg struct{}

type testProgramModel struct {
	gotSize, gotColor, gotInitTick, gotColorTick bool
}

func (m *testProgramModel) Init() Cmd {
	return Tick(5*time.Millisecond, func(time.Time) Msg { return tickTestMsg{} })
}

func (m *testProgramModel) Update(msg Msg) (Model, Cmd) {
	switch msg.(type) {
	case WindowSizeMsg:
		m.gotSize = true
	case ColorProfileMsg:
		m.gotColor = true
		// Returning a Cmd from ColorProfileMsg must be executed (not dropped).
		return m, func() Msg { return "from-color" }
	case string:
		m.gotColorTick = true
	case tickTestMsg:
		m.gotInitTick = true
	}
	if m.gotSize && m.gotColor && m.gotColorTick && m.gotInitTick {
		return m, Quit
	}
	return m, nil
}

func (m *testProgramModel) View() View { return NewView("ok") }

func TestProgramDeliversInitAndLiveTicks(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	var out bytes.Buffer
	m := &testProgramModel{}
	p := NewProgram(m, WithInput(r), WithOutput(&out), WithWindowSize(80, 24))
	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Program.Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		p.Quit()
		t.Fatalf("Program hung: %+v", m)
	}
	if !m.gotSize || !m.gotColor || !m.gotColorTick || !m.gotInitTick {
		t.Fatalf("missing startup messages: %+v", m)
	}
}

type panicModel struct{}

func (panicModel) Init() Cmd                 { return func() Msg { panic("boom") } }
func (m panicModel) Update(Msg) (Model, Cmd) { return m, nil }
func (panicModel) View() View                { return NewView("ok") }

// A command that panics ends the program from where the terminal is put back,
// saying where it was.
func TestPanicInACommandReachesRun(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	p := NewProgram(panicModel{}, WithInput(r), WithOutput(io.Discard), WithWindowSize(80, 24))
	got := make(chan any, 1)
	go func() {
		defer func() { got <- recover() }()
		_, _ = p.Run()
	}()
	select {
	case r := <-got:
		if s, _ := r.(string); !strings.Contains(s, "boom") || !strings.Contains(s, "term_test.go") {
			t.Errorf("Run ended with %v", r)
		}
	case <-time.After(5 * time.Second):
		p.Quit()
		t.Fatal("the panic went nowhere")
	}
}
