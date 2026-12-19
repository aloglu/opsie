// Package blocks is the design where color is the surface and an area is
// always an amount: each reading owns a solid field, a bar is its row's
// own background, and what's selected is a block of cream.
//
// It's all here: nothing outside this folder belongs to it but its two
// lines in internal/design/all. See ../README.md.
package blocks

import (
	"fmt"
	"strings"

	"github.com/aloglu/opsie/internal/design"
)

// Design draws opsie in blocks of color.
type Design struct{}

var _ design.Design = Design{}

var (
	ground = design.Hex("#191720")
	white  = design.Hex("#ffffff")
	soft   = design.Hex("#a79fb8")
	idle   = design.Hex("#cfc7dd")
	cream  = design.Hex("#f6e7c8")
	tan    = design.Hex("#5c5344")
	panel  = design.Hex("#2a2634")
	raised = design.Hex("#453e54")
	even   = design.Hex("#24212d")
	odd    = design.Hex("#1f1c27")
	coral  = design.Hex("#f0563f")
	amber  = design.Hex("#f0b54a")
	pale   = design.Hex("#ffb3a5")
	ember  = design.Hex("#2b0905")
	rust   = design.Hex("#5a2119")
	straw  = design.Hex("#f6d58a")
	sky    = design.Hex("#86c5ff")
	mint   = design.Hex("#7ff0d4")
	black  = design.Hex("#000000")
)

// hue is the colors a reading owns: its field, what fills it, what's
// brightest, and the empty part of a bar.
type hue struct{ field, fill, bright, rest design.RGB }

var hues = [design.Kinds]hue{
	design.CPU:     {design.Hex("#1c3f94"), design.Hex("#2f6be0"), design.Hex("#86c5ff"), design.Hex("#1b2b55")},
	design.Memory:  {design.Hex("#4a2a86"), design.Hex("#7b4fd0"), design.Hex("#d0b3ff"), design.Hex("#33215a")},
	design.Network: {design.Hex("#0c5752"), design.Hex("#149384"), design.Hex("#7ff0d4"), design.Hex("#123a3a")},
	design.Disk:    {design.Hex("#7a3217"), design.Hex("#c9602b"), design.Hex("#ffc08a"), design.Hex("#4b2417")},
	design.Tokens:  {design.Hex("#3f5a14"), design.Hex("#6f9a20"), design.Hex("#d3f07a"), design.Hex("#2b3a17")},
	design.Seen:    {design.Hex("#3a3f52"), design.Hex("#667091"), design.Hex("#c9d2ea"), design.Hex("#2b2e3d")},
}

func (Design) Name() string { return "blocks" }

func (Design) Palette() design.Palette {
	pal := design.Palette{
		Ground: ground, Panel: panel, Foot: design.Mix(panel, ground, .6),
		Ink: white, Idle: idle, Soft: soft, Faint: design.Mix(ground, soft, .78),
		Link: sky, Good: mint,
		Pick: cream, OnPick: ground, Button: raised,
		Warn: amber, Bad: coral, OnLevel: ember, WarnText: amber, BadText: pale,
	}
	for k, u := range hues {
		pal.Kinds[k] = u.bright
	}
	return pal
}

// said is the color of a line that's only text.
func said(l design.Level, calm design.RGB) design.RGB {
	switch l {
	case design.Warn:
		return amber
	case design.Bad:
		return pale
	}
	return calm
}

func zebra(i int) design.RGB {
	if i%2 == 0 {
		return even
	}
	return odd
}

// --- the pages ---

func (Design) Nav(p *design.Pen, y int, s *design.Screen) {
	if p.Phone {
		phoneNav(p, y, s)
		return
	}
	p.Rect(0, y, p.W, 1, panel)
	// The block behind the page you're on takes a column of the next one's
	// space, so that all ten fit.
	pad, apart := 2, 1
	if p.W < 100 {
		pad = 1
	}
	x := 0
	for _, pg := range s.Pages {
		w := design.Width(pg.Name) + 2*pad
		color := said(pg.Level, idle)
		if pg.On {
			p.Rect(x, y, w, 1, cream)
			color = ground
		}
		p.Text(x+pad, y, pg.Name, color, pg.On || pg.Level != design.Calm)
		p.Tap(x, y, w-apart, 1, design.Go, pg.ID)
		x += w - apart
	}
	room := p.W - x - 4
	if s.Job.Text != "" {
		text := design.Fit(s.Job.Text, room)
		w := design.Width(text)
		p.Right(p.W-2, y, text, said(s.Job.Level, cream), true)
		p.Tap(p.W-2-w, y, w, 1, design.OpenJob, "")
		return
	}
	if where := s.Host + "  " + s.Clock; design.Width(where) <= room {
		p.Right(p.W-2, y, where, idle, false)
	} else if design.Width(s.Clock) <= room {
		p.Right(p.W-2, y, s.Clock, idle, false)
	}
}

