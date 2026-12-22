package ribbon

import (
	"fmt"
	"slices"
	"strings"

	"github.com/aloglu/opsie/internal/design"
)

// --- Overview ---

// Needs are a row each under a heading in the color of the worst of them.
func (Design) Needs(p *design.Pen, y int, list []design.Need) int {
	const x = margin
	w := p.W - 2*margin
	worst := design.Warn
	nameW, sayW := 0, 0
	for _, n := range list {
		worst = max(worst, n.Level)
		nameW, sayW = max(nameW, design.Width(n.Name)), max(sayW, design.Width(n.Say))
	}
	nameW = min(nameW, w/2)
	head(p, x, y, w, "Needs attention", alarm(worst, hot), ending(x, w, "Needs attention", fmt.Sprint(len(list))))
	y++
	inset := 1
	if p.Phone {
		inset = 0
	}
	for _, n := range list {
		h := 1
		var called, say []string
		if p.Phone {
			called, say = n.Lines(w - 2)
			h = len(called) + len(say)
		}
		color := orange
		if n.Level == design.Bad {
			color = coral
		}
		name, more := color, soft
		on := p.Item(n.ID, 0, y, p.W, h)
		if on {
			picked(p, y, h)
			name, more = onGlow(said(n.Level, ink)), ink
		}
		p.Text(x+inset, y, "●", color, false)
		at := x + inset + 2
		end := p.W - margin
		if p.Phone {
			for i, l := range called {
				p.Text(at, y+i, l, name, true)
			}
			for i, l := range say {
				p.Text(at, y+len(called)+i, l, ink, false)
			}
			y += h
			continue
		}
		const open = "⏎ open"
		end -= design.Width(open) + 3
		if on {
			p.Right(p.W-margin-1, y, open, ink, true)
		}
		p.Text(at, y, design.Fit(n.Name, nameW), name, true)
		at += nameW + 2
		p.Text(at, y, design.Fit(n.Say, end-at), ink, on)
		// More about it is in a column of its own, if there's room.
		if at += sayW + 3; end-at >= 12 {
			p.Text(at, y, design.Fit(n.More, end-at), more, false)
		}
		y += h
	}
	return y
}

// picked is the glow behind a row of the page. On a phone it goes a column
// further, as nothing is inset there.
func picked(p *design.Pen, y, h int) {
	x, w := margin, p.W-2*margin
	if p.Phone {
		x, w = x-1, w+2
	}
	lit(p, x, y, w, h)
}

// Below are sections beside each other, as many as fit: the rankings, what
// happened, and in the columns that are left in the last row what's worth
// knowing.
func (Design) Below(p *design.Pen, y int, o *design.Overview) int {
	const least, gap = 38, 3
	w := p.W - 2*margin
	n := len(o.Behind) + 1
	fit := 1
	if !p.Phone {
		fit = (w + gap) / (least + gap)
	}
	cols, rest := design.Sections(n, fit, len(o.Also) > 0)
	span := func(i, k int) (x, wide int) {
		x = i * (w + gap) / cols
		return margin + x, (i+k)*(w+gap)/cols - gap - x
	}
	low := y
	for i := range n {
		if i > 0 && i%cols == 0 {
			y = low
		}
		x, wide := span(i%cols, 1)
		if i < len(o.Behind) {
			low = max(low, ranking(p, x, y+1, wide, o.Behind[i], o))
		} else {
			low = max(low, events(p, x, y+1, wide, o))
		}
	}
	if len(o.Also) == 0 {
		return low
	}
	first := cols - rest
	if first == 0 {
		y = low
	}
	x, wide := span(first, rest)
	head(p, x, y+1, wide, "Worth knowing", ramps[design.Network])
	each := (len(o.Also) + rest - 1) / rest
	for i, r := range o.Also {
		x, w := span(first+i/each, 1)
		row := y + 2 + i%each
		name, say := said(r.Level, ink), soft
		on := p.Item(r.ID, x, row, w, 1)
		if on {
			lit(p, x, row, w, 1)
			name, say = onGlow(name), ink
		}
		// The name comes first, and what's said gets the room it leaves.
		said := design.Fit(r.Say, max(w-design.Width(r.Name)-4, w/3))
		p.Text(x+1, row, design.Fit(r.Name, w-design.Width(said)-4), name, on)
		p.Right(x+w-1, row, said, say, false)
	}
	return max(low, y+2+each) + 1
}

