package design

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Details, the buttons under them, and questions. They're a popup, or on a
// phone a page. What's in them, and its order, is the same.

const (
	popupWidth = 100
	askWidth   = 60
	// factName is how wide the names of facts are at most, and factsApart
	// the width from which they're in two columns.
	factName   = 16
	factsApart = 70
)

// detailPage is them as a phone's page.
func (f *frame) detailPage(bottom int) {
	t := f.s.Detail
	high := 4
	if f.H < 20 {
		high = 2
	}
	ink := f.d.Strip(f.Pen, 0, 0, f.W, high, t.Level)
	row := (high - 1) / 2
	f.Text(2, row, Fit(t.Title, f.W-7), ink, true)
	end := f.W - 7
	if t.Place != "" && high > 2 {
		// Under the way out, each side big enough for a thumb.
		end = f.W - Width(t.Place) - 12
		f.jumps(f.W-Width(t.Place)-10, row+1, 1, t, ink)
	}
	f.Text(2, row+1, Fit(t.State, end-2), ink, false)
	f.Right(f.W-2, row, "✕", ink, true)
	f.Tap(f.W-7, 0, 7, row+1, Close, "")
	_, rows := f.plan(t, f.W-4)
	f.detail(0, high+1, f.W, bottom-high-1, 2, rows+1, f.pal.Ground, t)
}

