package horizon

import (
	"math"
	"slices"
	"strconv"

	"github.com/aloglu/opsie/internal/design"
)

// --- Overview ---

// Needs are a row each, on a wash of how bad it is.
func (Design) Needs(p *design.Pen, y int, list []design.Need) int {
	nameW, sayW := 0, 0
	for _, n := range list {
		nameW, sayW = max(nameW, design.Width(n.Name)), max(sayW, design.Width(n.Say))
	}
	nameW = min(nameW, p.W/2)
	for _, n := range list {
		h := 1
		var called, say []string
		if p.Phone {
			called, say = n.Lines(p.W - 2*margin - 2)
			h = len(called) + len(say)
		}
		color, name, more := warn, warn, idle
		if n.Level == design.Bad {
			color, name = bad, pale
		}
		on := p.Item(n.ID, 0, y, p.W, h)
		if on {
			lit(p, 0, y, p.W, h)
			name, more = onLit(name), ink
		} else {
			wash(p, 0, y, p.W, h, panel, color, alert)
		}
		p.Text(margin, y, "●", color, false)
		at, end := margin+2, p.W-margin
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
		end -= design.Width(open) + 2
		if on {
			p.Right(p.W-margin, y, open, ink, true)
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

// section is one of several beside each other, w wide from x.
type section struct{ x, w int }

// lit lights a row of it. That starts before the text and ends after it, so
// that the text stays where it is.
func (s section) lit(p *design.Pen, y int) { lit(p, s.x-2, y, s.w+3, 1) }

// Below are sections beside each other, as many as fit: the rankings, what
// happened, and in the columns that are left in the last row what's worth
// knowing.
func (Design) Below(p *design.Pen, y int, o *design.Overview) int {
	const least, gap = 35, 4
	w := p.W - 2*margin
	n := len(o.Behind) + 1
	fit := 1
	if !p.Phone {
		fit = (w + gap) / (least + gap)
	}
	cols, rest := design.Sections(n, fit, len(o.Also) > 0)
	span := func(i, k int) section {
		x := i * (w + gap) / cols
		return section{margin + x, (i+k)*(w+gap)/cols - gap - x}
	}
	low := y
	for i := range n {
		if i > 0 && i%cols == 0 {
			y = low
		}
		if s := span(i%cols, 1); i < len(o.Behind) {
			low = max(low, ranking(p, s, y+1, o.Behind[i], o))
		} else {
			low = max(low, events(p, s, y+1, o))
		}
	}
	if len(o.Also) == 0 {
		return low
	}
	first := cols - rest
	if first == 0 {
		y = low
	}
	p.Text(span(first, rest).x, y+1, "Worth knowing", cream, true)
	each := (len(o.Also) + rest - 1) / rest
	for i, r := range o.Also {
		s := span(first+i/each, 1)
		row := y + 2 + i%each
		name, say := said(r.Level, ink), soft
		on := p.Item(r.ID, s.x, row, s.w, 1)
		if on {
			s.lit(p, row)
			name, say = onLit(name), ink
		}
		// The name comes first, and what's said gets the room it leaves.
		text := design.Fit(r.Say, max(s.w-design.Width(r.Name)-2, s.w/3))
		p.Text(s.x, row, design.Fit(r.Name, s.w-design.Width(text)-2), name, on)
		p.Right(s.x+s.w, row, text, say, false)
	}
	return max(low, y+2+each) + 1
}

func ranking(p *design.Pen, s section, y int, r design.Ranking, o *design.Overview) int {
	title := r.Title
	if !o.Moment.Live {
		title += " at " + o.Moment.When
	}
	p.Text(s.x, y, design.Fit(title, s.w), cream, true)
	y++
	if len(r.Rows) == 0 {
		return p.Wrapped(s.x, y, s.w, r.Empty, soft)
	}
	nameW, figure := min(16, s.w*2/5), 6
	for _, a := range r.Rows {
		figure = max(figure, design.Width(a.Value))
	}
	for _, a := range r.Rows {
		on := p.Item(a.ID, s.x, y, s.w, 1)
		name := said(a.Level, ink)
		if on {
			s.lit(p, y)
			name = onLit(name)
		}
		p.Text(s.x, y, design.Fit(a.Name, nameW-1), name, on)
		p.Right(s.x+nameW+figure, y, a.Value, ink, true)
		meter(p, s.x+nameW+figure+1, y, s.w-nameW-figure-1, r.Kind, a.Level, a.Value, a.Part, on)
		y++
	}
	return y
}

func events(p *design.Pen, s section, y int, o *design.Overview) int {
	p.Text(s.x, y, o.Lately, cream, true)
	y++
	if len(o.Events) == 0 {
		return p.Wrapped(s.x, y, s.w, "Nothing happened.", soft)
	}
	at := o.EventsAt()
	for _, e := range o.Events {
		when, say := soft, said(e.Level, idle)
		on := p.Item(e.ID, s.x, y, s.w, 1)
		switch {
		case on:
			s.lit(p, y)
			when, say = ink, onLit(said(e.Level, ink))
		case e.Here:
			p.Rect(s.x-1, y, s.w+2, 1, button)
			when, say = ink, said(e.Level, ink)
		}
		p.Text(s.x, y, e.When, when, false)
		p.Text(s.x+at, y, design.Fit(e.Say, s.w-at), say, on || e.Here)
		y++
	}
	return y
}

// --- tiles ---

// own are the colors an app can get: round the whole circle, as soft as the
// rest here, but none that could be taken for a warning, a problem or what's
// selected.
var own = func() (out []design.RGB) {
	tones := [3][2]float64{{.72, .1}, {.82, .08}, {.76, .12}}
	for i := range 108 {
		t := tones[i%3]
		c := design.LCH(t[0], t[1], float64(i)*360/108)
		if design.Apart(c, warn) > .09 && design.Apart(c, bad) > .09 && design.Apart(c, cream) > .07 && design.Contrast(c, ground) >= 5 {
			out = append(out, c)
		}
	}
	return out
}()

// TileWidth is the page's: each app is a range of its own, in a list.
func (Design) TileWidth(w int, _ []design.Tile) int { return w }

// Tiles are ranges of hills behind each other, under one sky: the last day of
// each app, in its own color. All are of the same hours, so what happened at
// once is under each other.
func (Design) Tiles(p *design.Pen, y int, title string, rows [][]design.Tile) int {
	var list []design.Tile
	for _, r := range rows {
		list = append(list, r...)
	}
	var names []string
	longest := 0
	var of, facts string // what the first that has figures calls them
	var first *design.Tile
	for i, t := range list {
		if !t.Sum {
			names = append(names, t.Name)
		}
		longest = max(longest, design.Width(t.Name))
		if of == "" && t.Figure != "" {
			of = t.Of
			if len(t.Facts) > 0 {
				facts = t.Facts[0].Name
			}
		}
		if first == nil && t.Day != nil {
			first = &list[i]
		}
	}
	colors := design.Distinct(names, own)

	// The name, the sky, and what's used now at the right end.
	const figure, gap = 6, 2
	r := ridge{sky: margin + min(max(longest+3, 14), 26), end: p.W - margin, rows: 2}
	if r.stacked = p.W < 60; r.stacked {
		r.rows = 3
		r.main, r.net = r.end, r.end-len("↓ 1023K/s")
		r.sky = min(r.sky, max(p.W*2/5, 12))
		r.w = r.net - 1 - r.sky
	} else {
		r.net = r.end - len("1023K/s") - 2
		r.also = r.net - gap - 1
		r.main = r.also - figure - gap
		r.w = r.main - figure - gap - r.sky
	}

	p.Text(margin, y, design.Fit(title, r.sky-margin-1), cream, true)
	if !r.stacked {
		p.Right(r.main, y, of, soft, false)
		p.Right(r.also, y, design.Fit(facts, figure), soft, false)
	}
	if first != nil {
		every := 3
		for every < 12 && r.w*every/24 < 8 {
			every *= 2
		}
		for hour := 0; hour < 24; hour += every {
			s := strconv.Itoa(100 + hour)[1:] + ":00"
			at := int(math.Mod(float64(hour)-first.Hour+24, 24)/24*float64(r.w)) - design.Width(s)/2
			if at >= 0 && at+design.Width(s) <= r.w {
				p.Text(r.sky+at, y, s, soft, false)
			}
		}
	}
	y++
	var day []int
	if first != nil {
		day = hours(&design.Chart{Hour: first.Hour, Hours: 24}, r.w)
	}
	air := airOf(airKey{false, len(list) * r.rows, behind})
	for i := range list {
		t := &list[i]
		color := colors[t.Name]
		if t.Sum {
			color = soft
		}
		on := p.Item(t.ID, 0, y, p.W, r.rows)
		if on {
			lit(p, 0, y, p.W, r.rows)
		}
		for k := range len(day) * r.rows * 2 {
			x, half := k%len(day), k/len(day)
			p.Half(r.sky+x, y+half/2, half%2 == 1, air[day[x]][i*r.rows*2+half])
		}
		r.draw(p, y, t, color, on)
		y += r.rows
	}
	return y
}

// ridge is where the parts of an app's range are: the sky and how wide it is,
// where its CPU and its memory end, and where the speeds start. On a phone
// they're stacked: the memory under the CPU, and what comes in under that.
type ridge struct {
	sky, w, main, also, net, end, rows int
	stacked                            bool
}

func (r ridge) draw(p *design.Pen, y int, t *design.Tile, color design.RGB, on bool) {
	name, quiet := color, soft
	if on {
		name, quiet = onLit(color), ink
	}
	p.Text(margin, y, design.Fit(t.Name, r.sky-margin-1), name, true)
	if room := r.sky - margin - 1; t.Now != nil {
		ink, _ := Design{}.Act(p, margin-1, y+1, room+1, 1, t.Now.Stage, t.Now.Level, t.Now.Part)
		say := t.Now.Title + " " + t.Now.Say
		if design.Width(say) > room {
			say = t.Now.Title
		}
		p.Text(margin, y+1, design.Fit(say, room), ink, true)
	} else {
		state := said(t.Level, quiet)
		if on {
			state = onLit(state)
		}
		p.Text(margin, y+1, design.Fit(t.State, room), state, t.Level != design.Calm)
	}

	if r.w > 0 {
		// It stands on a line, so there's a horizon on a quiet day too.
		for i := range r.w {
			p.Text(r.sky+i, y+r.rows-1, "▁", design.Mix(ground, color, .5), false)
		}
		if t.Day != nil {
			// Half a row of sky is over its highest peak, so that it never
			// touches the range above.
			day := design.Columns(t.Day, r.w)
			for i := range day {
				day[i] = min(day[i], 1) * (1 - .5/float64(r.rows))
			}
			p.Area(r.sky, y, r.w, r.rows, day, func(at, _ float64, _ design.RGB, _ int) design.RGB {
				return design.Mix(ground, color, .5+.4*at)
			})
		}
	}
	if t.Figure == "" {
		say := design.Fit(t.Say, r.end-r.sky-r.w-1)
		p.Right(r.end, y, say, idleOr(on), false)
		return
	}
	p.Right(r.main, y, t.Figure+t.Unit, said(t.Level, ink), true)
	for i, a := range t.Facts[:min(len(t.Facts), 3)] {
		switch {
		case i == 0 && r.stacked:
			p.Right(r.end, y+1, a.Value, idleOr(on), false)
		case i == 0:
			p.Right(r.also, y, a.Value, idleOr(on), false)
		case r.stacked && i == 1:
			p.Right(r.end, y+2, a.Value, quiet, false)
		case !r.stacked:
			p.Text(r.net, y+i-1, a.Value, quiet, false)
		}
	}
}

// idleOr is the color of what only tells, on what's selected or not.
func idleOr(on bool) design.RGB {
	if on {
		return ink
	}
	return idle
}

// --- sections ---

// dawn is the light of a section's own color over back: as much of it as a
// light name can have behind it, so that they're all light. It returns that
// too.
func dawn(c, back design.RGB) (light float64, name design.RGB) {
	light, name = .42, design.Mix(c, ink, .5)
	for light > .1 && design.Contrast(name, design.Mix(back, c, light)) < design.Legible {
		light -= .02
	}
	return light, name
}

// SectionWidth is the names and the values beside each other, with what's
// free around them.
func (Design) SectionWidth(_ int, list []design.Section) int {
	return margin + design.SectionNames(list) + 1 + design.SectionSay + 2
}

// Sections are each in the light of a color of their own, which falls in
// from the left over the name and fades on the way down over what's in them.
func (Design) Sections(p *design.Pen, y int, rows [][]design.Section) int {
	at := margin + design.SectionNames(slices.Concat(rows...)) + 1
	for _, row := range rows {
		most := 0
		for _, s := range row {
			most = max(most, len(s.Lines(false)))
		}
		for j := range row {
			s := &row[j]
			x, w := design.TileSpan(p.W+1, len(row), j)
			w-- // between two of them it's dark
			title, calm, back := ink, idle, ground
			on := p.Item(s.ID, x, y, w, 1+most)
			c, colored := s.Color(own)
			light := 0.
			if colored {
				light, title = dawn(c, ground)
			}
			if on {
				lit(p, x, y, w, 1+most)
				title, calm, back = onLit(title), ink, design.Mix(button, cream, glow)
			} else if colored {
				back = design.Mix(ground, c, light*.4)
				for i := range 1 + most {
					down := light
					if i > 0 {
						down *= .4 * (1 - float64(i-1)/float64(most))
					}
					// Two columns at a time: it's a lot of colors to send, and as
					// many as can be seen.
					for k := 0; k < w; k += 2 {
						far := 1 - float64(k)/float64(w)
						p.Rect(x+k, y+i, min(2, w-k), 1, design.Mix(ground, c, down*far*far))
					}
				}
			}
			value := x + max(at, w/2)
			end := p.Text(x+margin, y, design.Fit(s.Name, w-margin-1), title, true)
			p.Text(max(value, end+2), y, design.Fit(s.Say, x+w-1-max(value, end+2)), calm, false)
			p.Settings(x+margin, value, x+w-1, y+1, s.Lines(false), ink, calm, back, on)
		}
		y += 1 + most + 1
	}
	return y
}

// --- tables ---

// places are where a table's parts are: each is where it ends, or where the
// next one starts. First the line, then the figures, under each other in all
// tables of a page.
type places struct {
	// name is where the line starts, or what a row says in its place; line
	// is how long that is.
	name, line int
	// main and also are where the two figures end.
	main, also int
	// side is where that starts and sideW how wide it is, and about what
	// more there is to say.
	side, sideW, about int
}

// wide is the width from which a table has room for a column about each row.
const wide = 100

func columnsOf(p *design.Pen, t *design.Table) places {
	var c places
	longest := t.Names
	second, side, boxes := false, t.Sides, false
	for _, r := range t.Rows {
		if !r.Add {
			longest = max(longest, r.NameWidth())
		}
		boxes = boxes || r.Box != design.NoBox
		second = second || r.Also != nil || r.Wide
		side = max(side, design.Width(r.Side), design.Width(r.Tag.Text))
	}
	if p.Phone {
		c.name = min(max(longest+margin+2, 14), 20)
		if p.W < 40 {
			c.name = min(c.name, p.W/3+3)
		}
		c.also = p.W - margin
		c.main = c.also
		figure := 8
		if second {
			c.main -= figure
		}
		c.line = max(c.main-figure-c.name, 0)
		c.side, c.about = p.W, p.W
		return c
	}
	const figures, step = 10, 4
	c.name = 22
	most := p.W / 3
	if boxes {
		most = p.W / 2 // what's chosen here are the names
	}
	for c.name < longest+margin+3 && c.name+step <= most {
		c.name += step
	}
	if t.Noted {
		c.about = c.name + design.NotedText
		c.main, c.also, c.side = c.about, c.about, c.about
		return c
	}
	if side > 0 {
		c.sideW = min(max(side, design.Width(t.Col(2)), 12), 22)
	}
	c.line = p.W - margin - c.name - 2*figures - 3 - 2 - 14
	if p.W >= wide {
		c.line = (p.W - c.name - 2*figures) * 32 / 100
	}
	c.main = c.name + c.line + figures + 1
	c.also = c.main + figures
	c.side = c.also + 3
	c.about = c.side + 14 + 2
	if c.sideW > 14 {
		c.about = c.side + c.sideW + 2
	}
	if p.W < wide || !slices.ContainsFunc(t.Rows, func(r design.Line) bool { return r.Sub != "" }) {
		c.about = p.W // under the row it's about
	}
	c.sideW = min(c.about, p.W-margin+2) - 2 - c.side
	return c
}

func (Design) Table(p *design.Pen, y int, t *design.Table) int {
	if slices.ContainsFunc(t.Rows, func(r design.Line) bool { return len(r.Limits) > 0 }) {
		return limits(p, y, t)
	}
	c := columnsOf(p, t)
	// Either all rows have their day, or none: a list is of one kind.
	measured, days, phrases := false, true, true
	told := 0
	for _, r := range t.Rows {
		switch {
		case r.Main != nil:
			measured = true
			days = days && (r.Day != nil || r.Main.Off)
			phrases = phrases && r.Wide
		case !r.Add:
			told = max(told, design.Width(r.Text))
		}
	}
	days = days && measured

	y++
	if t.Title != "" || t.Note != "" || len(t.Cols) > 0 {
		free := p.Text(margin, y, design.Fit(t.Title, p.W-2*margin), cream, true) + 2
		tint := soft
		say := func(x int, s string) {
			if s != "" && x >= free && x+design.Width(s) <= p.W-margin+1 {
				free = p.Text(x, y, s, tint, false) + 2
			}
		}
		if days && c.line > 12 {
			say(c.name, "its day")
		}
		if measured {
			at := c.main
			if phrases {
				at = c.also
			}
			say(at-design.Width(t.Col(0)), t.Col(0))
			say(c.also-design.Width(t.Col(1)), t.Col(1))
		}
		if !p.Phone {
			say(c.side, t.Col(2))
		}
		tint = p.Said(t.Level, t.Fine, soft)
		say(p.W-margin-design.Width(t.Note), t.Note)
		y++
	}
	if len(t.Rows) == 0 {
		return p.Wrapped(margin, y, p.W-2*margin, t.Empty, soft)
	}
	// What a told row says keeps to the columns if all of them do.
	kept := !p.Phone && (measured || p.W >= wide) && told <= c.side-c.name-2 && !t.Noted
	for i := range t.Rows {
		r := &t.Rows[i]
		h := 1
		if r.Sub != "" && c.about == p.W && p.Picked(r.ID) {
			h = 2
		}
		on := p.Item(r.ID, 0, y, p.W, h)
		if on {
			lit(p, 0, y, p.W, h)
		}
		row(p, y, c, r, kept, days, on)
		if h == 2 {
			p.Text(margin, y+1, design.Fit(r.Sub, p.W-2*margin), ink, false)
		}
		y += h
	}
	return y
}

func row(p *design.Pen, y int, c places, r *design.Line, kept, days, on bool) {
	if r.Add {
		p.Text(margin, y, design.Fit("+ "+r.Name, p.W-2*margin), idleOr(on), false)
		return
	}
	name, back := said(r.Level, ink), ground
	if r.New {
		name = cream
	}
	if on {
		name, back = onLit(name), design.Mix(button, cream, glow)
	}
	p.Name(margin, y, c.name-margin-3, r, name, back, on || r.Level != design.Calm || r.New)
	if on && r.Turns {
		turns(p, y, c, r)
	}
	side, color := r.Side, soft
	if r.Tag.Text != "" {
		side, color = r.Tag.Text, said(r.Tag.Level, cream)
	}
	if on {
		if r.Tag.Text == "" {
			color = ink
		}
		color = onLit(color)
	}
	end := p.W - margin
	if r.Main == nil {
		room := end - c.name
		switch n := design.Width(side); {
		case c.about < p.W && c.sideW == 0: // a note has the place of that
			if r.Sub != "" {
				room = design.NotedText - 2
			}
		case kept:
			room = c.side - c.name - 2
			p.Text(c.side, y, design.Fit(side, c.sideW), color, r.Tag.Text != "")
		case side != "" && n < room/2:
			p.Right(end, y, side, color, r.Tag.Text != "")
			room -= n + 2
		}
		say := p.Said(design.Calm, r.Fine, p.Value(r.Tone, idleOr(on)))
		if on {
			say = onLit(say)
		}
		p.Text(c.name, y, design.Fit(r.Text, room), say, on && say != ink && r.Tone != design.Unset)
	} else {
		at := c.main
		if r.Wide {
			at = c.also
		}
		main := ink
		if r.Main.Off {
			if main = bad; on {
				main = onLit(main)
			}
		}
		value := design.Fit(r.Main.Value, at-c.name)
		p.Right(at, y, value, main, true)
		if r.Also != nil && !r.Wide {
			p.Right(c.also, y, design.Fit(r.Also.Value, c.also-c.main-1), idleOr(on), false)
		}
		// The line has what the figure leaves, and one of a cell or two would
		// say nothing.
		long := min(c.line, at-design.Width(value)-2-c.name)
		if r.Turns {
			long = min(c.line, at-design.Width(value)-4-c.name)
		}
		switch {
		case long < 3 || r.Main.Off:
		case days:
			dayline(p, c.name, y, long, r.Main.Kind, r.Day, on)
		default:
			meter(p, c.name, y, long, r.Main.Kind, design.Calm, r.Main.Value, r.Main.Part, on)
		}
		if !p.Phone {
			p.Text(c.side, y, design.Fit(side, c.sideW), color, r.Tag.Text != "")
		}
	}
	if c.about < p.W {
		about := soft
		if on {
			about = ink
		}
		p.Text(c.about, y, design.Fit(r.Sub, end-c.about), about, false)
	}
}

// turns are the arrows around a value that ← and → change. They're in cells
// that are empty otherwise, and can be tapped.
func turns(p *design.Pen, y int, c places, r *design.Line) {
	from, to := c.name-2, c.name+design.Width(r.Text)+1
	if r.Main != nil {
		at := c.main
		if r.Wide {
			at = c.also
		}
		from, to = at-design.Width(r.Main.Value)-2, at+1
	}
	for _, a := range []struct {
		x    int
		sign string
		goes bool
		do   design.Do
	}{{from, "<", r.Less, design.Less}, {min(to, p.W-1), ">", r.More, design.More}} {
		color := cream
		if !a.goes {
			color = soft
		}
		p.Text(a.x, y, a.sign, color, a.goes)
		p.Tap(a.x-1, y, min(3, p.W-a.x+1), 1, a.do, r.ID)
	}
}

// limits is a table of what has limits: a column for each, with how much of
// it is used, a meter of that, and when it starts over. Where the columns
// don't fit, each limit has a row.
func limits(p *design.Pen, y int, t *design.Table) int {
	const figure, gap = 4, 3
	nameW, capW, tillW, asOf := 0, 0, 0, 0
	for _, r := range t.Rows {
		nameW, asOf = max(nameW, design.Width(r.Name)), max(asOf, design.Width(r.Sub))
		for _, l := range r.Limits {
			capW, tillW = max(capW, design.Width(l.Name)), max(tillW, design.Width(l.Till))
		}
	}
	nameW = min(max(nameW+margin+3, 22), p.W/3)
	least := figure + 1 + 10 + 1 + tillW + gap
	right := p.W - margin
	stacked := p.Phone || nameW+least*len(t.Cols) > right
	// How old it is goes at the end, where that leaves the meters long.
	end := right + gap
	if asOf > 0 && !stacked && nameW+(least+10)*len(t.Cols)+asOf <= right {
		end = right - asOf
	}
	col := func(i int) (x, w int) {
		x = nameW + i*(end-nameW)/len(t.Cols)
		return x, nameW + (i+1)*(end-nameW)/len(t.Cols) - x - gap
	}

	y++
	free := p.Text(margin, y, design.Fit(t.Title, p.W-2*margin), cream, true) + 2
	if !stacked {
		for i, c := range t.Cols {
			x, _ := col(i)
			free = p.Text(x, y, c, soft, false) + 2
		}
	}
	if x := right - design.Width(t.Note); x >= free {
		p.Text(x, y, t.Note, soft, false)
	}
	y++
	for i := range t.Rows {
		r := &t.Rows[i]
		h := 1
		worst := r.Level
		for _, l := range r.Limits {
			worst = max(worst, l.Level)
			if stacked && l.Name != "" {
				h++
			}
		}
		on := p.Item(r.ID, 0, y, p.W, h)
		name, quiet := said(worst, ink), soft
		if on {
			lit(p, 0, y, p.W, h)
			name, quiet = onLit(name), ink
		}
		bold := on || worst != design.Calm
		if stacked {
			x := p.Text(margin, y, design.Fit(r.Name, right-margin), name, bold) + 2
			if len(r.Limits) == 0 {
				p.Text(x, y, design.Fit(r.Text, right-x), idleOr(on), false)
			} else if x+design.Width(r.Sub) <= right {
				p.Right(right, y, r.Sub, quiet, false)
			}
			row := y + 1
			for _, l := range r.Limits {
				if l.Name == "" {
					continue
				}
				p.Text(margin+2, row, l.Name, idleOr(on), false)
				limit(p, margin+capW+4, row, right-margin-capW-4, figure, tillW, l, on)
				row++
			}
			y += h
			continue
		}
		p.Text(margin, y, design.Fit(r.Name, nameW-margin-2), name, bold)
		if len(r.Limits) == 0 {
			p.Text(nameW, y, design.Fit(r.Text, right-nameW), idleOr(on), false)
		}
		for j, l := range r.Limits {
			if x, w := col(j); l.Name != "" {
				limit(p, x, y, w, figure, tillW, l, on)
			}
		}
		if end < right {
			p.Right(right, y, r.Sub, quiet, false)
		}
		y++
	}
	return y
}

// limit is one limit, in w columns.
func limit(p *design.Pen, x, y, w, figure, tillW int, l design.Limit, on bool) {
	color, quiet := said(l.Level, ink), soft
	if on {
		color, quiet = onLit(color), ink
	}
	p.Right(x+figure, y, l.Value, color, true)
	meter(p, x+figure+1, y, max(w-figure-2-tillW, 0), l.Kind, l.Level, l.Value, l.Part, on)
	p.Text(x+w-tillW, y, l.Till, quiet, false)
}