// phoneNav is a tab a page, its sign over its name, and the menu as one
// more. They share the width out evenly: what's left over goes round all of
// them.
func phoneNav(p *design.Pen, y int, s *design.Screen) {
	type tab struct {
		icon, name string
		on         bool
		level      design.Level
		do         design.Do
		id         string
	}
	var tabs []tab
	menu := tab{icon: "≡", name: "Menu", on: s.Menu, do: design.OpenMenu}
	waiting := 0
	for _, pg := range s.Pages {
		if pg.Main {
			tabs = append(tabs, tab{pg.Icon, pg.Name, pg.On && !s.Menu, pg.Level, design.Go, pg.ID})
			continue
		}
		menu.level = max(menu.level, pg.Level)
		if pg.Level != design.Calm {
			waiting++
		}
		if pg.On {
			menu.name, menu.on = pg.Name, true
		}
	}
	switch {
	case s.Menu:
		menu.icon, menu.name = "✕", "Close"
	case !menu.on && waiting > 0:
		menu.icon = fmt.Sprintf("≡ %d", waiting)
	}
	tabs = append(tabs, menu)
	left := p.W
	for _, t := range tabs {
		left -= design.Width(t.name)
	}
	if last := &tabs[len(tabs)-1]; left < len(tabs) {
		left += design.Width(last.name) - design.Width(last.icon)
		last.name, last.icon = last.icon, ""
	}
	h := 4
	if p.Short {
		h = 3
	}
	p.Rect(0, y, p.W, h, panel)
	x := 0
	for i, t := range tabs {
		pad := max(left, 0) / (len(tabs) - i)
		left -= pad
		w := design.Width(t.name) + pad
		color, sign := said(t.level, idle), said(t.level, soft)
		if t.on {
			p.Rect(x, y, w, h, cream)
			color, sign = ground, ground
		}
		p.Text(x+(w-design.Width(t.name))/2, y+h/2, design.Fit(t.name, w), color, true)
		if !p.Short {
			p.Text(x+(w-design.Width(t.icon))/2, y+1, t.icon, sign, true)
		}
		p.Tap(x, y, w, h, t.do, t.id)
		x += w
	}
}

func (Design) Menu(p *design.Pen, y, end int, s *design.Screen) {
	p.Text(2, y, s.Host, cream, true)
	p.Right(p.W-2, y, s.Clock, soft, false)
	y += 2
	var rest []design.Page
	for _, pg := range s.Pages {
		if !pg.Main {
			rest = append(rest, pg)
		}
	}
	for i, pg := range rest {
		top, bottom := y+i*(end-y)/len(rest), y+(i+1)*(end-y)/len(rest)
		h := bottom - top
		// Each page is a block of its own color, with its day in it.
		field, say, figure := zebra(i), idle, ""
		if c := pg.Chart; c != nil {
			u := hues[c.Kind]
			field, say, figure = u.field, u.bright, c.Figure+c.Unit
			p.Rect(0, top, p.W, h, field)
			low := design.Columns(c.Values, p.W)
			for i := range low {
				low[i] *= .8
			}
			area(p, 0, top, p.W, h, low, u, 0, 0)
		} else {
			p.Rect(0, top, p.W, h, field)
		}
		if pg.ID == s.MenuPage {
			p.Rect(0, top, 1, h, cream)
		}
		row := top + max(h-2, 0)/2
		words := design.Fit(pg.Say, p.W-6)
		name := p.Text(3, row, pg.Name, white, true)
		at, wr := 3, row+1
		if h < 2 {
			// One row has to do for both.
			at, wr = name+2, row
			words = design.Fit(pg.Say, p.W-at-design.Width(figure)-4)
		}
		if words != "" {
			if pg.Level != design.Calm {
				p.Rect(at-1, wr, design.Width(words)+2, 1, amber)
				if pg.Level == design.Bad {
					p.Rect(at-1, wr, design.Width(words)+2, 1, coral)
				}
				say = ember
			}
			p.Text(at, wr, words, say, pg.Level != design.Calm)
		}
		p.Right(p.W-2, row, figure, white, true)
		p.Tap(0, top, p.W, h, design.Go, pg.ID)
	}
}

