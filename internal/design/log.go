package design

import "strconv"

// The log: one long list of lines, of which only those in sight are drawn.

func (l *LogLine) times() string {
	if l.Times < 2 {
		return ""
	}
	return " ×" + strconv.Itoa(l.Times)
}

// minute is when it was without the seconds.
func (l *LogLine) minute() string {
	if len(l.When) > len("15:04") {
		return l.When[:len("15:04")]
	}
	return l.When
}

func (f *frame) log(top, end int) {
	l := f.s.Log
	y := top
	if l.Chart != nil && end-top >= 12 {
		y = f.d.Charts(f.Pen, y, []Chart{*l.Chart}, l.Moment)
	}
	f.chips(y, l)
	y++
	room := end - y
	if len(l.Lines) == 0 {
		f.Text(2, y+1, Fit(l.Empty, f.W-4), f.pal.Soft, false)
		return
	}

	// Every line is a row, but the selected one is as many as it needs. A
	// scratch line tells where this design has the text.
	sel := min(max(l.Selected, 0), len(l.Lines)-1)
	x, _ := f.d.LogLine(f.scroll(f.W, f.pal.Ground), 0, 1, &l.Lines[sel], true)
	on := l.Lines[sel]
	whole := Wrap(Clean(on.Say), f.W-x-2-Width(on.times()))
	if len(whole) == 0 {
		whole = []string{""}
	}
	whole = whole[:min(len(whole), max(room-2, 1))]
	extra := len(whole) - 1
	length := len(l.Lines) + extra

	at := f.v.Scroll
	if f.v.Follow {
		at = min(at, sel)
		at = max(at, sel+len(whole)-room)
	}
	at = min(max(at, 0), max(length-room, 0))
	f.out.Scroll = at

	i := at
	if at > sel {
		i = max(at-extra, sel)
	}
	body := f.scroll(f.W, f.pal.Ground)
	from := i
	if i > sel {
		from += extra
	}
	for row := from; row < at+room && i < len(l.Lines); i++ {
		line := l.Lines[i]
		if f.Phone {
			line.When = line.minute()
		}
		text := []string{Fit(line.Say, f.W-x-2-Width(line.times()))}
		if i == sel {
			text = whole
		}
		tx, ink := f.d.LogLine(body, row-from, len(text), &line, i == sel)
		for j, s := range text {
			body.Text(tx, row-from+j, s, ink, false)
		}
		body.Right(f.W-2, row-from, line.times(), ink, true)
		body.Tap(0, row-from, f.W, len(text), ReadLine, strconv.Itoa(i))
		row += len(text)
	}
	f.paste(body.Canvas, at-from, 0, y, min(room, body.H-(at-from)))
	f.keep(body.targets, at-from, 0, y, room)
	f.bar(f.W-1, y, room, length, at)
}

// chips are the ways to narrow the log down, and what's looked for in it.
func (f *frame) chips(y int, l *Log) {
	f.Rect(0, y, f.W, 1, f.pal.Panel)
	x := 1
	for _, c := range l.Chips {
		w := Width(c.Label) + 2
		if x+w > f.W-2 {
			break
		}
		ink := f.pal.Idle
		if c.On {
			f.Rect(x, y, w, 1, f.pal.Pick)
			ink = f.pal.OnPick
		}
		f.Text(x+1, y, c.Label, ink, c.On)
		f.Tap(x, y, w, 1, Narrow, c.ID)
		x += w
	}
	say, ink := l.Follow, f.pal.Soft
	if l.Typing || l.Filter != "" {
		say, ink = "/ "+l.Filter, f.pal.Ink
		if l.Typing {
			say += "▏"
		}
	}
	room := f.W - x - 3
	for Width(say) > room && len(say) > 0 && l.Typing {
		// What's being typed is at the end.
		say = string([]rune(say)[1:])
	}
	f.Right(f.W-2, y, Fit(say, room), ink, true)
	f.Tap(x, y, f.W-x, 1, Filter, "")
}

// find is the search: over the page, or as a phone's page.
func (f *frame) find(top, end int) {
	s := f.s.Find
	x, y, w, h, pad, ground := 0, top, f.W, end-top, 2, f.pal.Ground
	if !f.Phone {
		w = min(popupWidth, f.W-4)
		x, y, h, pad, ground = (f.W-w)/2, top+1, end-top-2, 3, f.pal.Panel
		f.dim(Close, "")
	}
	f.Rect(x, y, w, h, ground)
	f.Tap(x, y, w, h, Stay, "")
	f.input(x+pad, y+1, w-2*pad, &s.Input)

	body := f.scroll(w, ground)
	row := 0
	for _, g := range s.Groups {
		if row > 0 {
			row++
		}
		body.Text(pad, row, Fit(g.Title, w-2*pad), f.pal.Soft, true)
		row++
		for _, r := range g.Rows {
			name, say := f.pal.Ink, f.pal.Soft
			on := body.Item(r.ID, 0, row, w, 1)
			if on {
				body.Rect(0, row, w, 1, f.pal.Pick)
				name, say = f.pal.OnPick, f.pal.OnPick
			} else if r.Level != Calm {
				say = [...]RGB{say, f.pal.WarnText, f.pal.BadText}[r.Level]
			}
			text := Fit(r.Say, (w-2*pad)/2)
			body.Text(pad, row, Fit(r.Name, w-2*pad-Width(text)-2), name, on)
			body.Right(w-pad, row, text, say, false)
			row++
		}
	}
	if row == 0 {
		body.Text(pad, 0, Fit(s.Empty, w-2*pad), f.pal.Soft, false)
		row = 1
	}
	for i := range body.targets {
		body.targets[i].Do = PickFound
	}
	room := h - 4
	at := scrolled(View{Follow: true, Scroll: f.v.Inside}, body, row, room)
	f.out.Inside, f.out.Most = at, max(row-room, 0)
	f.paste(body.Canvas, at, x, y+3, min(room, row-at))
	f.keep(body.targets, at, x, y+3, room)
	f.bar(x+w-1, y+3, room, row, at)
}
