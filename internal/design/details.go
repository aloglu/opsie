package design

import "strings"

// Details, the buttons under them, and questions. Where they are depends on
// the room: beside the list, in a popup, or as a phone's page. What's in
// them, and its order, doesn't.

const (
	popupWidth = 92
	askWidth   = 60
	// factName is how wide the names of facts are when each has a row, and
	// factsApart the width from which they're beside each other.
	factName   = 16
	factsApart = 70
)

// detailSide is the selected item's details beside the list.
func (f *frame) detailSide(x, y, w, h int) {
	f.Rect(x, y, w, h, f.pal.Side)
	t := f.s.Detail
	if t == nil || h < 4 {
		return
	}
	f.strip(x, y, w, t, 2, false)
	f.detail(x, y+2, w, h-2, 2, f.pal.Side, t)
}

// detailPage is them as a phone's page.
func (f *frame) detailPage(end int) {
	t := f.s.Detail
	high := 4
	if f.H < 20 {
		high = 2
	}
	ink := f.d.Strip(f.Pen, 0, 0, f.W, high, t.Level)
	row := (high - 1) / 2
	f.Text(2, row, Fit(t.Title, f.W-7), ink, true)
	f.Text(2, row+1, Fit(t.State, f.W-7), ink, false)
	f.Right(f.W-2, row, "✕", ink, true)
	f.Tap(f.W-7, 0, 7, high, Close, "")
	f.detail(0, high+1, f.W, end-high-1, 2, f.pal.Ground, t)
}

// detailPopup is them over the page.
func (f *frame) detailPopup() {
	t := f.s.Detail
	w := min(popupWidth, f.W-4)
	body := f.body(w-6, f.pal.Panel, t, 0)
	_, rows := f.plan(t, w-6)
	if n := len(t.Charts); n > 0 {
		// Charts would like a few more rows than they have to have.
		body.H += 2 * n
	}
	h := min(f.H-3, 2+body.H+rows+2)
	x, y := (f.W-w)/2, 1+(f.H-2-h)/2
	f.dim(Close, "")
	f.Rect(x, y, w, h, f.pal.Panel)
	f.Tap(x, y, w, h, Stay, "")
	f.strip(x, y, w, t, 3, true)
	f.detail(x, y+2, w, h-2, 3, f.pal.Panel, t)
}

// strip is the one row over details.
func (f *frame) strip(x, y, w int, t *Detail, pad int, shut bool) {
	ink := f.d.Strip(f.Pen, x, y, w, 1, t.Level)
	end := x + w - pad
	if shut {
		f.Right(x+w-2, y, "esc ✕", ink, true)
		f.Tap(x+w-8, y, 8, 1, Close, "")
		end -= 6
	}
	at := f.Text(x+pad, y, Fit(t.Title, end-x-pad), ink, true) + 2
	f.Text(at, y, Fit(t.State, end-at), ink, false)
}

// detail is what's under the strip: what there is to say, which scrolls if
// it has to, and the buttons, which are always in sight.
func (f *frame) detail(x, y, w, h, pad int, ground RGB, t *Detail) {
	iw := w - 2*pad
	_, rows := f.plan(t, iw)
	room := h - 1
	if rows > 0 {
		room -= rows + 1
	}
	if room < 1 {
		// So little room that the buttons have to go with the rest.
		room, rows = max(h, 0), 0
	}
	body := f.body(iw, ground, t, room)
	f.out.Most = max(body.H-room, 0)
	f.out.Inside = min(max(f.v.Inside, 0), f.out.Most)
	f.paste(body.Canvas, f.out.Inside, x+pad, y, min(room, body.H-f.out.Inside))
	f.keep(body.targets, f.out.Inside, x+pad, y, room)
	f.bar(x+w-1, y, room, body.H, f.out.Inside)
	if rows > 0 {
		f.buttons(x+pad, y+h-1-rows, iw, t)
	}
}

// body is everything there is to say about something. Charts get what room
// there is, and at least what they need.
func (f *frame) body(w int, ground RGB, t *Detail, room int) *Pen {
	p := f.scroll(w, ground)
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
		y = f.facts(p, y, t.Facts)
	}
	if len(t.Steps) > 0 {
		gap()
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
	if len(t.Log) > 0 {
		gap()
		y = f.d.Heading(p, y, t.LogTitle)
		for _, l := range t.Log {
			times := l.times()
			p.Text(0, y, l.minute(), f.pal.Soft, false)
			ink := [...]RGB{f.pal.Ink, f.pal.WarnText, f.pal.BadText}[l.Level]
			p.Text(6, y, Fit(l.Say, w-6-Width(times)), ink, false)
			p.Right(w, y, times, ink, true)
			y++
		}
	}
	p.grow(y)
	return p
}

