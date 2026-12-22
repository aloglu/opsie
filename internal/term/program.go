package term

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aloglu/opsie/internal/design"
)

// View describes what a Model wants displayed and which terminal modes it wants.
type View struct {
	Content     string
	AltScreen   bool
	MouseMode   MouseMode
	ReportFocus bool
	WindowTitle string
}

// NewView wraps text in a View.
func NewView(content string) View { return View{Content: content} }

// Model is the state machine driven by Program.
type Model interface {
	Init() Cmd
	Update(Msg) (Model, Cmd)
	View() View
}

// Tick delivers fn(t) after duration d.
func Tick(d time.Duration, fn func(time.Time) Msg) Cmd {
	return func() Msg {
		timer := time.NewTimer(d)
		defer timer.Stop()
		t := <-timer.C
		return fn(t)
	}
}

type execProcessMsg struct {
	cmd *exec.Cmd
	fn  func(error) Msg
}

// ExecProcess suspends the terminal UI, runs cmd interactively attached to the
// terminal, restores the UI, and delivers fn(err).
func ExecProcess(cmd *exec.Cmd, fn func(error) Msg) Cmd {
	return func() Msg { return execProcessMsg{cmd: cmd, fn: fn} }
}

type clipboardMsg string

// SetClipboard writes text to the terminal clipboard via OSC 52.
func SetClipboard(text string) Cmd {
	return func() Msg { return clipboardMsg(text) }
}

// Option configures a Program.
type Option func(*Program)

// WithOutput sets the output writer (normally os.Stdout or a *design.Painter).
func WithOutput(w io.Writer) Option {
	return func(p *Program) {
		p.out = w
		if painter, ok := w.(*design.Painter); ok {
			p.painter = painter
		}
	}
}

// WithInput sets the input reader (defaults to os.Stdin).
func WithInput(r io.Reader) Option {
	return func(p *Program) { p.in = r }
}

// WithWindowSize sets an initial window size when not connected to a TTY.
func WithWindowSize(w, h int) Option {
	return func(p *Program) { p.initW, p.initH = w, h }
}

// Program runs a Model on the terminal with zero background renderer tickers.
type Program struct {
	model   Model
	in      io.Reader
	out     io.Writer
	painter *design.Painter
	initW   int
	initH   int

	msgs chan Msg
	done chan struct{}
	once sync.Once

	inFD  int
	outFD int
	tty   *termiosState

	lastTitle  string
	inlineRows int
	altActive  bool
}

// NewProgram constructs a Program for m.
func NewProgram(m Model, opts ...Option) *Program {
	p := &Program{
		model: m,
		in:    os.Stdin,
		out:   os.Stdout,
		msgs:  make(chan Msg, 256),
		done:  make(chan struct{}),
		inFD:  -1,
		outFD: -1,
	}
	for _, opt := range opts {
		opt(p)
	}
	if f, ok := p.in.(interface{ Fd() uintptr }); ok {
		p.inFD = int(f.Fd())
	}
	if f, ok := p.out.(interface{ Fd() uintptr }); ok {
		p.outFD = int(f.Fd())
	}
	return p
}

// Quit stops a running Program externally.
func (p *Program) Quit() {
	p.Send(quitMsg{})
}

// Send enqueues a message into the running Program.
func (p *Program) Send(msg Msg) {
	if msg == nil {
		return
	}
	select {
	case p.msgs <- msg:
	case <-p.done:
	}
}

func (p *Program) writeSeq(s string) {
	if p.painter != nil {
		p.painter.WriteRaw([]byte(s))
		return
	}
	_, _ = io.WriteString(p.out, s)
}

const (
	enterAltSeq = "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1002h\x1b[?1006h\x1b[?1004h\x1b[?2004h\x1b[?2026$p"
	leaveAltSeq = "\x1b[?2004l\x1b[?1004l\x1b[?1006l\x1b[?1002l\x1b[?1000l\x1b[?25h\x1b[?1049l"
)

func (p *Program) enterAlt() {
	if p.altActive {
		return
	}
	p.altActive = true
	if p.painter != nil {
		// Flip painter active and emit the mode burst in one synchronized step.
		p.painter.EnterAlt([]byte(enterAltSeq))
		return
	}
	_, _ = io.WriteString(p.out, enterAltSeq)
}

