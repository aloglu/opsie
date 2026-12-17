package tui

import (
	"image/color"
	"math"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/human"
)

type colorT = color.Color

// fit truncates or pads s to exactly w cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	if pad := w - lipgloss.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// spread puts left and right at either end of w cells. When they don't
// both fit, right is dropped and ok is false.
func spread(left, right string, w int) (string, bool) {
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if right == "" {
		return fit(left, w), true
	}
	if lw+1+rw > w {
		return fit(left, w), false
	}
	return left + strings.Repeat(" ", w-lw-rw) + right, true
}

// wrap word-wraps s to w cells. A style that runs over the end of a line
// is ended there and taken up again on the next, so each line stands on
// its own.
func wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	lines := strings.Split(ansi.Wrap(s, w, ""), "\n")
	if !strings.Contains(s, "\x1b[") {
		return lines
	}
	style := ""
	for i, line := range lines {
		start := style
		for _, code := range sgrRe.FindAllString(line, -1) {
			if code == "\x1b[m" || code == "\x1b[0m" {
				style = ""
			} else {
				style += code
			}
		}
		if style != "" {
			line += "\x1b[m"
		}
		lines[i] = start + line
	}
	return lines
}

var sgrRe = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// block is a rendered rectangle of lines with the clickable regions inside
// it, in coordinates relative to its top-left corner.
type block struct {
	lines []string
	w     int
	hits  []hit
	// focus is the row range [top, bottom) to keep on screen when
	// scrolling; top is -1 when there's nothing to follow.
	focus [2]int
}

func newBlock(w int) block { return block{w: w, focus: [2]int{-1, -1}} }

func (b block) height() int { return len(b.lines) }

// vstack puts blocks below each other.
func vstack(w int, blocks ...block) block {
	out := newBlock(w)
	for _, b := range blocks {
		dy := len(out.lines)
		for _, line := range b.lines {
			out.lines = append(out.lines, fit(line, w))
		}
		for _, h := range b.hits {
			h.y += dy
			out.hits = append(out.hits, h)
		}
		if b.focus[0] >= 0 && out.focus[0] < 0 {
			out.focus = [2]int{b.focus[0] + dy, b.focus[1] + dy}
		}
	}
	return out
}

// hstack puts blocks side by side with gap columns between them, padding
// the shorter ones at the bottom.
func hstack(gap int, blocks ...block) block {
	total, height := 0, 0
	for i, b := range blocks {
		if i > 0 {
			total += gap
		}
		total += b.w
		height = max(height, b.height())
	}
	out := newBlock(total)
	out.lines = make([]string, height)
	x := 0
	for i, b := range blocks {
		if i > 0 {
			x += gap
		}
		for row := 0; row < height; row++ {
			if i > 0 {
				out.lines[row] += strings.Repeat(" ", gap)
			}
			line := ""
			if row < len(b.lines) {
				line = b.lines[row]
			}
			out.lines[row] += fit(line, b.w)
		}
		for _, h := range b.hits {
			h.x += x
			out.hits = append(out.hits, h)
		}
		if b.focus[0] >= 0 && out.focus[0] < 0 {
			out.focus = b.focus
		}
		x += b.w
	}
	return out
}

// split divides w into n columns with gap cells between, as evenly as
// possible.
func split(w, n, gap int) []int {
	avail := w - gap*(n-1)
	widths := make([]int, n)
	for i := range widths {
		widths[i] = avail / n
		if i < avail%n {
			widths[i]++
		}
	}
	return widths
}

// card draws a part of a page: a heading with a rule to the edge and badge
// at the end of it, then body, two cells in, then an empty row. There's no
// frame around it. body lines are fitted to the inner width, which is four
// less than w; rows selected up to selEnd get the selection band, unless
// selected is -1. Rows are padded to minBody. A focused card is the
// selection itself: it's marked all the way down, and nothing in it is
// covered. The rows in opens, which open something, end in a › in the
// margin; -1 is the heading, for a card that opens as a whole.
func (t theme) card(title, badge string, body []string, w, minBody, selected, selEnd int, focused bool, opens []int) block {
	inner := w - 4
	b := newBlock(w)
	if inner < 1 {
		return b
	}
	marked := map[int]bool{}
	for _, i := range opens {
		marked[i] = true
	}
	if marked[-1] {
		b.lines = append(b.lines, t.heading(title, badge, w-2, focused)+" "+t.opens())
	} else {
		b.lines = append(b.lines, t.heading(title, badge, w, focused))
	}
	for len(body) < minBody {
		body = append(body, "")
	}
	for i, line := range body {
		row := "  " + fit(line, inner) + "  "
		if marked[i] {
			row = "  " + fit(line, inner) + " " + t.opens()
		}
		switch {
		case selected >= 0 && i >= selected && i < max(selEnd, selected+1):
			row = t.highlight(row)
		case focused:
			row = t.accentText.Render("▌") + ansi.Cut(row, 1, w)
		}
		b.lines = append(b.lines, row)
	}
	b.lines = append(b.lines, strings.Repeat(" ", w))
	return b
}