func ranking(p *design.Pen, x, y, w int, r design.Ranking, o *design.Overview) int {
	title := r.Title
	if !o.Moment.Live {
		title += " at " + o.Moment.When
	}
	head(p, x, y, w, title, ramps[r.Kind])
	y++
	if len(r.Rows) == 0 {
		return p.Wrapped(x+1, y, w-2, r.Empty, soft)
	}
	nameW, figure := min(17, w*2/5), least
	for _, s := range r.Rows {
		figure = max(figure, design.Width(s.Value))
	}
	for _, s := range r.Rows {
		on := p.Item(s.ID, x, y, w, 1)
		name := said(s.Level, ink)
		if on {
			lit(p, x, y, w, 1)
			name = onGlow(name)
		}
		p.Text(x+1, y, design.Fit(s.Name, nameW-2), name, true)
		amount(p, x+nameW, y, w-nameW, figure, 0, 1, &design.Amount{Kind: r.Kind, Value: s.Value, Part: s.Part}, on)
		y++
	}
	return y
}

func events(p *design.Pen, x, y, w int, o *design.Overview) int {
	head(p, x, y, w, o.Lately, pink)
	y++
	if len(o.Events) == 0 {
		return p.Wrapped(x+1, y, w-2, "Nothing happened.", soft)
	}
	at := 1 + o.EventsAt()
	for _, e := range o.Events {
		when, say := soft, said(e.Level, idle)
		on := p.Item(e.ID, x, y, w, 1)
		switch {
		case on:
			lit(p, x, y, w, 1)
			when, say = ink, onGlow(said(e.Level, ink))
		case e.Here:
			p.Rect(x, y, w, 1, button)
			when, say = ink, said(e.Level, ink)
		}
		p.Text(x+1, y, e.When, when, false)
		p.Text(x+at, y, design.Fit(e.Say, w-at-1), say, on || e.Here)
		y++
	}
	return y
}

// --- tiles ---

// own are the colors an app can get: round the whole circle, light enough to
// be text and to be written on, but none that could be taken for a warning
// or a problem.
var own = func() (out []design.RGB) {
	tones := [3][2]float64{{.69, .14}, {.82, .1}, {.75, .15}}
	for i := range 108 {
		t := tones[i%3]
		c := design.LCH(t[0], t[1], float64(i)*360/108)
		if design.Apart(c, orange) > .1 && design.Apart(c, coral) > .1 && design.Contrast(c, ground) >= 5 {
			out = append(out, c)
		}
	}
	return out
}()

// tails are the ramps of those: each to a lighter one of its own.
var tails = func() map[design.RGB]*ramp {
	out := map[design.RGB]*ramp{}
	for _, c := range append(slices.Clone(own), soft) {
		var r ramp
		for i := range r {
			r[i] = design.Mix(c, ink, .45*float64(i)/float64(len(r)-1))
		}
		out[c] = &r
	}
	return out
}()

// TileWidth is the page's: each app is a ribbon of its own, in a list.
func (Design) TileWidth(w int, _ []design.Tile) int { return w }

// longestRate is the widest a speed gets.
const longestRate = "↓ 1023K/s"

