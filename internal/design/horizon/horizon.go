// Package horizon is the design where the server's day is a landscape: the
// sky is the hour it was, the hills are what the processor did, and the water
// under them hangs with the network's traffic. Under the picture it's plain
// text, with each thing's own day as a line.
//
// It's all here: nothing outside this folder belongs to it but its two lines
// in internal/design/all. See ../README.md.
package horizon

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/aloglu/opsie/internal/design"
)

// Design draws opsie as a landscape.
type Design struct{}

var _ design.Design = Design{}

var (
	ground  = design.Hex("#0d131b")
	ink     = design.Hex("#f1eee6")
	idle    = design.Hex("#b4c2ca")
	soft    = design.Hex("#8a9ca8")
	panel   = design.Hex("#15202b")
	button  = design.Hex("#283a4a")
	cream   = design.Hex("#f3d19a")
	bad     = design.Hex("#f47766")
	warn    = design.Hex("#f4bd5c")
	pale    = design.Hex("#f79a8c")
	water   = design.Hex("#9adbe8")
	slate   = design.Hex("#3b556b")
	meadow  = design.Hex("#8cc084")
	heather = design.Hex("#c4b2f2")

	// track is the part of a meter that isn't reached, on the page and on
	// what's selected.
	track, trackLit = design.Mix(ground, soft, .1), design.Mix(button, soft, .2)
)

// ramp is colors with equal steps between them, worked out once: there are
// many cells in a frame, and mixing takes a while.
type ramp [129]design.RGB

func through(colors ...string) *ramp {
	var r ramp
	for i := range r {
		at := float64(i) / float64(len(r)-1) * float64(len(colors)-1)
		k := min(int(at), len(colors)-2)
		r[i] = design.Mix(design.Hex(colors[k]), design.Hex(colors[k+1]), at-float64(k))
	}
	return &r
}

func (r *ramp) step(t float64) int { return int(design.Clamp(t)*float64(len(r)-1) + .5) }

func (r *ramp) at(t float64) design.RGB { return r[r.step(t)] }

var ramps = [design.Kinds]*ramp{
	design.CPU:     through("#1f6f78", "#2fa08f", "#8cc084", "#f2c65f", "#f08a4b", "#e2475b"),
	design.Memory:  through("#3a4d7a", "#6f87bd", "#a9b9de"),
	design.Network: through("#1f5680", "#3f93bd", "#9adbe8"),
	design.Disk:    through("#24455a", "#4a8a80", "#e0b25c", "#e8674f"),
	design.Tokens:  through("#2c5a52", "#6fa56a", "#d6d98a"),
	design.Seen:    through("#3b4558", "#78859c", "#d5dbe6"),
	// Clay, white, blue and indigo.
	design.Claude:     through("#7a4030", "#d97757", "#f6c9b0"),
	design.OpenAI:     through("#5a6068", "#adb2b8", "#f4f4f2"),
	design.Google:     through("#27508f", "#4f8af6", "#b9d4ff"),
	design.OpenRouter: through("#3f4196", "#7c7ff5", "#cfd0ff"),
}

// What's bad is in the color of that, whatever it's of.
var alarms = map[design.Level]*ramp{
	design.Warn: through("#8a6120", "#f4bd5c"),
	design.Bad:  through("#a3423a", "#f47766"),
}

func alarm(l design.Level, calm *ramp) *ramp {
	if r := alarms[l]; r != nil {
		return r
	}
	return calm
}

func (Design) Name() string { return "horizon" }

func (Design) Palette() design.Palette {
	pal := design.Palette{
		Ground: ground, Panel: panel, Foot: design.Mix(panel, ground, .6),
		Ink: ink, Idle: idle, Soft: soft, Faint: design.Mix(ground, soft, .7),
		Link: water, Good: meadow,
		Pick: cream, OnPick: ground, Button: button,
		Main: design.Hex("#6fc3dc"), Own: heather,
		Warn: warn, Bad: bad, OnLevel: ground, WarnText: warn, BadText: bad,
	}
	for k, r := range ramps {
		pal.Kinds[k] = r.at(.85)
	}
	pal.Kinds[design.CPU] = ramps[design.CPU].at(.4) // its upper part is trouble
	return pal
}

// said is the color of text that says how something is.
func said(l design.Level, calm design.RGB) design.RGB {
	switch l {
	case design.Warn:
		return warn
	case design.Bad:
		return bad
	}
	return calm
}

