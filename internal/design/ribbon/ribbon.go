// Package ribbon is the design where everything starts with a ribbon: a
// label filled with a gradient, whose color runs on as hatching that fades
// into the night. Color runs along a line and never fills a field.
//
// It's all here: nothing outside this folder belongs to it but its two
// lines in internal/design/all. See ../README.md.
package ribbon

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/aloglu/opsie/internal/design"
)

// Design draws opsie in ribbons of color.
type Design struct{}

var _ design.Design = Design{}

var (
	ground = design.Hex("#1a1025")
	ink    = design.Hex("#fff4df")
	idle   = design.Hex("#d8c8ee")
	soft   = design.Hex("#a894c4")
	dim    = design.Hex("#7d6a99")
	off    = design.Hex("#3b2a50")
	panel  = design.Hex("#271838")
	button = design.Hex("#46305f")
	coral  = design.Hex("#ff6b5e")
	orange = design.Hex("#ffb05c")
	pale   = design.Hex("#ffa99f")
	green  = design.Hex("#1fd6a5")
	mint   = design.Hex("#7df2d0")
	rose   = design.Hex("#ff9ecb")
)

// ramp is colors with equal steps between them, worked out once: there are
// many cells in a frame, and mixing takes a while.
type ramp [129]design.RGB

func through(colors ...string) *ramp {
	var r ramp
	for i := range r {
		at := float64(i) / float64(len(r)-1) * float64(len(colors)-1)
		k := min(int(at), len(colors)-2)
		r[i] = design.Mix(design.Hex(colors[k]), design.Hex(colors[k+1]), at-float64(k))
	}
	return &r
}

func (r *ramp) at(t float64) design.RGB {
	return r[int(design.Clamp(t)*float64(len(r)-1)+.5)]
}

// over is the ramp with ground in it: t of the color is left.
func (r *ramp) over(back design.RGB, t float64) *ramp {
	var out ramp
	for i, c := range r {
		out[i] = design.Mix(back, c, t)
	}
	return &out
}

var (
	pink  = through("#ff5fa2", "#c76bff", "#6f8cff")
	hot   = through("#ff6b5e", "#ff5fa2", "#c76bff")
	amber = through("#ffb05c", "#ff8a5c", "#ff5fa2")

	// glow is behind what's selected, and night behind the pages' names.
	glow  = pink.over(ground, .2)
	night = pink.over(ground, .28)

	// An action runs along the night, the steps behind it are green, and
	// those to come hardly stand out.
	run   = pink.over(ground, .46)
	fresh = through("#1fd6a5", "#7df2d0", "#b6ffe6")
	past  = through("#1fd6a5", "#2cc79c", "#36b08c").over(panel, .22)
	next  = pink.over(panel, .1)
	white = design.Mix(idle, ink, .8)
)

var ramps = [design.Kinds]*ramp{
	design.CPU:     through("#6d7cff", "#a86bff", "#ff5fa2", "#ffb05c"),
	design.Memory:  through("#8574ff", "#a77bff", "#e0b0ff"),
	design.Network: through("#12b892", "#46e0bd", "#b6ffe6"),
	design.Disk:    through("#ff5f8f", "#ff8a5c", "#ffd27a"),
	design.Tokens:  through("#6fa8ff", "#5fe0d0", "#d8ff8a"),
	design.Seen:    through("#9580b3", "#b49bd6", "#ffe1f4"),
	// Clay, white, blue and indigo.
	design.Claude:     through("#dd7551", "#f39d76", "#ffd4ba"),
	design.OpenAI:     through("#9b9ba2", "#cdcdd3", "#ffffff"),
	design.Google:     through("#4f8af6", "#82b2ff", "#c6deff"),
	design.OpenRouter: through("#8082fa", "#a6a8ff", "#d8d9ff"),
}

func (Design) Name() string { return "ribbon" }

func (Design) Palette() design.Palette {
	pal := design.Palette{
		Ground: ground, Panel: panel, Foot: design.Mix(panel, ground, .6),
		Ink: ink, Idle: idle, Soft: soft, Faint: design.Mix(dim, soft, .3),
		Link: design.Mix(design.Hex("#6f8cff"), ink, .3), Good: green,
		Pick: ink, OnPick: ground, Button: button,
		Main: mint, Own: rose,
		Warn: orange, Bad: coral, OnLevel: ground, WarnText: orange, BadText: pale,
	}
	for k, r := range ramps {
		pal.Kinds[k] = r.at(.65)
	}
	return pal
}