// Tiles are ribbons under each other: a band in the app's own color that
// runs out behind its name, and what it uses in pips of the same color.
func (Design) Tiles(p *design.Pen, y int, title string, rows [][]design.Tile) int {
	var list []design.Tile
	for _, r := range rows {
		list = append(list, r...)
	}
	var names []string
	longest, state := 0, len("up 999d")
	// The figures are named over their columns, by what the first that has
	// them calls them.
	var of, facts string
	for _, t := range list {
		if !t.Sum {
			names = append(names, t.Name)
		}
		longest = max(longest, design.Width(t.Name))
		state = max(state, design.Width(shorter(t.State)))
		if of == "" && t.Figure != "" {
			of = t.Of
			if len(t.Facts) > 0 {
				facts = t.Facts[0].Name
			}
		}
	}
	colors := design.Distinct(names, own)

	const figure, rate = least, len("1023K/s") + 4
	c := ribbon{band: min(max(longest+8, 18), 30), rows: 1, end: p.W - margin}
	if p.W < wide {
		// Under the name, where the band leaves no room beside it.
		c.rows, c.band = 2, p.W-2*margin
		c.main, c.net = margin+figure, c.end-2*rate+2
		switch {
		case p.W < 40:
			c.net = c.end - rate + 1 // only what comes in
		case p.W >= 60:
			c.main += 6 // so its name is beside the title
		}
		// Both have pips where there's room, or else the first.
		if c.pips = (c.net - c.main - figure - 7) / 2; c.pips < 4 {
			c.pips, c.short = c.net-c.main-figure-3, true
		}
	} else {
		c.state = c.end - min(state, 16)
		c.net = c.state - 2*rate - 1
		c.main = margin + c.band + 2 + figure
		c.pips = (c.net - c.main - figure - 7) / 2
	}
	c.also = c.main + 2 + c.pips + 3 + figure
	if c.short {
		c.also = c.net - 2
	}

	head(p, margin, y, p.W-2*margin, title, pink, word{x: c.main - design.Width(of), s: of}, word{x: c.also - design.Width(facts), s: facts})
	y++
	for i := range list {
		t := &list[i]
		f := tails[soft]
		if !t.Sum {
			f = tails[colors[t.Name]]
		}
		on := p.Item(t.ID, 0, y, p.W, c.rows)
		if on {
			picked(p, y, c.rows)
		}
		c.draw(p, y, t, f, on)
		y += c.rows
	}
	return y
}

// ribbon is where the parts of an app's ribbon are: how wide its band is, and
// where its two figures end, which have pips after them. The speeds start at
// net, and how it is at state, or at the end of the first row of two.
type ribbon struct {
	band, rows, main, also, pips, net, state, end int
	// short is for a phone: only the CPU has pips.
	short bool
}

func (c ribbon) draw(p *design.Pen, y int, t *design.Tile, f *ramp, on bool) {
	quiet := idle
	if on {
		quiet = ink
	}
	// How it is.
	state := shorter(t.State)
	if c.rows == 2 {
		state = t.State
	}
	if t.Now != nil {
		if state = t.Now.Title + " " + t.Now.Say; c.rows == 2 && p.W < 40 {
			state = t.Now.Title
		}
	}
	state = design.Fit(state, 18)
	at := c.state
	if c.rows == 2 {
		at = c.end - design.Width(state)
	}
	// The band: solid behind the name, and then it runs out. A problem is in
	// the color of that.
	band := alarm(t.Level, f)
	room := c.band
	if c.rows == 2 {
		room -= design.Width(state) + 1
	}
	name := design.Fit(t.Name, room-2)
	solid := design.Width(name) + 2
	for i := range room {
		color, back := band.at(float64(i)/float64(room)), ground
		if on {
			back = glow.at(float64(margin+i) / float64(p.W))
		}
		if i >= solid {
			left := float64(room-i) / float64(room-solid+1)
			color = design.Mix(back, color, .6*left*left)
		}
		p.Rect(margin+i, y, 1, 1, color)
	}
	p.Text(margin+1, y, name, ground, true)
	switch {
	case t.Now == nil:
		color := said(t.Level, quiet)
		if on {
			color = onGlow(color)
		}
		p.Text(at, y, state, color, t.Level != design.Calm)
	case c.rows == 2:
		ink, _ := Design{}.Act(p, at-1, y, c.end-at+2, 1, t.Now.Stage, t.Now.Level, t.Now.Part)
		p.Text(at, y, state, ink, true)
	default:
		// The speeds make room for it.
		ink, quiet := Design{}.Act(p, c.net-1, y, c.end-c.net+2, 1, t.Now.Stage, t.Now.Level, t.Now.Part)
		end := p.Text(c.net, y, t.Now.Title, ink, true)
		p.Right(c.end, y, design.Fit(t.Now.Say, c.end-end-1), quiet, false)
	}
	if c.rows == 2 {
		y++
	}
	if t.Figure == "" {
		p.Text(c.main-least, y, design.Fit(t.Say, c.end-c.main), quiet, false)
		return
	}
	amount := func(end int, s string, part float64, n int) {
		color := shine(f, part)
		if part <= 0 {
			color = soft
		}
		if on {
			color = onGlow(color)
		}
		p.Right(end, y, s, color, true)
		if n > 1 {
			pips(p, end+1, y, n, part, f)
		}
	}
	also := c.pips
	if c.short {
		also = 0
	}
	amount(c.main, t.Figure+t.Unit, t.Part, c.pips)
	for i, a := range t.Facts {
		if i > 0 && t.Now != nil && c.rows == 1 {
			break
		}
		switch x := c.net + (i-1)*(design.Width(longestRate)+2); {
		case i == 0:
			amount(c.also, a.Value, a.Part, also)
		case x+design.Width(a.Value) <= c.end:
			p.Text(x, y, a.Value, quiet, false)
		}
	}
}