// An action is a day: the sea lights up from the left as far as it is, with
// the sun where it's got to.
var (
	sea   = through("#1d4f6e", "#2b6f8a")
	deep  = through("#162838", "#13212d")
	noon  = through("#a5d08d", "#6fb39a")
	dusk  = through("#f4bd5c", "#d9984a")
	fire  = through("#f47766", "#d5604f")
	foam  = design.Hex("#d3ebf0")
	light = through("#7fd0e6", "#5fb4cf")
)

// over is the color of an action that went like that.
func over(l design.Level) *ramp {
	switch l {
	case design.Warn:
		return dusk
	case design.Bad:
		return fire
	}
	return noon
}

// margin is the room on both sides of a page.
const margin = 2

// How much of their color falls on what's selected and on what needs you. As
// much as text in them can have behind it and still read.
const glow, alert = .05, .11

// --- what it's made of ---

// lit is what's selected: light falls in from the left, where the first
// column is solid.
func lit(p *design.Pen, x, y, w, h int) {
	for i := range w {
		far := 1 - float64(i)/float64(w)
		p.Rect(x+i, y, 1, h, design.Mix(button, cream, glow*far*far))
	}
	p.Rect(x, y, 1, h, cream)
}

// onLit is a color as text on it, where it stays the color it is.
func onLit(c design.RGB) design.RGB {
	return design.Readable(c, design.Mix(button, cream, glow))
}

// wash is a color that runs out to the right, over back.
func wash(p *design.Pen, x, y, w, h int, back, color design.RGB, most float64) {
	for i := range w {
		far := 1 - float64(i)/float64(w)
		p.Rect(x+i, y, 1, h, design.Mix(back, color, most*far*far))
	}
}

// strip is a bar over something: a section, or details.
func strip(p *design.Pen, x, y, w, h int, l design.Level) {
	color := slate
	if r := alarms[l]; r != nil {
		color = r[0]
	}
	for i := range w {
		p.Rect(x+i, y, 1, h, design.Mix(color, panel, .75*float64(i)/float64(w)))
	}
}

// inSteps is a part in steps too small to see. Colors go by it: without
// them everything would be drawn again for each frame in which it grows.
func inSteps(part float64) float64 { return math.Round(design.Clamp(part)*16) / 16 }

// busy is how much a share of the CPU really is, not who comes first: 4% is
// calm, also at the top of a list.
func busy(value string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
	return math.Sqrt(design.Clamp(v / 70)), err == nil && strings.HasSuffix(value, "%")
}

// meter says how much something is, half a row high so that rows stay apart:
// as many of w columns as it's a part, and the rest is its track.
func meter(p *design.Pen, x, y, w int, kind design.Kind, l design.Level, value string, part float64, on bool) {
	if w < 1 {
		return
	}
	n := 0
	if part > 0 {
		n = max(int(design.Clamp(part)*float64(w)+.5), 1)
	}
	f := alarm(l, ramps[kind])
	real, flat := busy(value)
	flat = flat && kind == design.CPU && l == design.Calm
	for i := range n {
		color := f.at(.15 + .85*float64(i)/float64(w))
		if flat {
			color = f.at(.12 + .88*inSteps(real))
		}
		p.Text(x+i, y, "▄", color, false)
	}
	if rest := track; n < w {
		if on {
			rest = trackLit
		}
		p.Text(x+n, y, strings.Repeat("▄", w-n), rest, false)
	}
}

// dayline is something's own day on one line, as if seen from far away: the
// brighter, the more it was. Where nothing was recorded there's only a track.
func dayline(p *design.Pen, x, y, w int, kind design.Kind, day []float64, on bool) {
	back, none := ground, track
	if on {
		back, none = button, trackLit
	}
	for i := range w {
		from := i * len(day) / w
		v := slices.Max(day[from:max((i+1)*len(day)/w, from+1)])
		color := none
		if k := math.Sqrt(v); v >= 0 {
			color = design.Mix(back, ramps[kind].at(k), .35+.65*k)
		}
		p.Text(x+i, y, "▄", color, false)
	}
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
		color := idle
		if pg.On {
			p.Rect(x, y, w, 1, cream)
			color = ground
		}
		p.Text(x+pad, y, pg.Name, color, pg.On)
		p.Tap(x, y, w-apart, 1, design.Go, pg.ID)
		x += w - apart
	}
	room := p.W - x - 4
	if where := s.Host + "  " + s.Clock; design.Width(where) <= room {
		p.Right(p.W-2, y, where, idle, false)
	} else if design.Width(s.Clock) <= room {
		p.Right(p.W-2, y, s.Clock, idle, false)
	}
}

