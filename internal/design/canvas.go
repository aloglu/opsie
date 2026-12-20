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

// linear is a color channel as light, which is what mixing has to add up.
var linear = func() (out [256]float64) {
	for i := range out {
		out[i] = math.Pow(float64(i)/255, 2.2)
	}
	return out
}()

// channel is light as a color channel again, worked out beforehand.
var channel = func() (out [1 << 14]uint8) {
	for i := range out {
		out[i] = uint8(math.Round(255 * math.Pow(float64(i)/float64(len(out)-1), 1/2.2)))
	}
	return out
}()

// Mix is a color t of the way from a to b.
func Mix(a, b RGB, t float64) RGB {
	switch {
	case t <= 0:
		return a
	case t >= 1:
		return b
	}
	var out RGB
	for i := range out {
		light := linear[a[i]]*(1-t) + linear[b[i]]*t
		if light < 1./1024 {
			// Nearly black the table's steps are too big.
			out[i] = uint8(math.Round(255 * math.Pow(light, 1/2.2)))
			continue
		}
		out[i] = channel[int(light*float64(len(channel)-1)+.5)]
	}
	return out
}

// Clamp keeps v between 0 and 1.
func Clamp(v float64) float64 { return min(max(v, 0), 1) }

// cell is one place on the screen. A character two cells wide is followed
// by a cell whose text is "".
type cell struct {
	text   string
	fg, bg RGB
	bold   bool
}

