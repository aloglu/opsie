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
	head(p, x, y, w, "Needs you", alarm(worst, hot), ending(x, w, "Needs you", fmt.Sprint(len(list))))
	y++
	inset, h := 1, 1
	if p.Phone {
		inset, h = 0, 2
	}
	for _, n := range list {
		color := orange
		if n.Level == design.Bad {
			color = coral
		}
		name, more := color, soft
		on := p.Item(n.ID, 0, y, p.W, h)
		if on {
			picked(p, y, h)
			name, more = ink, ink
		}
		p.Text(x+inset, y, "●", color, false)
		at := x + inset + 2
		end := p.W - margin
		if p.Phone {
			say := n.Say
			if n.More != "" {
				say += " · " + n.More
			}
			p.Text(at, y, design.Fit(n.Name, end-at), name, true)
			p.Text(at, y+1, design.Fit(say, end-at), ink, false)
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
			name, say = ink, ink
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
			name = ink
		}
		p.Text(x+1, y, design.Fit(s.Name, nameW-2), name, true)
		amount(p, x+nameW, y, w-nameW, figure, 0, 1, &design.Amount{Kind: r.Kind, Value: s.Value, Part: s.Part}, on)
		y++
	}
	return y
}

func events(p *design.Pen, x, y, w int, o *design.Overview) int {
	head(p, x, y, w, "Last 24 hours", pink)
	y++
	if len(o.Events) == 0 {
		return p.Wrapped(x+1, y, w-2, "Nothing happened.", soft)
	}
	for _, e := range o.Events {
		when, say := soft, said(e.Level, idle)
		on := p.Item(e.ID, x, y, w, 1)
		switch {
		case on:
			lit(p, x, y, w, 1)
			when, say = ink, ink
		case e.Here:
			p.Rect(x, y, w, 1, button)
			when, say = ink, said(e.Level, ink)
		}
		p.Text(x+1, y, e.When, when, false)
		p.Text(x+8, y, design.Fit(e.Say, w-9), say, on || e.Here)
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

// gutter is the room between tiles. A phone has none to spare.
func gutter(w int) int {
	if design.IsPhone(w) {
		return 1
	}
	return 3
}

// Tiles are a small ribbon each, in the app's own color, with its figure and
// what else is measured under it.
func (Design) Tiles(p *design.Pen, y int, rows [][]design.Tile) int {
	var names []string
	for _, row := range rows {
		for _, t := range row {
			if !t.Sum {
				names = append(names, t.Name)
			}
		}
	}
	colors := design.Distinct(names, own)
	const h = 4
	// What a figure and a fact are of is said on all tiles or on none,
	// whatever their values are now and whichever is a column narrower.
	told, named := true, true
	for _, row := range rows {
		for i, t := range row {
			_, w := inner(p.W, len(row), i)
			told = told && figureWidth(w)-design.BigWidth(fullFigure) > design.Width(t.Of)
			for _, f := range t.Facts {
				named = named && (f.Name == "" || design.Width(longestAmount)+1+design.Width(f.Name) <= w-figureWidth(w))
			}
		}
	}
	for j, row := range rows {
		if j > 0 {
			y++
		}
		for i, t := range row {
			color := colors[t.Name]
			if t.Sum {
				color = soft
			}
			x, w := inner(p.W, len(row), i)
			tx, tw := design.TileSpan(p.W, len(row), i)
			on := p.Item(t.ID, tx, y, tw, h)
			tile(p, x, y, w, h, t, color, told, named, on)
		}
		y += h
	}
	return y
}

// inner is where what's in a tile goes: they're apart from each other, and
// the first and the last start and end where everything else does.
func inner(w, n, i int) (x, width int) {
	x, width = design.TileSpan(w-2*margin+gutter(w), n, i)
	return margin + x, width - gutter(w)
}

// The longest readings a tile has to have room for: CPU on its left part,
// and the memory and the network's speeds on the other.
const (
	fullFigure    = "100"
	phoneFigure   = "10"
	longestRate   = "↓ 1023K/s"
	longestAmount = "1023M"
)

// TileWidth is the two parts of a tile beside each other, each as wide as
// the longest it ever says, or more when most of the names need it.
func (Design) TileWidth(w int, list []design.Tile) int {
	figure := fullFigure
	if design.IsPhone(w) {
		figure = phoneFigure
	}
	least := design.BigWidth(figure) + 2 + design.Width(longestRate) + gutter(w)
	var needs []int
	for _, t := range list {
		// "up 9h" has the room of "up 19h" already, so the tiles don't
		// move as time goes by.
		state := max(design.Width(shorter(t.State)), len("up 999d"))
		needs = append(needs, design.Width(t.Name)+2+1+state+gutter(w))
	}
	// Names alone never take more than half as much again: past that
	// they're cut short.
	return max(least, min(design.Most(needs), least*3/2))
}

// shorter is how something is in fewer words: "up 19h" says enough of
// "up 19h 47m", and "1 of 2" of "1 of 2 up".
func shorter(state string) string {
	if f := strings.Fields(state); len(f) > 2 && f[0] == "up" {
		return f[0] + " " + f[1]
	}
	return strings.TrimSuffix(state, " up")
}

// figureWidth is the part of a tile for the figure, with the room after it.
// It has at least room for "9.9%".
func figureWidth(w int) int { return max(min(16, w*6/10), w*2/5, 12) }

func tile(p *design.Pen, x, y, w, h int, t design.Tile, color design.RGB, told, named, on bool) {
	f := alarm(t.Level, tails[color])
	figure, text, quiet := color, ink, soft
	if t.Level != design.Calm {
		figure = said(t.Level, color)
	}
	if on {
		lit(p, x-1, y, w+2, h)
		figure, quiet = ink, ink
	}
	state := t.State
	if design.Width(t.Name)+design.Width(state)+3 > w {
		state = shorter(state)
	}
	state = design.Fit(state, w/2)
	name := design.Fit(t.Name, w-design.Width(state)-3)
	if on {
		p.Text(x+1, y, name, ink, true)
		p.Right(x+w, y, state, ink, t.Level != design.Calm)
	} else {
		head(p, x, y, w, name, f, word{x + w - design.Width(state), state})
	}
	y++
	if t.Figure == "" {
		p.Text(x+1, y, design.Fit(t.Say, w-2), quiet, false)
		return
	}
	n := figureWidth(w)
	end := p.BigUnder(x, y, t.Figure, figure)
	p.Text(end, y, design.Fit(t.Unit, x+n-end), figure, true)
	if told && design.Width(t.Of) < x+n-end {
		p.Text(end, y+2, t.Of, quiet, false)
	}
	for j, a := range t.Facts[:min(len(t.Facts), 3)] {
		end := p.Text(x+n, y+j, design.Fit(a.Value, w-n), text, true)
		if a.Name != "" && named {
			p.Text(end+1, y+j, a.Name, quiet, false)
		}
	}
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
	for _, r := range t.Rows {
		if r.Add {
			continue
		}
		longest = max(longest, design.Width(r.Name))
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
	for c.name < longest+c.text+1 && c.name+6 <= p.W/4+2 {
		c.name += 6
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

// section is the name of a part of the page, over the width of it like the
// pages' names, so that it's over the headings of its tables.
func section(p *design.Pen, y int, t *design.Table, at int) {
	fill(p, 0, y, p.W, 1, night)
	room := p.W - margin
	if note := t.Note; t.Title == "" && note != "" && at+design.Width(t.Section.Say)+2+design.Width(note) < room {
		p.Right(room, y, note, soft, false)
		room -= design.Width(note) + 2
	}
	end := p.Text(margin, y, design.Fit(t.Section.Name, room-margin), ink, true)
	if x := max(at, end+2); x < room {
		p.Text(x, y, design.Fit(t.Section.Say, room-x), idle, false)
	}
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

	if y++; t.Section != nil {
		section(p, y, t, c.name)
		if y++; t.Title != "" {
			y++
		}
	}
	if t.Title != "" || t.Section == nil && t.Note != "" || len(t.Cols) > 0 {
		f := pink
		if !c.measured {
			f = ramps[design.Network]
		}
		var words []word
		for i, x := range []int{c.name + before(t.Col(0), c.figure), alsoX + before(t.Col(1), c.second), sideX} {
			if i < 2 || c.side > 0 {
				words = append(words, word{x, t.Col(i)})
			}
		}
		head(p, margin, y, w, t.Title, f, append(words, ending(margin, w, t.Title, t.Note))...)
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
		p.Text(c.dot, y, "●", dot(r, set), false)
		p.Text(c.text, y, design.Fit(r.Name, c.name-c.text-1), ink, true)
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
			if r.Tag.Level == design.Bad {
				back = coral
			}
			label(p, x-1, y, design.Fit(r.Tag.Text, room-1), back)
		}
		text := r.Side
		if r.Tag.Text != "" {
			text = r.Tag.Text
		}
		if r.Main == nil {
			say := quiet
			if r.New && !on {
				say = mint
			}
			// A told row keeps to the columns. Where its table only tells and
			// there's no room for them, its side is at the end.
			room := p.W - margin - c.name
			switch {
			case c.sided || c.measured && c.side > 0 && design.Width(r.Text) <= c.amounts()-2:
				room = c.amounts() - 2
				side(sideX, c.side-2)
			case text != "" && design.Width(text) < room/2:
				side(p.W-margin-design.Width(text), design.Width(text)+1)
				room -= design.Width(text) + 3
			}
			p.Text(c.name, y, design.Fit(r.Text, room), say, false)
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
func dot(r *design.Line, set bool) design.RGB {
	switch {
	case r.Level == design.Bad:
		return coral
	case r.Level == design.Warn:
		return orange
	case r.New:
		return mint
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
	case on:
		color = ink
	case a.Off:
		color = coral
	case a.Part <= 0:
		color = soft // nothing to look at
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
			words = append(words, word{x, c})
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
		p.Text(dotX, y, "●", dot(&worst, len(r.Limits) == 0), false)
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
		color, quiet = ink, ink
	}
	p.Right(x+figure, y, l.Value, color, true)
	pips(p, x+figure+1, y, max(w-figure-1-1-tillW, 0), l.Part, f)
	p.Text(x+w-tillW, y, l.Till, quiet, false)
}
