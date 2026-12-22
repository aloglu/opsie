package design

import (
	"bytes"
	"image/color"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// Compile-time check that cell is 12 bytes with no implicit padding so
// byte-level row comparisons are exact.
var _ [12 - unsafe.Sizeof(cell{})]byte
var _ [unsafe.Sizeof(cell{}) - 12]byte

func cellBytes(row []cell) []byte {
	if len(row) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&row[0])), len(row)*12)
}

// Painter puts canvases on a terminal, and writes only the cells that
// changed. Bubble Tea's own renderer is given text, which it has to read
// again and compare whole for every frame: that was two thirds of what opsie
// took while it ran.
//
// Bubble Tea still does all the rest: it's given the painter to write to, and
// a view without content. Whenever it writes something, such as when it
// starts, is resized, or comes back from another program, the whole screen is
// painted right after it, in the same write.
type Painter struct {
	out *os.File

	// next is what's to be shown. A terminal that's slower than the frames
	// only gets the newest.
	waits sync.Mutex
	next  *Canvas
	wake  chan struct{}

	// The rest is what the terminal has.
	mu    sync.Mutex
	shown *Canvas
	// on is set while the terminal shows the screen for programs, the
	// alternate one. Nothing is painted on the other.
	on      bool
	synced  bool
	erases  bool
	profile colorprofile.Profile
	fg, bg  map[RGB]string
	buf     []byte

	pace pace
}

// NewPainter paints on a terminal.
func NewPainter(out *os.File) *Painter {
	p := &Painter{out: out, wake: make(chan struct{}, 1), profile: colorprofile.TrueColor, erases: erases()}
	go func() {
		for range p.wake {
			until(p.pace.wait)
			p.paint()
		}
	}()
	return p
}

// Done gives a canvas back that isn't shown.
func (c *Canvas) Done() { c.done() }

// Show has a canvas on the screen as soon as the terminal can take it. The
// canvas is the painter's from then on.
func (p *Painter) Show(c *Canvas) {
	p.waits.Lock()
	if p.next != nil {
		p.next.done()
	}
	p.next = c
	p.waits.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Painter) paint() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.waits.Lock()
	c := p.next
	p.next = nil
	p.waits.Unlock()
	if c == nil {
		return
	}
	was := p.shown
	p.shown = c
	if p.on {
		if p.buf = p.changes(p.buf[:0], was, c); len(p.buf) > 0 {
			p.buf = p.frame(p.buf)
			_, _ = p.out.Write(p.buf)
		}
	}
	if was != nil {
		was.done()
	}
}

// frame ends what's about to be written with the question whether it arrived.
func (p *Painter) frame(b []byte) []byte {
	b = append(b, p.pace.question()...)
	p.pace.wrote(time.Now(), len(b))
	return b
}

// Paced has the painter wait for a connection that's behind. It takes a
// terminal that can answer, and someone to call Arrived when it does.
func (p *Painter) Paced() { p.pace.start() }

// Arrived says that the terminal answered "\x1b[0n".
func (p *Painter) Arrived() { p.pace.answered(time.Now()) }

// Settle stops painting, and waits for the answers that are still on their
// way: whoever has the terminal next would take them for keys.
func (p *Painter) Settle() {
	p.mu.Lock()
	p.on = false
	p.mu.Unlock()
	until(p.pace.left)
}

// Colors sets what colors the terminal has.
func (p *Painter) Colors(profile colorprofile.Profile) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if profile != p.profile {
		p.profile, p.fg, p.bg = profile, nil, nil
		p.again()
	}
}

// Synced has the terminal show each frame at once, for one that can.
func (p *Painter) Synced() {
	p.mu.Lock()
	p.synced = true
	p.mu.Unlock()
}

func (p *Painter) again() {
	if p.on && p.shown != nil {
		_, _ = p.out.Write(p.frame(p.changes(nil, nil, p.shown)))
	}
}

