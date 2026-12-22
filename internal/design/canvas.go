package design

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// RGB is a color. Designs use the whole range of a truecolor terminal;
// Bubble Tea brings it down to what a lesser one can show.
type RGB [3]uint8

// Hex reads a color like "#2f6be0". Colors are written in the code, so one
// that can't be read is a mistake there.
func Hex(s string) RGB {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 {
		panic("design: not a color: " + s)
	}
	return RGB{uint8(n >> 16), uint8(n >> 8), uint8(n)}
}

// decByte holds the decimal text of every byte, avoiding strconv on every cell.
var decByte = func() (out [256]string) {
	for i := range out {
		out[i] = strconv.Itoa(i)
	}
	return out
}()

// linear is a color channel as light, which is what mixing has to add up.
// channel and darkChannel map linear light back to sRGB bytes and are
// initialized lazily on first Mix so non-TUI commands (helper, daemon, version)
// pay zero init cost.
var (
	mixOnce     sync.Once
	linear      [256]float64
	channel     [1 << 14]uint8
	darkChannel [512]uint8
)

func initMixTables() {
	for i := range linear {
		linear[i] = math.Pow(float64(i)/255, 2.2)
	}
	invCh := 1.0 / float64(len(channel)-1)
	for i := range channel {
		channel[i] = uint8(math.Round(255 * math.Pow(float64(i)*invCh, 1/2.2)))
	}
	invDark := (1.0 / 1024.0) / float64(len(darkChannel)-1)
	for i := range darkChannel {
		darkChannel[i] = uint8(math.Round(255 * math.Pow(float64(i)*invDark, 1/2.2)))
	}
}

// Mix is a color t of the way from a to b.
func Mix(a, b RGB, t float64) RGB {
	switch {
	case t <= 0:
		return a
	case t >= 1:
		return b
	case a == b:
		return a
	}
	mixOnce.Do(initMixTables)
	invT := 1 - t
	var out RGB
	for i := range out {
		light := linear[a[i]]*invT + linear[b[i]]*t
		if light < 1./1024 {
			out[i] = darkChannel[int(light*(1024*float64(len(darkChannel)-1))+.5)]
			continue
		}
		out[i] = channel[int(light*float64(len(channel)-1)+.5)]
	}
	return out
}

// Clamp keeps v between 0 and 1.
func Clamp(v float64) float64 { return min(max(v, 0), 1) }

// cell flags packed into cell.ch (Unicode code points use bits 0..20).
const (
	cellRuneMask uint32 = 0x1fffff
	cellBold     uint32 = 1 << 30
	cellMulti    uint32 = 1 << 31
)

// cell is one place on the screen. It is 12 bytes, pointer-free, and
// padding-free so Go's GC never scans canvases and slices.Equal compiles to
// SIMD memequal. ch == 0 is the trailing half of a wide character;
// ch&cellMulti != 0 points into Canvas.extra[extra-1].
type cell struct {
	ch     uint32
	extra  uint16
	fg, bg RGB
}

func (p cell) rune() rune    { return rune(p.ch & cellRuneMask) }
func (p cell) isBold() bool  { return p.ch&cellBold != 0 }
func (p cell) isMulti() bool { return p.ch&cellMulti != 0 }

func makeCh(r rune, bold bool) uint32 {
	v := uint32(r)
	if bold {
		v |= cellBold
	}
	return v
}

// Canvas is a screen of cells. Drawing outside it does nothing, except
// that one made with rows to spare grows downwards as it's drawn on.
type Canvas struct {
	W, H   int
	ground RGB
	cells  []cell
	// extra holds rare multi-rune grapheme clusters (ZWJ emoji, combining
	// marks), referenced by 1-based cell.extra.
	extra []string
	// tall canvases grow; H is then how far down anything was drawn.
	tall bool
}

// spare are the cells of canvases that are done with, for the next frame.
var spare = sync.Pool{New: func() any { return new([]cell) }}

// newCells is room for a canvas, and done gives it back. After that it
// can't be drawn on.
func newCells() []cell { return (*spare.Get().(*[]cell))[:0] }

func (c *Canvas) done() {
	cells := c.cells
	c.cells, c.extra, c.H = nil, nil, 0
	spare.Put(&cells)
}

