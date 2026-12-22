package design

import (
	"slices"
	"sync"
)

// Where the layouts change, in columns and rows.
const (
	// phoneBelow is the width under which the pages are along the bottom
	// and everything is in one column. The ten pages' names need this much
	// to be beside each other.
	phoneBelow = 76
	// shortBelow is the height under which the charts are smaller and
	// scroll away with the rest, and the empty rows round them go.
	shortBelow = 32
	// navRows is how tall the pages along a phone's bottom are.
	navRows = 3
)

// View is where things are scrolled to.
type View struct {
	Scroll int
	// Follow scrolls to the selected item.
	Follow bool
	// Inside is how far the details are scrolled, and Seek scrolls them to
	// the link that's lit.
	Inside int
	Seek   bool
	// Act is how far what an action says is scrolled, and End keeps it at
	// the end of what it prints.
	Act int
	End bool
	// Bar shows where you are in what doesn't all fit. It's only there for
	// a while after you scrolled.
	Bar bool
	// Targets is an optional backing slice reused for Drawing.Targets to
	// avoid allocating a fresh target slice every animation frame.
	Targets []Target
}

// Drawing is a screen that's been drawn.
type Drawing struct {
	// Screen is it as a canvas, from Compose, and Text as text, from Draw.
	Screen  *Canvas
	Text    string
	Targets []Target
	// Scroll is where the page ended up, within what there is of it.
	Scroll int
	// Inside is the same for the details, and Most how far they go. Act and
	// ActMost are the action's.
	Inside, Most int
	Act, ActMost int

	// bars are scroll bars that would be drawn if View.Bar were set.
	bars []scrollBarSpec
}

type scrollBarSpec struct {
	x, y, thumb int
	ink         RGB
}

// ShowBars paints the scroll bars onto Screen without re-composing it.
func (d *Drawing) ShowBars() {
	if d.Screen == nil {
		return
	}
	for _, b := range d.bars {
		d.Screen.Tint(b.x, b.y, 1, b.thumb, b.ink, .2)
	}
	d.bars = nil
}

// IsPhone reports whether a screen this wide gets the phone layout.
func IsPhone(w int) bool { return w < phoneBelow }

// spareTargets reuses scratch target slices for intermediate pens inside Compose.
var spareTargets = sync.Pool{New: func() any { s := make([]Target, 0, 256); return &s }}

// frame draws one screen.
type frame struct {
	d    Design
	pal  Palette
	s    *Screen
	v    View
	w, h int
	out  Drawing
	*Pen
	// canvases are all that was drawn on, to use again.
	canvases []*Canvas
	// scratchPens hold intermediate target slices to return to spareTargets.
	scratchPens []*Pen
}

// pen draws on a canvas of this screen.
func (f *frame) pen(c *Canvas) *Pen {
	f.canvases = append(f.canvases, c)
	return &Pen{Canvas: c, Phone: IsPhone(f.w), Short: f.h < shortBelow, pal: f.pal, selected: f.s.Selected}
}

// scroll is a canvas as tall as what's drawn on it.
func (f *frame) scroll(w int, ground RGB) *Pen {
	p := f.pen(&Canvas{W: w, ground: ground, tall: true, cells: newCells()})
	p.targets = (*spareTargets.Get().(*[]Target))[:0]
	f.scratchPens = append(f.scratchPens, p)
	return p
}

// Draw draws a screen in a design, as text.
func Draw(d Design, w, h int, s *Screen, v View) Drawing {
	out := Compose(d, w, h, s, v)
	out.Text = out.Screen.String()
	out.Screen.done()
	out.Screen = nil
	return out
}

// Compose draws a screen in a design, for a Painter.
func Compose(d Design, w, h int, s *Screen, v View) Drawing {
	f := &frame{d: d, pal: d.Palette(), s: s, v: v, w: w, h: h, out: Drawing{Scroll: v.Scroll}}
	f.Pen = f.pen(NewCanvas(w, h, f.pal.Ground))
	if v.Targets != nil {
		f.Pen.targets = v.Targets[:0]
	}
	top, end := 1, h-1
	if f.Phone {
		top, end = 0, h-navRows
	}
	under := end // what's in sight whatever is open: the keys, or the pages
	if s.Bar != nil {
		end -= f.barRows()
	}

	switch {
	case s.Act != nil && f.Phone:
		// It's a page of its own.
	case s.Menu && f.Phone:
		d.Menu(f.Pen, top, end, s)
	case f.Phone && s.Find != nil:
		f.find(top, end)
	case f.Phone && s.Detail != nil:
		f.detailPage(end)
	case s.Log != nil:
		f.log(top, end)
	default:
		f.page(top, end)
	}
	if f.Phone {
		d.Nav(f.Pen, under, s)
	} else {
		d.Nav(f.Pen, 0, s)
	}
	if s.Bar != nil {
		f.actBar(end, under-end, s.Bar)
	}
	switch {
	case s.Act != nil:
		f.act(end, s.Act)
	case f.Phone:
	default:
		if s.Detail != nil {
			f.detailPopup()
		}
		if s.Find != nil {
			f.find(top, under)
		}
	}
	if !f.Phone {
		// Over whatever is open: they're the keys that work there.
		f.hints(under, s.Hints)
	}
	// Right above the keys, or a phone's pages, which stay in sight.
	f.flash(end-1, s.Flash)
	f.out.Screen, f.out.Targets = f.Canvas, f.targets
	for _, c := range f.canvases[1:] {
		c.done()
	}
	for _, p := range f.scratchPens {
		t := p.targets
		clear(t)
		t = t[:0]
		p.targets = nil
		spareTargets.Put(&t)
	}
	return f.out
}

