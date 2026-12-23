package design

import "strconv"

// An action has one screen, from the question before it to how it went, and a
// bar on every page while that's closed. What's in them and where it is are
// the same in every design, which draws the surfaces: see Design.Act and
// Design.Step.

const (
	// stepLabel is how wide the part of a step with its number is.
	stepLabel = 6
	// outputRows is how much of what it prints is in sight where there's
	// room, outputLeast where there isn't, and outputWhy when it failed.
	outputRows  = 10
	outputLeast = 3
	outputWhy   = 6
	// actChoices is how many choices there's always room for, and actSay how
	// many rows of text: as they come and go, the rest stays where it is.
	actChoices = 4
	actSay     = 3
	// choiceSay is where what comes of a choice starts, and choiceSayCard
	// where it does on a card.
	choiceSay     = 32
	choiceSayCard = 25
)

// actSize is how tall the head and each step of an action are.
type actSize struct{ head, step int }

// actSizes are what they can be, the first that fits.
func (f *frame) actSizes() []actSize {
	if f.Phone {
		return []actSize{{6, 3}, {4, 1}, {2, 1}, {1, 1}}
	}
	return []actSize{{5, 3}, {5, 1}, {3, 1}, {1, 1}}
}

// act is an action, over the page and all that's on it; on a phone it's a
// page, down to row end.
func (f *frame) act(end int, a *Act) {
	x, y, w, side := 0, 0, f.W, 0
	if !f.Phone {
		w, side, y = f.popupW(), 2, 2
		if f.Short {
			y = 1
		}
		x, end = (f.W-w)/2, f.H-y
	}
	if !f.Phone || a.Stage == Asking {
		f.dim(Choose, a.Choices[0].Key)
	}
	each, foot := f.actChoiceRows(a.Choices, end-y)
	most := foot
	if spare := actChoices - len(a.Choices); spare > 0 && !f.Phone {
		most += spare
	} else if spare > 1 {
		// They're big. What of it is said in a row of its own is within this.
		most = max(most, (len(a.Choices)+spare-1)*each)
	}
	prints := a.Prints || len(a.Output) > 0
	shown := prints && a.Stage != Asking
	least, usual := 0, 0
	if prints {
		least, usual = 2+outputLeast, 2+outputRows
		if a.Stage == Over && a.Level == Bad {
			least = 2 + min(outputWhy, max(len(a.Output), outputLeast))
		}
	}

	// The question has the size and the place it has once it's under way, so
	// that nothing jumps.
	bw := w - 2*side
	gap := 1 // over the steps
	if f.Phone && len(a.Steps) > 0 {
		gap = 0
	}
	var size actSize
	var body *Pen
	var now, need int
	sizes := f.actSizes()
	for i := 0; i < len(sizes); i++ {
		size = sizes[i]
		var steps int
		body, steps, now = f.actBody(bw, a, size, false)
		switch {
		case steps == 0:
			steps = body.H
		case f.Phone:
			// Only the one it's on says what it does, and that changes.
			steps = len(a.Steps)*size.step + actSay
		default:
			steps += actSay
		}
		if shown {
			steps = max(steps, body.H)
		}
		need = size.head + gap + steps + least + 1 + most
		if need <= end-y {
			break
		}
		if i == len(sizes)-1 && a.Stage == Over && len(a.Next) > 0 {
			// Why it failed matters more than what waits, which its choices
			// speak of as well.
			alone := *a
			alone.Next = nil
			a, i = &alone, -1
		}
	}
	below := 1 // over the choices
	if size.head+gap+below+foot >= end-y {
		gap, below = 0, 0
		if !f.Phone {
			foot = len(a.Choices) * each
		}
	}
	if f.Phone && a.Stage == Asking && size.step > 1 {
		// What each step does is under its name, if there's room for that.
		if full, _, _ := f.actBody(bw, a, size, true); size.head+gap+full.H+below+foot <= end {
			body = full
		}
	}
	if !f.Phone {
		// Its place is that of the biggest it can be: as it gets smaller to
		// make room for more to say, its title stays where it is.
		big := f.actSizes()[0]
		tall := big.head + gap + max(len(a.Steps)*big.step, actSay) + usual + below + most
		y += max(end-y-max(tall, need), 0) / 3
	}

	out := f.actOutput(a, bw-4)
	room := max(end-y-size.head-gap-below-foot, 0)
	show := 0 // rows of output in a window of their own
	switch {
	case !shown:
	case body.H+2+outputLeast > room:
		// So little room that it all goes in one, one under the other.
		f.outputInto(body, body.H, bw, len(out), out)
	case f.Phone:
		show = room - body.H - 2
	default:
		show = outputRows
		if a.Stage == Over && a.Level == Bad {
			show = max(show, len(out))
		}
		show = min(show, room-body.H-2)
	}
	high := min(body.H, room)
	h := size.head + gap + high + below + foot
	if show > 0 {
		h += 2 + show
	}
	if f.Phone {
		h = end
	}

	f.Rect(x, y, w, h, f.pal.Panel)
	f.Tap(x, y, w, h, Stay, "")
	f.actHead(x, y, w, size.head, side+2, a)
	top := y + size.head + gap

	// What's scrolled is what it prints, or else all of it.
	total, window := body.H, high
	if show > 0 {
		total, window = len(out), show
	}
	f.out.ActMost = max(total-window, 0)
	at := f.v.Act
	switch {
	case !f.v.End:
	case show > 0:
		at = total
	case a.Stage != Asking:
		at = now + 1 - window // the step it's on
	}
	at = min(max(at, 0), f.out.ActMost)
	f.out.Act = at
	if show == 0 {
		f.paste(body.Canvas, at, x+side, top, high)
		f.bar(x+w-1, top, window, total, at)
	} else {
		f.paste(body.Canvas, 0, x+side, top, high)
		p := f.scroll(bw, f.pal.Panel)
		f.outputInto(p, 0, bw, show, out[at:min(at+show, len(out))])
		f.paste(p.Canvas, 0, x+side, top+body.H, p.H)
		f.bar(x+w-side-1, top+body.H+2, show, total, at)
	}
	f.choices(x, y+h-foot, w, foot, each, side, a)
}