func (p *Program) leaveAlt() {
	if !p.altActive {
		return
	}
	p.altActive = false
	if p.painter != nil {
		p.painter.LeaveAlt([]byte(leaveAltSeq))
		return
	}
	_, _ = io.WriteString(p.out, leaveAltSeq)
}

func (p *Program) applyTitle(title string) {
	if title == "" || title == p.lastTitle {
		return
	}
	p.lastTitle = title
	p.writeSeq("\x1b]2;" + title + "\x07")
}

func (p *Program) renderInline(content string) {
	var b strings.Builder
	if p.inlineRows > 0 {
		// Move up inlineRows-1 lines and clear to end of screen.
		b.WriteString("\r")
		if p.inlineRows > 1 {
			b.WriteString("\x1b[")
			b.WriteString(itoa(p.inlineRows - 1))
			b.WriteString("A")
		}
		b.WriteString("\x1b[J")
	}
	// Replace LF with CRLF when raw mode is active (OPOST cleared).
	if p.tty != nil && p.tty.raw {
		b.WriteString(strings.ReplaceAll(content, "\n", "\r\n"))
	} else {
		b.WriteString(content)
	}
	_, _ = io.WriteString(p.out, b.String())
	p.inlineRows = strings.Count(content, "\n") + 1
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (p *Program) windowSize() (int, int, bool) {
	if p.outFD >= 0 {
		if tw, th, ok := ttySize(p.outFD); ok {
			return tw, th, true
		}
	}
	if p.inFD >= 0 {
		if tw, th, ok := ttySize(p.inFD); ok {
			return tw, th, true
		}
	}
	return 0, 0, false
}

// Run executes the program until Quit or termination signal.
func (p *Program) Run() (Model, error) {
	defer p.once.Do(func() { close(p.done) })

	// Put stdin into raw mode when attached to a TTY.
	if p.inFD >= 0 && isTTY(p.inFD) {
		if st, err := makeRaw(p.inFD); err == nil {
			p.tty = st
		}
	}

	cleanup := func() {
		p.leaveAlt()
		if p.tty != nil {
			p.tty.restore()
		}
	}
	defer func() {
		r := recover()
		cleanup()
		if r != nil {
			panic(r)
		}
	}()

	// Determine initial window size synchronously before Init() so frame 1 is
	// laid out at the real terminal dimensions immediately.
	w, h := p.initW, p.initH
	if w == 0 || h == 0 {
		if tw, th, ok := p.windowSize(); ok {
			w, h = tw, th
		}
	}
	profile := detectColorProfile(p.out)
	if p.painter != nil {
		p.painter.Colors(profile)
	}

	// Signal handling: SIGWINCH (resize), SIGCONT (resume), SIGINT/SIGTERM (exit).
	winchCh := make(chan os.Signal, 2)
	contCh := make(chan os.Signal, 1)
	termCh := make(chan os.Signal, 2)
	signal.Notify(winchCh, syscall.SIGWINCH)
	signal.Notify(contCh, syscall.SIGCONT)
	signal.Notify(termCh, syscall.SIGINT, syscall.SIGTERM)
	defer func() {
		signal.Stop(winchCh)
		signal.Stop(contCh)
		signal.Stop(termCh)
	}()

	// Input reader goroutine (pausable for ExecProcess via self-pipe).
	reader := newInputReader(p.in, p.inFD, p.msgs, p.done)
	if p.painter != nil {
		reader.arrived = p.painter.Arrived
		if p.tty != nil && isTTY(p.outFD) {
			p.painter.Paced()
		}
	}
	reader.start()
	defer func() {
		p.settle()
		reader.stop()
	}()

	// Deliver color profile and initial size (always executing returned cmds so
	// motion.due is never left stranded), then run Init(). WindowSizeMsg runs
	// after ColorProfileMsg so motion.waiting is false for synchronous frame 1.
	{
		var cmd Cmd
		p.model, cmd = p.model.Update(ColorProfileMsg{Profile: profile})
		p.execCmd(cmd)
	}
	if w > 0 && h > 0 {
		var cmd Cmd
		p.model, cmd = p.model.Update(WindowSizeMsg{Width: w, Height: h})
		p.execCmd(cmd)
	}

	if initCmd := p.model.Init(); initCmd != nil {
		p.execCmd(initCmd)
	}

	// Render frame 1 immediately!
	p.renderView()

	for {
		var msg Msg
		select {
		case <-termCh:
			return p.model, nil
		case <-contCh:
			if p.tty != nil {
				p.tty.reenter()
			}
			if p.altActive {
				p.altActive = false
				p.enterAlt()
				p.lastTitle = ""
			}
			if tw, th, ok := p.windowSize(); ok {
				msg = WindowSizeMsg{Width: tw, Height: th}
			}
			if msg == nil {
				p.renderView()
				continue
			}
		case <-winchCh:
			if tw, th, ok := p.windowSize(); ok {
				msg = WindowSizeMsg{Width: tw, Height: th}
			}
			if msg == nil {
				continue
			}
		case msg = <-p.msgs:
		}

		// Process the message and drain any already-queued messages so burst
		// input/readings coalesce into a single render pass.
		quit := false
		for {
			if q := p.handleMsg(msg, reader); q {
				quit = true
				break
			}
			select {
			case next := <-p.msgs:
				msg = next
			default:
				msg = nil
			}
			if msg == nil {
				break
			}
		}
		if quit {
			if !p.altActive {
				p.renderView()
			}
			return p.model, nil
		}
		p.renderView()
	}
}

func (p *Program) renderView() {
	v := p.model.View()
	if v.AltScreen {
		p.enterAlt()
		p.applyTitle(v.WindowTitle)
		if p.painter == nil && v.Content != "" {
			_, _ = io.WriteString(p.out, "\x1b[H"+v.Content)
		}
		return
	}
	p.renderInline(v.Content)
}

func (p *Program) handleMsg(msg Msg, reader *inputReader) bool {
	switch m := msg.(type) {
	case nil:
		return false
	case quitMsg:
		return true
	case panicMsg:
		panic(fmt.Sprintf("%v\n\n%s", m.what, m.stack))
	case BatchMsg:
		for _, c := range m {
			p.execCmd(c)
		}
		return false
	case sequenceMsg:
		p.execSequence(m)
		return false
	case clipboardMsg:
		enc := base64.StdEncoding.EncodeToString([]byte(m))
		p.writeSeq("\x1b]52;c;" + enc + "\x07")
		return false
	case execProcessMsg:
		p.runSubprocess(m, reader)
		return false
	}
	var cmd Cmd
	p.model, cmd = p.model.Update(msg)
	if cmd != nil {
		p.execCmd(cmd)
	}
	return false
}

// settle has the terminal's last answers read before it's given away.
func (p *Program) settle() {
	if p.painter != nil {
		p.painter.Settle()
	}
}

func (p *Program) runSubprocess(m execProcessMsg, reader *inputReader) {
	p.settle()
	reader.stop()
	wasAlt := p.altActive
	p.leaveAlt()
	if p.tty != nil {
		p.tty.restore()
	}
	m.cmd.Stdin = os.Stdin
	m.cmd.Stdout = os.Stdout
	m.cmd.Stderr = os.Stderr
	err := m.cmd.Run()

	if p.tty != nil {
		p.tty.reenter()
	}
	if wasAlt {
		p.enterAlt()
		p.lastTitle = ""
	}
	reader.start()
	if m.fn != nil {
		if res := m.fn(err); res != nil {
			p.Send(res)
		}
	}
	// Re-check window size in case terminal was resized while in subprocess.
	if tw, th, ok := p.windowSize(); ok {
		p.Send(WindowSizeMsg{Width: tw, Height: th})
	}
}

func (p *Program) execCmd(cmd Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		defer p.caught()
		msg := cmd()
		if msg == nil {
			return
		}
		switch m := msg.(type) {
		case BatchMsg:
			for _, c := range m {
				p.execCmd(c)
			}
		case sequenceMsg:
			p.execSequence(m)
		default:
			p.Send(msg)
		}
	}()
}