// cellText returns the string drawn in p.
func (c *Canvas) cellText(p cell) string {
	if p.ch == 0 {
		return ""
	}
	if p.isMulti() {
		if p.extra > 0 && int(p.extra) <= len(c.extra) {
			return c.extra[p.extra-1]
		}
		return ""
	}
	r := p.rune()
	if r == ' ' {
		return " "
	}
	return string(r)
}

// appendCellText appends p's UTF-8 text to b without allocating.
func (c *Canvas) appendCellText(b []byte, p cell) []byte {
	if p.ch == 0 {
		return b
	}
	if p.isMulti() {
		if p.extra > 0 && int(p.extra) <= len(c.extra) {
			return append(b, c.extra[p.extra-1]...)
		}
		return b
	}
	r := p.rune()
	if r < 0x80 {
		return append(b, byte(r))
	}
	return utf8.AppendRune(b, r)
}

// addExtra stores a multi-rune grapheme cluster and returns its 1-based index.
func (c *Canvas) addExtra(s string) uint16 {
	if len(c.extra) >= math.MaxUint16 {
		return 0
	}
	c.extra = append(c.extra, s)
	return uint16(len(c.extra))
}

// fillCells fills dst with v using doubling copy.
func fillCells(dst []cell, v cell) {
	if len(dst) == 0 {
		return
	}
	dst[0] = v
	for filled := 1; filled < len(dst); filled *= 2 {
		copy(dst[filled:], dst[:filled])
	}
}

// NewCanvas is a screen filled with one color.
func NewCanvas(w, h int, ground RGB) *Canvas {
	c := &Canvas{W: w, ground: ground, cells: newCells()}
	c.grow(h)
	return c
}

func (c *Canvas) grow(h int) {
	if h <= c.H {
		return
	}
	// A tall one gets rows to spare, so that it isn't moved for every row.
	n := len(c.cells)
	c.cells = slices.Grow(c.cells, h*c.W-n)[:h*c.W]
	fillCells(c.cells[n:], cell{ch: ' ', fg: c.ground, bg: c.ground})
	c.H = h
}

func (c *Canvas) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= c.W {
		return nil
	}
	if y >= c.H {
		if !c.tall {
			return nil
		}
		c.grow(y + 1)
	}
	return &c.cells[y*c.W+x]
}

// putRune writes one single-rune cell, and mends a wide character it lands on
// half of. ch == 0 marks the continuation half of a wide character.
func (c *Canvas) putRune(x, y int, ch rune) *cell {
	p := c.at(x, y)
	if p == nil {
		return nil
	}
	if p.ch == 0 {
		if left := c.at(x-1, y); left != nil {
			left.ch, left.extra = ' ', 0
		}
	}
	if x+1 < c.W {
		if right := &c.cells[y*c.W+x+1]; right.ch == 0 {
			right.ch, right.extra = ' ', 0
		}
	}
	p.ch, p.extra = uint32(ch), 0
	return p
}

// putCluster writes a cluster string (single or multi-rune) into cell (x, y).
func (c *Canvas) putCluster(x, y int, text string) *cell {
	if text == "" {
		return c.putRune(x, y, 0)
	}
	if len(text) == 1 && text[0] < 0x80 {
		return c.putRune(x, y, rune(text[0]))
	}
	r, n := utf8.DecodeRuneInString(text)
	if n == len(text) {
		return c.putRune(x, y, r)
	}
	p := c.putRune(x, y, 0)
	if p != nil {
		p.ch = cellMulti
		p.extra = c.addExtra(text)
	}
	return p
}

// Rect fills a rectangle with a color.
func (c *Canvas) Rect(x, y, w, h int, color RGB) {
	from, to := max(x, 0), min(x+w, c.W)
	if from >= to {
		return
	}
	blank := cell{ch: ' ', fg: color, bg: color}
	for j := max(y, 0); j < y+h; j++ {
		// The ends mend what they land on half of; nothing is left of the rest.
		if c.putRune(from, j, ' ') == nil {
			return
		}
		c.putRune(to-1, j, ' ')
		fillCells(c.cells[j*c.W+from:j*c.W+to], blank)
	}
}

