package term

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"slices"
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

// said is what some input comes to, in short.
func said(msgs []Msg) []string {
	var out []string
	for _, m := range msgs {
		if k, ok := m.(KeyPressMsg); ok {
			out = append(out, k.String())
		} else {
			out = append(out, strings.TrimPrefix(fmt.Sprintf("%T %+v", m, m), "term."))
		}
	}
	return out
}

// Terminals write the same key in many ways.
func TestKeysAsTerminalsWriteThem(t *testing.T) {
	for in, want := range map[string]string{
		"\x1bOA\x1bOB\x1bOC\x1bOD\x1bOH\x1bOF":  "up down right left home end",
		"\x1b[H\x1b[F\x1b[1~\x1b[4~\x1b[7~":     "home end home end home",
		"\x1b[3~\x1b[5~\x1b[6~":                 "delete pgup pgdown",
		"\x1bOP\x1bOQ\x1bOR\x1bOS\x1b[P\x1b[R":  "f1 f2 f3 f4 f1 f3",
		"\x1b[17~\x1b[21~\x1b[24~":              "f6 f10 f12",
		"\x1b[1;5C\x1b[1;2A\x1b[1;3D\x1b[1;5S":  "ctrl+right shift+up alt+left ctrl+f4",
		"\r\n\t\x7f\x08\x00\x17":                "enter enter tab backspace backspace ctrl+space ctrl+w",
		"\x1bx\x1b\x7f\x1bé\x1b\x1b[A":          "alt+x alt+backspace alt+é esc up",
		"\x1b[27;5;13~\x1b[13;5u\x1b[97;5u":     "ctrl+enter ctrl+enter ctrl+a",
		"\x1b[97;2u\x1b[49:33;2u\x1b[27u":       "A ! esc",
		"\x1b[97;1:3u\x1b[12;40R\x1b[99~\x1bOz": "",    // let go, where the cursor is, and what nobody knows
		"\x1b]11;rgb:1/2/3\x07a\x1b]0;x\x1b\\b": "a b", // answers of the terminal
	} {
		var p parser
		if got := strings.Join(said(p.feed([]byte(in), false)), " "); got != want {
			t.Errorf("%q is %q, not %q", in, got, want)
		}
		if len(p.buf) > 0 {
			t.Errorf("%q leaves %q", in, p.buf)
		}
	}
	// What only looks like the start of a sequence is a key after a while.
	for in, want := range map[string]string{"\x1b[": "alt+[", "\x1bO": "alt+O", "\x1b": "esc"} {
		var p parser
		if got := p.feed([]byte(in), false); len(got) > 0 {
			t.Errorf("%q doesn't wait for the rest: %v", in, said(got))
		}
		if got := strings.Join(said(p.feed(nil, true)), " "); got != want {
			t.Errorf("%q is %q, not %q", in, got, want)
		}
	}
}

// Terminals without the newer way to say where the mouse is use the old one.
func TestOldMouse(t *testing.T) {
	var p parser
	at := func(b, x, y int) string { return "\x1b[M" + string([]byte{byte(b + 32), byte(x + 33), byte(y + 33)}) }
	got := p.feed([]byte(at(0, 9, 4)+at(32, 11, 4)+at(3, 11, 4)+at(2, 0, 0)+at(3, 0, 0)+at(35, 5, 5)+at(64, 1, 1)+at(65, 1, 1)), false)
	want := []Msg{MouseClickMsg{X: 9, Y: 4, Button: MouseLeft}, MouseMotionMsg{X: 11, Y: 4, Button: MouseLeft}, MouseReleaseMsg{X: 11, Y: 4, Button: MouseLeft},
		MouseClickMsg{Button: MouseRight}, MouseReleaseMsg{Button: MouseRight}, MouseMotionMsg{X: 5, Y: 5, Button: MouseNone},
		MouseWheelMsg{X: 1, Y: 1, Button: MouseWheelUp}, MouseWheelMsg{X: 1, Y: 1, Button: MouseWheelDown}}
	if !slices.Equal(got, want) {
		t.Errorf("%v\nnot %v", said(got), said(want))
	}
}