// actHead says what it is and how far, with the time it's taken in big
// figures where there's room.
func (f *frame) actHead(x, y, w, h, pad int, a *Act) {
	ink, quiet := f.d.Act(f.Pen, x, y, w, h, a.Stage, a.Level, a.Part)
	if f.Phone {
		pad = 2
	}
	end := x + w - pad
	if big := BigWidth(a.Clock) - 1; h >= 5 && a.Clock != "" {
		row := y + 1
		if f.Phone {
			row = y + 2
		}
		f.Big(end-big, row, a.Clock, ink)
		if !f.Phone {
			end -= big + 2
		}
		f.Text(x+pad, y+1, Fit(a.Title, end-x-pad), ink, true)
		if f.Phone {
			end -= big + 2
		}
		for i, l := range Wrap(a.Say, end-x-pad) {
			if i < h-4 {
				f.Text(x+pad, y+3+i, Fit(l, end-x-pad), quiet, false)
			}
		}
		return
	}
	if h >= 5 {
		f.Text(x+pad, y+1, Fit(a.Title, end-x-pad), ink, true)
		f.Text(x+pad, y+3, Fit(a.Say, end-x-pad), quiet, false)
		return
	}
	row := y + (h-1)/2
	if a.Clock != "" {
		f.Right(end, row, a.Clock, ink, true)
		end -= Width(a.Clock) + 2
	}
	at := f.Text(x+pad, row, Fit(a.Title, end-x-pad), ink, true)
	switch {
	case !f.Phone:
		f.Text(at+3, row, Fit(a.Say, end-at-3), quiet, false)
	case h > 1:
		f.Text(x+pad, row+1, Fit(a.Say, w-2*pad), quiet, false)
	}
}

