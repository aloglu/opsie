package design

import (
	"strconv"
	"strings"
)

// What's open is a popup, or on a phone a page. First it's a card: the short
// of something, its readings in big figures, and what can be done about it, a
// row each. All there is to say is in its details, which are the same popup,
// only wider and with nothing to do in them.

const (
	popupWidth = 100
	// cardWidth is how wide a card is, and cardWide one with three readings,
	// so that they fit beside each other in big digits.
	cardWidth = 66
	cardWide  = 78
	// factName is how wide the names of facts are at most, and factsApart
	// the width from which they're in two columns.
	factName   = 16
	factsApart = 70
)

// CardText is how wide the text on a card is.
const CardText = cardWidth - 2*popupPad

// popupPad is what's free at both sides of what a popup says.
const popupPad = 4

// detailPage is it as a phone's page.
func (f *frame) detailPage(bottom int) {
	t := f.s.Detail
	high, way := 4, 3
	if f.H < 20 {
		high, way = 2, 1
	}
	ink := f.detailHead(0, 0, f.W, high, t)
	row := (high - 1) / 2
	f.Text(2, row, Fit(t.Title, f.W-7), ink, true)
	end := f.W - 2
	if t.Place != "" {
		// Under the way out, each side big enough for a thumb.
		end = f.W - Width(t.Place) - 10
		f.jumps(f.W-Width(t.Place)-10, row+1, min(high-2, 1), t, ink)
	}
	f.state(2, row+1, end-2, t, ink)
	f.Right(f.W-2, row, "✕", ink, true)
	f.Tap(f.W-7, 0, 7, row+1, Close, "")

	// An empty row over the way out keeps it apart from what's above it.
	room := bottom - high - way - 1
	figs := f.figureRows(t, f.W, room)
	if figs > 0 && 1+f.body(f.W-2*bleed, f.pal.Ground, t, 0, figs, 2).H > room-figs {
		figs = figs / 6 * 5 // a row less for each, for more of what's under them
	}
	if figs > 0 {
		f.figures(0, high, f.W, figs, t.Charts)
	}
	if n, to := f.detail(0, high+figs, f.W, room-figs, 2, figs, f.pal.Ground, t); to > 0 {
		// In the empty row, so nothing moves for it.
		say := "more ↓"
		if n > 0 {
			say = strconv.Itoa(n) + " " + say
		}
		f.Text((f.W-Width(say))/2, bottom-way-1, say, f.pal.Soft, false)
		f.Tap(0, bottom-way-1, f.W, 1, ScrollTo, strconv.Itoa(to))
	}

	// The way out is always in the same place, and always as big. What the
	// charts show is beside it: a phone has no line of keys for that.
	x, w := 1, f.W-2
	if t.Span != "" {
		w = (w - 1) / 2
		f.button(x, bottom-way, w, way, t.Span, false)
		f.Tap(x, bottom-way, w, way, PressButton, SpanKey)
		x, w = x+w+1, f.W-2-w-1
	}
	_, label := t.way()
	f.button(x, bottom-way, w, way, label, t.wayLit())
	f.Tap(x, bottom-way, w, way, PressButton, CloseKey)
}

// popupW is how wide a popup is.
func (f *frame) popupW() int {
	if f.W >= 100 {
		return min(popupWidth, f.W-12)
	}
	return f.W - 4
}

// figureLeast is how wide the field of a reading is at least: big digits
// don't fit in less.
const figureLeast = 14

// figureRows is how tall the readings of a card are that's w wide, if there's
// room for them: if there isn't, they're facts, among what it says.
func (f *frame) figureRows(t *Detail, w, room int) int {
	if !t.Brief || len(t.Charts) == 0 || w/len(t.Charts) < figureLeast {
		return 0
	}
	rows := 7
	switch {
	case f.Phone:
		rows = 6
	case f.Short:
		rows = 5
	}
	if room-rows < 8 {
		return 0
	}
	// Three that don't fit beside each other are in two rows of fields.
	if len(t.Charts) == 3 && w/3 < f.figureFits() && room-2*rows >= 8 {
		return 2 * rows
	}
	return rows
}