// shorter is how something is in fewer words: "up 19h" says enough of
// "up 19h 47m", and "1 of 2" of "1 of 2 up".
func shorter(state string) string {
	if f := strings.Fields(state); len(f) > 2 && f[0] == "up" {
		return f[0] + " " + f[1]
	}
	return strings.TrimSuffix(state, " up")
}

// --- sections ---

// apart is what's free between two sections beside each other.
const apart = 2

// SectionWidth is the names and the values beside each other, with the room
// to the next one, and its part of the margins.
func (Design) SectionWidth(w int, list []design.Section) int {
	least := 1 + design.SectionNames(list) + 1 + design.SectionSay + apart
	inner := max(w-2*margin+apart, 1)
	return (least*w + inner - 1) / inner
}

// Sections have a heading each in a color of their own, with how things are
// in them at its end.
func (Design) Sections(p *design.Pen, y int, rows [][]design.Section) int {
	at := 1 + design.SectionNames(slices.Concat(rows...)) + 1
	for _, row := range rows {
		most := 0
		for _, s := range row {
			most = max(most, len(s.Lines(false)))
		}
		for j := range row {
			s := &row[j]
			x, w := design.TileSpan(p.W-2*margin+apart, len(row), j)
			x, w = x+margin, w-apart
			on := p.Item(s.ID, x, y, w, 1+most)
			name, calm, back := ink, idle, ground
			if on {
				lit(p, x, y+1, w, most)
				calm, back = ink, lightest
			}
			f := tails[soft]
			if c, ok := s.Color(own); ok {
				f = tails[c]
			}
			head(p, x, y, w, s.Name, f, ending(x, w, s.Name, s.Say))
			p.Settings(x+1, x+max(at, w/2), x+w, y+1, s.Lines(false), name, calm, back, on)
		}
		y += 1 + most + 1
	}
	return y
}

// --- tables ---

// columns are where a table's parts are: how wide each is, with the room
// after it.
type columns struct {
	// dot is where a row starts, text where its name does, and name where
	// that column ends.
	dot, text                     int
	name, main, also, side, about int
	// figure and second are the widest figures of the two amounts, which
	// end under each other; their pips start after that.
	figure, second int
	// measured is whether any row has an amount.
	measured bool
	// sided is whether told rows have their sides in the column for it, and
	// not at the right end.
	sided bool
}

// amounts is how wide the two are together.
func (c columns) amounts() int { return c.main + c.also }

const (
	// least is the room a figure has in any table, so that those of a page
	// are under each other.
	least = 6
	// wide is the width from which a table has room for a column about each
	// row.
	wide = 100
)