// However input is cut into pieces on its way here, it comes to the same, and
// nothing can make the reader stop or fall over.
func TestInputInPieces(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	parts := []string{"a", "é", "写", "\x1b", "\x1b[", "\x1bO", "\x1b[A", "\x1b[1;5C", "\x1b[<0;10;5M", "\x1b[<0;10;5m", "\x1b[M !!", "\x1b[200~", "pasted\n", "\x1b[201~",
		"\x1b]11;x\x07", "\x1b[?2026;2$y", "\x1b[0n", "\x1b[97;5u", ";", "~", "\x00", "\xff", "\xc3", "\r"}
	for round := range 3000 {
		in := ""
		for range 1 + r.Intn(8) {
			in += parts[r.Intn(len(parts))]
		}
		var whole, cut parser
		want := said(whole.feed([]byte(in), false))
		var got []string
		for left := in; left != ""; {
			n := 1 + r.Intn(len(left))
			got = append(got, said(cut.feed([]byte(left[:n]), false))...)
			left = left[n:]
		}
		if !slices.Equal(got, want) || !bytes.Equal(cut.buf, whole.buf) {
			t.Fatalf("round %d: %q in pieces is %q with %q left, and whole %q with %q left", round, in, got, cut.buf, want, whole.buf)
		}
		// Nothing more comes: outside a paste, nothing is kept.
		whole.feed(nil, true)
		if len(whole.buf) > 0 && !whole.inPaste {
			t.Fatalf("round %d: %q leaves %q for good", round, in, whole.buf)
		}
	}
}

// The keys of a line that's typed in are those of a shell.
func TestTextInputKeys(t *testing.T) {
	press := func(in TextInput, keys ...string) TextInput {
		for _, k := range keys {
			msg := KeyPressMsg{Code: rune(k[len(k)-1])}
			switch {
			case strings.HasPrefix(k, "ctrl+"):
				msg.Mod = ModCtrl
			case k == "alt+backspace":
				msg = KeyPressMsg{Code: KeyBackspace, Mod: ModAlt}
			case k == "home":
				msg.Code = KeyHome
			case k == "delete":
				msg.Code = KeyDelete
			case k == "left":
				msg.Code = KeyLeft
			case k == "space":
				msg = KeyPressMsg{Code: KeySpace, Text: " "}
			default:
				msg.Text = k
			}
			in, _ = in.Update(msg)
		}
		return in
	}
	for _, c := range []struct {
		keys []string
		want string
		at   int
	}{
		{[]string{"ctrl+w"}, "one two ", 8},
		{[]string{"ctrl+w", "ctrl+w"}, "one ", 4},
		{[]string{"alt+backspace", "x"}, "one two x", 9},
		{[]string{"ctrl+a", "delete"}, "ne two three", 0},
		{[]string{"home", "ctrl+f", "ctrl+f", "ctrl+f", "ctrl+k"}, "one", 3},
		{[]string{"left", "left", "ctrl+u"}, "ee", 0},
		{[]string{"ctrl+b", "ctrl+h", "ctrl+e", "space", "!"}, "one two thre !", 14},
		{[]string{"ctrl+x", "ctrl+d"}, "one two three", 13},
	} {
		in := NewTextInput()
		in.SetValue("one two three")
		if in = press(in, c.keys...); in.Value() != c.want || in.Position() != c.at {
			t.Errorf("%v makes it %q at %d, not %q at %d", c.keys, in.Value(), in.Position(), c.want, c.at)
		}
	}
	in := NewTextInput()
	if in, _ = in.Update(PasteMsg{Content: "a\r\nb\nc"}); in.Value() != "a b c" {
		t.Errorf("pasted it's %q", in.Value())
	}
}