// page is a page of charts and items. It's drawn as tall as it is, and then
// as much of it as fits is put on the screen.
func (f *frame) page(top, end int) {
	// An empty row sets what's at the top of a page apart, where there are
	// rows to spare.
	air := 1
	if f.Short {
		air = 0
	}
	head := func(p *Pen) int { return 0 }
	rest := func(p *Pen, y int) int { return y }
	switch o, s := f.s.Overview, f.s.Sheet; {
	case o != nil:
		head = func(p *Pen) int {
			// The charts come first: nothing is over them. What there is to
			// say is right under them.
			y := 0
			if len(o.Charts) > 0 {
				y = f.d.Charts(p, air, o.Charts, o.Moment)
			}
			return f.say(p, y+air, []Note{{Text: o.Title}, o.Soon}, o.Moment)
		}
		rest = func(p *Pen, y int) int {
			if len(o.Needs) > 0 {
				y = f.d.Needs(p, y+air, o.Needs)
			}
			return f.d.Below(p, y, o)
		}
	case s != nil:
		head = func(p *Pen) int {
			y := 0
			if len(s.Charts) > 0 {
				y = f.d.Charts(p, air, s.Charts, s.Moment)
			}
			if s.Note.Text != "" || !s.Moment.Live || s.Moment.Range != "" {
				y = f.say(p, y+air, []Note{s.Note}, s.Moment)
			}
			return y
		}
		rest = func(p *Pen, y int) int {
			if len(s.Tiles) > 0 {
				y = f.d.Tiles(p, y+air, s.TilesTitle, TileRows(f.d, f.w, s.Tiles))
			}
			if len(s.Needs) > 0 {
				y = f.d.Needs(p, y+air, s.Needs)
			}
			if len(s.Sections) > 0 {
				y = f.d.Sections(p, y+air, SectionRows(f.d, f.w, s.Sections))
			}
			tables := lineUp(s.Tables, f.w)
			for i := range tables {
				y = f.d.Table(p, y, &tables[i])
			}
			return y
		}
	}

	above, body := f.scroll(f.w, f.pal.Ground), f.scroll(f.w, f.pal.Ground)
	pinned := head(above)
	if f.Phone || f.Short || pinned > (end-top)*2/3 {
		// No room to keep the charts in sight: they scroll with the rest.
		above, pinned = f.scroll(f.w, f.pal.Ground), 0
	}
	y := 0
	if pinned == 0 {
		y = head(body)
	}
	length := rest(body, y)

	room := end - top - pinned
	f.out.Scroll = scrolled(f.v, body, length, room)
	f.paste(above.Canvas, 0, 0, top, pinned)
	f.keep(above.targets, 0, 0, top, pinned)
	f.paste(body.Canvas, f.out.Scroll, 0, top+pinned, min(room, length-f.out.Scroll))
	f.keep(body.targets, f.out.Scroll, 0, top+pinned, room)
	f.bar(f.w-1, top+pinned, room, length, f.out.Scroll)
}

// NoteRoom is the least width at which a table that's Noted has a column for
// that, and NotedText how wide the one before it is.
const (
	NoteRoom  = 80
	NotedText = 23
)

// lineUp is the tables under each other as a design draws them w wide: each
// is told how wide the names and the sides of them all are, so that they can
// have the same columns, and has its notes only where there's room for those.
func lineUp(list []Table, w int) []Table {
	list = slices.Clone(list)
	name, side := 0, 0
	for i := range list {
		t := &list[i]
		notes := t.Noted
		if notes {
			t.Rows, t.Noted = slices.Clone(t.Rows), w >= NoteRoom
		}
		for j := range t.Rows {
			r := &t.Rows[j]
			switch {
			case !notes:
			case !t.Noted, Width(r.Text) > NotedText-2:
				r.Sub = "" // there's no room, or what it says has the whole row
			case r.Side != "":
				r.Sub, r.Side = r.Side, ""
			}
			if !r.Add && len(r.Limits) == 0 {
				name, side = max(name, Width(r.Name)), max(side, Width(r.Side), Width(r.Tag.Text))
			}
		}
	}
	for i := range list {
		list[i].Names, list[i].Sides = name, side
	}
	return list
}