// Half fills the upper or the lower half of a cell.
func (c *Canvas) Half(x, y int, lower bool, color RGB) {
	if !lower {
		c.Rect(x, y, 1, 1, color)
		return
	}
	if p := c.at(x, y); p != nil && p.bg != color {
		upper := p.bg
		p = c.putRune(x, y, '▀')
		p.fg, p.bg = upper, color
	}
}

// FillHalves fills a w×h rectangle where each cell holds two vertical half
// colors (top, bottom) returned by pair(col, row).
func (c *Canvas) FillHalves(x, y, w, h int, pair func(col, row int) (top, bottom RGB)) {
	from, to := max(x, 0), min(x+w, c.W)
	if from >= to {
		return
	}
	for r := range h {
		rowY := y + r
		if rowY < 0 {
			continue
		}
		if c.putRune(from, rowY, ' ') == nil {
			return
		}
		c.putRune(to-1, rowY, ' ')
		row := c.cells[rowY*c.W : (rowY+1)*c.W]
		for cx := from; cx < to; cx++ {
			top, bot := pair(cx-x, r)
			row[cx] = cell{ch: '▀', fg: top, bg: bot}
		}
	}
}

// Text writes s over whatever color is there, and returns where it ended.
func (c *Canvas) Text(x, y int, s string, color RGB, bold bool) int {
	// Fast path when y is outside a fixed canvas and s is plain ASCII.
	if (y < 0 || (!c.tall && y >= c.H)) && isPlainASCII(s) {
		return min(x+len(s), max(x, c.W))
	}
	for s != "" {
		// Fast path for plain printable ASCII not followed by a non-ASCII byte
		// (which could be a combining mark).
		if b0 := s[0]; b0 >= ' ' && b0 < 0x7f && (len(s) == 1 || s[1] < 0x80) {
			s = s[1:]
			if x >= c.W {
				break
			}
			if x >= 0 {
				p := c.at(x, y)
				if p != nil {
					ground := p.under()
					if p.ch == 0 {
						if left := c.at(x-1, y); left != nil {
							left.ch, left.extra = ' ', 0
						}
					}
					if x+1 < c.W {
						if right := &c.cells[y*c.W+x+1]; right.ch == 0 {
							right.ch, right.extra = ' ', 0
						}
					}
					p.ch, p.fg, p.bg, p.extra = makeCh(rune(b0), bold), color, ground, 0
				}
			}
			x++
			continue
		}
		// Fast path for box-drawing and block elements (U+2500..U+259F).
		if isBlock(s) && (len(s) == 3 || s[3] < 0x80 || isBlock(s[3:])) {
			r := rune(s[0]&0x0f)<<12 | rune(s[1]&0x3f)<<6 | rune(s[2]&0x3f)
			s = s[3:]
			if x >= c.W {
				break
			}
			if x >= 0 {
				if p := c.at(x, y); p != nil {
					ground := p.under()
					p = c.putRune(x, y, r)
					p.ch, p.fg, p.bg = makeCh(r, bold), color, ground
				}
			}
			x++
			continue
		}

		var cluster string
		var w int
		if s[0] < 0x80 && (len(s) == 1 || s[1] < 0x80) {
			cluster, w = s[:1], 1
		} else {
			cluster, w = ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		}
		if cluster == "" {
			break
		}
		s = s[len(cluster):]
		// A byte that's no text could be a control character to a terminal
		// that isn't set to UTF-8.
		if cluster[0] >= 0x80 && !utf8.ValidString(cluster) {
			cluster, w = "\uFFFD", 1
		}
		// Names and log lines come from outside: nothing in them may
		// steer the terminal.
		if w < 1 || cluster[0] < ' ' || cluster[0] == 0x7f {
			continue
		}
		if x+w > c.W {
			break
		}
		p := c.at(x, y)
		if p == nil {
			x += w
			continue
		}
		ground := p.under()
		var ch uint32
		var extra uint16
		r, n := utf8.DecodeRuneInString(cluster)
		if n == len(cluster) {
			ch = makeCh(r, bold)
		} else {
			ch = cellMulti
			if bold {
				ch |= cellBold
			}
			extra = c.addExtra(cluster)
		}
		for i := range w {
			if i == 0 {
				if q := c.putRune(x, y, ' '); q != nil {
					q.ch, q.fg, q.bg, q.extra = ch, color, ground, extra
				}
			} else if q := c.putRune(x+i, y, 0); q != nil {
				q.fg, q.bg = color, ground
			}
		}
		// putRune on the second half sees ch == 0 on the cell it overwrote
		// only if that cell was already 0; restore the head cell cleanly.
		if w > 1 {
			head := &c.cells[y*c.W+x]
			head.ch, head.extra = ch, extra
		}
		x += w
	}
	return x
}