// figureFits is how wide the field of a reading has to be for one like
// 24.7 Gbps in big digits.
func (f *frame) figureFits() int { return f.Margin() + 19 }

// figures are the readings of a card, h rows in all. If they're in two rows of
// fields, the first has one of its own.
func (f *frame) figures(x, y, w, h int, list []Chart) {
	if h >= 10 { // see figureRows
		h /= 2
		f.d.Figures(f.Pen, x, y, w, h, list[:1])
		y, list = y+h, list[1:]
	}
	f.d.Figures(f.Pen, x, y, w, h, list)
}

// detailHead is the head of what's open: on the color of how it is, or that of
// an action while it's being measured and once that's over.
func (f *frame) detailHead(x, y, w, h int, t *Detail) RGB {
	if t.Stage == Asking {
		return f.d.Strip(f.Pen, x, y, w, h, t.Level, t.Section)
	}
	ink, _ := f.d.Act(f.Pen, x, y, w, h, t.Stage, t.Level, t.Part)
	return ink
}

// detailPopup is it over the page: a head on the color of how it is, what
// there is to say, and under that what can be done. In the head it's as on a
// phone: how it is under its name, and where it is under the way out. Without
// rows to spare all of that is in one.
func (f *frame) detailPopup() {
	t := f.s.Detail
	w := f.popupW()
	if t.Brief {
		wide := cardWidth
		if len(t.Charts) == 3 {
			wide = cardWide
		}
		w = min(w, wide)
	}
	const pad = popupPad
	high, top, air := 4, 2, 1
	if f.Short {
		high, top = 1, 1
	}
	most := f.H - 2*top
	figs := f.figureRows(t, w, most-high)
	need := f.body(w-2*pad, f.pal.Panel, t, 0, figs, 1).H
	if !t.Brief {
		need += 5 * len(t.Charts) // they'd like a few more rows than they have to have
	}
	if f.Short && high+figs+1+need >= most {
		air = 0
	}
	h := min(most, high+figs+1+need+air)
	x, y := (f.W-w)/2, top+(most-h)/3
	f.dim(Close, "")
	f.Rect(x, y, w, h, f.pal.Panel)
	f.Tap(x, y, w, h, Stay, "")

	ink := f.detailHead(x, y, w, high, t)
	row := y + (high-1)/2
	// The way out is in the head, lit like anything else that's chosen.
	key, label := t.way()
	long := Width(key) + Width(label) + 3
	end := x + w - pad - long + 1
	if t.wayLit() {
		f.Rect(end, row, long, 1, f.pal.Pick)
		f.Text(f.Text(end+1, row, key, f.pal.OnPick, true)+1, row, label, f.pal.OnPick, true)
	} else {
		f.Text(f.Text(end+1, row, key, ink, false)+1, row, label, ink, true)
	}
	end -= 2
	if high > 1 {
		f.Text(x+pad, row, Fit(t.Title, end-x-pad), ink, true)
		row, end = row+1, x+w-pad
	}
	if t.Place != "" {
		end -= Width(t.Place) + 7
		f.jumps(end, row, 0, t, ink)
		end -= 2
	}
	at := x + pad
	if high == 1 {
		at = f.Text(at, row, Fit(t.Title, end-at), ink, true) + 2
	}
	f.state(at, row, end-at, t, ink)

	if figs > 0 {
		f.figures(x, y+high, w, figs, t.Charts)
	}
	f.detail(x, y+high+figs, w, h-high-figs-air, pad, figs, f.pal.Panel, t)
	f.Tap(x+w-pad-long-1, y, pad+long+1, high, PressButton, CloseKey)
}