// --- what every page has ---

func (Design) Title(p *design.Pen, y int, say design.Note, m design.Moment) int {
	if m.Live {
		color := cream
		if say.Level != design.Calm {
			color = said(say.Level, cream)
		}
		for _, line := range design.Wrap(say.Text, p.W-4) {
			p.Text(2, y, line, color, true)
			y++
		}
		return y
	}
	p.Rect(0, y, p.W, 1, raised)
	x := p.Text(2, y, "At "+m.When, cream, true) + 2
	back := "esc back to now"
	if p.Phone {
		back = "now ✕"
	}
	room := p.W - x - design.Width(back) - 4
	p.Text(x, y, design.Fit(m.Event.Text, room), said(m.Event.Level, idle), false)
	p.Right(p.W-2, y, back, soft, false)
	w := design.Width(back)
	p.Tap(p.W-3-w, y, w+3, 1, design.Now, "")
	return y + 1
}

func (Design) Charts(p *design.Pen, y int, list []design.Chart, m design.Moment) int {
	if p.Phone {
		h := 6
		if len(list) > 2 {
			h = 5
			if p.Short {
				h = 4
			}
		}
		last := 0
		for i, c := range list {
			if len(c.Parts) == 0 {
				last = i
			}
		}
		for i, c := range list {
			rows := h
			if n := len(c.Parts); n > 0 {
				rows = n + 3
			}
			tile(p, 0, y, p.W, rows, c, m, i == last)
			y += rows
		}
		return y
	}
	if len(list) > 2 {
		for i := 0; i < len(list); i += 2 {
			h := 9
			switch {
			case p.Short:
				h = 5
			}
			if i == len(list)-1 {
				tile(p, 0, y, p.W, h, list[i], m, true)
				return y + h
			}
			// The first is the one looked at most, so it's the widest.
			left := p.W / 2
			if i == 0 {
				left = p.W * 62 / 100
			}
			tile(p, 0, y, left, h, list[i], m, true)
			tile(p, left, y, p.W-left, h, list[i+1], m, true)
			y += h
		}
		return y
	}
	h := 10
	if p.Short || len(list) == 1 && list[0].Errors != nil {
		// A log has better use for the rows.
		h = 7
	}
	if len(list) == 1 {
		tile(p, 0, y, p.W, h, list[0], m, true)
		return y + h
	}
	left := p.W / 2
	if n := len(list[1].Parts); n > 0 {
		left = p.W * 62 / 100
		h = max(h, n+1)
	}
	tile(p, 0, y, left, h, list[0], m, true)
	tile(p, left, y, p.W-left, h, list[1], m, true)
	return y + h
}

// area fills a chart: deep at its foot, and brighter the higher it goes.
func area(p *design.Pen, x, y, w, h int, values []float64, u hue, warn, bad float64) {
	p.Area(x, y, w, h, values, func(at, top float64, _ design.RGB, _ int) design.RGB {
		switch {
		case bad > 0 && top >= bad:
			return coral
		case warn > 0 && top >= warn:
			return amber
		}
		deep := design.Mix(u.fill, u.bright, max(0, at-.25)*1.1)
		return design.Mix(u.field, deep, .55+.45*at/max(top, .01))
	})
}

// --- Overview ---