// isBlock reports whether s starts with one of the characters that areas and
// lines are drawn with, from ─ to ▟.
func isBlock(s string) bool {
	return len(s) >= 3 && s[0] == 0xe2 && s[1] >= 0x94 && s[1] <= 0x96 && s[2] >= 0x80 && s[2] < 0xc0 && (s[1] < 0x96 || s[2] <= 0x9f)
}

// under is the color text gets behind it: a chart's own where it covers one.
func (p *cell) under() RGB {
	r := p.rune()
	switch r {
	case ' ', 0:
		return p.bg
	case '▀':
		return Mix(p.fg, p.bg, .5)
	}
	if r >= '▁' && r <= '█' {
		return Mix(p.bg, p.fg, float64(r-'▁'+1)/8)
	}
	return p.bg
}

// Wrapped writes text over as many rows of w columns as it needs, and
// returns the row after it.
func (c *Canvas) Wrapped(x, y, w int, s string, color RGB) int {
	for _, l := range Wrap(s, w) {
		c.Text(x, y, l, color, false)
		y++
	}
	return y
}

// Right writes s so that it ends just before x.
func (c *Canvas) Right(x, y int, s string, color RGB, bold bool) {
	c.Text(x-Width(s), y, s, color, bold)
}

var (
	eighthRunes = [8]rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	barRunes    = [7]rune{'▏', '▎', '▍', '▌', '▋', '▊', '▉'}
)

// Area fills a chart's columns from the bottom up, values running 0 to 1.
// Its edge is drawn to an eighth of a cell, and there are two shades in
// each cell below it. color is given a height and the height of its
// column, both 0 to 1, the color that was there, and the column.
func (c *Canvas) Area(x, y, w, h int, values []float64, color func(at, top float64, was RGB, col int) RGB) {
	if h < 1 || w < 1 {
		return
	}
	cols := min(w, len(values))
	if cols < 1 {
		return
	}
	if c.tall && y+h > c.H {
		c.grow(y + h)
	}
	rStart := max(-y, 0)
	rEnd := min(h, c.H-y)
	if rStart >= rEnd {
		return
	}
	iStart := max(-x, 0)
	iEnd := min(cols, c.W-x)
	if iStart >= iEnd {
		return
	}
	full := float64(h * 8)
	invFull := 1 / full
	cw := c.W
	cells := c.cells
	for i := iStart; i < iEnd; i++ {
		cx := x + i
		top := Clamp(values[i])
		topFull := top * full
		if topFull < .5 {
			continue
		}
		for r := rStart; r < rEnd; r++ {
			base := float64((h - 1 - r) * 8)
			fill := topFull - base
			if fill < .5 {
				continue
			}
			idx := (y+r)*cw + cx
			p := &cells[idx]
			if p.ch == 0 || (cx+1 < cw && cells[idx+1].ch == 0) {
				p = c.putRune(cx, y+r, ' ')
			}
			was := p.bg
			if fill >= 8 {
				p.ch, p.extra = uint32('▀'), 0
				p.fg, p.bg = color((base+6)*invFull, top, was, i), color((base+2)*invFull, top, was, i)
				continue
			}
			n := min(max(int(math.Round(fill)), 1), 8)
			p.ch, p.extra = uint32(eighthRunes[n-1]), 0
			p.fg = color((base+fill*.5)*invFull, top, was, i)
		}
	}
}

// Bar fills part of w columns from the left, to an eighth of one: at least
// that, if it isn't nothing.
func (c *Canvas) Bar(x, y, w int, part float64, color RGB) {
	if part <= 0 || w < 1 {
		return
	}
	n := max(int(math.Round(Clamp(part)*float64(w*8))), 1)
	c.Rect(x, y, n/8, 1, color)
	if n%8 == 0 {
		return
	}
	if p := c.at(x+n/8, y); p != nil {
		ground := p.under()
		p = c.putRune(x+n/8, y, barRunes[n%8-1])
		p.fg, p.bg = color, ground
	}
}

