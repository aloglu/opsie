package design

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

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
	air := 1
	if f.Short {
		air = 0
	}
	y := top + air
	if l.Chart != nil && end-top >= 18 {
		y = f.d.Charts(f.Pen, y, []Chart{*l.Chart}, l.Moment) + air
	}
	if f.Phone {
		f.chips(y, l)
	} else {
		f.d.Title(f.Pen, y, Note{Text: Fit(l.Title, f.W-Width(l.Note)-8)}, Moment{Live: true})
		f.Right(f.W-2, y, l.Note, f.pal.Soft, false)
	}
	y += 1 + air
	room := end - y
	if len(l.Lines) == 0 {
		f.Text(2, y, Fit(l.Empty, f.W-4), f.pal.Soft, false)
		return
	}

	// Every line is a row, but the selected one is as many as it needs. A
	// scratch line tells where this design has the text.
	sel := min(max(l.Selected, 0), len(l.Lines)-1)
	x, _ := f.d.LogLine(f.scroll(f.W, f.pal.Ground), 0, 1, &l.Lines[sel], !l.Following)
	on := l.Lines[sel]
	whole := Wrap(Clean(on.Say), f.W-x-2-Width(on.times()))
	if len(whole) == 0 || l.Following {
		whole = []string{Fit(on.Say, f.W-x-2-Width(on.times()))}
	}
	whole = whole[:min(len(whole), max(room-2, 1))]
	extra := len(whole) - 1
	length := len(l.Lines) + extra

	at := f.v.Scroll
	if f.v.Follow {
		at = min(at, sel)
		at = max(at, sel+len(whole)-room)
		if !slices.ContainsFunc(l.Lines[:sel], func(l LogLine) bool { return !l.Mark }) {
			at = 0 // the first line brings its day's name into sight
		}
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
	want := strings.Fields(l.Filter)
	said := "" // the time that was drawn last
	for row := from; row < at+room && i < len(l.Lines); i++ {
		line := l.Lines[i]
		if line.Mark {
			if line.Say != "" {
				f.d.Title(body, row-from, Note{Text: Fit(line.Say, f.W-4)}, Moment{Live: true})
			}
			body.Tap(0, row-from, f.W, 1, Stay, "")
			row, said = row+1, ""
			continue
		}
		if f.Phone {
			line.When = line.minute()
		}
		// The same time again and again is said once, so what was written
		// together is together.
		if row >= at {
			if line.When == said && (i != sel || l.Following) {
				line.When = ""
			} else {
				said = line.When
			}
		}
		lit := i == sel && !l.Following
		text := []string{Fit(line.Say, f.W-x-2-Width(line.times()))}
		if i == sel {
			text = whole
		}
		tx, ink := f.d.LogLine(body, row-from, len(text), &line, lit)
		for j, s := range text {
			body.Text(tx, row-from+j, s, ink, false)
			if r := []rune(s); !lit && line.Rest > 0 && line.Rest < len(r) {
				body.Text(tx+Width(string(r[:line.Rest])), row-from+j, string(r[line.Rest:]), f.pal.Soft, false)
			}
			if r := []rune(s); !lit && line.Rest > 0 && line.Rest < len(r) {
				body.Text(tx+Width(string(r[:line.Rest])), row-from+j, string(r[line.Rest:]), f.pal.Soft, false)
			}
			f.mark(body, tx, row-from+j, s, want, lit)
		}
		body.Right(f.W-2, row-from, line.times(), ink, true)
		body.Tap(0, row-from, f.W, len(text), ReadLine, strconv.Itoa(i))
		row += len(text)
	}
	f.paste(body.Canvas, at-from, 0, y, min(room, body.H-(at-from)))
	f.keep(body.targets, at-from, 0, y, room)
	f.bar(f.W-1, y, room, length, at)
}

// mark lights up what's being looked for in a line.
func (f *frame) mark(p *Pen, x, y int, s string, want []string, on bool) {
	fold := func(s string) []rune {
		out := []rune(s)
		for i, r := range out {
			out[i] = unicode.ToLower(r)
		}
		return out
	}
	text, low := []rune(Clean(s)), fold(Clean(s))
	back, ink := f.pal.Pick, f.pal.OnPick
	if on {
		back, ink = ink, back
	}
	for _, w := range want {
		word := fold(w)
		for i := 0; i+len(word) <= len(low); i++ {
			if string(low[i:i+len(word)]) != string(word) {
				continue
			}
			at := x + Width(string(text[:i]))
			hit := string(text[i : i+len(word)])
			p.Rect(at, y, Width(hit), 1, back)
			p.Text(at, y, hit, ink, true)
			i += len(word) - 1
		}
	}
}

// chips are the keys of the page as buttons, for a phone, or while what's
// looked for is typed, that.
func (f *frame) chips(y int, l *Log) {
	if l.Input != nil {
		f.input(2, y, f.W-4, l.Input)
		return
	}
	x := 2
	for _, c := range l.Chips {
		w := min(Width(c.Label)+2, f.W-2-x)
		if w < 4 {
			break
		}
		back, ink := f.pal.Button, f.pal.Ink
		if c.On {
			back, ink = f.pal.Pick, f.pal.OnPick
		}
		f.Rect(x, y, w, 1, back)
		f.Text(x+1, y, Fit(c.Label, w-2), ink, true)
		// The empty rows round it are as good as it, for a thumb.
		from, to := y, y+1
		if !f.Short {
			from, to = y-1, y+2
		}
		f.Tap(x, from, w, to-from, Narrow, c.ID)
		x += w + 1
	}
}

// find is the search: over the page, or as a phone's page.
// findHeight is how tall the search is where it's a popup.
const findHeight = 20

func (f *frame) find(top, end int) {
	s := f.s.Find
	x, y, w, h, pad, ground := 0, top, f.W, end-top, 2, f.pal.Ground
	if !f.Phone {
		w = min(popupWidth, f.W-4)
		// As tall whatever is found, so that it doesn't move while you type,
		// and a little over the middle.
		h = min(findHeight, end-top-2)
		x, y, pad, ground = (f.W-w)/2, top+max((end-top-h)/3, 1), 3, f.pal.Panel
		f.dim(Close, "")
	}
	f.Rect(x, y, w, h, ground)
	f.Tap(x, y, w, h, Stay, "")
	f.input(x+pad, y+1, w-2*pad, &s.Input)

	body := f.scroll(w, ground)
	body.selected = s.Selected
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