func (Design) Needs(p *design.Pen, y int, o *design.Overview) int {
	if len(o.Needs) == 0 {
		return y
	}
	nameW, sayW, high := 0, 0, 1
	for _, n := range o.Needs {
		nameW, sayW = max(nameW, design.Width(n.Name)), max(sayW, design.Width(n.Say))
	}
	if p.Phone {
		high = 2
	}
	nameW = min(nameW, p.W/2)
	// Each is on the color of how bad it is, with a row of it to spare at
	// the top and the bottom.
	field := func(n design.Need) design.RGB {
		if n.Level == design.Bad {
			return coral
		}
		return amber
	}
	p.Rect(0, y, p.W, 1, field(o.Needs[0]))
	y++
	for _, n := range o.Needs {
		color := ember
		p.Rect(0, y, p.W, high, field(n))
		if on := p.Item(n.ID, 0, y, p.W, high); on {
			p.Rect(0, y, p.W, high, ember)
			color = design.Mix(field(n), white, .6)
			if !p.Phone {
				p.Right(p.W-2, y, "⏎ open", color, true)
			}
		}
		if p.Phone {
			p.Text(2, y, design.Fit(n.Name, p.W-4), color, true)
			say := n.Say
			if n.More != "" {
				say += " · " + n.More
			}
			p.Text(2, y+1, design.Fit(say, p.W-4), color, false)
		} else {
			p.Text(2, y, design.Fit(n.Name, nameW), color, true)
			p.Text(5+nameW, y, design.Fit(n.Say, p.W-nameW-15), color, false)
			// More about it is in a column of its own, if there's room.
			if x := max(5+nameW+sayW+3, 42); p.W-x-10 >= 12 {
				p.Text(x, y, design.Fit(n.More, p.W-x-10), color, false)
			}
		}
		y += high
	}
	p.Rect(0, y, p.W, 1, field(o.Needs[len(o.Needs)-1]))
	return y + 1
}

// tile is a reading: its figure on a dark block, and its day on a field of
// its own color.
func tile(p *design.Pen, x, y, w, h int, c design.Chart, m design.Moment, hours bool) {
	u := hues[c.Kind]
	if len(c.Parts) > 0 {
		parts(p, x, y, w, h, c)
		return
	}
	n := min(20, w/2)
	if p.Phone {
		n = 18
	}
	label, name, figure := design.Mix(u.field, black, .3), u.bright, white
	if c.Level != design.Calm {
		label, name, figure = amber, ember, ember
		if c.Level == design.Bad {
			label = coral
		}
	}
	p.Rect(x, y, n, h, label)
	p.Rect(x+n, y, w-n, h, u.field)
	area(p, x+n, y, w-n, h, design.Columns(c.Values, w-n), u, c.Warn, c.Bad)
	if c.Errors != nil {
		p.Area(x+n, y, w-n, h, design.Columns(c.Errors, w-n), func(_, _ float64, _ design.RGB, _ int) design.RGB { return coral })
	}
	if !m.Live {
		p.Tint(x+n+int(m.At*float64(w-n-1)+.5), y, 1, h, white, .65)
	}
	if hours {
		// Every one, every other one or every fourth, as there's room.
		every := 1
		for every < 4 && len(c.Ticks) > 1 && (c.Ticks[1].At-c.Ticks[0].At)*float64((w-n)*every) < 7 {
			every *= 2
		}
		for i := 0; i < len(c.Ticks); i += every {
			t := c.Ticks[i]
			at := x + n + int(t.At*float64(w-n)) - design.Width(t.Text)/2
			if at > x+n && at+design.Width(t.Text) < x+w {
				p.Text(at, y+h-1, t.Text, white, false)
			}
		}
	}
	if !m.Fixed {
		p.Timeline(x+n, y, w-n, h)
	}

	row := y
	if h >= 5 {
		row++
	}
	mark := ""
	if c.Page != "" {
		mark = c.Key
		if p.Phone {
			mark = "›"
		}
	}
	p.Text(x+2, row, design.Fit(c.Name, n-5), name, true)
	p.Right(x+n-1, row, mark, name, false)
	digits := row + 1
	if h >= 9 {
		digits++
	}
	end := p.Big(x+2, digits, c.Figure, figure)
	p.Text(end, digits, design.Fit(c.Unit, x+n-end), figure, true)
	if h >= 7 {
		note := []string{c.Note}
		if a, b, ok := strings.Cut(c.Note, " · "); ok && design.Width(c.Note) > n-3 && digits+5 < y+h {
			note = []string{a, b} // a row each
		}
		for i, s := range note {
			p.Text(x+2, digits+4+i, design.Fit(s, n-3), name, false)
		}
	}
	if c.Page != "" {
		p.Tap(x, y, n, h, design.Go, c.Page)
	}
}