// Tint mixes a color into a column of cells, such as the line that marks
// a moment on a chart.
func (c *Canvas) Tint(x, y, w, h int, color RGB, t float64) {
	// Most tints touch only a handful of distinct colors; keep a small stack
	// cache before falling back to a map.
	type entry struct{ k, v RGB }
	var small [12]entry
	nSmall := 0
	var mixed map[RGB]RGB
	mix := func(a RGB) RGB {
		for i := range nSmall {
			if small[i].k == a {
				return small[i].v
			}
		}
		if mixed != nil {
			if out, ok := mixed[a]; ok {
				return out
			}
		}
		out := Mix(a, color, t)
		if nSmall < len(small) {
			small[nSmall] = entry{a, out}
			nSmall++
		} else {
			if mixed == nil {
				mixed = make(map[RGB]RGB, 32)
			}
			mixed[a] = out
		}
		return out
	}
	x0, x1 := max(x, 0), min(x+w, c.W)
	y0 := max(y, 0)
	y1 := y + h
	if !c.tall {
		y1 = min(y1, c.H)
	}
	for j := y0; j < y1; j++ {
		if j >= c.H {
			c.grow(j + 1)
		}
		row := c.cells[j*c.W : (j+1)*c.W]
		for i := x0; i < x1; i++ {
			p := &row[i]
			p.fg, p.bg = mix(p.fg), mix(p.bg)
		}
	}
}

// Invert swaps a cell's colors, such as under a cursor.
func (c *Canvas) Invert(x, y int) {
	if p := c.at(x, y); p != nil {
		if p.rune() == ' ' {
			// A space has no color of its own to swap with.
			p.bg = Mix(p.bg, RGB{255, 255, 255}, .7)
			return
		}
		p.fg, p.bg = p.bg, p.fg
	}
}

// digits are the big figures, each five dots tall, three rows of cells.
var digits = map[rune]string{
	'0': "####.##.##.####", '1': "##..#..#..#.###", '2': "###..#####..###", '3': "###..####..####",
	'4': "#.##.####..#..#", '5': "####..###..####", '6': "####..####.####", '7': "###..#..#..#..#",
	'8': "####.#####.####", '9': "####.####..####", '.': "....#", ':': ".#.#.", '$': ".#.##.###.##.#.",
}

// BigWidth is how wide Big writes something, with the column after it.
func BigWidth(s string) int {
	w := 0
	for _, r := range s {
		if dots, ok := digits[r]; ok {
			w += len(dots)/5 + 1
		}
	}
	return w
}

// Big writes a figure three rows tall and returns where it ended. It's two
// and a half rows really: the free half is under it.
func (c *Canvas) Big(x, y int, s string, color RGB) int {
	for _, r := range s {
		dots, ok := digits[r]
		if !ok {
			continue
		}
		n := len(dots) / 5
		for i := range n {
			lit := func(j int) bool { return j < 5 && dots[j*n+i] == '#' }
			for row := range 3 {
				up, down := lit(row*2), lit(row*2+1)
				if !up && !down {
					continue
				}
				ch := '█'
				if !down {
					ch = '▀'
				} else if !up {
					ch = '▄'
				}
				if p := c.at(x+i, y+row); p != nil {
					ground := p.under()
					p = c.putRune(x+i, y+row, ch)
					p.fg, p.bg = color, ground
				}
			}
		}
		x += n + 1
	}
	return x
}

// Blit copies src onto c at (x, y) using row-level memmove, growing a tall
// canvas when needed. Used for cached static backdrops.
func (c *Canvas) Blit(x, y int, src *Canvas) {
	if src == nil || src.W < 1 || src.H < 1 {
		return
	}
	if c.tall && y+src.H > c.H {
		c.grow(y + src.H)
	}
	c.paste(src, 0, x, y, src.H)
}