// columnsOf shares the width out: first what has to be read, and the pips
// get what's left, up to a length that can be taken in at a glance.
func columnsOf(p *design.Pen, t *design.Table) columns {
	c := columns{dot: margin + 1, text: margin + 3, figure: max(least, design.Width(t.Col(0))), second: max(least, design.Width(t.Col(1)))}
	if p.Phone {
		c.dot, c.text = margin, margin+2
	}
	longest, side, told := 0, 0, 0
	boxes := false
	for _, r := range t.Rows {
		if r.Add {
			continue
		}
		longest = max(longest, r.NameWidth())
		boxes = boxes || r.Box != design.NoBox
		side = max(side, design.Width(r.Side), design.Width(r.Tag.Text)+1)
		if r.Main != nil {
			c.measured = true
			c.figure = max(c.figure, design.Width(r.Main.Value))
		} else {
			told = max(told, design.Width(r.Text))
		}
		if r.Also != nil {
			c.second = max(c.second, design.Width(r.Also.Value))
		}
		if r.Sub != "" && !p.Phone && p.W >= wide {
			c.about = 1
		}
	}
	if p.Phone {
		c.name = min(max(longest+c.text+2, 15), 20)
		if p.W < 40 {
			c.name = min(c.name, p.W/3+3)
		}
		left := p.W - c.name - 1
		c.main = left / 2
		c.also = left - c.main
		return c
	}
	// The tables of a page keep to the same columns, as far as they can.
	c.name = 24
	if p.W >= wide {
		c.name = 26
	}
	longest = max(longest, t.Names)
	most := p.W/4 + 2
	if boxes {
		most = p.W / 2 // what's chosen here are the names
	}
	for c.name < longest+c.text+1 && c.name+6 <= most {
		c.name += 6
	}
	if t.Noted {
		c.name = max(c.name, min(longest+c.text+2, p.W/3))
		c.main, c.about, c.sided = design.NotedText, p.W-c.name-design.NotedText, true
		return c
	}
	if side > 0 {
		c.side = min(max(side, t.Sides, 14)+2, 24)
	}
	left := p.W - c.name - c.side - margin
	if p.W >= wide {
		// Whatever its side says, so that the next table's is under it.
		left = (p.W - c.name - 18) * 55 / 100
	}
	c.main = left / 2
	c.also = left - c.main
	c.sided = c.about > 0 || c.side > 0 && p.W >= wide && told <= left-2
	if c.about > 0 {
		c.about = p.W - c.name - left - c.side
	}
	return c
}

func (Design) Table(p *design.Pen, y int, t *design.Table) int {
	if slices.ContainsFunc(t.Rows, func(r design.Line) bool { return len(r.Limits) > 0 }) {
		return limits(p, y, t)
	}
	c := columnsOf(p, t)
	w := p.W - 2*margin
	alsoX := c.name + c.main
	sideX := c.name + c.amounts()
	aboutX := sideX + c.side

	y++
	if t.Title != "" || t.Note != "" || len(t.Cols) > 0 {
		f := pink
		if !c.measured {
			f = ramps[design.Network]
		}
		var words []word
		for i, x := range []int{c.name + before(t.Col(0), c.figure), alsoX + before(t.Col(1), c.second), sideX} {
			if i < 2 || c.side > 0 {
				words = append(words, word{x: x, s: t.Col(i)})
			}
		}
		note, tint := ending(margin, w, t.Title, t.Note), p.Said(t.Level, t.Fine, idle)
		note.ink = &tint
		head(p, margin, y, w, t.Title, f, append(words, note)...)
		y++
	}
	if len(t.Rows) == 0 {
		return p.Wrapped(margin+1, y, w-2, t.Empty, soft)
	}
	// A setting isn't well or unwell.
	set := slices.ContainsFunc(t.Rows, func(r design.Line) bool { return r.Turns })
	for i := range t.Rows {
		r := &t.Rows[i]
		h := 1
		if r.Sub != "" && c.about == 0 && p.Picked(r.ID) {
			h = 2
		}
		on := p.Item(r.ID, 0, y, p.W, h)
		if on {
			picked(p, y, h)
		}
		if r.Add {
			p.Text(c.dot, y, "+", soft, true)
			p.Text(c.text, y, design.Fit(r.Name, p.W-margin-c.text), ink, true)
			y += h
			continue
		}
		p.Text(c.dot, y, "●", dot(p, r, set), false)
		back := ground
		if on {
			back = lightest
		}
		p.Name(c.text, y, c.name-c.text-1, r, ink, back, true)
		if on && r.Turns {
			turns(p, y, c, r)
		}
		quiet := idle
		if on {
			quiet = ink
		}
		side := func(x, room int) {
			if r.Tag.Text == "" {
				p.Text(x, y, design.Fit(r.Side, room), quiet, false)
				return
			}
			back := mint
			switch r.Tag.Level {
			case design.Warn:
				back = orange
			case design.Bad:
				back = coral
			}
			label(p, x-1, y, design.Fit(r.Tag.Text, room-1), back)
		}
		text := r.Side
		if r.Tag.Text != "" {
			text = r.Tag.Text
		}
		if r.Main == nil {
			say := p.Value(r.Tone, quiet)
			if r.New || r.Fine {
				say = mint
			}
			if on {
				say = onGlow(say)
			}
			// A told row keeps to the columns. Where its table only tells and
			// there's no room for them, its side is at the end.
			room := p.W - margin - c.name
			switch {
			case t.Noted && r.Sub == "":
			case c.sided || c.measured && c.side > 0 && design.Width(r.Text) <= c.amounts()-2:
				room = c.amounts() - 2
				side(sideX, c.side-2)
			case text != "" && design.Width(text) < room/2:
				side(p.W-margin-design.Width(text), design.Width(text)+1)
				room -= design.Width(text) + 3
			}
			p.Text(c.name, y, design.Fit(r.Text, room), say, on && say != ink && r.Tone != design.Unset)
		} else {
			if r.Wide {
				gap := 0
				if r.Turns {
					gap = 2 // for its arrow
				}
				amount(p, c.name, y, c.amounts(), c.figure, gap, 2, r.Main, on)
			} else {
				after := 2
				if p.Phone {
					after = 1
				}
				amount(p, c.name, y, c.main, c.figure, 0, after, r.Main, on)
				amount(p, alsoX, y, c.also, c.second, 0, after, r.Also, on)
			}
			if c.side > 0 {
				side(sideX, c.side-2)
			}
		}
		if c.about > 0 {
			about := soft
			if on {
				about = ink
			}
			p.Text(aboutX, y, design.Fit(r.Sub, p.W-margin-aboutX), about, false)
		}
		if h == 2 {
			p.Text(c.text, y+1, design.Fit(r.Sub, p.W-margin-c.text), ink, false)
		}
		y += h
	}
	return y
}

