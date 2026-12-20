package design

import (
	"bytes"
	"image/color"
	"os"
	"strconv"
	"sync"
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
	profile colorprofile.Profile
	fg, bg  map[RGB]string
	buf     []byte
}

// NewPainter paints on a terminal.
func NewPainter(out *os.File) *Painter {
	p := &Painter{out: out, wake: make(chan struct{}, 1), profile: colorprofile.TrueColor}
	go func() {
		for range p.wake {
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
			_, _ = p.out.Write(p.buf)
		}
	}
	if was != nil {
		was.done()
	}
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
		_, _ = p.out.Write(p.changes(nil, nil, p.shown))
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
		_, _ = p.out.Write(p.changes(bytes.Clone(seq), nil, p.shown))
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
		if _, err := p.out.Write(p.changes(bytes.Clone(b), nil, p.shown)); err != nil {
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

// sameCell reports whether two cells from canvases a and b look identical.
// A space shows no text color.
func sameCell(a *Canvas, p *cell, b *Canvas, q *cell) bool {
	if p.bg != q.bg {
		return false
	}
	if p.rune() == ' ' && q.rune() == ' ' && !p.isMulti() && !q.isMulti() {
		return true
	}
	if p.ch != q.ch || p.fg != q.fg {
		return false
	}
	if p.isMulti() {
		return a.cellText(*p) == b.cellText(*q)
	}
	return true
}

// changes appends what turns was into c. Without was, or with one of another
// size, that's all of it.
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
		for x := range w {
			q := &cRow[x]
			if q.ch == 0 {
				continue
			}
			if wRow != nil {
				wCell := &wRow[x]
				if !hasExtra {
					if *wCell == *q || (wCell.rune() == ' ' && q.rune() == ' ' && wCell.bg == q.bg) {
						continue
					}
				} else if sameCell(was, wCell, c, q) {
					continue
				}
			}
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
			if q.rune() != ' ' || q.isMulti() {
				bold := q.isBold()
				if bold != penBold {
					if bold {
						b = append(b, "\x1b[1m"...)
					} else {
						b = append(b, "\x1b[22m"...)
					}
				}
				if !inked || q.fg != penFG {
					b = p.color(b, &p.fg, "38", 30, q.fg)
				}
				penFG, penBold, inked = q.fg, bold, true
			}
			if !filled || q.bg != penBG {
				b = p.color(b, &p.bg, "48", 40, q.bg)
				penBG, filled = q.bg, true
			}
			b = c.appendCellText(b, *q)
			atX, atY = x+1, y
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

// color appends what sets a color: 38 and 30 for text, 48 and 40 for what's
// behind it. What a terminal with few colors has for it is looked up once.
func (p *Painter) color(b []byte, known *map[RGB]string, kind string, basic int, v RGB) []byte {
	if p.profile == colorprofile.TrueColor {
		b = append(b, "\x1b["...)
		b = append(b, kind...)
		b = append(b, ";2;"...)
		b = append(b, decByte[v[0]]...)
		b = append(b, ';')
		b = append(b, decByte[v[1]]...)
		b = append(b, ';')
		b = append(b, decByte[v[2]]...)
		return append(b, 'm')
	}
	s, ok := (*known)[v]
	if !ok {
		switch c := p.profile.Convert(color.RGBA{v[0], v[1], v[2], 255}).(type) {
		case ansi.IndexedColor:
			s = "\x1b[" + kind + ";5;" + strconv.Itoa(int(c)) + "m"
		case ansi.BasicColor:
			n := basic + int(c)
			if c >= 8 {
				n += 60 - 8
			}
			s = "\x1b[" + strconv.Itoa(n) + "m"
		}
		if *known == nil {
			*known = map[RGB]string{}
		}
		(*known)[v] = s
	}
	return append(b, s...)
}