// EnterAlt switches to the alternate screen and paints any pending or shown
// canvas immediately in the same write syscall (zero flicker).
func (p *Painter) EnterAlt(seq []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.on = true
	p.waits.Lock()
	if p.next != nil {
		if p.shown != nil {
			p.shown.done()
		}
		p.shown = p.next
		p.next = nil
	}
	p.waits.Unlock()
	if p.shown != nil {
		_, _ = p.out.Write(p.frame(p.changes(bytes.Clone(seq), nil, p.shown)))
		return
	}
	_, _ = p.out.Write(seq)
}

// LeaveAlt disables painting and writes the exit escape sequence cleanly.
func (p *Painter) LeaveAlt(seq []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.on = false
	_, _ = p.out.Write(seq)
}

// WriteRaw writes a terminal control sequence (such as window title or OSC 52
// clipboard) without interleaving with painted frames.
func (p *Painter) WriteRaw(b []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.out.Write(b)
}

var programScreen, shellScreen = []byte("\x1b[?1049h"), []byte("\x1b[?1049l")

// Write passes on what Bubble Tea writes.
func (p *Painter) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if on, off := bytes.LastIndex(b, programScreen), bytes.LastIndex(b, shellScreen); on != off {
		p.on = on > off
	}
	if p.on && p.shown != nil {
		if _, err := p.out.Write(p.frame(p.changes(bytes.Clone(b), nil, p.shown))); err != nil {
			return 0, err
		}
		return len(b), nil
	}
	return p.out.Write(b)
}

// Read, Close and Fd make it a terminal to Bubble Tea, which asks it for its
// size and its modes.
func (p *Painter) Read(b []byte) (int, error) { return p.out.Read(b) }

// Close closes the terminal.
func (p *Painter) Close() error { return p.out.Close() }

// Fd is the terminal's.
func (p *Painter) Fd() uintptr { return p.out.Fd() }

// alike reports whether two colors can stand in for each other. Nobody can
// tell them apart, and a gradient takes half as much to write.
func alike(a, b RGB) bool {
	for i, v := range a {
		if d := int(v) - int(b[i]); d < -2 || d > 2 {
			return false
		}
	}
	return true
}

// sameCell reports whether two cells from canvases a and b look the same.
// A space shows no text color.
func sameCell(a *Canvas, p *cell, b *Canvas, q *cell) bool {
	if !alike(p.bg, q.bg) {
		return false
	}
	if p.blank() && q.blank() {
		return true
	}
	if p.ch != q.ch || !alike(p.fg, q.fg) {
		return false
	}
	if p.isMulti() {
		return a.cellText(*p) == b.cellText(*q)
	}
	return true
}

// blank reports whether a cell only shows what's behind it.
func (p *cell) blank() bool { return p.rune() == ' ' && !p.isMulti() }

// erases reports whether the terminal can clear a stretch in a color, which
// is shorter than writing the spaces. GNU screen clears it in black.
func erases() bool {
	return !strings.HasPrefix(os.Getenv("TERM"), "screen") || os.Getenv("TMUX") != ""
}

// worthErasing is how many spaces are longer to write than to clear.
const worthErasing = 12

