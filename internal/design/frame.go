package design

// Where the layouts change, in columns and rows.
const (
	// phoneBelow is the width under which the pages are along the bottom
	// and everything is in one column. The ten pages' names need this much
	// to be beside each other.
	phoneBelow = 76
	// besideFrom is the width from which an item's details are beside the
	// list it's in, which is then listWidth wide.
	besideFrom = 104
	listWidth  = 64
	// shortBelow is the height under which the charts are smaller and
	// scroll away with the rest.
	shortBelow = 32
	navRows    = 3
)

// View is where things are scrolled to.
type View struct {
	Scroll int
	// Follow scrolls to the selected item.
	Follow bool
	// Inside is how far the details are scrolled.
	Inside int
}

// Drawing is a screen that's been drawn.
type Drawing struct {
	Text    string
	Targets []Target
	// Scroll is where the page ended up, within what there is of it.
	Scroll int
	// Inside is the same for the details, and Most how far they go.
	Inside, Most int
}

// IsPhone reports whether a screen this wide gets the phone layout.
func IsPhone(w int) bool { return w < phoneBelow }

// IsBeside reports whether a page of tables this wide has the selected
// item's details beside it.
func IsBeside(w int) bool { return w >= besideFrom }

// frame draws one screen.
type frame struct {
	d    Design
	pal  Palette
	s    *Screen
	v    View
	w, h int
	out  Drawing
	*Pen
}

// pen draws on a canvas of this screen.
func (f *frame) pen(c *Canvas) *Pen {
	return &Pen{Canvas: c, Phone: IsPhone(f.w), Short: f.h < shortBelow, pal: f.pal, selected: f.s.Selected}
}

// scroll is a canvas as tall as what's drawn on it.
func (f *frame) scroll(w int, ground RGB) *Pen {
	return f.pen(&Canvas{W: w, ground: ground, tall: true})
}

// Draw draws a screen in a design.
func Draw(d Design, w, h int, s *Screen, v View) Drawing {
	f := &frame{d: d, pal: d.Palette(), s: s, v: v, w: w, h: h, out: Drawing{Scroll: v.Scroll}}
	f.Pen = f.pen(NewCanvas(w, h, f.pal.Ground))
	top, end := 1, h-1
	if f.Phone {
		top, end = 0, h-navRows
	}

	switch {
	case s.Menu && f.Phone:
		d.Menu(f.Pen, top, end, s)
	case f.Phone && s.Find != nil:
		f.find(top, end)
	case f.Phone && s.Detail != nil && s.Detail.Open:
		f.detailPage(end)
	case s.Log != nil:
		f.log(top, end)
	default:
		f.page(top, end)
	}
	if f.Phone {
		d.Nav(f.Pen, end, s)
	} else {
		d.Nav(f.Pen, 0, s)
		f.hints(end, s.Hints)
		if s.Detail != nil && s.Detail.Open && !f.beside() {
			f.detailPopup()
		}
		if s.Find != nil {
			f.find(top, end)
		}
	}
	if s.Ask != nil {
		f.ask(s.Ask)
	}
	if f.Phone {
		f.flash(end-1, s.Flash)
	} else {
		f.flash(end, s.Flash)
	}
	f.out.Text, f.out.Targets = f.String(), f.targets
	return f.out
}

func (f *frame) beside() bool { return f.s.Sheet != nil && IsBeside(f.w) }

// page is a page of charts and items. It's drawn as tall as it is, and then
// as much of it as fits is put on the screen.
func (f *frame) page(top, end int) {
	head := func(p *Pen) int { return 0 }
	rest := func(p *Pen, y int) int { return y }
	switch o, s := f.s.Overview, f.s.Sheet; {
	case o != nil:
		head = func(p *Pen) int {
			y := f.d.Needs(p, f.d.Title(p, 0, Note{Text: o.Title}, o.Moment), o)
			if len(o.Charts) > 0 {
				y = f.d.Charts(p, y, o.Charts, o.Moment)
			}
			return y
		}
		rest = func(p *Pen, y int) int { return f.d.Also(p, f.d.Behind(p, y, o), o) }
	case s != nil:
		head = func(p *Pen) int {
			y := 0
			if len(s.Charts) > 0 {
				y = f.d.Charts(p, 0, s.Charts, s.Moment)
			}
			if s.Note.Text != "" || !s.Moment.Live {
				y = f.d.Title(p, y, s.Note, s.Moment)
			}
			return y
		}
		rest = func(p *Pen, y int) int {
			for i := range s.Tables {
				y = f.d.Table(p, y, &s.Tables[i])
			}
			return y
		}
	}

	lw, beside := f.w, f.beside()
	if beside {
		lw = listWidth
	}
	above, body := f.scroll(f.w, f.pal.Ground), f.scroll(lw, f.pal.Ground)
	body.Beside, body.Away = beside, beside && f.s.Detail != nil && f.s.Detail.Open
	pinned := head(above)
	if !beside && (f.Phone || f.Short || pinned > (end-top)*2/3) {
		// No room to keep the charts in sight: they scroll with the rest.
		above, pinned = f.scroll(f.w, f.pal.Ground), 0
	}
	// Beside details the charts can't scroll with a list that's narrower
	// than they are, so where there's no room they give way to it.
	if beside && pinned > (end-top)*2/3 {
		pinned = 0
	}
	y := 0
	if pinned == 0 && !beside {
		y = head(body)
	}
	length := rest(body, y)

	room := end - top - pinned
	f.out.Scroll = scrolled(f.v, body, length, room)
	f.paste(above.Canvas, 0, 0, top, pinned)
	f.keep(above.targets, 0, 0, top, pinned)
	f.paste(body.Canvas, f.out.Scroll, 0, top+pinned, min(room, length-f.out.Scroll))
	f.keep(body.targets, f.out.Scroll, 0, top+pinned, room)
	f.bar(lw-1, top+pinned, room, length, f.out.Scroll)
	if beside {
		f.detailSide(lw+1, top+pinned, f.w-lw-1, room)
	}
}

// scrolled is how far down a page is shown: where it was, or far enough to
// see the selected item.
func scrolled(v View, p *Pen, length, room int) int {
	at := v.Scroll
	if v.Follow && p.picked[1] > 0 {
		// The first item brings what's above it into sight too.
		from, to := p.picked[0], p.picked[1]
		if first := firstItem(p.targets); first.ID == p.selected {
			from = 0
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
// doesn't all fit.
func (f *frame) bar(x, y, room, length, at int) {
	if most := length - room; most > 0 && room > 0 {
		thumb := max(room*room/length, 1)
		f.Tint(x, y+(room-thumb)*at/most, 1, thumb, f.pal.Ink, .2)
	}
}

// keep takes over the targets of what was pasted: rows from on, shown at
// column x from row top down.
func (p *Pen) keep(list []Target, from, x, top, rows int) {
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
		}
		return n
	}
	for len(list) > 1 && width() > f.W {
		list = append(list[:len(list)-2:len(list)-2], list[len(list)-1])
	}
	x := 2
	for _, h := range list {
		f.Tap(x-1, y, Width(h.Key)+Width(h.Label)+3, 1, Press, h.Key)
		x = f.Text(x, y, h.Key, f.pal.Ink, true) + 1
		x = f.Text(x, y, h.Label, f.pal.Soft, false) + 3
	}
}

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