// phoneNav is a tab a page, and the menu as one more, always called Other.
// They share the width out evenly, whatever is open or lit, so that nothing
// moves.
func phoneNav(p *design.Pen, y int, s *design.Screen) {
	type tab struct {
		name string
		on   bool
		do   design.Do
		id   string
	}
	var tabs []tab
	menu := tab{name: "Other", on: s.Menu, do: design.OpenMenu}
	for _, pg := range s.Pages {
		if pg.Main {
			tabs = append(tabs, tab{pg.Name, pg.On && !s.Menu, design.Go, pg.ID})
			continue
		}
		menu.on = menu.on || pg.On
	}
	tabs = append(tabs, menu)
	left := p.W
	for _, t := range tabs {
		left -= design.Width(t.name)
	}
	// Each needs a column apart from the next; the longest name gives it.
	for left < len(tabs) {
		long := 0
		for i, t := range tabs {
			if design.Width(t.name) > design.Width(tabs[long].name) {
				long = i
			}
		}
		n := design.Width(tabs[long].name)
		if n < 3 {
			break
		}
		tabs[long].name = design.Fit(tabs[long].name, n-1)
		left++
	}
	const h = 3
	p.Rect(0, y, p.W, h, panel)
	x := 0
	for i, t := range tabs {
		pad := max(left, 0) / (len(tabs) - i)
		left -= pad
		w := design.Width(t.name) + pad
		color := idle
		if t.on {
			p.Rect(x, y, w, h, cream)
			color = ground
		}
		p.Text(x+pad/2, y+1, t.name, color, true)
		p.Tap(x, y, w, h, t.do, t.id)
		x += w
	}
}

func (Design) Menu(p *design.Pen, y, end int, s *design.Screen) {
	p.Text(margin, y, design.Fit(s.Host, p.W-12), cream, true)
	p.Right(p.W-margin, y, s.Clock, soft, false)
	y += 2
	var rest []design.Page
	for _, pg := range s.Pages {
		if !pg.Main {
			rest = append(rest, pg)
		}
	}
	// A row each, only tall enough for a thumb.
	h := min((end-y)/len(rest), 4)
	for i, pg := range rest {
		top := y + i*h
		say := soft
		if pg.ID == s.MenuPage {
			lit(p, 0, top, p.W, h)
			say = ink
		}
		row := top + max(h-2, 0)/2
		p.Right(p.W-margin, row, pg.Figure, ink, true)
		at := p.Text(margin, row, pg.Name, ink, true)
		if h >= 2 {
			p.Text(margin, row+1, design.Fit(pg.Say, p.W-2*margin), say, false)
		} else {
			p.Text(at+2, row, design.Fit(pg.Say, p.W-at-design.Width(pg.Figure)-6), say, false)
		}
		p.Tap(0, top, p.W, h, design.Go, pg.ID)
	}
}

// --- what every page has ---

func (Design) Title(p *design.Pen, y int, say design.Note, m design.Moment) int {
	if m.Live {
		room := p.W - 2*margin
		if m.Range != "" {
			w := design.Width(m.Range)
			p.Right(p.W-margin, y, m.Range, soft, false)
			p.Tap(p.W-margin-1-w, y, w+3, 1, design.Range, "")
			if room -= w + 2; say.Text == "" {
				return y + 1
			}
		}
		for _, line := range design.Wrap(say.Text, room) {
			p.Text(margin, y, line, said(say.Level, ink), true)
			y++
		}
		return y
	}
	x := p.Text(margin, y, "At "+m.When, cream, true) + 2
	back := "esc back to now"
	if p.Phone {
		back = "now ✕"
	}
	w := design.Width(back)
	p.Text(x, y, design.Fit(m.Event.Text, p.W-x-w-4), said(m.Event.Level, idle), false)
	p.Right(p.W-margin, y, back, soft, false)
	p.Tap(p.W-margin-1-w, y, w+3, 1, design.Now, "")
	return y + 1
}

// --- details ---

func (Design) Heading(p *design.Pen, y int, title string) int {
	p.Text(0, y, design.Fit(title, p.W), cream, true)
	return y + 1
}