// state is how it is, in as much of w columns as it takes: its first part has
// a color of its own if that's fine, and the rest only tells.
func (f *frame) state(x, y, w int, t *Detail, ink RGB) {
	color := f.pal.Value(t.Tone, ink)
	if color == ink || t.Tone == Unset || t.Level != Calm {
		f.Text(x, y, inParts(t.State, w), ink, false)
		return
	}
	word, rest, more := strings.Cut(inParts(t.State, w-wordRoom), " · ")
	x = f.d.Word(f.Pen, x, y, word, color)
	if more {
		f.Text(x, y, " · "+rest, ink, false)
	}
}

// wordRoom is how many columns a design may add to what it writes with Word.
const wordRoom = 2

// inParts is as many of the parts of a state, such as "warning · 2283/tcp",
// as fit in w columns, or what fits of the first.
func inParts(s string, w int) string {
	for Width(s) > w {
		i := strings.LastIndex(s, " · ")
		if i < 0 {
			break
		}
		s = s[:i]
	}
	return Fit(s, w)
}

// jumps are the ways to the items before and after, with where this one is
// between them. more is how many rows under it they also take taps on.
func (f *frame) jumps(x, y, more int, t *Detail, ink RGB) {
	w := Width(t.Place)
	f.Text(x+1, y, "‹", ink, true)
	f.Text(x+4, y, t.Place, ink, false)
	f.Text(x+w+6, y, "›", ink, true)
	f.Tap(x-1, y, 4+w/2, 1+more, Jump, "back")
	f.Tap(x+3+w/2, y, w-w/2+5, 1+more, Jump, "next")
}

// detail is what's under the head, h rows of it and the first of them empty,
// or on a phone the design's if charts come first (see Design.Inside):
// what there is to say, and what can be done. That's always in sight and the
// rest scrolls, unless there's so little room, or so much to do, that all of
// it has to scroll. On a phone it always does. figs is how tall the readings
// over it are.
//
// If there's more under what's in sight, to is the row to scroll to for the
// next of it, and more how many choices are there.
func (f *frame) detail(x, y, w, h, pad, figs int, ground RGB, t *Detail) (more, to int) {
	iw := w - 2*pad
	if !f.Phone || t.Brief || len(t.About) > 0 || len(t.Charts) == 0 {
		y, h = y+1, h-1
	}
	each, foot := 1, 0
	if len(t.Choices) > 0 {
		foot = choiceRows(t.Choices, 1)
		if f.Phone {
			// As big as there's room for, and at least so big that a thumb
			// finds it.
			bare := *t
			bare.Choices = nil
			each = 3
			if left := h - f.body(iw, ground, &bare, 0, figs, 1).H - 1; bigRows(t.Choices, w, 3) > left {
				each = 2
			}
		}
	}
	fixed := foot > 0 && !f.Phone
	if fixed {
		bare := *t
		bare.Choices = nil
		say := f.body(iw, ground, &bare, 0, figs, 1).H
		if fixed = h-foot-1 >= min(say, 4); fixed {
			p := f.scroll(iw+2*bleed, ground)
			f.choiceList(p, 0, 1, t)
			f.paste(p.Canvas, 0, x+pad-bleed, y+h-foot, foot)
			f.keep(p.targets, 0, x+pad-bleed, y+h-foot, foot)
			if h -= foot + 1; say == 0 {
				h = 0
			}
			t = &bare
		}
	}
	room := max(h, 0)
	body := f.body(iw, ground, t, room, figs, each)
	f.out.Most = max(body.H-room, 0)
	at := f.v.Inside
	if f.v.Seek && body.picked[1] > 0 {
		at = min(max(at, body.picked[1]-room), body.picked[0])
		if body.picked[1] <= room {
			at = 0 // with what's over it
		}
	}
	f.out.Inside = min(max(at, 0), f.out.Most)
	f.paste(body.Canvas, f.out.Inside, x+pad-bleed, y, min(room, body.H-f.out.Inside))
	f.keep(body.targets, f.out.Inside, x+pad-bleed, y, room)
	f.bar(x+w-1, y, room, body.H, f.out.Inside)

	end := f.out.Inside + room
	if f.out.Inside == f.out.Most {
		return 0, 0
	}
	if f.Phone && len(t.Choices) > 0 {
		// Those with text that's out of sight. What's under the last one's
		// text is nothing to scroll for.
		tops := bigTops(t.Choices, w, each)
		first := body.H - bigRows(t.Choices, w, each)
		for i, c := range t.Choices {
			last := first + tops[i] + each/2
			if each > 1 && !c.besides(w) {
				last++
			}
			if last >= end {
				more++
			}
		}
		if more == 0 {
			return 0, 0
		}
	}
	// Two rows stay, to see where it goes on.
	return more, min(f.out.Inside+max(room-2, 1), f.out.Most)
}