// parts is a chart of what something is made of: a bar for each, all from
// the same column to the same column.
func parts(p *design.Pen, x, y, w, h int, c design.Chart) {
	u := hues[c.Kind]
	p.Rect(x, y, w, h, design.Mix(u.field, black, .45))
	row, at := 0, 0
	if h >= len(c.Parts)+3 {
		row = 1
	}
	nameW, valueW := 0, 0
	for _, a := range c.Parts {
		nameW, valueW = max(nameW, design.Width(a.Name)), max(valueW, design.Width(a.Value))
	}
	nameW = min(nameW, w/3)
	if h > len(c.Parts) {
		p.Text(x+2, y+row, design.Fit(c.Name, w-4), u.bright, true)
		at = row + 1
		if h >= len(c.Parts)+row+3 {
			at++
		}
	}
	bx := x + 2 + nameW + 1
	bw := max(x+w-2-valueW-1-bx, 0)
	for i, a := range c.Parts {
		Y := y + at + i
		if Y >= y+h {
			return
		}
		p.Text(x+2, Y, design.Fit(a.Name, nameW), u.bright, false)
		p.Rect(bx, Y, bw, 1, u.field)
		fill := design.Mix(u.fill, u.bright, max(0, a.Part-.4))
		switch a.Level {
		case design.Warn:
			fill = amber
		case design.Bad:
			fill = coral
		}
		p.Rect(bx, Y, filled(a.Part, bw), 1, fill)
		p.Right(x+w-2, Y, a.Value, white, true)
	}
}

// filled is how many of w columns an amount takes: at least one, if it
// isn't nothing.
func filled(part float64, w int) int {
	if part <= 0 || w < 1 {
		return 0
	}
	return max(int(design.Clamp(part)*float64(w)+.5), 1)
}

// --- tables ---

// columns are where a table's parts are.
type columns struct {
	name, main, also, side, about int // how wide
}

// columnsOf shares the width out: first what has to be read, and the bars
// get the rest.
func columnsOf(p *design.Pen, t *design.Table) columns {
	var c columns
	longest, side, about := 0, 0, false
	for _, r := range t.Rows {
		if r.Add {
			continue
		}
		longest = max(longest, design.Width(r.Name))
		side = max(side, design.Width(r.Side), design.Width(r.Tag.Text))
		about = about || r.Sub != ""
	}
	if p.Phone {
		c.name = min(max(longest+3, 14), 18)
		if p.W < 40 {
			c.name = min(c.name, p.W/3+1)
		}
		bars := p.W - c.name - 2
		c.main = bars / 2
		c.also = bars - c.main - 1
		return c
	}
	// The tables of a page keep to the same columns, as far as they can.
	c.name = 22
	for c.name < longest+3 && c.name+6 <= p.W/4 {
		c.name += 6
	}
	if side > 0 {
		c.side = min(max(side+2, 16), 24)
	}
	bars := p.W - c.name - c.side - 2
	if about && p.W >= wide {
		c.about = bars * 45 / 100
		bars -= c.about
	}
	c.main = bars * 6 / 10
	c.also = bars - c.main - 1
	return c
}

// wide is the width from which a table has room for a column about each
// row.
const wide = 100