// dot is the color of how a row is.
func dot(p *design.Pen, r *design.Line, set bool) design.RGB {
	switch {
	case r.Level == design.Bad:
		return coral
	case r.Level == design.Warn:
		return orange
	case r.New:
		return mint
	case r.Fine:
		return green
	case set || r.Main == nil || r.Main.Kind == design.Seen:
		return dim // nothing says that it's well
	}
	return green
}

// turns are the arrows around a value that ← and → change. They're in cells
// that are empty otherwise, and can be tapped.
func turns(p *design.Pen, y int, c columns, r *design.Line) {
	from, to := c.name-2, c.name+design.Width(r.Text)+1
	if r.Main != nil {
		from, to = c.name+before(r.Main.Value, c.figure)-2, c.name+c.figure+1
	}
	if from < c.text+min(design.Width(r.Name), c.name-c.text-1) {
		from++ // a long name leaves one cell
	}
	for _, a := range []struct {
		x    int
		sign string
		goes bool
		do   design.Do
	}{{from, "<", r.Less, design.Less}, {to, ">", r.More, design.More}} {
		color := ink
		if !a.goes {
			color = soft
		}
		p.Text(a.x, y, a.sign, color, a.goes)
		p.Tap(a.x-1, y, 3, 1, a.do, r.ID)
	}
}

// amount draws a figure and the pips that say how much it is, in w columns
// with the room after it. Figures are in a column figure wide and pips start
// under each other, so both can be compared down the list.
func amount(p *design.Pen, x, y, w, figure, gap, after int, a *design.Amount, on bool) {
	if a == nil {
		return
	}
	figure = min(figure, w-after)
	f := ramps[a.Kind]
	color := shine(f, a.Part)
	switch {
	case a.Off:
		color = coral
	case a.Part <= 0 && !on:
		color = soft // nothing to look at
	case a.Part <= 0:
		color = ink
	}
	if on {
		color = onGlow(color)
	}
	value := design.Fit(a.Value, figure)
	p.Text(x+before(value, figure), y, value, color, a.Off || a.Part > 0)
	// One of a cell or two would say nothing.
	if long := w - figure - 1 - gap - after; long > 2 && !a.Off && a.Part > 0 {
		pips(p, x+figure+1+gap, y, long, a.Part, f)
	}
}