// said is the color of text that says how something is.
func said(l design.Level, calm design.RGB) design.RGB {
	switch l {
	case design.Warn:
		return orange
	case design.Bad:
		return pale
	}
	return calm
}

// alarm is the ramp of something that's as bad as that.
func alarm(l design.Level, calm *ramp) *ramp {
	switch l {
	case design.Warn:
		return amber
	case design.Bad:
		return hot
	}
	return calm
}

// margin is the room on both sides of a page.
const margin = 2

// --- what it's made of ---

// word is something that stands in a heading's tail, from a column on. Its
// ink is the tail's, unless it has one of its own.
type word struct {
	x   int
	s   string
	ink *design.RGB
}

// head is the heading everything starts with: a label on the start of the
// ramp, and hatching that fades on the way to the right. Words stand in the
// hatching, over what they name; those that don't fit are left out. It
// returns where the label ended.
func head(p *design.Pen, x, y, w int, title string, f *ramp, words ...word) int {
	return headed(p, x, y, w, title, f, idle, words...)
}

func headed(p *design.Pen, x, y, w int, title string, f *ramp, say design.RGB, words ...word) int {
	if w < 3 {
		return x
	}
	at := func(i int) float64 { return float64(i) / float64(w) }
	title = design.Fit(title, w-2)
	n := 0
	if title != "" {
		n = design.Width(title) + 2
		for i := range n {
			p.Rect(x+i, y, 1, 1, f.at(at(i)))
		}
		p.Text(x+1, y, title, ground, true)
		n++
	}
	end := x + n - 1
	taken := make([]bool, w)
	free := n
	for _, a := range words {
		i := a.x - x
		if a.s == "" || i < free || i+design.Width(a.s) > w {
			continue
		}
		color := say
		if a.ink != nil {
			color = *a.ink
		}
		p.Text(a.x, y, a.s, color, false)
		free = i + design.Width(a.s) + 1
		for k := max(i-1, 0); k < min(free, w); k++ {
			taken[k] = true
		}
	}
	for i := n; i < w; i++ {
		if !taken[i] {
			p.Text(x+i, y, "╱", design.Mix(ground, f.at(at(i)), .75-.5*float64(i-n)/float64(w-n)), false)
		}
	}
	return end
}

// ending is a word that ends where a heading x and w does, if it leaves
// some of the hatching.
func ending(x, w int, title, s string) word {
	if design.Width(title)+design.Width(s)+6 > w {
		return word{}
	}
	return word{x: x + w - design.Width(s), s: s}
}

// lit is the glow behind what's selected.
func lit(p *design.Pen, x, y, w, h int) { fill(p, x, y, w, h, glow) }

// lightest is where the glow leaves text the least contrast.
var lightest = slices.MinFunc(glow[:], func(a, b design.RGB) int {
	return cmp.Compare(design.Contrast(ink, a), design.Contrast(ink, b))
})

// onGlow is a color as text on it, where it stays the color it is.
func onGlow(c design.RGB) design.RGB { return design.Readable(c, lightest) }

func fill(p *design.Pen, x, y, w, h int, f *ramp) {
	for i := range w {
		p.Rect(x+i, y, 1, h, f.at(float64(i)/float64(max(w, 1))))
	}
}

// label is a word that's filled in.
func label(p *design.Pen, x, y int, s string, back design.RGB) {
	p.Rect(x, y, design.Width(s)+2, 1, back)
	p.Text(x+1, y, s, ground, true)
}

// inSteps is a part in steps too small to see. Colors go by it: without
// them everything would be drawn again for each frame in which it grows.
func inSteps(part float64) float64 { return math.Round(design.Clamp(part)*12) / 12 }

// shine is the color of a figure: brighter for more.
func shine(f *ramp, part float64) design.RGB { return f.at(.3 + .7*inSteps(part)) }

// filled is how many of w pips an amount takes: at least one, if it isn't
// nothing.
func filled(part float64, w int) int {
	if part <= 0 || w < 1 {
		return 0
	}
	return max(int(design.Clamp(part)*float64(w)+.5), 1)
}