// actBody is what's between its head and what it prints: the steps, what it
// means, what's to be typed and what waits for it. steps is how many rows the
// steps take, and now the row of the one it's on. With all, a phone says what
// each of them does.
func (f *frame) actBody(w int, a *Act, size actSize, all bool) (p *Pen, steps, now int) {
	const pad = 2
	p = f.scroll(w, f.pal.Panel)
	y := 0
	if len(a.Steps) > 0 {
		steps, now = f.steps(p, a.Steps, size.step, all)
		y = steps
	}
	gap := func() {
		if y > 0 {
			y++
		}
	}
	if len(a.About) > 0 {
		gap()
		for _, s := range a.About {
			if s == "" {
				y++
			}
			for _, l := range Wrap(s, w-2*pad) {
				p.Styled(pad, y, l)
				y++
			}
		}
	}
	if a.Input != nil {
		gap()
		p.grow(y + 2)
		f.input(p, pad, y, w-2*pad, a.Input)
		y += 2
	}
	if len(a.Next) > 0 {
		gap()
		y = f.heading(p, y, pad, "Waiting")
		for _, r := range a.Next {
			at := p.Text(pad, y, Fit(r.Name, w-2*pad), f.pal.Ink, false)
			p.Text(at+2, y, Fit(r.Say, w-pad-at-2), f.pal.Soft, false)
			y++
		}
	}
	p.grow(y)
	return p, steps, now
}

// heading is a title as it is within details, pad columns in.
func (f *frame) heading(p *Pen, y, pad int, title string) int {
	t := f.scroll(p.W-2*pad, f.pal.Panel)
	end := f.d.Heading(t, 0, title)
	t.grow(end)
	p.grow(y + end)
	p.paste(t.Canvas, 0, pad, y, end)
	return y + end
}

// steps are a band each. What a step does is beside its name, or on a phone
// under it, and never cut.
func (f *frame) steps(p *Pen, list []Step, tall int, all bool) (end, now int) {
	const gap = 2
	names, tooks := 0, len("0:00")
	for _, s := range list {
		names, tooks = max(names, Width(s.Name)), max(tooks, Width(s.Took))
	}
	label := stepLabel
	if f.Phone {
		label--
	}
	name := label + gap
	about := name + min(max(names, 20), p.W/3) + gap
	y := 0
	for i, s := range list {
		var say []string
		high := tall
		if f.Phone {
			// Where there's no room for all of them, it's the one that
			// matters.
			if all || s.State == Running || s.State == Failed {
				say = Wrap(s.About, p.W-name-gap)
			}
			high += len(say)
		} else {
			say = Wrap(s.About, p.W-about-gap-tooks-gap)
			high = max(high, len(say)+tall-1)
		}
		mark, ink, quiet := f.d.Step(p, 0, y, p.W, high, label, i, s.State)
		row := y + (tall-1)/2
		sign, bold := strconv.Itoa(i+1), s.State != Waiting && s.State != Skipped
		switch s.State {
		case Running:
			sign, now = "▸", y+high-1
		case Done:
			sign = "✓"
		case Failed:
			sign, now = "✗", y+high-1
		case Skipped:
			sign = "–"
		}
		p.Text(gap, row, sign, mark, true)
		p.Text(name, row, Fit(s.Name, p.W-name-gap-tooks-1), ink, true)
		p.Right(p.W-gap, row, s.Took, ink, bold && s.State != Done)
		for j, l := range say {
			if f.Phone {
				p.Text(name, row+1+j, l, quiet, false)
			} else {
				p.Text(about, row+j, l, quiet, false)
			}
		}
		y += high
	}
	return y, now
}

// outRow is a row of what an action printed.
type outRow struct {
	text  string
	level Level
	last  bool
}

// actOutput is what an action printed, each line whole.
func (f *frame) actOutput(a *Act, w int) []outRow {
	out := make([]outRow, 0, len(a.Output))
	for i, l := range a.Output {
		last := i == len(a.Output)-1 && a.Stage == Going
		if Width(l.Say) <= w {
			out = append(out, outRow{l.Say, l.Level, last})
			continue
		}
		for _, s := range Wrap(l.Say, w) {
			out = append(out, outRow{s, l.Level, last})
		}
	}
	return out
}

// outputInto draws rows of it under their heading, on the ground the Logs
// page has.
func (f *frame) outputInto(p *Pen, y, w, rows int, list []outRow) {
	const pad = 2
	y = f.heading(p, y+1, pad, "Output")
	p.Rect(0, y, w, rows, f.pal.Ground)
	for i, l := range list {
		color := f.pal.Soft
		if l.last {
			color = f.pal.Ink
		}
		color = [...]RGB{color, f.pal.WarnText, f.pal.BadText}[l.level]
		p.Text(pad, y+i, Fit(l.text, w-2*pad), color, false)
	}
	p.grow(y + rows)
}