func (Design) Strip(p *design.Pen, x, y, w, h int, l design.Level, of *design.Section) design.RGB {
	if c, ok := of.Color(own); ok && l == design.Calm {
		light, _ := dawn(c, panel)
		p.Rect(x, y, w, h, panel)
		wash(p, x, y, w, h, panel, c, light)
		return ink
	}
	strip(p, x, y, w, h, l)
	return ink
}

func (Design) Word(p *design.Pen, x, y int, s string, color design.RGB) int {
	return p.Text(x, y, s, design.Readable(color, slate), true)
}

// Figures are in the light of what they're of, which runs out to the right,
// and under each is its day as if seen from far away.
func (Design) Figures(p *design.Pen, x, y, w, h int, list []design.Chart) {
	in := p.Margin()
	for i := range list {
		c := &list[i]
		at, wide := design.TileSpan(w, len(list), i)
		f := alarm(c.Level, ramps[c.Kind])
		color := f.at(.5)
		if c.Kind == design.CPU && c.Level == design.Calm {
			color = f.at(.2) // its middle is of being busy
		}
		wash(p, x+at, y, wide, h, panel, color, .5)
		end := p.Text(x+at+in, y+1, design.Fit(c.Name, wide-in-1), said(c.Level, foam), true) + 2
		if end+design.Width(c.Note)+in <= x+at+wide {
			// The light is still strong here in a wide field.
			far := 1 - float64(end-x-at)/float64(wide)
			p.Text(end, y+1, c.Note, design.Readable(idle, design.Mix(panel, color, .5*far*far)), false)
		}
		p.Reading(x+at, y, wide, h, c, said(c.Level, ink))
		if len(c.Values) > 0 && h > 5 { // below the digits
			dayline(p, x+at, y+h-1, wide, c.Kind, c.Columns(wide), false)
		}
	}
}

// --- actions ---

// Act is the sea with the sun over it, and in the light of how it went once
// it's over.
func (Design) Act(p *design.Pen, x, y, w, h int, s design.Stage, l design.Level, part float64) (ink_, quiet design.RGB) {
	paint := func(from, to int, f *ramp) {
		for i := from; i < to; i++ {
			p.Rect(x+i, y, 1, h, f.at(float64(i)/float64(w)))
		}
	}
	switch s {
	case design.Asking:
		strip(p, x, y, w, h, design.Calm)
		return ink, foam
	case design.Over:
		paint(0, w, over(l))
		return ground, ground
	}
	n := 0
	if part > 0 {
		n = max(int(design.Clamp(part)*float64(w)+.5), 1)
	}
	paint(n, w, deep)
	paint(0, n, sea)
	return ink, foam
}

// Step is quiet until its turn comes: then the light is on it.
func (Design) Step(p *design.Pen, x, y, w, h, label, i int, s design.StepState) (mark, ink_, quiet design.RGB) {
	back := design.Mix(panel, button, .3)
	p.Rect(x, y, w, h, back)
	mark, ink_, quiet = soft, idle, design.Mix(soft, idle, .5)
	f := light
	switch s {
	case design.Done:
		wash(p, x, y, w, h, back, noon[0], .26)
		return noon[0], ink, foam
	case design.Running:
	case design.Failed:
		f = fire
	default:
		return mark, ink_, quiet
	}
	for i := range w {
		p.Rect(x+i, y, 1, h, f.at(float64(i)/float64(w)))
	}
	return ground, ground, ground
}

// --- the log ---

// LogLine is quiet. A problem is on a wash of its color, and a warning has
// the name of what wrote it in its own.
func (Design) LogLine(p *design.Pen, y, rows int, l *design.LogLine, on bool) (int, design.RGB) {
	from, who := 12, 9
	if p.Phone {
		from, who = 8, 7
	} else if p.W >= 120 {
		who = 15
	}
	when, source, text := soft, soft, ink
	switch l.Level {
	case design.Warn:
		source = warn
	case design.Bad:
		source, text = pale, pale
	}
	switch {
	case on:
		lit(p, 0, y, p.W, rows)
		when, source, text = ink, onLit(said(l.Level, ink)), onLit(said(l.Level, ink))
	case l.Level == design.Bad:
		wash(p, 0, y, p.W, rows, ground, bad, .13)
	}
	p.Text(margin, y, l.When, when, false)
	p.Text(from, y, design.Fit(l.Who, who), source, l.Level != design.Calm)
	return from + who + 1, text
}