// pips are a bar: a row of w, of which as many are lit as it's a part.
func pips(p *design.Pen, x, y, w int, part float64, f *ramp) {
	n := filled(part, w)
	for i := range n {
		p.Text(x+i, y, "▰", f.at(float64(i)/float64(w)), false)
	}
	if n < w {
		p.Text(x+n, y, strings.Repeat("▰", w-n), off, false)
	}
}

// --- the pages ---

func (Design) Nav(p *design.Pen, y int, s *design.Screen) {
	if p.Phone {
		phoneNav(p, y, s)
		return
	}
	fill(p, 0, y, p.W, 1, night)
	// The block behind the page you're on takes a column of the next one's
	// space, so that all ten fit.
	pad, apart := 2, 1
	if p.W < 100 {
		pad = 1
	}
	x := 0
	for _, pg := range s.Pages {
		w := design.Width(pg.Name) + 2*pad
		color := idle
		if pg.On {
			p.Rect(x, y, w, 1, ink)
			color = ground
		}
		p.Text(x+pad, y, pg.Name, color, pg.On)
		p.Tap(x, y, w-apart, 1, design.Go, pg.ID)
		x += w - apart
	}
	room := p.W - x - 4
	if where := s.Host + "  " + s.Clock; design.Width(where) <= room {
		p.Right(p.W-2, y, where, idle, false)
	} else if design.Width(s.Clock) <= room {
		p.Right(p.W-2, y, s.Clock, idle, false)
	}
}

// phoneNav is a tab a page, and the menu as one more, always called Other.
// They share the width out evenly, whatever is open or lit, so that nothing
// moves.
func phoneNav(p *design.Pen, y int, s *design.Screen) {
	type tab struct {
		name string
		on   bool
		do   design.Do
		id   string
	}
	var tabs []tab
	menu := tab{name: "Other", on: s.Menu, do: design.OpenMenu}
	for _, pg := range s.Pages {
		if pg.Main {
			tabs = append(tabs, tab{pg.Name, pg.On && !s.Menu, design.Go, pg.ID})
			continue
		}
		menu.on = menu.on || pg.On
	}
	tabs = append(tabs, menu)
	left := p.W
	for _, t := range tabs {
		left -= design.Width(t.name)
	}
	// Each needs a column apart from the next; the longest name gives it.
	for left < len(tabs) {
		long := 0
		for i, t := range tabs {
			if design.Width(t.name) > design.Width(tabs[long].name) {
				long = i
			}
		}
		n := design.Width(tabs[long].name)
		if n < 3 {
			break
		}
		tabs[long].name = design.Fit(tabs[long].name, n-1)
		left++
	}
	const h = 3
	fill(p, 0, y, p.W, h, night)
	x := 0
	for i, t := range tabs {
		pad := max(left, 0) / (len(tabs) - i)
		left -= pad
		w := design.Width(t.name) + pad
		color := idle
		if t.on {
			p.Rect(x, y, w, h, ink)
			color = ground
		}
		p.Text(x+pad/2, y+1, t.name, color, true)
		p.Tap(x, y, w, h, t.do, t.id)
		x += w
	}
}

func (Design) Menu(p *design.Pen, y, end int, s *design.Screen) {
	x := 2
	for i, r := range []rune(design.Fit(s.Host, p.W-12)) {
		x = p.Text(x, y, string(r), pink.at(float64(i)/float64(max(len(s.Host), 1))), true)
	}
	p.Right(p.W-2, y, s.Clock, soft, false)
	y += 2
	var rest []design.Page
	for _, pg := range s.Pages {
		if !pg.Main {
			rest = append(rest, pg)
		}
	}
	// A row each, only tall enough for a thumb.
	h := min((end-y)/len(rest), 4)
	for i, pg := range rest {
		top := y + i*h
		say := soft
		if pg.ID == s.MenuPage {
			lit(p, 0, top, p.W, h)
			say = ink
		}
		row := top + max(h-2, 0)/2
		p.Right(p.W-2, row, pg.Figure, ink, true)
		at := p.Text(2, row, pg.Name, ink, true)
		if h >= 2 {
			p.Text(2, row+1, design.Fit(pg.Say, p.W-4), say, false)
		} else {
			p.Text(at+2, row, design.Fit(pg.Say, p.W-at-design.Width(pg.Figure)-6), say, false)
		}
		p.Tap(0, top, p.W, h, design.Go, pg.ID)
	}
}