func (p *Program) execSequence(cmds []Cmd) {
	go func() {
		defer p.caught()
		p.runSequence(cmds)
	}()
}

// panicMsg is a panic in a command, with where it was.
type panicMsg struct {
	what  any
	stack []byte
}

// caught hands a command's panic to Run, which puts the terminal back before
// it ends the program. On its own goroutine it would end it in raw mode, with
// the message lost on the other screen.
func (p *Program) caught() {
	if r := recover(); r != nil {
		p.Send(panicMsg{r, debug.Stack()})
	}
}

func (p *Program) runSequence(cmds []Cmd) bool {
	for _, c := range cmds {
		if c == nil {
			continue
		}
		msg := c()
		if msg == nil {
			continue
		}
		switch m := msg.(type) {
		case quitMsg:
			p.Send(m)
			return true
		case sequenceMsg:
			if p.runSequence(m) {
				return true
			}
		case BatchMsg:
			for _, bc := range m {
				p.execCmd(bc)
			}
		default:
			p.Send(msg)
		}
	}
	return false
}

// inputReader reads terminal bytes from r/fd and parses them into out. When fd
// is a real file descriptor it uses SYS_PPOLL with a self-pipe so stop() exits
// immediately without leaving a blocked Read goroutine on stdin.
type inputReader struct {
	r      io.Reader
	fd     int
	out    chan<- Msg
	progDn <-chan struct{}
	mu     sync.Mutex
	wake   [2]int
	done   chan struct{}
	// arrived is called when the terminal says that it's fine, which is how
	// it answers design.Painter. That can't wait in line with the keys.
	arrived func()
}