func (f *frame) facts(p *Pen, y int, list []Fact) int {
	if p.W < factsApart {
		for _, a := range list {
			p.Text(0, y, Fit(a.Name, factName-1), f.pal.Soft, false)
			from := y
			for _, l := range Wrap(a.Value, p.W-factName) {
				f.value(p, factName, y, l, a)
				y++
			}
			y = max(y, from+1)
		}
		return y
	}
	x := 0
	for _, a := range list {
		w := Width(a.Name) + 1 + Width(a.Value)
		if x > 0 && x+w > p.W {
			x = 0
			y++
		}
		x = p.Text(x, y, a.Name, f.pal.Soft, false) + 1
		x = f.value(p, x, y, Fit(a.Value, p.W-x), a) + 4
	}
	return y + 1
}

func (f *frame) value(p *Pen, x, y int, s string, a Fact) int {
	role := Plain
	if a.ID != "" {
		role = Link
		p.Tap(0, y, p.W, 1, FollowLink, a.ID)
	}
	return p.styled(x, y, s, role)
}

func (f *frame) steps(p *Pen, y int, list []Step) int {
	for _, s := range list {
		mark, color, say := "·", f.pal.Faint, f.pal.Soft
		switch s.State {
		case Running:
			mark, color, say = "▸", f.pal.Link, f.pal.Ink
		case Done:
			mark, color, say = "✓", f.pal.Good, f.pal.Ink
		case Failed:
			mark, color, say = "✗", f.pal.BadText, f.pal.BadText
		case Skipped:
			mark = "–"
		}
		p.Text(0, y, mark, color, true)
		p.Right(p.W, y, s.Took, f.pal.Soft, false)
		for i, l := range Wrap(s.Say, p.W-3-Width(s.Took)) {
			if i > 0 {
				y++
			}
			p.Text(2, y, l, say, s.State == Running)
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
// two beside each other, and the last of them closes the details.
func (f *frame) plan(t *Detail, w int) ([]place, int) {
	list := f.shown(t)
	if len(list) == 0 {
		return nil, 0
	}
	var out []place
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

// shown are the buttons with the one that closes the details, which the
// list beside them does without until they have the keys.
func (f *frame) shown(t *Detail) []Button {
	if !t.Open {
		return t.Buttons
	}
	return Shown(t)
}

// Shown are the buttons of details that have the keys, in order.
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
		f.button(x+b.x, y+b.y, b.w, high, b.Button, t.Open && i == t.Picked, f.pal.Pick, f.pal.OnPick)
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
	w := f.W
	pad := 2
	if !f.Phone {
		w, pad = min(askWidth, f.W-4), 3
	}
	iw := w - 2*pad
	var lines []string
	for i, s := range a.Say {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, Wrap(s, iw)...)
	}
	rows := len(lines)
	if a.Input != nil {
		rows += 3
	}
	if a.Wait != "" {
		rows += 2
	}

	x, y, h, ground := 0, 0, f.H, f.pal.Ground
	high, big := 3, 3
	if f.H < 20 {
		high, big = 1, 1
	}
	f.dim(Answer, "no")
	if !f.Phone {
		high, big = 1, 1
		h, ground = min(rows+6, f.H-2), f.pal.Panel
		x, y = (f.W-w)/2, (f.H-h)/2
	}
	f.Rect(x, y, w, h, ground)
	f.Tap(x, y, w, h, Stay, "")
	f.Rect(x, y, w, high, f.pal.Warn)
	f.Text(x+pad, y+high/2, Fit(a.Title, iw), f.pal.OnLevel, true)

	at, last := y+high+1, y+h-big-2
	for _, l := range lines {
		if at >= last {
			break
		}
		f.Styled(x+pad, at, l)
		at++
	}
	if a.Input != nil {
		at++
		f.input(x+pad, at, iw, a.Input)
		at += 2
	}
	if a.Wait != "" && at+1 < last+1 {
		f.Text(x+pad, at+1, Fit(a.Wait, iw), f.pal.WarnText, false)
	}

	by := y + h - big - 1
	no, yes := Button{"", a.No}, Button{"", a.Yes}
	nw, yw := Width(a.No)+2, min(Width(a.Yes)+2, iw-Width(a.No)-3)
	if f.Phone {
		nw = (iw - 1) / 2
		yw = iw - nw - 1
	}
	f.button(x+pad, by, nw, big, no, !a.Sure, f.pal.Pick, f.pal.OnPick)
	f.Tap(x+pad, by, nw, big, Answer, "no")
	if a.Yes != "" {
		f.button(x+pad+nw+1, by, yw, big, yes, a.Sure, f.pal.Warn, f.pal.OnLevel)
		f.Tap(x+pad+nw+1, by, yw, big, Answer, "yes")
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
	}
}

func ansiCut(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	return strings.TrimSuffix(Fit(s, w+1), "…")
}