// --- what every page has ---

func (Design) Title(p *design.Pen, y int, say design.Note, m design.Moment) int {
	if m.Live {
		room := p.W - 2*margin
		if m.Range != "" {
			w := design.Width(m.Range)
			p.Right(p.W-margin, y, m.Range, soft, false)
			p.Tap(p.W-margin-1-w, y, w+3, 1, design.Range, "")
			if room -= w + 2; say.Text == "" {
				return y + 1
			}
		}
		for _, line := range design.Wrap(say.Text, room) {
			p.Text(margin, y, line, said(say.Level, ink), true)
			y++
		}
		return y
	}
	x := p.Text(margin, y, "At "+m.When, ink, true) + 2
	back := "esc back to now"
	if p.Phone {
		back = "now ✕"
	}
	w := design.Width(back)
	p.Text(x, y, design.Fit(m.Event.Text, p.W-x-w-4), said(m.Event.Level, idle), false)
	p.Right(p.W-margin, y, back, soft, false)
	p.Tap(p.W-margin-1-w, y, w+3, 1, design.Now, "")
	return y + 1
}

// --- charts ---

func (Design) Charts(p *design.Pen, y int, list []design.Chart, m design.Moment) int {
	w := p.W - 2*margin
	if p.Phone {
		h := 4
		if len(list) > 2 {
			h = 3
		}
		last := lastTimed(list)
		for i, c := range list {
			y = chart(p, margin, y, w, h, &c, m, i == last)
			if len(c.Parts) > 0 && i < len(list)-1 {
				y++
			}
		}
		return y
	}
	const gap = 4
	// The first page: the first is the one looked at most, and the others
	// are beside it under each other.
	if len(list) == 4 && len(list[0].Parts) == 0 {
		left := w * 6 / 10
		big, small := 13, 4
		if p.Short {
			big, small = 5, 1
		}
		end := chart(p, margin, y, left, big, &list[0], m, true)
		at := y
		for i, c := range list[1:] {
			x, wide := margin+left+gap, w-left-gap
			at = chart(p, x, at, wide, small, &c, m, i == 2 && p.Short)
		}
		return max(end, at)
	}
	// Otherwise two beside each other. Where one is a list of parts, the
	// other gets more of the width.
	h := 8
	if p.Short || len(list) == 1 && list[0].Errors != nil {
		h = 4
	}
	for len(list) > 0 {
		row := list[:min(len(list), 2)]
		list = list[len(row):]
		if len(row) == 1 {
			y = chart(p, margin, y, w, h, &row[0], m, true)
		} else {
			left := (w - gap) / 2
			tall := h
			if n := len(row[1].Parts); n > 0 {
				tall = max(h, n-1)
				if len(row[0].Parts) == 0 {
					left = w * 62 / 100
				}
			}
			a := chart(p, margin, y, left, tall, &row[0], m, true)
			b := chart(p, margin+left+gap, y, w-left-gap, tall, &row[1], m, true)
			y = max(a, b)
		}
		if len(list) > 0 {
			y++
		}
	}
	return y
}

// lastTimed is the last chart that's of a time.
func lastTimed(list []design.Chart) int {
	last := 0
	for i, c := range list {
		if len(c.Parts) == 0 {
			last = i
		}
	}
	return last
}

// chart is a heading with h rows of a chart right under it, on the ground.
// With times it's a row taller, for those, and where there are none the
// chart has it: so it's as tall whatever it shows.
func chart(p *design.Pen, x, y, w, h int, c *design.Chart, m design.Moment, times bool) int {
	f := ramps[c.Kind]
	figure := c.Figure + c.Unit
	if c.Unit != "" && c.Unit[0] >= 'a' && c.Unit[0] <= 'z' {
		figure = c.Figure + " " + c.Unit // a word, like "errors"
	}
	note := c.Note
	if note != "" && figure != "" {
		note = ", " + note
	}
	key := ""
	if c.Page != "" {
		key = c.Key
		if p.Phone {
			key = "›"
		}
	}
	name := design.Fit(c.Name, w-2)
	room := w - design.Width(name) - design.Width(key) - 8
	if design.Width(figure+note) > room || w <= 44 && len(c.Parts) == 0 {
		note = ""
	}
	end := head(p, x, y, w, name, alarm(c.Level, f), word{x: x + design.Width(name) + 3, s: key}, ending(x, w, name, figure+note))
	if at := x + w - design.Width(figure+note); figure != "" && at > end {
		// The reading is what's looked for, so it stands out of its line.
		p.Text(at, y, figure, said(c.Level, ink), true)
	}
	if c.Page != "" {
		p.Tap(x, y, w, 1, design.Go, c.Page)
	}
	y++
	if len(c.Parts) > 0 {
		return parts(p, x, y, w, c)
	}
	foot := 0
	if times {
		if h++; len(c.Ticks) > 0 || !m.Live {
			h, foot = h-1, 1
		}
	}
	plot(p, x, y, w, h, c, m)
	if foot > 0 {
		hours(p, x, y+h, w, c, m)
	}
	if !m.Fixed {
		p.Timeline(x, y, w, h+foot, c)
	}
	return y + h + foot
}