// deliver hands on what was typed, and reports whether there's anyone left
// to take it.
func (ir *inputReader) deliver(msgs []Msg) bool {
	for _, msg := range msgs {
		if _, ok := msg.(fineMsg); ok {
			if ir.arrived != nil {
				ir.arrived()
			}
			continue
		}
		select {
		case ir.out <- msg:
		case <-ir.progDn:
			return false
		}
	}
	return true
}

func newInputReader(r io.Reader, fd int, out chan<- Msg, progDone <-chan struct{}) *inputReader {
	return &inputReader{r: r, fd: fd, out: out, progDn: progDone, wake: [2]int{-1, -1}}
}

func (ir *inputReader) start() {
	ir.mu.Lock()
	defer ir.mu.Unlock()
	if ir.done != nil || ir.r == nil {
		return
	}
	done := make(chan struct{})
	ir.done = done
	if ir.fd >= 0 {
		var pipeFDs [2]int
		if err := syscall.Pipe2(pipeFDs[:], syscall.O_CLOEXEC|syscall.O_NONBLOCK); err == nil {
			ir.wake = pipeFDs
			go ir.loopFD(pipeFDs[0], done)
			return
		}
	}
	go ir.loopReader(done)
}

func (ir *inputReader) stop() {
	ir.mu.Lock()
	done := ir.done
	wake := ir.wake
	ir.done = nil
	ir.wake = [2]int{-1, -1}
	ir.mu.Unlock()
	if done == nil {
		return
	}
	if wake[1] >= 0 {
		_, _ = syscall.Write(wake[1], []byte{1})
		<-done
		_ = syscall.Close(wake[0])
		_ = syscall.Close(wake[1])
	}
}

func (ir *inputReader) loopFD(wakeFD int, done chan struct{}) {
	defer close(done)
	var p parser
	var buf [4096]byte
	for {
		timeout := -1
		if p.hasPendingEsc() {
			timeout = 25 // ms to disambiguate lone ESC vs escape sequence
		}
		inReady, wakeReady, err := pollTwo(ir.fd, wakeFD, timeout)
		if err != nil || wakeReady {
			return
		}
		if !inReady {
			// Timeout expired with pending ESC.
			if !ir.deliver(p.feed(nil, true)) {
				return
			}
			continue
		}
		n, rerr := syscall.Read(ir.fd, buf[:])
		if rerr == syscall.EINTR {
			continue
		}
		if n <= 0 || rerr != nil {
			return
		}
		if !ir.deliver(p.feed(buf[:n], false)) {
			return
		}
	}
}

func (ir *inputReader) loopReader(done chan struct{}) {
	defer close(done)
	var p parser
	var buf [4096]byte
	for {
		n, err := ir.r.Read(buf[:])
		if n > 0 && !ir.deliver(p.feed(buf[:n], false)) {
			return
		}
		if err != nil {
			return
		}
	}
}