// before is the room before a figure in its column. Figures end under each
// other; where they're phrases, like "90% of 5 hours", they start there.
func before(s string, figure int) int {
	if figure > 10 {
		return 0
	}
	return max(figure-design.Width(s), 0)
}

// limits is a table of what has limits: a column for each, with how much of
// it is used, pips for that, and when it starts over. Where the columns
// don't fit, each limit has a row.
func limits(p *design.Pen, y int, t *design.Table) int {
	const figure, gap = 4, 3
	dotX, textX := margin+1, margin+3
	if p.Phone {
		dotX, textX = margin, margin+2
	}
	nameW, capW, tillW, asOf := 0, 0, 0, 0
	for _, r := range t.Rows {
		nameW, asOf = max(nameW, design.Width(r.Name)), max(asOf, design.Width(r.Sub))
		for _, l := range r.Limits {
			capW, tillW = max(capW, design.Width(l.Name)), max(tillW, design.Width(l.Till))
		}
	}
	nameW = min(max(nameW+textX+2, 24), p.W/3)
	least := figure + 1 + 10 + 1 + tillW + gap
	right := p.W - margin
	stacked := p.Phone || nameW+least*len(t.Cols) > right
	// How old it is goes at the end, where that leaves the pips long.
	end := right + gap
	if asOf > 0 && !stacked && nameW+(least+10)*len(t.Cols)+asOf <= right {
		end = right - asOf
	}
	col := func(i int) (x, w int) {
		x = nameW + i*(end-nameW)/len(t.Cols)
		return x, nameW + (i+1)*(end-nameW)/len(t.Cols) - x - gap
	}

	y++
	var words []word
	if !stacked {
		for i, c := range t.Cols {
			x, _ := col(i)
			words = append(words, word{x: x, s: c})
		}
	}
	head(p, margin, y, p.W-2*margin, t.Title, pink, append(words, ending(margin, p.W-2*margin, t.Title, t.Note))...)
	y++
	for i := range t.Rows {
		r := &t.Rows[i]
		h := 1
		if stacked {
			for _, l := range r.Limits {
				if l.Name != "" {
					h++
				}
			}
		}
		say, quiet := idle, soft
		on := p.Item(r.ID, 0, y, p.W, h)
		if on {
			picked(p, y, h)
			say, quiet = ink, ink
		}
		worst := *r
		for _, l := range r.Limits {
			worst.Level = max(worst.Level, l.Level)
		}
		p.Text(dotX, y, "●", dot(p, &worst, len(r.Limits) == 0), false)
		if stacked {
			x := p.Text(textX, y, design.Fit(r.Name, right-textX), ink, true) + 2
			if len(r.Limits) == 0 {
				p.Text(x, y, design.Fit(r.Text, right-x), say, false)
			} else if x+design.Width(r.Sub) <= right {
				p.Right(right, y, r.Sub, quiet, false)
			}
			row := y + 1
			for _, l := range r.Limits {
				if l.Name == "" {
					continue
				}
				p.Text(textX, row, l.Name, say, false)
				meter(p, textX+capW+2, row, right-textX-capW-2, figure, tillW, l, on)
				row++
			}
			y += h
			continue
		}
		p.Text(textX, y, design.Fit(r.Name, nameW-textX-1), ink, true)
		if len(r.Limits) == 0 {
			p.Text(nameW, y, design.Fit(r.Text, right-nameW), say, false)
		}
		for j, l := range r.Limits {
			if x, w := col(j); l.Name != "" {
				meter(p, x, y, w, figure, tillW, l, on)
			}
		}
		if end < right {
			p.Right(right, y, r.Sub, quiet, false)
		}
		y++
	}
	return y
}

// meter is one limit, in w columns.
func meter(p *design.Pen, x, y, w, figure, tillW int, l design.Limit, on bool) {
	f := alarm(l.Level, ramps[l.Kind])
	color, quiet := said(l.Level, shine(f, l.Part)), soft
	if on {
		color, quiet = onGlow(color), ink
	}
	p.Right(x+figure, y, l.Value, color, true)
	pips(p, x+figure+1, y, max(w-figure-1-1-tillW, 0), l.Part, f)
	p.Text(x+w-tillW, y, l.Till, quiet, false)
}