// detailPopup is them over the page: a head on the color of how it is, what
// there is to say, and the buttons on a foot of their own.
func (f *frame) detailPopup() {
	t := f.s.Detail
	w := min(popupWidth, f.W-4)
	if f.W >= 100 {
		w = min(popupWidth, f.W-12)
	}
	const pad = 4
	body := f.body(w-2*pad, f.pal.Panel, t, 0)
	_, rows := f.plan(t, w-2*pad)
	high, foot, top := 3, rows, 2
	switch {
	case f.Short:
		high, top = 1, 1
	case rows > 0:
		foot += 2
	}
	// Charts would like a few more rows than they have to have.
	say := body.H + 5*len(t.Charts)
	most := f.H - 2*top
	h := min(most, high+1+say+1+foot)
	x, y := (f.W-w)/2, top+(most-h)/3
	f.dim(Close, "")
	f.Rect(x, y, w, h, f.pal.Panel)
	f.Tap(x, y, w, h, Stay, "")

	ink := f.d.Strip(f.Pen, x, y, w, high, t.Level)
	row := y + high/2
	// The way out is in the head, lit like any other button.
	list := Shown(t)
	way := list[len(list)-1]
	long := Width(way.Key) + Width(way.Label) + 3
	end := x + w - pad - long + 1
	if t.Lit == "" && t.Picked == len(list)-1 {
		f.Rect(end, row, long, 1, f.pal.Pick)
		f.Text(f.Text(end+1, row, way.Key, f.pal.OnPick, true)+1, row, way.Label, f.pal.OnPick, true)
	} else {
		f.Text(f.Text(end+1, row, way.Key, ink, false)+1, row, way.Label, ink, true)
	}
	end -= 2
	if t.Place != "" {
		if from := end - Width(t.Place) - 9; from > x+pad+20 {
			end = from
			f.jumps(from, row, 0, t, ink)
			end -= 2
		}
	}
	at := f.Text(x+pad, row, Fit(t.Title, end-x-pad), ink, true) + 2
	f.Text(at, row, Fit(t.State, end-at), ink, false)

	f.detail(x, y+high+1, w, h-high-1, pad, foot, f.pal.Panel, t)
	f.Tap(x+w-pad-long-1, y, pad+long+1, high, PressButton, way.Key)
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

// detail is what's under the strip: what there is to say, which scrolls if
// it has to, and the buttons, which are always in sight.
// foot is how many rows those have, with an empty one over them.
func (f *frame) detail(x, y, w, h, pad, foot int, ground RGB, t *Detail) {
	iw := w - 2*pad
	_, rows := f.plan(t, iw)
	room := h - foot - 1
	if room < 1 && rows > 0 {
		// So little room that the buttons have to go with the rest.
		room, rows = max(h, 0), 0
	}
	body := f.body(iw, ground, t, room)
	f.out.Most = max(body.H-room, 0)
	at := f.v.Inside
	if f.v.Seek && t.Lit != "" {
		at = min(max(at, body.picked[1]-room), body.picked[0])
	}
	f.out.Inside = min(max(at, 0), f.out.Most)
	f.paste(body.Canvas, f.out.Inside, x+pad-bleed, y, min(room, body.H-f.out.Inside))
	f.keep(body.targets, f.out.Inside, x+pad-bleed, y, room)
	f.bar(x+w-1, y, room, body.H, f.out.Inside)
	if rows == 0 {
		return
	}
	if !f.Phone && foot > rows {
		f.Rect(x, y+h-foot, w, foot, f.pal.Foot)
	}
	f.buttons(x+pad, y+h-foot+(foot-rows)/2, iw, t)
}

// bleed is how far the bands of lists reach out on both sides of what's in
// details, so that the names in them are under everything else.
const bleed = 2

// body is everything there is to say about something, w wide with a bleed
// on both sides. Charts get what room there is, and at least what they
// need.
func (f *frame) body(w int, ground RGB, t *Detail, room int) *Pen {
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
		charts = max(room-f.body(w, ground, &bare, 0).H-1, 0)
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
		y = f.d.Inside(p, y, charts, t.Charts, t.Moment)
	}
	if len(t.Facts) > 0 {
		gap()
		y = f.facts(p, y, t)
	}
	if len(t.Steps) > 0 {
		gap()
		if t.StepsTitle != "" {
			y = f.d.Heading(p, y, t.StepsTitle)
		}
		y = f.steps(p, y, t.Steps)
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
	for i := range t.Tables {
		// The rows of a page's tables, which here are links.
		add(y)
		out.selected = t.Lit
		from := len(out.targets)
		y = f.d.Table(out, y+min(y, 1)-1, &t.Tables[i])
		for i := range out.targets[from:] {
			out.targets[from+i].Do = FollowLink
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
	return out
}

// links are rows that open other things.
func (f *frame) links(p *Pen, y int, t *Detail) int {
	for _, r := range t.Links {
		name, say := f.pal.Link, f.pal.Soft
		if r.Level != Calm {
			say = [...]RGB{say, f.pal.WarnText, f.pal.BadText}[r.Level]
		}
		on := r.ID == t.Lit
		if on {
			p.Rect(0, y, p.W, 1, f.pal.Pick)
			name, say = f.pal.OnPick, f.pal.OnPick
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
		return p.styled(x, y, s, Plain)
	}
	p.Tap(x, y, Width(s), 1, FollowLink, a.ID)
	if a.ID != lit {
		return p.styled(x, y, s, Link)
	}
	p.Rect(x, y, Width(s), 1, f.pal.Pick)
	p.picked = [2]int{y, y + 1}
	return p.Text(x, y, ansi.Strip(s), f.pal.OnPick, true)
}

func (f *frame) steps(p *Pen, y int, list []Step) int {
	for _, s := range list {
		mark, color, say := "·", f.pal.Faint, Quiet
		switch s.State {
		case Running:
			mark, color, say = "▸", f.pal.Link, Key
		case Done:
			mark, color, say = "✓", f.pal.Good, Plain
		case Failed:
			mark, color, say = "✗", f.pal.BadText, Trouble
		case Skipped:
			mark = "–"
		}
		p.Text(0, y, mark, color, true)
		p.Right(p.W, y, s.Took, f.pal.Soft, false)
		for i, l := range Wrap(s.Say, p.W-3-Width(s.Took)) {
			if i > 0 {
				y++
			}
			p.styled(2, y, l, say)
		}
		y++
		if s.Last != "" {
			p.Text(2, y, Fit(s.Last, p.W-2), f.pal.Faint, false)
			y++
		}
	}
	return y
}

// place is where a button goes.
type place struct {
	Button
	x, y, w int
}

// plan puts the buttons in as many rows as they need. A phone's are big,
// two beside each other, and the last of them closes the details; a popup
// has that in its head.
func (f *frame) plan(t *Detail, w int) ([]place, int) {
	list := Shown(t)
	var out []place
	if !f.Phone {
		if list = t.Buttons; len(list) == 0 {
			return nil, 0
		}
	}
	if f.Phone {
		half := (w - 1) / 2
		for i, b := range list {
			a := place{b, i % 2 * (half + 1), i / 2 * 4, half}
			if i%2 == 1 {
				a.w = w - half - 1
			}
			if i == len(list)-1 && i%2 == 0 {
				a.w = w
			}
			out = append(out, a)
		}
		rows := (len(list)+1)/2*4 - 1
		if rows > f.H/2 {
			// Too many to all be big.
			for i := range out {
				out[i].y /= 4
			}
			rows = (len(list) + 1) / 2
		}
		return out, rows
	}
	x, y := 0, 0
	for _, b := range list {
		n := min(Width(b.Key)+Width(b.Label)+3, w)
		if x > 0 && x+n > w {
			x, y = 0, y+2
		}
		out = append(out, place{b, x, y, n})
		x += n + 1
	}
	return out, y + 1
}

// CloseKey is the key of the button that closes details.
const CloseKey = "esc"

// Shown are the buttons of details, in order, with the one that closes them.
func Shown(t *Detail) []Button {
	name := "Close"
	if t.Back {
		name = "Back"
	}
	return append(t.Buttons[:len(t.Buttons):len(t.Buttons)], Button{CloseKey, name})
}

func (f *frame) buttons(x, y, w int, t *Detail) {
	list, rows := f.plan(t, w)
	high := 1
	if f.Phone && rows == (len(list)+1)/2*4-1 {
		high = 3
	}
	for i, b := range list {
		f.button(x+b.x, y+b.y, b.w, high, b.Button, t.Lit == "" && i == t.Picked, f.pal.Pick, f.pal.OnPick)
		f.Tap(x+b.x, y+b.y, b.w, high, PressButton, b.Key)
	}
}

func (f *frame) button(x, y, w, h int, b Button, on bool, lit, onLit RGB) {
	back, key, ink := f.pal.Button, f.pal.Soft, f.pal.Ink
	if on {
		back, key, ink = lit, onLit, onLit
	}
	f.Rect(x, y, w, h, back)
	if f.Phone {
		name := Fit(b.Label, w-2)
		f.Text(x+(w-Width(name))/2, y+h/2, name, ink, true)
		return
	}
	at := x + 1
	if b.Key != "" {
		at = f.Text(at, y, b.Key, key, true) + 1
	}
	f.Text(at, y, Fit(b.Label, x+w-at), ink, true)
}

// ask is a question, over everything else.
func (f *frame) ask(a *Ask) {
	w, pad := f.W, 2
	if !f.Phone {
		w, pad = min(askWidth, f.W-4), 3
	}
	iw := w - 2*pad
	text := f.scroll(iw, f.pal.Panel)
	n := 0
	for i, s := range a.Say {
		if i > 0 {
			n++
		}
		for _, l := range Wrap(s, iw) {
			text.Styled(0, n, l)
			n++
		}
	}
	// What's under the text, which is always in sight.
	under := 0
	if a.Input != nil {
		under += 3
	}
	if a.Wait != "" {
		under += 2
	}

	x, y, h, ground := 0, 0, f.H, f.pal.Ground
	high, big := 3, 3
	if f.H < 20 {
		high, big = 1, 1
	}
	if !f.Phone {
		high, big = 1, 1
		h, ground = min(n+under+6, f.H-2), f.pal.Panel
		x, y = (f.W-w)/2, (f.H-h)/2
	}
	text.ground = ground
	f.dim(Answer, "no")
	f.Rect(x, y, w, h, ground)
	f.Tap(x, y, w, h, Stay, "")
	f.Rect(x, y, w, high, f.pal.Warn)
	f.Text(x+pad, y+high/2, Fit(a.Title, iw), f.pal.OnLevel, true)

	at := y + high + 1
	room := max(min(n, h-high-big-3-under), 0)
	f.out.AskMost = max(n-room, 0)
	f.out.Ask = min(max(f.v.Ask, 0), f.out.AskMost)
	f.paste(text.Canvas, f.out.Ask, x+pad, at, room)
	f.bar(x+w-1, at, room, n, f.out.Ask)
	at += room
	if a.Input != nil {
		f.input(x+pad, at+1, iw, a.Input)
		at += 3
	}
	if a.Wait != "" {
		f.Text(x+pad, at+1, Fit(a.Wait, iw), f.pal.WarnText, true)
	}

	// Cancel comes first and is as wide as it needs; the rest share what's
	// left, and on a phone they're all as wide as each other.
	type reply struct {
		name string
		is   Reply
		id   string
	}
	var list []reply
	for _, r := range []reply{{a.No, No, "no"}, {a.Other, Other, "other"}, {a.Yes, Yes, "yes"}} {
		if r.name != "" {
			list = append(list, r)
		}
	}
	by, bx := y+h-big-1, x+pad
	left := iw - (len(list) - 1)
	for i, r := range list {
		bw := min(Width(r.name)+2, left)
		if f.Phone {
			bw = left / (len(list) - i)
		}
		lit, onLit := f.pal.Pick, f.pal.OnPick
		if r.is != No {
			lit, onLit = f.pal.Warn, f.pal.OnLevel
		}
		f.button(bx, by, bw, big, Button{"", r.name}, r.is == a.Picked, lit, onLit)
		f.Tap(bx, by, bw, big, Answer, r.id)
		bx += bw + 1
		left -= bw
	}
}

// input is a line to type in, with what's wrong with it under it.
func (f *frame) input(x, y, w int, in *Input) {
	f.Rect(x, y, w, 1, f.pal.Button)
	value := []rune(Clean(in.Value))
	at := min(max(in.At, 0), len(value))
	// The end of what's too long to show is what's being typed.
	from := 0
	for from < at && Width(string(value[from:at])) > w-3 {
		from++
	}
	if len(value) == 0 {
		f.Text(x+1, y, Fit(in.Hint, w-2), f.pal.Soft, false)
	} else {
		f.Text(x+1, y, ansiCut(string(value[from:]), w-2), f.pal.Ink, false)
	}
	f.Invert(x+1+Width(string(value[from:at])), y)
	if in.Error != "" {
		f.Text(x, y+1, Fit(in.Error, w), f.pal.BadText, false)
	} else {
		f.Text(x, y+1, Fit(in.Note, w), f.pal.Good, false)
	}
}

func ansiCut(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	return strings.TrimSuffix(Fit(s, w+1), "…")
}