// actChoiceRows is how tall each choice is, and all of them with the empty
// rows round them. A phone's are big where there's room.
func (f *frame) actChoiceRows(list []Choice, most int) (each, all int) {
	n := len(list)
	if f.Phone {
		each = min(max(most/2/n, 1), 3)
		return each, bigRows(list, f.W, each)
	}
	if f.Short {
		return 1, n + 1
	}
	return 1, n + 2
}

// choices are what can be done, under each other, each with what comes of it.
func (f *frame) choices(x, y, w, h, each, side int, a *Act) {
	if f.Phone {
		f.bigList(f.Pen, y, each, a.Choices, a.Picked, Choose)
		return
	}
	f.Rect(x, y, w, h, f.pal.Foot)
	x, w = x+side, w-2*side
	y += (h - len(a.Choices)*each) / 2
	keys, names := 4, 0
	for _, c := range a.Choices {
		keys, names = max(keys, Width(c.Key)), max(names, Width(c.Label))
	}
	for i, c := range a.Choices {
		f.Tap(x, y, w, each, Choose, c.Key)
		f.choiceRow(f.Pen, x, y, w, c, i == a.Picked, keys, max(choiceSay, keys+names+7))
		y += each
	}
}

// choiceRow is a choice in a row: its key, its name, and from column say on
// what comes of it. keys is how wide the keys are.
func (f *frame) choiceRow(p *Pen, x, y, w int, c Choice, on bool, keys, say int) {
	const gap = 2
	key, ink, quiet, tag := f.pal.Soft, f.pal.option(c.Tone, f.pal.Ink), f.pal.Soft, f.pal.Good
	if on {
		p.Rect(x, y, w, 1, f.pal.Pick)
		ink, tag = Readable(f.pal.option(c.Tone, f.pal.OnPick), f.pal.Pick), Readable(tag, f.pal.Pick)
		quiet = Mix(f.pal.OnPick, f.pal.Pick, .15)
		key = quiet
	}
	if edge, ok := f.pal.Edge(c.Tone); ok {
		p.Rect(x, y, 1, 1, edge)
	}
	name, end := x+gap+keys+gap, x+w-gap
	p.Text(x+gap, y, c.Key, key, true)
	p.Text(name, y, Fit(c.Label, end-name), ink, true)
	at := p.Text(x+say, y, Fit(c.Say, end-x-say), quiet, false)
	if left := end - at - Width(c.Tag); c.Tag != "" && left >= 2 {
		p.Text(at+min(left, 3), y, c.Tag, tag, true)
	}
}

// A phone's choices are blocks as wide as the way out under them, big enough
// for a thumb and with the text in the middle. Each is 3 rows tall, or 2 where
// there's less room. Nothing is in the middle of 2 rows, so those start and end
// in the middle of one: half a row, the text, and half a row.
const (
	bigEdge = 1 // what's free at both sides of them
	bigPad  = 3 // where their text starts, and ends on the other side
)

// besides reports whether what comes of a choice has room beside its name, on
// a page w wide.
func (c Choice) besides(w int) bool {
	return bigPad+Width(c.Label)+2+c.says() <= w-bigPad
}

// says is how wide what comes of it is, with its tag.
func (c Choice) says() int {
	n := Width(c.Tag) + Width(c.Say)
	if c.Tag != "" && c.Say != "" {
		n += Width(" · ")
	}
	return n
}

// bigHigh is how tall one is: a row more than each if what comes of it is
// under its name.
func bigHigh(c Choice, w, each int) int {
	if each > 1 && !c.besides(w) {
		return each + 1
	}
	return each
}

// bigTops is the row each of them starts in, with an empty one between groups,
// and after those the one they end in.
func bigTops(list []Choice, w, each int) []int {
	tops, n := make([]int, 0, len(list)+1), 0
	for i, c := range list {
		if i > 0 && c.Group != list[i-1].Group {
			n++
		}
		tops = append(tops, n)
		n += bigHigh(c, w, each)
	}
	return append(tops, n)
}

// bigRows is how many rows they all take.
func bigRows(list []Choice, w, each int) int {
	n := bigTops(list, w, each)[len(list)]
	if each == 2 {
		n++ // half a row over them, and half a row under them
	}
	return n
}