// opens is the mark at the end of a line that opens something: a page
// row, a link in a detail, a reading on Now.
func (t theme) opens() string { return t.subtle.Render("›") }

// heading is a title, a rule, and badge at the far end.
func (t theme) heading(title, badge string, w int, focused bool) string {
	name := t.bold.Render(title)
	if focused {
		name = t.accentText.Bold(true).Render(title)
	}
	if badge != "" {
		badge = " " + badge
	}
	fill := w - lipgloss.Width(name) - 1 - lipgloss.Width(badge)
	if fill < 1 {
		badge = ""
		fill = w - lipgloss.Width(name) - 1
	}
	if fill < 1 {
		return fit(name, w)
	}
	return name + " " + t.borderText.Render(strings.Repeat("─", fill)) + badge
}

// frame draws a box around body, for what floats over a page: popups,
// Find and the help. Its border and title take the selection's color.
func (t theme) frame(title, badge string, body []string, w int) block {
	inner := w - 4
	b := newBlock(w)
	if inner < 1 {
		return b
	}
	edge, name := t.accentText, t.accentText.Bold(true)

	// ╭─ Title ──────── badge ─╮
	titleText := " " + name.Render(title) + " "
	badgeText := ""
	if badge != "" {
		badgeText = " " + badge + " "
	}
	fill := w - 4 - lipgloss.Width(titleText) - lipgloss.Width(badgeText)
	if fill < 1 {
		badgeText = ""
		fill = w - 4 - lipgloss.Width(titleText)
	}
	if fill < 1 {
		titleText = fit(titleText, w-5)
		fill = 1
	}
	lk := t.look
	b.lines = append(b.lines, edge.Render(lk.tl+lk.h)+titleText+edge.Render(strings.Repeat(lk.h, fill))+badgeText+edge.Render(lk.h+lk.tr))
	for _, line := range body {
		b.lines = append(b.lines, edge.Render(lk.v)+" "+fit(line, inner)+" "+edge.Render(lk.v))
	}
	b.lines = append(b.lines, edge.Render(lk.bl+strings.Repeat(lk.h, w-2)+lk.br))
	return b
}

// chart draws the last w values as vertical bars h rows tall, scaled to
// top. colorOf picks each bar's color from its value. Columns without data
// show a faint baseline.
func (t theme) chart(values []float64, w, h int, top float64, colorOf func(v float64) color.Color) []string {
	return t.chartAt(values, w, h, top, func(_ int, v float64) color.Color { return colorOf(v) })
}

// chartAt is chart with colors that can depend on the column too.
func (t theme) chartAt(values []float64, w, h int, top float64, colorOf func(col int, v float64) color.Color) []string {
	return t.bars(values, w, h, top, colorOf)
}

// bars draws chartAt's bars.
func (t theme) bars(values []float64, w, h int, top float64, colorOf func(col int, v float64) color.Color) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	if len(values) > w {
		values = values[len(values)-w:]
	}
	offset := w - len(values)
	if top <= 0 {
		top = 1
	}
	bars := t.look.bars
	steps := len(bars) - 1
	floor := bars[1]
	// The tallest bar stops short of the top of its cell, so a peak never
	// runs into whatever is drawn on the line above.
	full := h*steps - max(steps/4, 1)
	rows := make([]string, h)
	for row := 0; row < h; row++ {
		level := h - 1 - row // 0 is the bottom row
		var b strings.Builder
		var run []rune
		var runColor color.Color
		flush := func() {
			if len(run) > 0 {
				b.WriteString(lipgloss.NewStyle().Foreground(runColor).Render(string(run)))
				run = run[:0]
			}
		}
		for col := 0; col < w; col++ {
			var r rune
			var c color.Color
			if col < offset {
				r, c = ' ', t.faint
				if level == 0 {
					r = floor
					c = t.track
				}
			} else {
				v := values[col-offset]
				parts := int(math.Round(math.Min(v/top, 1) * float64(full)))
				if v > 0 && parts == 0 {
					parts = 1
				}
				cell := min(max(parts-level*steps, 0), steps)
				// A column is one color, for how high it went.
				r, c = bars[cell], colorOf(col, v)
				if cell == 0 && level == 0 {
					r, c = floor, t.track
				}
			}
			if !sameColor(c, runColor) {
				flush()
				runColor = c
			}
			run = append(run, r)
		}
		flush()
		rows[row] = b.String()
	}
	return rows
}

func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