func (Design) Table(p *design.Pen, y int, t *design.Table) int {
	w := p.W
	c := columnsOf(p, t)
	bars := c.main + 1 + c.also
	alsoX := c.name + c.main + 1
	sideX := c.name + bars + 1
	aboutX := c.name + bars + c.side + 1

	// The names of the columns are in the title's row, as far as it leaves
	// them room.
	if y++; t.Title+t.Note != "" || len(t.Cols) > 0 {
		end := p.Text(2, y, design.Fit(t.Title, w-4), cream, true)
		for i, x := range []int{c.name + 1, alsoX + 1, sideX} {
			if s := t.Col(i); s != "" && x > end && (i < 2 || c.side > 0) {
				end = p.Text(x, y, design.Fit(s, w-x), soft, false)
			}
		}
		if note := t.Note; note != "" && end+2+design.Width(note) < w-2 {
			p.Right(w-2, y, note, soft, false)
		}
		y++
	}
	if len(t.Rows) == 0 {
		for _, l := range design.Wrap(t.Empty, w-4) {
			p.Text(2, y, l, soft, false)
			y++
		}
		return y
	}

	for i := range t.Rows {
		r := &t.Rows[i]
		h := 1
		if r.Sub != "" && c.about == 0 && p.Picked(r.ID) {
			h = 2
		}
		on := p.Item(r.ID, 0, y, w, h)
		back, name := zebra(i), white
		switch r.Level {
		case design.Warn:
			name = amber
		case design.Bad:
			back = rust
		}
		if on {
			back, name = cream, ground
		}
		p.Rect(0, y, w, h, back)

		if r.Add {
			p.Text(2, y, design.Fit("+ "+r.Name, w-4), name, true)
			y += h
			continue
		}
		bar := func(x, w int, a *design.Amount) {
			if a == nil {
				return
			}
			u := hues[a.Kind]
			rest := u.rest
			if on {
				rest = design.Mix(back, u.fill, .25)
			}
			fill := filled(a.Part, w)
			p.Rect(x, y, w, 1, rest)
			p.Rect(x, y, fill, 1, u.fill)
			ink := white
			switch {
			case on && fill < design.Width(a.Value)+1:
				ink = ground
			case a.Off:
				ink = pale
			}
			p.Text(x+1, y, design.Fit(a.Value, w-1), ink, on || a.Off)
		}
		p.Text(2, y, design.Fit(r.Name, c.name-3), name, true)
		side, color := r.Side, soft
		if r.Tag.Text != "" {
			side, color = r.Tag.Text, straw
			if r.Tag.Level == design.Bad {
				color = pale
			}
		}
		about := soft
		if on {
			color, about = ground, tan
		}
		if r.Main == nil {
			say := idle
			switch {
			case on:
				say = ground
			case r.New:
				say = straw
			}
			// Where there are columns a told row keeps to them; in a table
			// that only tells, its side is at the end.
			room := w - c.name - 3
			switch {
			case c.about > 0:
				room = bars - 2
				p.Text(sideX, y, design.Fit(side, c.side-2), color, false)
			case side != "" && design.Width(side) < room/2:
				p.Right(w-2, y, side, color, false)
				room -= design.Width(side) + 2
			}
			p.Text(c.name+1, y, design.Fit(r.Text, room), say, false)
		} else {
			if r.Wide {
				bar(c.name, bars, r.Main)
			} else {
				bar(c.name, c.main, r.Main)
				bar(alsoX, c.also, r.Also)
			}
			if c.side > 0 {
				p.Text(sideX, y, design.Fit(side, c.side-2), color, false)
			}
		}
		if c.about > 0 {
			p.Text(aboutX, y, design.Fit(r.Sub, w-aboutX-2), about, false)
		}
		if h == 2 {
			p.Text(2, y+1, design.Fit(r.Sub, w-4), tan, false)
		}
		y += h
	}
	return y
}

// --- the log ---

func (Design) LogLine(p *design.Pen, y, rows int, l *design.LogLine, on bool) (int, design.RGB) {
	// The times are in a gutter, which is where the color of a line is: a
	// block of it is found at a glance, and the text stays easy to read.
	gutter, who := 12, 11
	if p.Phone {
		gutter, who = 9, 7
	}
	side, when, source, ink := even, soft, idle, white
	switch l.Level {
	case design.Warn:
		side, when, source, ink = amber, ember, amber, straw
	case design.Bad:
		side, when, source, ink = coral, ember, pale, pale
	}
	if on {
		when, source, ink = tan, ground, ground
		if l.Level != design.Calm {
			when = ember
		} else {
			side = cream
		}
		p.Rect(0, y, p.W, rows, cream)
	}
	p.Rect(0, y, gutter, rows, side)
	p.Text(2, y, l.When, when, l.Level != design.Calm)
	text := gutter + 1
	if l.Who != "" {
		p.Text(text, y, design.Fit(l.Who, who-1), source, true)
		text += who
	}
	return text, ink
}

// --- details ---

func (Design) Heading(p *design.Pen, y int, title string) int {
	p.Text(0, y, design.Fit(title, p.W), cream, true)
	return y + 1
}

func (Design) Strip(p *design.Pen, x, y, w, h int, l design.Level) design.RGB {
	back, ink := raised, white
	switch l {
	case design.Warn:
		back, ink = amber, ember
	case design.Bad:
		back, ink = coral, ember
	}
	p.Rect(x, y, w, h, back)
	return ink
}