// plot is a filled area: its color is how high it is, and a column gets
// stronger towards its top.
func plot(p *design.Pen, x, y, w, h int, c *design.Chart, m design.Moment) {
	f := ramps[c.Kind]
	p.Area(x, y, w, h, c.Columns(w), func(at, top float64, _ design.RGB, _ int) design.RGB {
		color := f.at(at)
		switch {
		case c.Bad > 0 && top >= c.Bad:
			color = coral
		case c.Warn > 0 && top >= c.Warn:
			color = orange
		}
		return design.Mix(ground, color, .45+.55*at/max(top, .01))
	})
	if c.Errors != nil {
		p.Area(x, y, w, h, c.Trouble(w), func(_, _ float64, _ design.RGB, _ int) design.RGB { return coral })
	}
	if !m.Live {
		p.Tint(x+c.Col(m.At, w), y, 1, h, ink, .65)
	}
}

// hours are the times under a chart, and away from now the one it's about.
func hours(p *design.Pen, x, y, w int, c *design.Chart, m design.Moment) {
	// The moment has its place, and no other time stands in it or against it.
	from, to := 0, 0
	if !m.Live {
		n := min(design.Width(m.When)+2, w)
		from = min(max(c.Col(m.At, w)-n/2, 0), w-n)
		to = from + n
		label(p, x+from, y, m.When, ink)
	}
	// Every one, every other one or every fourth, as there's room.
	every := 1
	for every < 4 && len(c.Ticks) > 1 && (c.Ticks[1].At-c.Ticks[0].At)*float64(w*every) < 7 {
		every *= 2
	}
	for i := 0; i < len(c.Ticks); i += every {
		t := c.Ticks[i]
		n := design.Width(t.Text)
		if at := c.Col(t.At, w) - n/2; at > 0 && at+n < w && (at > to || at+n < from) {
			p.Text(x+at, y, t.Text, dim, false)
		}
	}
}

// parts is a chart of what something is made of: a row of pips for each,
// all from the same column to the same column.
func parts(p *design.Pen, x, y, w int, c *design.Chart) int {
	nameW, valueW := 0, 0
	for _, a := range c.Parts {
		nameW, valueW = max(nameW, design.Width(a.Name)), max(valueW, design.Width(a.Value))
	}
	nameW = min(nameW, w/3)
	for _, a := range c.Parts {
		f := alarm(a.Level, ramps[c.Kind])
		p.Text(x, y, design.Fit(a.Name, nameW), soft, false)
		pips(p, x+nameW+1, y, w-nameW-valueW-2, a.Part, f)
		p.Right(x+w, y, a.Value, said(a.Level, shine(f, a.Part)), true)
		y++
	}
	return y
}

func (Design) Inside(p *design.Pen, y, rows int, list []design.Chart, m design.Moment) int {
	in := 0
	if p.Phone {
		in = margin // as on a page
		if y == 0 {
			y, rows = 1, rows-1 // apart from the strip
		}
	}
	h := min(max((rows-1)/len(list), 3), 7)
	last := lastTimed(list)
	for i, c := range list {
		y = chart(p, in, y, p.W-2*in, h-1, &c, m, i == last)
	}
	return y
}