// rangeGauge is gauge in the color of how far it goes, all the way along:
// see rangeColor.
func (t theme) rangeGauge(pct float64, w int, warn, crit float64) string {
	if w <= 0 {
		return ""
	}
	pct = math.Min(math.Max(pct, 0), 100)
	filled := int(math.Round(pct / 100 * float64(w)))
	if pct > 0 && filled == 0 {
		filled = 1
	}
	fill := lipgloss.NewStyle().Foreground(t.rangeColor(pct, warn, crit)).Render(strings.Repeat(t.look.fill, filled))
	return fill + lipgloss.NewStyle().Foreground(t.track).Render(strings.Repeat(t.look.rest, w-filled))
}

// gauge draws a horizontal bar w cells wide filled to pct.
func (t theme) gauge(pct float64, w int, c color.Color) string {
	if w <= 0 {
		return ""
	}
	filled := int(math.Round(math.Min(math.Max(pct, 0), 100) / 100 * float64(w)))
	if pct > 0 && filled == 0 {
		filled = 1
	}
	return lipgloss.NewStyle().Foreground(c).Render(strings.Repeat(t.look.fill, filled)) +
		lipgloss.NewStyle().Foreground(t.track).Render(strings.Repeat(t.look.rest, w-filled))
}

// pill renders a button, with the letter that presses it before its
// label, where menus and the help show keys too.
func (t theme) pill(label, key string, focused, danger bool) string {
	text := label
	if key != "" {
		text = key + " " + label
	}
	switch {
	case focused && danger:
		return t.buttonDanger.Render(text)
	case focused:
		return t.buttonFocus.Render(text)
	case t.raised == nil:
		return t.button.Render(text)
	}
	if danger {
		label = t.dangerText.Render(label)
	}
	if key != "" {
		label = t.key.Render(key) + " " + label
	}
	return on(t.raised, " "+label+" ")
}

// highlight marks the selected row: a bar at its left edge, and a band a
// shade away from the background that the row's own colors still read on.
// When the background isn't known there's no such shade, so the band is
// the accent color and the row's colors are dropped.
func (t theme) highlight(row string) string {
	if t.tint == nil {
		return t.selected.Render(ansi.Strip(row))
	}
	if strings.HasPrefix(ansi.Strip(row), " ") {
		row = t.accentText.Render("▌") + ansi.Cut(row, 1, lipgloss.Width(row))
	}
	return on(t.tint, row)
}

// on draws s on a background, under the colors it already has.
func on(bg color.Color, s string) string {
	if bg == nil {
		return s
	}
	start, _, _ := strings.Cut(lipgloss.NewStyle().Background(bg).Render("x"), "x")
	return start + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+start) + "\x1b[m"
}

// panel is body on a shade of its own with a bar down its left edge, for
// what needs attention. It's as wide as w; body has four cells less.
func (t theme) panel(bar color.Color, body []string, w int) []string {
	edge := lipgloss.NewStyle().Foreground(bar).Render("▌")
	out := make([]string, len(body))
	for i, line := range body {
		out[i] = on(t.surface, edge+" "+fit(line, w-4)+"  ")
	}
	return out
}

// barPart is one part of a whole in a stackBar.
type barPart struct {
	name string
	size uint64
	c    colorT
	// other is what's left of the whole that isn't named, and free is the
	// room that's not used: both quieter than the parts.
	other, free bool
	// note is said after the size in the legend.
	note string
}

// stackBar is a whole as one bar inner wide, each part with its share of
// it in its own color, and the legend that names them: on one line when
// it fits, or as many as it takes. Parts are solid, what isn't named is
// shaded and what's free is the bar's track, so the eye goes to the parts
// first.
func (t theme) stackBar(parts []barPart, inner int) (bar string, legend []string) {
	var whole uint64
	for _, p := range parts {
		whole += p.size
	}
	if whole == 0 || inner < len(parts) {
		return "", nil
	}
	left := inner
	var items []string
	for i, p := range parts {
		n := int(float64(p.size) / float64(whole) * float64(inner))
		if i == len(parts)-1 {
			n = left
		}
		n = min(max(n, 1), left-(len(parts)-1-i))
		left -= n
		glyph, c, swatch := "█", p.c, "■"
		switch {
		case p.free:
			glyph, c, swatch = t.look.rest, t.track, "□"
		case p.other:
			glyph, swatch = "▒", "▒"
		}
		style := lipgloss.NewStyle().Foreground(c)
		bar += style.Render(strings.Repeat(glyph, n))
		item := style.Render(swatch) + " " + t.subtle.Render(p.name+" ") + human.Bytes(p.size)
		if p.note != "" {
			item += t.dim.Render(" " + p.note)
		}
		items = append(items, item)
	}
	line := ""
	for _, it := range items {
		switch {
		case line == "":
			line = it
		case lipgloss.Width(line)+3+lipgloss.Width(it) <= inner:
			line += "   " + it
		default:
			legend = append(legend, line)
			line = it
		}
	}
	return bar, append(legend, line)
}