// bleed is how far the bands of lists reach out on both sides of what's in
// details, so that the names in them are under everything else.
const bleed = 2

// body is everything there is to say about something, w wide with a bleed
// on both sides, and under it what can be done, each a row as tall as each.
// Charts get what room there is, and at least what they need. On a card
// they're only readings, over all of this, or if there's no room for that
// (figs is 0) facts.
func (f *frame) body(w int, ground RGB, t *Detail, room, figs, each int) *Pen {
	if t.Brief && len(t.Charts) > 0 {
		short := *t
		short.Charts = nil
		if figs == 0 {
			short.Facts = nil
			for _, c := range t.Charts {
				short.Facts = append(short.Facts, Fact{Name: c.Name, Value: strings.TrimSpace(c.Figure + c.Unit)})
			}
			short.Facts = append(short.Facts, t.Facts...)
		}
		t = &short
	}
	out, p := f.scroll(w+2*bleed, ground), f.scroll(w, ground)
	// add puts what's drawn on p on it so far, and what's on a canvas of
	// the full width under that.
	done := 0
	add := func(y int) {
		p.grow(y)
		out.grow(y)
		out.paste(p.Canvas, done, bleed, done, y-done)
		out.keep(p.targets, 0, bleed, 0, y)
		if p.picked[1] > 0 {
			out.picked = p.picked
		}
		p.targets, p.picked = nil, [2]int{}
		done = y
	}
	charts := 0
	if len(t.Charts) > 0 {
		// How much the rest takes is known once it's drawn.
		bare := *t
		bare.Charts = nil
		charts = max(room-f.body(w, ground, &bare, 0, figs, each).H-1, 0)
	}
	y := 0
	gap := func() {
		if y > 0 {
			y++
		}
	}
	for _, s := range t.About {
		if s == "" {
			y++
		}
		for _, l := range Wrap(s, w) {
			p.Styled(0, y, l)
			y++
		}
	}
	if len(t.Charts) > 0 {
		gap()
		if f.Phone {
			// From edge to edge, as on its pages.
			add(y)
			y = f.d.Inside(out, y, charts, t.Charts, t.Moment)
			p.grow(y)
			done = y
		} else {
			y = f.d.Inside(p, y, charts, t.Charts, t.Moment)
		}
	}
	if len(t.Facts) > 0 {
		gap()
		y = f.facts(p, y, t)
	}
	if len(t.Text) > 0 {
		gap()
		for _, s := range t.Text {
			if s == "" {
				y++
			}
			for _, l := range Wrap(s, w) {
				p.Styled(0, y, l)
				y++
			}
		}
	}
	tables := lineUp(t.Tables, w+2*bleed)
	for i := range tables {
		// The rows of a page's tables, which here are links.
		add(y)
		out.selected = t.Lit
		from := len(out.targets)
		y = f.d.Table(out, y+min(y, 1)-1, &tables[i])
		for i := range out.targets[from:] {
			if g := &out.targets[from+i]; g.Do == Open { // and not an arrow
				g.Do = FollowLink
			}
		}
		p.grow(y)
		done = y
	}
	if len(t.Links) > 0 {
		gap()
		if t.LinksTitle != "" {
			y = f.d.Heading(p, y, t.LinksTitle)
		}
		add(y)
		y = f.links(out, y, t)
		p.grow(y)
		done = y
	}
	if len(t.Log) > 0 {
		gap()
		y = f.d.Heading(p, y, t.LogTitle)
		say := 0
		for _, l := range t.Log {
			if l.When != "" {
				say = 6
			}
		}
		// On the ground the Logs page has, with a column of it to spare.
		in := 1
		if f.Phone {
			in = 0
		}
		p.Rect(0, y, w, len(t.Log), f.pal.Ground)
		for _, l := range t.Log {
			times := l.times()
			p.Text(in, y, l.minute(), f.pal.Soft, false)
			ink := [...]RGB{f.pal.Ink, f.pal.WarnText, f.pal.BadText}[l.Level]
			p.Text(in+say, y, Fit(l.Say, w-say-2*in-Width(times)), ink, false)
			p.Right(w-in, y, times, ink, true)
			y++
		}
	}
	add(y)
	if len(t.Choices) > 0 {
		if y > 0 {
			y++
		}
		out.grow(y)
		f.choiceList(out, y, each, t)
	}
	return out
}