// Figures start with a ribbon each, like everything else. One's hatching goes
// on to where the next one starts.
func (Design) Figures(p *design.Pen, x, y, w, h int, list []design.Chart) {
	in := p.Margin()
	for i := range list {
		c := &list[i]
		at, wide := design.TileSpan(w, len(list), i)
		// The name in the ribbon is over the figure, so the ribbon starts a
		// column before it.
		from, long := x+at+in-1, wide-1
		if i == len(list)-1 {
			long = wide - 2*in + 2
		}
		note := word{}
		if len(list) == 1 {
			note = ending(from, long, c.Name, c.Note)
		}
		head(p, from, y+1, long, c.Name, alarm(c.Level, ramps[c.Kind]), note)
		top := y
		if h == 6 {
			top++ // apart from the ribbon: here nothing is filled under it
		}
		p.Reading(x+at, top, wide, h, c, said(c.Level, ink))
	}
}

// --- details ---

func (Design) Heading(p *design.Pen, y int, title string) int {
	head(p, 0, y, p.W, title, pink)
	return y + 1
}

func (Design) Strip(p *design.Pen, x, y, w, h int, l design.Level, of *design.Section) design.RGB {
	calm := pink
	if c, ok := of.Color(own); ok {
		calm = tails[c]
	}
	fill(p, x, y, w, h, alarm(l, calm))
	return ground
}

// Word is a label cut out of the ribbon: a color is lost on its pink.
func (Design) Word(p *design.Pen, x, y int, s string, color design.RGB) int {
	w := design.Width(s) + 2
	p.Rect(x, y, w, 1, ground)
	p.Text(x+1, y, s, design.Readable(color, ground), true)
	return x + w
}

// --- actions ---

// Act is a ribbon that runs along the night as far as it is, where its color
// goes on as hatching.
func (Design) Act(p *design.Pen, x, y, w, h int, s design.Stage, l design.Level, part float64) (ink_, quiet design.RGB) {
	if s == design.Over {
		fill(p, x, y, w, h, alarm(l, fresh))
		return ground, ground
	}
	fill(p, x, y, w, h, night)
	if s == design.Asking {
		return ink, idle
	}
	n := filled(part, w)
	at := func(i int) float64 { return float64(i) / float64(w) }
	for i := range n {
		p.Rect(x+i, y, 1, h, run.at(at(i)))
	}
	const tail = 8
	for i := n; i < min(n+tail, w); i++ {
		color := design.Mix(night.at(at(i)), pink.at(at(i)), .6*float64(n+tail-i)/tail)
		for j := range h {
			p.Text(x+i, y+j, "╱", color, false)
		}
	}
	return ink, white
}

// Step is a ribbon a step: the one it's on in full color.
func (Design) Step(p *design.Pen, x, y, w, h, label, i int, s design.StepState) (mark, ink_, quiet design.RGB) {
	f, dark := next, .2
	mark, ink_, quiet = idle, idle, design.Mix(soft, idle, .4)
	switch s {
	case design.Done:
		f, dark, mark, ink_, quiet = past, .14, mint, ink, white
	case design.Running:
		f, dark, mark, ink_, quiet = pink, .1, ground, ground, ground
	case design.Failed:
		f, dark, mark, ink_, quiet = hot, .1, ground, ground, ground
	}
	fill(p, x, y, w, h, f)
	for i := range label {
		p.Rect(x+i, y, 1, h, design.Mix(f.at(float64(i)/float64(w)), ground, dark))
	}
	return mark, ink_, quiet
}

// --- the log ---

// LogLine is quiet. Only a warning or a problem has color: the name of what
// wrote it is filled in.
func (Design) LogLine(p *design.Pen, y, rows int, l *design.LogLine, on bool) (int, design.RGB) {
	from, who, pad := 12, 9, 1
	if p.Phone {
		from, who, pad = 8, 7, 0
	} else if p.W >= 120 {
		who = 15
	}
	when, source, text := dim, soft, ink
	if l.Level == design.Bad {
		text = design.Hex("#ffc1b8")
	}
	if on {
		lit(p, 0, y, p.W, rows)
		when, source, text = ink, ink, onGlow(said(l.Level, ink))
	}
	p.Text(margin, y, l.When, when, false)
	if l.Who == "" {
		return from, text
	}
	name := design.Fit(l.Who, who)
	if l.Level != design.Calm {
		back := orange
		if l.Level == design.Bad {
			back = coral
		}
		p.Rect(from-pad, y, design.Width(name)+2*pad, 1, back)
		p.Text(from, y, name, ground, true)
	} else {
		p.Text(from, y, name, source, false)
	}
	return from + who + 1 + pad, text
}