// changes appends what turns was into c. Without was, or with one of another
// size, that's all of it. A color that's near the one already there or in use
// is left at that, and c then says what the terminal really shows.
func (p *Painter) changes(b []byte, was, c *Canvas) []byte {
	if was != nil && (was.W != c.W || was.H != c.H) {
		was = nil
	}
	start := len(b)
	if p.synced {
		b = append(b, ansi.SetModeSynchronizedOutput...)
	}
	b = append(b, "\x1b[m"...)
	head := len(b)

	var penFG, penBG RGB
	var penBold bool
	inked, filled := false, false
	atX, atY := -1, -1 // where the terminal writes next, if that's known
	w := c.W
	hasExtra := len(c.extra) > 0 || (was != nil && len(was.extra) > 0)
	for y := range c.H {
		rowOff := y * w
		cRow := c.cells[rowOff : rowOff+w]
		var wRow []cell
		if was != nil {
			wRow = was.cells[rowOff : rowOff+w]
			// Fast SIMD row skip when the entire row is byte-identical.
			if !hasExtra && bytes.Equal(cellBytes(wRow), cellBytes(cRow)) {
				continue
			}
		}
		// there reports whether the terminal has a cell already.
		there := func(x int) bool {
			q := &cRow[x]
			if q.ch == 0 {
				return true
			}
			if wRow == nil {
				return false
			}
			if old := &wRow[x]; !hasExtra && *old == *q {
				return true
			} else if sameCell(was, old, c, q) {
				q.fg, q.bg = old.fg, old.bg
				return true
			}
			return false
		}
		for x := 0; x < w; x++ {
			if there(x) {
				continue
			}
			q := &cRow[x]
			switch {
			case atY != y:
				b = append(b, "\x1b["...)
				if y+1 < len(decByte) {
					b = append(b, decByte[y+1]...)
				} else {
					b = strconv.AppendInt(b, int64(y+1), 10)
				}
				b = append(b, ';')
				if x+1 < len(decByte) {
					b = append(b, decByte[x+1]...)
				} else {
					b = strconv.AppendInt(b, int64(x+1), 10)
				}
				b = append(b, 'H')
			case atX != x:
				b = append(b, "\x1b["...)
				if dx := x - atX; dx > 0 && dx < len(decByte) {
					b = append(b, decByte[dx]...)
				} else {
					b = strconv.AppendInt(b, int64(x-atX), 10)
				}
				b = append(b, 'C')
			}
			// All that's set is set in one go.
			b = append(b, "\x1b["...)
			set := len(b)
			if q.rune() != ' ' || q.isMulti() {
				if bold := q.isBold(); bold != penBold {
					if penBold = bold; bold {
						b = append(b, "1;"...)
					} else {
						b = append(b, "22;"...)
					}
				}
				if !inked || !alike(q.fg, penFG) {
					b = p.color(b, &p.fg, "38", 30, q.fg)
					penFG, inked = q.fg, true
				}
				q.fg = penFG
			}
			if !filled || !alike(q.bg, penBG) {
				b = p.color(b, &p.bg, "48", 40, q.bg)
				penBG, filled = q.bg, true
			}
			q.bg = penBG
			if len(b) > set {
				b[len(b)-1] = 'm'
			} else {
				b = b[:set-2]
			}
			atX, atY = x, y
			if p.erases && q.blank() {
				n := 1
				for x+n < w && cRow[x+n].blank() && alike(cRow[x+n].bg, penBG) {
					n++
				}
				if n > worthErasing {
					for i := range n {
						cRow[x+i].bg = penBG
					}
					b = append(b, "\x1b["...)
					b = strconv.AppendInt(b, int64(n), 10)
					b = append(b, 'X')
					x += n - 1
					continue
				}
			}
			b = c.appendCellText(b, *q)
			atX++
			// Terminals don't agree on how wide some characters are, nor on
			// where they are after the last column.
			if q.isMulti() || atX >= w || cRow[atX].ch == 0 {
				atY = -1
			}
		}
	}
	if len(b) == head {
		return b[:start]
	}
	b = append(b, "\x1b[m"...)
	if p.synced {
		b = append(b, ansi.ResetModeSynchronizedOutput...)
	}
	return b
}

// color appends what sets a color, with a semicolon behind it: 38 and 30 for
// text, 48 and 40 for what's behind it. What a terminal with few colors has
// for it is looked up once, and one without any gets nothing.
func (p *Painter) color(b []byte, known *map[RGB]string, kind string, basic int, v RGB) []byte {
	if p.profile == colorprofile.TrueColor {
		b = append(b, kind...)
		b = append(b, ";2;"...)
		b = append(b, decByte[v[0]]...)
		b = append(b, ';')
		b = append(b, decByte[v[1]]...)
		b = append(b, ';')
		b = append(b, decByte[v[2]]...)
		return append(b, ';')
	}
	s, ok := (*known)[v]
	if !ok {
		switch c := p.profile.Convert(color.RGBA{v[0], v[1], v[2], 255}).(type) {
		case ansi.IndexedColor:
			s = kind + ";5;" + strconv.Itoa(int(c)) + ";"
		case ansi.BasicColor:
			n := basic + int(c)
			if c >= 8 {
				n += 60 - 8
			}
			s = strconv.Itoa(n) + ";"
		}
		if *known == nil {
			*known = map[RGB]string{}
		}
		(*known)[v] = s
	}
	return append(b, s...)
}