func (Design) Inside(p *design.Pen, y, rows int, list []design.Chart, m design.Moment) int {
	h := min(max(rows/len(list), 4), 9)
	last := 0
	for i, c := range list {
		if len(c.Parts) == 0 {
			last = i
		}
	}
	for i, c := range list {
		n := h
		if k := len(c.Parts); k > 0 {
			n = k + 1
		}
		tile(p, 0, y, p.W, n, c, m, i == last)
		y += n
	}
	return y
}

// --- the rest of Overview ---

func (Design) Behind(p *design.Pen, y int, o *design.Overview) int {
	// Side by side while there are three or fewer of them, with the events
	// as one of them, or else the events go under the rest.
	across := len(o.Behind)
	beside := !p.Phone && across < 3
	if beside {
		across++
	}
	if p.Phone {
		for _, r := range o.Behind {
			y = ranking(p, 0, y+1, p.W, r, o)
		}
		return events(p, 0, y+1, p.W, o)
	}
	const gap = 2
	w := (p.W - gap*(across-1)) / across
	low := y
	for i, r := range o.Behind {
		low = max(low, ranking(p, i*(w+gap), y+1, w, r, o))
	}
	if beside {
		x := len(o.Behind) * (w + gap)
		return max(low, events(p, x, y+1, p.W-x, o))
	}
	return events(p, 0, low+1, p.W, o)
}

func ranking(p *design.Pen, x, y, w int, r design.Ranking, o *design.Overview) int {
	title := r.Title
	if !o.Moment.Live {
		title += " at " + o.Moment.When
	}
	p.Text(x+2, y, design.Fit(title, w-3), cream, true)
	y++
	if len(r.Rows) == 0 {
		p.Text(x+2, y, design.Fit(r.Empty, w-3), soft, false)
		return y + 1
	}
	u := hues[r.Kind]
	nameW := min(18, w*2/5)
	for i, s := range r.Rows {
		on := p.Item(s.ID, x, y, w, 1)
		row, name, rest := zebra(i), said(s.Level, white), u.rest
		if on {
			row, name, rest = cream, ground, design.Mix(cream, u.fill, .25)
		}
		p.Rect(x, y, w, 1, row)
		p.Text(x+2, y, design.Fit(s.Name, nameW-3), name, true)
		bar := w - nameW
		fill := int(design.Clamp(s.Part)*float64(bar) + .5)
		p.Rect(x+nameW, y, bar, 1, rest)
		p.Rect(x+nameW, y, fill, 1, u.fill)
		value := white
		if on && fill < design.Width(s.Value)+1 {
			value = ground
		}
		p.Text(x+nameW+1, y, design.Fit(s.Value, bar-1), value, on)
		y++
	}
	return y
}

func events(p *design.Pen, x, y, w int, o *design.Overview) int {
	p.Text(x+2, y, "Today", cream, true)
	y++
	if len(o.Events) == 0 {
		p.Text(x+2, y, design.Fit("Nothing happened in the last 24 hours.", w-3), soft, false)
		return y + 1
	}
	for i, e := range o.Events {
		on := p.Item(e.ID, x, y, w, 1)
		row, when, say := zebra(i), soft, said(e.Level, idle)
		if e.Here {
			row, when, say = raised, white, said(e.Level, white)
		}
		if on {
			row, when, say = cream, tan, ground
		}
		p.Rect(x, y, w, 1, row)
		p.Text(x+2, y, e.When, when, false)
		p.Text(x+9, y, design.Fit(e.Say, w-10), say, on || e.Here)
		y++
	}
	return y
}

func (Design) Also(p *design.Pen, y int, o *design.Overview) int {
	if len(o.Also) == 0 {
		return y
	}
	y++
	p.Text(2, y, "Worth knowing", cream, true)
	y++
	cols, gap := 1, 2
	if p.W >= 100 {
		cols = 2
	}
	w := (p.W - gap*(cols-1)) / cols
	each := (len(o.Also) + cols - 1) / cols
	for i, r := range o.Also {
		x, row := i/each*(w+gap), y+i%each
		on := p.Item(r.ID, x, row, w, 1)
		back, name, say := zebra(i%each), said(r.Level, white), soft
		if on {
			back, name, say = cream, ground, tan
		}
		p.Rect(x, row, w, 1, back)
		text := design.Fit(r.Say, w/2-2)
		p.Text(x+2, row, design.Fit(r.Name, w-design.Width(text)-6), name, on)
		p.Right(x+w-2, row, text, say, false)
	}
	return y + each + 1
}