// paste copies h rows of another canvas, from its row from, to x, y.
func (c *Canvas) paste(src *Canvas, from, x, y, h int) {
	n := min(src.W, c.W-x)
	if n < 1 {
		return
	}
	hasExtra := len(src.extra) > 0
	for j := range h {
		if from+j < 0 || from+j >= src.H || y+j < 0 || y+j >= c.H {
			continue
		}
		// What it lands on half of is mended.
		c.putRune(x, y+j, ' ')
		c.putRune(x+n-1, y+j, ' ')
		at := (y + j) * c.W
		dst := c.cells[at+x : at+x+n]
		copy(dst, src.cells[(from+j)*src.W:(from+j)*src.W+n])
		if hasExtra {
			for i := range dst {
				if dst[i].isMulti() && dst[i].extra > 0 {
					dst[i].extra = c.addExtra(src.extra[dst[i].extra-1])
				}
			}
		}
	}
}

// String is the screen as a terminal takes it.
func (c *Canvas) String() string {
	b := make([]byte, 0, len(c.cells)*6)
	for y := range c.H {
		if y > 0 {
			b = append(b, '\n')
		}
		// Only what's different from the cell before is said.
		var lastFG, lastBG RGB
		var lastBold bool
		inked, first := false, true
		row := c.cells[y*c.W : (y+1)*c.W]
		for x := range c.W {
			p := &row[x]
			if p.ch == 0 {
				continue
			}
			// A space shows no text color, so it doesn't change it.
			if p.rune() != ' ' {
				bold := p.isBold()
				if !inked || p.fg != lastFG || bold != lastBold {
					if bold != lastBold {
						if bold {
							b = append(b, "\x1b[1m"...)
						} else {
							b = append(b, "\x1b[22m"...)
						}
					}
					if !inked || p.fg != lastFG {
						b = append(b, "\x1b[38;2;"...)
						b = append(b, decByte[p.fg[0]]...)
						b = append(b, ';')
						b = append(b, decByte[p.fg[1]]...)
						b = append(b, ';')
						b = append(b, decByte[p.fg[2]]...)
						b = append(b, 'm')
					}
					lastFG, lastBold, inked = p.fg, bold, true
				}
			}
			if first || p.bg != lastBG {
				b = append(b, "\x1b[48;2;"...)
				b = append(b, decByte[p.bg[0]]...)
				b = append(b, ';')
				b = append(b, decByte[p.bg[1]]...)
				b = append(b, ';')
				b = append(b, decByte[p.bg[2]]...)
				b = append(b, 'm')
				lastBG, first = p.bg, false
			}
			b = c.appendCellText(b, *p)
		}
		b = append(b, "\x1b[m"...)
	}
	return string(b)
}

// isPlainASCII reports whether every byte in s is a printable ASCII character
// (which has width 1 and no escape sequences).
func isPlainASCII(s string) bool {
	for i := range len(s) {
		if s[i] < ' ' || s[i] >= 0x7f {
			return false
		}
	}
	return true
}

// Width is how many cells s takes.
func Width(s string) int {
	if isPlainASCII(s) {
		return len(s)
	}
	return ansi.StringWidth(s)
}

// Fit cuts s to w cells, ending it in … when it's cut.
func Fit(s string, w int) string {
	if w < 1 {
		return ""
	}
	if isPlainASCII(s) {
		if len(s) <= w {
			return s
		}
		if w == 1 {
			return "…"
		}
		return s[:w-1] + "…"
	}
	return ansi.Truncate(s, w, "…")
}

// Columns brings values to n columns, each the highest of its stretch, so
// a short spike isn't lost on a narrow screen.
func Columns(values []float64, n int) []float64 {
	return ColumnsInto(nil, values, n)
}

// ColumnsInto is Columns writing into dst when it has capacity >= n, avoiding
// per-frame slice allocations on hot chart paths.
func ColumnsInto(dst, values []float64, n int) []float64 {
	if n <= 0 {
		return nil
	}
	var out []float64
	if cap(dst) >= n {
		out = dst[:n]
		clear(out)
	} else {
		out = make([]float64, n)
	}
	if len(values) == 0 {
		return out
	}
	for i := range out {
		from := i * len(values) / n
		to := max((i+1)*len(values)/n, from+1)
		for _, v := range values[from:min(to, len(values))] {
			out[i] = max(out[i], v)
		}
	}
	return out
}