// links are rows that open other things.
func (f *frame) links(p *Pen, y int, t *Detail) int {
	for _, r := range t.Links {
		name, say := f.pal.Link, f.pal.Said(r.Level, false, f.pal.Soft)
		on := r.ID == t.Lit
		if on {
			p.Rect(0, y, p.W, 1, f.pal.Pick)
			name = Readable(name, f.pal.Pick)
			say = Readable(f.pal.Said(r.Level, false, f.pal.OnPick), f.pal.Pick)
			p.picked = [2]int{y, y + 1}
		}
		text := Fit(r.Say, p.W*3/5)
		p.Text(bleed, y, Fit(r.Name, p.W-Width(text)-2*bleed-2), name, on)
		p.Right(p.W-bleed, y, text, say, false)
		p.Tap(0, y, p.W, 1, FollowLink, r.ID)
		y++
	}
	return y
}

func (f *frame) facts(p *Pen, y int, t *Detail) int {
	list := t.Facts
	names := 0
	for _, a := range list {
		names = max(names, Width(a.Name)+2)
	}
	names = min(names, factName)
	one := func(x, y, w int, a Fact) int {
		p.Text(x, y, Fit(a.Name, names-1), f.pal.Soft, false)
		from := y
		for _, l := range Wrap(a.Value, w-names) {
			f.value(p, x+names, y, l, a, t.Lit)
			y++
		}
		return max(y, from+1)
	}
	if p.W < factsApart {
		for _, a := range list {
			y = one(0, y, p.W, a)
		}
		return y
	}
	// In two columns, each name under the one above it. What's too long for
	// a column has the whole width, and so has what goes on in rows without
	// a name.
	const between = 4
	half := (p.W - between) / 2
	left := false // the left column of this row is taken
	for i, a := range list {
		long := Width(a.Value) > half-names || a.Name == "" || i+1 < len(list) && list[i+1].Name == ""
		switch {
		case long:
			if left {
				y, left = y+1, false
			}
			y = one(0, y, p.W, a)
		case left:
			y, left = one(half+between, y, half, a), false
		default:
			one(0, y, half, a)
			left = true
		}
	}
	if left {
		y++
	}
	return y
}