// say is what there is to say about a page, a line each, or away from now
// the time and what happened then, in as many rows: nothing under it moves
// when you move through time.
func (f *frame) say(p *Pen, y int, list []Note, m Moment) int {
	live := m
	live.Live = true
	measure := p
	if !m.Live {
		f.d.Title(p, y, Note{}, m)
		measure = f.scroll(p.W, f.pal.Ground)
	}
	end := y
	for _, n := range list {
		if n.Text != "" || live.Range != "" {
			end = f.d.Title(measure, end, n, live)
			live.Range = "" // once, with the first
		}
	}
	return max(end, y+1)
}

// scrolled is how far down a page is shown: where it was, or far enough to
// see the selected item.
func scrolled(v View, p *Pen, length, room int) int {
	at := v.Scroll
	if v.Follow && p.picked[1] > 0 {
		// The first item brings what's above it into sight too.
		from, to := p.picked[0], p.picked[1]
		if first := firstItem(p.targets); first.ID == p.selected {
			from = min(from, max(to+1-room, 0))
			if to < room {
				from = 0
			}
		}
		if to+1 > at+room {
			at = to + 1 - room
		}
		if from < at {
			at = from
		}
	}
	return min(max(at, 0), max(length-room, 0))
}

func firstItem(list []Target) Target {
	for _, t := range list {
		if t.Do == Open {
			return t
		}
	}
	return Target{}
}

// bar shows how much of something there is and where you are in it, if it
// doesn't all fit. It's over what's there, so nothing moves for it.
func (f *frame) bar(x, y, room, length, at int) {
	if most := length - room; most > 0 && room > 0 {
		thumb := max(room*room/length, 1)
		by := y + (room-thumb)*at/most
		if f.v.Bar {
			f.Tint(x, by, 1, thumb, f.pal.Ink, .2)
		} else {
			f.out.bars = append(f.out.bars, scrollBarSpec{x: x, y: by, thumb: thumb, ink: f.pal.Ink})
		}
	}
}

// keep takes over the targets of what was pasted: rows from on, shown at
// column x from row top down.
func (p *Pen) keep(list []Target, from, x, top, rows int) {
	if len(list) == 0 {
		return
	}
	p.targets = slices.Grow(p.targets, len(list))
	for _, t := range list {
		a, z := max(t.Y-from, 0), min(t.Y-from+t.H, rows)
		if z <= a {
			continue
		}
		t.X, t.Y, t.H = t.X+x, top+a, z-a
		p.targets = append(p.targets, t)
	}
}

// dim puts everything so far behind what's drawn next. A tap on it closes
// that, as do says.
func (f *frame) dim(do Do, id string) {
	f.Tint(0, 0, f.W, f.H, f.pal.Ground, .72)
	f.targets = nil
	f.Tap(0, 0, f.W, f.H, do, id)
}

// hints are the keys that work, as many as fit. The last one, which lists
// them all, always does.
func (f *frame) hints(y int, list []Hint) {
	width := func() int {
		n := 0
		for _, h := range list {
			n += Width(h.Key) + Width(h.Label) + 4
			if h.Input != nil {
				n += f.typedWidth()
			}
		}
		return n
	}
	// The last two are on every page, in the same order, and stay while
	// there's room for two.
	for len(list) > 1 && width() > f.W {
		i := max(len(list)-3, 0)
		list = slices.Delete(slices.Clone(list), i, i+1)
	}
	x := 2
	for _, h := range list {
		f.Tap(x-1, y, Width(h.Key)+Width(h.Label)+3, 1, Press, h.Key)
		x = f.Text(x, y, h.Key, f.pal.Ink, true) + 1
		if h.Input != nil {
			f.input(f.Pen, x, y, f.typedWidth(), h.Input)
			x += f.typedWidth() + 3
			continue
		}
		x = f.Text(x, y, h.Label, f.pal.Soft, false) + 3
	}
}

// typedWidth is how wide a field in the line of keys is.
func (f *frame) typedWidth() int { return min(40, f.W/3) }

// flash is the latest message, over the row it's given.
func (f *frame) flash(y int, n Note) {
	if n.Text == "" {
		return
	}
	color := f.pal.OnPick
	if n.Level != Calm {
		color = f.pal.OnLevel
	}
	f.Rect(0, y, f.W, 1, f.pal.Level(n.Level, f.pal.Pick))
	f.Text(2, y, Fit(n.Text, f.W-4), color, true)
	f.Tap(0, y, f.W, 1, Dismiss, "")
}