// bigList draws them from row y on, over the whole width of p.
func (f *frame) bigList(p *Pen, y, each int, list []Choice, picked int, do Do) {
	p.grow(y + bigRows(list, p.W, each))
	tops, from := bigTops(list, p.W, each), y
	for i, c := range list {
		y := from + tops[i]
		h := bigHigh(c, p.W, each)
		last := i == len(list)-1 || list[i+1].Group != c.Group
		f.bigChoice(p, y, h, each, i, c, i == picked, last)
		tall := h
		if each == 2 && last {
			tall++
		}
		p.Tap(0, y, p.W, tall, do, c.Key)
		if i == picked {
			p.picked = [2]int{y, y + tall}
		}
	}
}

// bigChoice is one of them, h rows of the list. The last of a group ends it.
func (f *frame) bigChoice(p *Pen, y, h, each, i int, c Choice, on, last bool) {
	back := f.pal.Button
	if i%2 == 0 {
		back = Mix(back, f.pal.Panel, .35) // so that each stands apart
	}
	ink, quiet, tag := f.pal.option(c.Tone, f.pal.Ink), Mix(f.pal.Idle, f.pal.Ink, .7), f.pal.Good
	if on {
		back, quiet = f.pal.Pick, Mix(f.pal.OnPick, f.pal.Pick, .1)
		ink, tag = Readable(f.pal.option(c.Tone, f.pal.OnPick), back), Readable(tag, back)
	}
	fill := func(x, w int, color RGB) {
		if each != 2 {
			p.Rect(x, y, w, h, color)
			return
		}
		for i := range w {
			p.Half(x+i, y, true, color)
		}
		p.Rect(x, y+1, w, h-1, color)
		// Its last half row is over the first of the next one, or the end.
		for i := range w {
			if cell := p.at(x+i, y+h); cell != nil && last {
				under := cell.bg
				p.Rect(x+i, y+h, 1, 1, color)
				p.Half(x+i, y+h, true, under)
			} else if cell != nil {
				p.Rect(x+i, y+h, 1, 1, color)
			}
		}
	}
	edge, ok := f.pal.Edge(c.Tone)
	if !ok {
		edge = back
	}
	fill(bigEdge, 1, edge)
	fill(bigEdge+1, p.W-2*bigEdge-1, back)

	row := y + each/2
	p.Text(bigPad, row, Fit(c.Label, p.W-2*bigPad), ink, true)
	at := p.W - bigPad - c.says()
	switch {
	case c.besides(p.W):
	case each > 1:
		at, row = bigPad, row+1
	default:
		return
	}
	if c.Tag != "" {
		at = p.Text(at, row, c.Tag, tag, true)
		if c.Say != "" {
			at = p.Text(at, row, " · ", quiet, false)
		}
	}
	p.Text(at, row, Fit(c.Say, p.W-bigPad-at), quiet, false)
}

// option is the color of the name of a choice. What it does is said at its
// edge; only an option that is how a setting would be has the color of that.
func (p Palette) option(t Tone, calm RGB) RGB {
	if t == On || t == Off || t == Own {
		return p.Value(t, calm)
	}
	return calm
}

// barRows is how tall the bar is.
func (f *frame) barRows() int {
	if f.Short {
		return 1
	}
	return 3
}

// actBar is the action over the keys, or over a phone's pages: what it is, how
// far, and for how long. What there's no room for goes from the least of it.
func (f *frame) actBar(y, h int, b *Bar) {
	const pad = 2
	ink, quiet := f.d.Act(f.Pen, 0, y, f.W, h, b.Stage, b.Level, b.Part)
	f.Tap(0, y, f.W, h, OpenAct, "")
	row, end := y+h/2, f.W-pad
	if f.Phone {
		f.Right(end, row, "›", quiet, false)
		end -= 3
	} else {
		f.Right(end, row, "open", quiet, false)
		f.Right(end-5, row, b.Key, ink, true)
		end -= 5 + Width(b.Key) + 4
	}
	f.Right(end, row, b.Clock, ink, true)
	end -= Width(b.Clock) + 3
	title := Fit(b.Title, end-pad)
	at := f.Text(pad, row, title, ink, true) + 3
	if b.Wait != "" && at+Width(b.Wait) <= end {
		f.Right(end, row, b.Wait, quiet, false)
		end -= Width(b.Wait) + 3
	}
	if parts := b.Say; end-at >= min(Width(parts), 6) {
		f.Text(at, row, Fit(parts, end-at), quiet, false)
	}
}