// value is what a fact says. One that opens something is a link.
func (f *frame) value(p *Pen, x, y int, s string, a Fact, lit string) int {
	if a.ID == "" {
		return p.Styled(x, y, s)
	}
	p.Tap(x, y, Width(s), 1, FollowLink, a.ID)
	if a.ID != lit {
		return p.styled(x, y, s, Link, nil)
	}
	p.Rect(x, y, Width(s), 1, f.pal.Pick)
	p.picked = [2]int{y, y + 1}
	return p.styled(x, y, s, Link, &f.pal.Pick)
}

const (
	// CloseKey is the key that closes what's open, and SpanKey the one that
	// has its charts show another stretch of time.
	CloseKey = "esc"
	SpanKey  = "h"
)

// way is the way out: its key, and what it's called.
func (t *Detail) way() (key, label string) {
	if t.Back {
		return CloseKey, "Back"
	}
	return CloseKey, "Close"
}

// wayLit reports whether the way out is what's lit: it comes after all that
// can be chosen.
func (t *Detail) wayLit() bool { return t.Lit == "" && t.Picked == len(t.Choices) }

// button is one with its name in the middle, as a phone has them.
func (f *frame) button(x, y, w, h int, label string, on bool) {
	back, ink := f.pal.Button, f.pal.Ink
	if on {
		back, ink = f.pal.Pick, f.pal.OnPick
	}
	f.Rect(x, y, w, h, back)
	name := Fit(label, w-2)
	f.Text(x+(w-Width(name))/2, y+h/2, name, ink, true)
}

// choiceRows is how many rows choices take, each of them each rows tall, with
// an empty one between two groups.
func choiceRows(list []Choice, each int) int {
	n := len(list) * each
	for i := 1; i < len(list); i++ {
		if list[i].Group != list[i-1].Group {
			n++
		}
	}
	return n
}

// choiceList is what can be done, in its groups, over the whole width of p.
func (f *frame) choiceList(p *Pen, y, each int, t *Detail) {
	if f.Phone {
		lit := t.Picked
		if t.Lit != "" {
			lit = -1
		}
		f.bigList(p, y, each, t.Choices, lit, PressButton)
		return
	}
	p.grow(y + choiceRows(t.Choices, each))
	names := 0
	for _, c := range t.Choices {
		names = max(names, Width(c.Label))
	}
	for i, c := range t.Choices {
		if i > 0 && c.Group != t.Choices[i-1].Group {
			y++
		}
		on := t.Lit == "" && i == t.Picked
		back := f.pal.Foot
		if i%2 == 0 {
			back = Mix(f.pal.Panel, f.pal.Foot, .55) // so that each row stands apart
		}
		p.Rect(0, y, p.W, each, back)
		f.choiceRow(p, 0, y, p.W, c, on, 1, max(choiceSayCard, names+8))
		p.Tap(0, y, p.W, each, PressButton, c.Key)
		if on {
			p.picked = [2]int{y, y + each}
		}
		y += each
	}
}

// input is a line to type in, with what's wrong with it under it.
func (f *frame) input(p *Pen, x, y, w int, in *Input) {
	p.Rect(x, y, w, 1, f.pal.Button)
	value := []rune(Clean(in.Value))
	at := min(max(in.At, 0), len(value))
	// The end of what's too long to show is what's being typed.
	from := at
	for wide := 0; from > 0; from-- {
		if wide += Width(string(value[from-1])); wide > w-3 {
			break
		}
	}
	if len(value) == 0 {
		p.Text(x+1, y, Fit(in.Hint, w-2), f.pal.Soft, false)
	} else {
		p.Text(x+1, y, ansiCut(string(value[from:]), w-2), f.pal.Ink, false)
	}
	p.Invert(x+1+Width(string(value[from:at])), y)
	if in.Error != "" {
		p.Text(x, y+1, Fit(in.Error, w), f.pal.BadText, false)
	} else {
		p.Text(x, y+1, Fit(in.Note, w), f.pal.Good, false)
	}
}

func ansiCut(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	return strings.TrimSuffix(Fit(s, w+1), "…")
}