// Canvas is a screen of cells. Drawing outside it does nothing, except
// that one made with rows to spare grows downwards as it's drawn on.
type Canvas struct {
	W, H   int
	ground RGB
	cells  []cell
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
	c.cells, c.H = nil, 0
	spare.Put(&cells)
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
	blank := cell{text: " ", fg: c.ground, bg: c.ground}
	for i := n; i < len(c.cells); i++ {
		c.cells[i] = blank
	}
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

// put writes one cell, and mends a wide character it lands on half of.
func (c *Canvas) put(x, y int, text string) *cell {
	p := c.at(x, y)
	if p == nil {
		return nil
	}
	if p.text == "" {
		if left := c.at(x-1, y); left != nil {
			left.text = " "
		}
	}
	if right := c.at(x+1, y); right != nil && right.text == "" {
		right.text = " "
	}
	p.text, p.bold = text, false
	return p
}

// Rect fills a rectangle with a color.
func (c *Canvas) Rect(x, y, w, h int, color RGB) {
	from, to := max(x, 0), min(x+w, c.W)
	if from >= to {
		return
	}
	for j := max(y, 0); j < y+h; j++ {
		// The ends mend what they land on half of; nothing is left of the rest.
		if c.put(from, j, " ") == nil {
			return
		}
		c.put(to-1, j, " ")
		row := c.cells[j*c.W+from : j*c.W+to]
		for i := range row {
			row[i] = cell{text: " ", fg: color, bg: color}
		}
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
		p = c.put(x, y, "▀")
		p.fg, p.bg = upper, color
	}
}

// Text writes s over whatever color is there, and returns where it ended.
func (c *Canvas) Text(x, y int, s string, color RGB, bold bool) int {
	for s != "" {
		cluster, w := s[:1], 1
		if isBlock(s) && (len(s) == 3 || s[3] < 0x80 || isBlock(s[3:])) {
			cluster = s[:3] // meters are many of them
		} else if s[0] >= 0x80 || len(s) > 1 && s[1] >= 0x80 {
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
		for i := range w {
			text := cluster
			if i > 0 {
				text = ""
			}
			if q := c.put(x+i, y, text); q != nil {
				q.fg, q.bg, q.bold = color, ground, bold
			}
		}
		// put takes a wide character's second half for half of another.
		if w > 1 {
			c.at(x, y).text = cluster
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
	switch i := strings.Index(eighths, p.text); {
	case p.text == "▀":
		return Mix(p.fg, p.bg, .5)
	case p.text == " " || p.text == "" || i < 0:
		return p.bg
	default:
		return Mix(p.bg, p.fg, float64(i/len("▁")+1)/8)
	}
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

const eighths = "▁▂▃▄▅▆▇█"

// Area fills a chart's columns from the bottom up, values running 0 to 1.
// Its edge is drawn to an eighth of a cell, and there are two shades in
// each cell below it. color is given a height and the height of its
// column, both 0 to 1, the color that was there, and the column.
func (c *Canvas) Area(x, y, w, h int, values []float64, color func(at, top float64, was RGB, col int) RGB) {
	full := float64(h * 8)
	parts := []rune(eighths)
	for i := 0; i < w && i < len(values); i++ {
		top := Clamp(values[i])
		for r := range h {
			base := float64((h - 1 - r) * 8)
			fill := top*full - base
			p := c.at(x+i, y+r)
			if fill < .5 || p == nil {
				continue
			}
			was := p.bg
			if fill >= 8 {
				p = c.put(x+i, y+r, "▀")
				p.fg, p.bg = color((base+6)/full, top, was, i), color((base+2)/full, top, was, i)
				continue
			}
			n := min(max(int(math.Round(fill)), 1), 8)
			p = c.put(x+i, y+r, string(parts[n-1]))
			p.fg = color((base+fill/2)/full, top, was, i)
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
		p = c.put(x+n/8, y, string([]rune("▏▎▍▌▋▊▉")[n%8-1]))
		p.fg, p.bg = color, ground
	}
}

// Tint mixes a color into a column of cells, such as the line that marks
// a moment on a chart.
func (c *Canvas) Tint(x, y, w, h int, color RGB, t float64) {
	// There are few colors among many cells, and mixing two takes a while.
	mixed := map[RGB]RGB{}
	mix := func(a RGB) RGB {
		out, ok := mixed[a]
		if !ok {
			out = Mix(a, color, t)
			mixed[a] = out
		}
		return out
	}
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if p := c.at(i, j); p != nil {
				p.fg, p.bg = mix(p.fg), mix(p.bg)
			}
		}
	}
}

// Invert swaps a cell's colors, such as under a cursor.
func (c *Canvas) Invert(x, y int) {
	if p := c.at(x, y); p != nil {
		if p.text == " " {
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
	'8': "####.#####.####", '9': "####.####..####", '.': "....#", '$': ".#.##.###.##.#.",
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
				text := "█"
				if !down {
					text = "▀"
				} else if !up {
					text = "▄"
				}
				if p := c.at(x+i, y+row); p != nil {
					ground := p.under()
					p = c.put(x+i, y+row, text)
					p.fg, p.bg = color, ground
				}
			}
		}
		x += n + 1
	}
	return x
}

// paste copies h rows of another canvas, from its row from, to x, y.
func (c *Canvas) paste(src *Canvas, from, x, y, h int) {
	for j := range h {
		if from+j < 0 || from+j >= src.H || y+j < 0 || y+j >= c.H {
			continue
		}
		n := min(src.W, c.W-x)
		if n < 1 {
			return
		}
		// What it lands on half of is mended.
		c.put(x, y+j, " ")
		c.put(x+n-1, y+j, " ")
		at := (y + j) * c.W
		copy(c.cells[at+x:at+x+n], src.cells[(from+j)*src.W:(from+j)*src.W+n])
	}
}

// String is the screen as a terminal takes it.
func (c *Canvas) String() string {
	b := make([]byte, 0, len(c.cells)*6)
	color := func(kind string, v RGB) {
		b = append(b, kind...)
		for i, n := range v {
			if i > 0 {
				b = append(b, ';')
			}
			b = strconv.AppendUint(b, uint64(n), 10)
		}
	}
	for y := range c.H {
		if y > 0 {
			b = append(b, '\n')
		}
		// Only what's different from the cell before is said.
		var last cell
		inked, first := false, true
		for x := range c.W {
			p := &c.cells[y*c.W+x]
			if p.text == "" {
				continue
			}
			// A space shows no text color, so it doesn't change it.
			if p.text != " " && (!inked || p.fg != last.fg || p.bold != last.bold) {
				if p.bold != last.bold {
					if p.bold {
						b = append(b, "\x1b[1m"...)
					} else {
						b = append(b, "\x1b[22m"...)
					}
				}
				if !inked || p.fg != last.fg {
					color("\x1b[38;2;", p.fg)
					b = append(b, 'm')
				}
				last.fg, last.bold, inked = p.fg, p.bold, true
			}
			if first || p.bg != last.bg {
				color("\x1b[48;2;", p.bg)
				b = append(b, 'm')
				last.bg, first = p.bg, false
			}
			b = append(b, p.text...)
		}
		b = append(b, "\x1b[m"...)
	}
	return string(b)
}

// Width is how many cells s takes.
func Width(s string) int { return ansi.StringWidth(s) }

// Fit cuts s to w cells, ending it in … when it's cut.
func Fit(s string, w int) string {
	if w < 1 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// Columns brings values to n columns, each the highest of its stretch, so
// a short spike isn't lost on a narrow screen.
func Columns(values []float64, n int) []float64 {
	out := make([]float64, max(n, 0))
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
