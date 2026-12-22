// Package blocks is the design where color is the surface and an area is
// always an amount: each reading owns a solid field, a bar is its row's
// own background, and what's selected is a block of cream.
//
// It's all here: nothing outside this folder belongs to it but its two
// lines in internal/design/all. See ../README.md.
package blocks

import (
	"math"
	"slices"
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
	lilac  = design.Hex("#cdb0ff")
	pine   = design.Hex("#06302a")
	black  = design.Hex("#000000")

	// An action is teal while it's under way: what's done of it on what
	// isn't yet, and the steps behind it.
	done = design.Hex("#0f6b60")
	left = design.Hex("#0a403d")
	ice  = design.Hex("#c9fff0")
	past = design.Mix(design.Hex("#0c5752"), panel, .55)
)

// hue is the colors a reading owns: its field, what fills it, and
// what's brightest.
type hue struct{ field, fill, bright design.RGB }

var hues = [design.Kinds]hue{
	design.CPU:     {design.Hex("#1c3f94"), design.Hex("#2f6be0"), design.Hex("#86c5ff")},
	design.Memory:  {design.Hex("#4a2a86"), design.Hex("#7b4fd0"), design.Hex("#d0b3ff")},
	design.Network: {design.Hex("#0c5752"), design.Hex("#149384"), design.Hex("#7ff0d4")},
	design.Disk:    {design.Hex("#7a3217"), design.Hex("#c9602b"), design.Hex("#ffc08a")},
	design.Tokens:  {design.Hex("#3f5a14"), design.Hex("#6f9a20"), design.Hex("#d3f07a")},
	design.Seen:    {design.Hex("#3a3f52"), design.Hex("#667091"), design.Hex("#c9d2ea")},
	// Clay, black and white, blue and indigo.
	design.Claude:     {design.Hex("#8a4029"), design.Hex("#cb6544"), design.Hex("#ffc2a8")},
	design.OpenAI:     {design.Hex("#4a4a4e"), design.Hex("#85858a"), design.Hex("#f4f4f4")},
	design.Google:     {design.Hex("#1d4a9e"), design.Hex("#3d7cec"), design.Hex("#a8cbff")},
	design.OpenRouter: {design.Hex("#3a3c9a"), design.Hex("#6467f2"), design.Hex("#c3c4ff")},
}

func (Design) Name() string { return "blocks" }

func (Design) Palette() design.Palette {
	pal := design.Palette{
		Ground: ground, Panel: panel, Foot: design.Mix(panel, ground, .6),
		Ink: white, Idle: idle, Soft: soft, Faint: design.Mix(ground, soft, .78),
		Link: sky, Good: mint,
		Pick: cream, OnPick: ground, Button: raised,
		Main: mint, Own: lilac,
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

// lit is a color as text on what's selected, where it stays the color it is.
func lit(c design.RGB) design.RGB { return design.Readable(c, cream) }

// saidLit is said there.
func saidLit(l design.Level, calm design.RGB) design.RGB {
	switch l {
	case design.Warn:
		return lit(amber)
	case design.Bad:
		return lit(coral)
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

// phoneNav is a tab a page, and the menu as one more. They share the width
// out evenly. Nothing in it depends on what's open or lit, so that nothing
// moves: the menu is always called Other.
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
	p.Text(2, y, s.Host, cream, true)
	p.Right(p.W-2, y, s.Clock, soft, false)
	y += 2
	var rest []design.Page
	for _, pg := range s.Pages {
		if !pg.Main {
			rest = append(rest, pg)
		}
	}
	// A row each, like those of a table, only tall enough for a thumb.
	h := min((end-y)/len(rest), 4)
	for i, pg := range rest {
		top := y + i*h
		back, name, say := zebra(i), white, soft
		if pg.ID == s.MenuPage {
			back, name, say = cream, ground, tan
		}
		p.Rect(0, top, p.W, h, back)
		row := top + max(h-2, 0)/2
		p.Right(p.W-2, row, pg.Figure, name, true)
		at := p.Text(2, row, pg.Name, name, true)
		if h >= 2 {
			p.Text(2, row+1, design.Fit(pg.Say, p.W-4), say, false)
		} else {
			p.Text(at+2, row, design.Fit(pg.Say, p.W-at-design.Width(pg.Figure)-6), say, false)
		}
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
		room := p.W - 4
		if m.Range != "" {
			w := design.Width(m.Range)
			p.Right(p.W-2, y, m.Range, soft, false)
			p.Tap(p.W-3-w, y, w+3, 1, design.Range, "")
			if room -= w + 2; say.Text == "" {
				return y + 1
			}
		}
		for _, line := range design.Wrap(say.Text, room) {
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
				if len(list) > 2 {
					rows--
				}
			}
			tile(p, 0, y, p.W, rows, &c, m, i == last)
			y += rows
		}
		return y
	}
	if !slices.ContainsFunc(list, func(c design.Chart) bool { return len(c.Parts) == 0 }) {
		// Alike, so they're as wide as each other.
		h := 0
		for _, c := range list {
			h = max(h, len(c.Parts)+3)
		}
		if p.Short {
			h--
		}
		for i, c := range list {
			x := i * p.W / len(list)
			tile(p, x, y, (i+1)*p.W/len(list)-x, h, &c, m, true)
		}
		return y + h
	}
	if len(list) > 2 {
		for i := 0; i < len(list); i += 2 {
			h := 9
			switch {
			case p.Short:
				h = 5
			}
			if i == len(list)-1 {
				tile(p, 0, y, p.W, h, &list[i], m, true)
				return y + h
			}
			// The first is the one looked at most, so it's the widest.
			left := p.W / 2
			if i == 0 {
				left = p.W * 62 / 100
			}
			tile(p, 0, y, left, h, &list[i], m, true)
			tile(p, left, y, p.W-left, h, &list[i+1], m, true)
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
		tile(p, 0, y, p.W, h, &list[0], m, true)
		return y + h
	}
	left := p.W / 2
	if n := len(list[1].Parts); n > 0 {
		left = p.W * 62 / 100
		h = max(h, n+1)
	}
	tile(p, 0, y, left, h, &list[0], m, true)
	tile(p, left, y, p.W-left, h, &list[1], m, true)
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

// sign is a warning's or a problem's, for who can't tell them by color.
func sign(l design.Level) string {
	if l == design.Bad {
		return "✕"
	}
	return "⚠"
}

// Needs are blocks like a tile: a darker part with a sign, and what it is on
// the color of how bad it is. Each is as wide as the lists under it, and all
// of it turns cream when it's selected, like everything else.
func (Design) Needs(p *design.Pen, y int, list []design.Need) int {
	nameW, sayW := 0, 0
	for _, n := range list {
		nameW, sayW = max(nameW, design.Width(n.Name)), max(sayW, design.Width(n.Say))
	}
	nameW = min(nameW, p.W/2)
	// One or two have an empty row over and under them, where there's room.
	const label = 5
	air := 1
	if p.Short || len(list) > 2 {
		air = 0
	}
	for i, n := range list {
		h := 1 + 2*air
		var name, say []string
		if p.Phone {
			name, say = n.Lines(p.W - label - 4)
			h = len(name) + len(say) + 2*air
		}
		field := amber
		if n.Level == design.Bad {
			field = coral
		}
		back, ink, quiet := field, ember, ember
		if i%2 == 1 {
			back = design.Mix(field, black, .07) // so that each is one of its own
		}
		on := p.Item(n.ID, 0, y, p.W, h)
		title := ink
		if on {
			back, ink, quiet, title = cream, ground, tan, lit(field)
		}
		p.Rect(0, y, p.W, h, back)
		p.Rect(0, y, label, h, design.Mix(field, black, .14))
		row := y + air
		p.Text(2, row, sign(n.Level), ember, true)
		x := label + 2
		if p.Phone {
			for i, l := range name {
				p.Text(x, row+i, l, title, true)
			}
			for i, l := range say {
				p.Text(x, row+len(name)+i, l, quiet, false)
			}
		} else {
			const open = "⏎ open"
			end := p.W - 2 - design.Width(open) - 2
			if on {
				p.Right(p.W-2, row, open, ink, true)
			}
			p.Text(x, row, design.Fit(n.Name, nameW), title, true)
			x += nameW + 3
			p.Text(x, row, design.Fit(n.Say, end-x), ink, false)
			// More about it is in a column of its own, if there's room.
			if x += sayW + 3; end-x >= 12 {
				p.Text(x, row, design.Fit(n.More, end-x), quiet, false)
			}
		}
		y += h
	}
	return y
}

// tile is a reading: its figure on a dark block, and its day on a field of
// its own color.
func tile(p *design.Pen, x, y, w, h int, c *design.Chart, m design.Moment, hours bool) {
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
	area(p, x+n, y, w-n, h, c.Columns(w-n), u, c.Warn, c.Bad)
	if c.Errors != nil {
		p.Area(x+n, y, w-n, h, c.Trouble(w-n), func(_, _ float64, _ design.RGB, _ int) design.RGB { return coral })
	}
	if !m.Live {
		p.Tint(x+n+c.Col(m.At, w-n), y, 1, h, white, .65)
	}
	if hours {
		// Every one, every other one or every fourth, as there's room.
		every := 1
		for every < 4 && len(c.Ticks) > 1 && (c.Ticks[1].At-c.Ticks[0].At)*float64((w-n)*every) < 7 {
			every *= 2
		}
		for i := 0; i < len(c.Ticks); i += every {
			t := c.Ticks[i]
			at := x + n + c.Col(t.At, w-n) - design.Width(t.Text)/2
			if at > x+n && at+design.Width(t.Text) < x+w {
				p.Text(at, y+h-1, t.Text, white, false)
			}
		}
	}
	if !m.Fixed {
		p.Timeline(x+n, y, w-n, h, c)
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
func parts(p *design.Pen, x, y, w, h int, c *design.Chart) {
	u := hues[c.Kind]
	p.Rect(x, y, w, h, design.Mix(u.field, black, .45))
	row, at := 0, 0
	if h >= len(c.Parts)+2 {
		row = 1
	}
	nameW, valueW := 0, 0
	for _, a := range c.Parts {
		nameW, valueW = max(nameW, design.Width(a.Name)), max(valueW, design.Width(a.Value))
	}
	nameW = min(nameW, w/3)
	if h > len(c.Parts) {
		figure := c.Figure + c.Unit
		end := p.Text(x+2, y+row, design.Fit(c.Name, w-5-design.Width(figure)), u.bright, true) + 2
		p.Right(x+w-2, y+row, figure, white, true)
		if room := x + w - 4 - design.Width(figure) - end; design.Width(c.Note) <= room {
			p.Text(end, y+row, c.Note, u.bright, false)
		}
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
		fill := design.Mix(u.fill, u.bright, max(0, inSteps(a.Part)-.4))
		switch a.Level {
		case design.Warn:
			fill = amber
		case design.Bad:
			fill = coral
		}
		p.Bar(bx, Y, bw, a.Part, fill)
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

// --- tiles ---

// own are the colors an app can get: round the whole circle in three tones,
// but none that could be taken for a warning, a problem or what's selected.
var own = func() (out []design.RGB) {
	tones := [3][2]float64{{.43, .115}, {.71, .12}, {.51, .13}}
	for i := range 108 {
		t := tones[i%3]
		c := design.LCH(t[0], t[1], float64(i)*360/108)
		if design.Apart(c, amber) > .15 && design.Apart(c, coral) > .13 && design.Apart(c, cream) > .1 {
			out = append(out, c)
		}
	}
	return out
}()

// shades are what goes with an app's color: the darker part of its tile, and
// its text, which is white or dark, whichever reads best.
func shades(field design.RGB) (label, ink, quiet design.RGB) {
	if ink = design.InkOn(field, white, ground); ink == ground {
		return design.Mix(field, black, .14), ink, design.Mix(ink, field, .05)
	}
	return design.Mix(field, black, .3), ink, design.Mix(ink, field, .1)
}

// Tiles are a block each, like a reading's, with the figure on a darker
// part.
func (Design) Tiles(p *design.Pen, y int, _ string, rows [][]design.Tile) int {
	var names []string
	for _, row := range rows {
		for _, t := range row {
			if !t.Sum {
				names = append(names, t.Name)
			}
		}
	}
	colors := design.Distinct(names, own)
	h, top, digits := 7, 1, 3
	switch {
	case p.Short:
		h, top, digits = 5, 0, 1
	case p.Phone:
		h, digits = 6, 2
	}
	// What a fact is of is said on all of them or on none, whatever their
	// values are now.
	named := true
	for _, row := range rows {
		for i, t := range row {
			_, w := design.TileSpan(p.W, len(row), i)
			for _, f := range t.Facts {
				named = named && (f.Name == "" || design.Width(longestAmount)+1+design.Width(f.Name)+2 <= w-figureWidth(w))
			}
		}
	}
	for _, row := range rows {
		for i, t := range row {
			x, w := design.TileSpan(p.W, len(row), i)
			field := colors[t.Name]
			if t.Sum {
				field = raised
			}
			appTile(p, x, y, w, h, top, digits, t, field, named)
		}
		y += h
	}
	return y
}

// The longest readings a tile has to have room for: CPU on its left part,
// and the memory and the network's speeds on the other.
const (
	fullFigure    = "100"
	phoneFigure   = "10"
	longestRate   = "↓ 1023K/s"
	longestAmount = "1023M"
)

// TileWidth is the two parts of a tile beside each other, each as wide as
// the longest it ever says, or more when most of the names need it.
func (Design) TileWidth(w int, list []design.Tile) int {
	figure := fullFigure
	if design.IsPhone(w) {
		figure = phoneFigure
	}
	least := 2 + design.BigWidth(figure) + 1 + 1 + design.Width(longestRate) + 1
	var needs []int
	for _, t := range list {
		// "up 9h" has the room of "up 19h" already, so the tiles don't
		// move as time goes by.
		state := max(design.Width(shorter(t.State)), len("up 999d"))
		needs = append(needs, 2+design.Width(t.Name)+2+state+1)
	}
	// Names alone never take more than half as much again: past that
	// they're cut short.
	return max(least, min(design.Most(needs), least*3/2))
}

// shorter is how something is in fewer words: "up 19h" says enough of
// "up 19h 47m", and "1 of 2" of "1 of 2 up".
func shorter(state string) string {
	if f := strings.Fields(state); len(f) > 2 && f[0] == "up" {
		return f[0] + " " + f[1]
	}
	return strings.TrimSuffix(state, " up")
}

// figureWidth is the part of a tile for the figure: as wide as a full one,
// and it grows with the tile.
func figureWidth(w int) int { return max(min(17, w*6/10), w*2/5) }

// appTile is one of Tiles; tile is one of Charts.
func appTile(p *design.Pen, x, y, w, h, top, digits int, t design.Tile, field design.RGB, named bool) {
	label, ink, quiet := shades(field)
	head := ink
	switch t.Level {
	case design.Warn:
		label, head = amber, ember
	case design.Bad:
		label, head = coral, ember
	}
	if p.Item(t.ID, x, y, w, h) {
		// What's wrong stays in its color, and the name in that of the app.
		if t.Level == design.Calm {
			label = design.Mix(cream, tan, .18)
			head = design.Readable(field, label)
		}
		field, ink, quiet = cream, ground, tan
	}
	n := figureWidth(w)
	p.Rect(x, y, n, h, label)
	loud := t.Level != design.Calm
	if t.Now != nil {
		ink, quiet = Design{}.Act(p, x+n, y, w-n, h, t.Now.Stage, t.Now.Level, t.Now.Part)
		t.State, t.Facts, loud = t.Now.Title, []design.Fact{{Value: t.Now.Say}}, true
	} else {
		p.Rect(x+n, y, w-n, h, field)
	}

	// The name and how it is start their parts. A longer name goes on over
	// the other part, as far as how it is leaves it room.
	state := t.State
	if design.Width(state) > w-n-2 || design.Width(t.Name)+design.Width(state)+5 > w {
		state = shorter(state)
	}
	state = design.Fit(state, w-n-2)
	end := x + w - 1
	if state != "" {
		at := max(x+n+1, min(x+2+design.Width(t.Name)+2, x+w-1-design.Width(state)))
		p.Text(at, y+top, state, ink, loud)
		end = at - 2
	}
	p.Text(x+2, y+top, design.Fit(t.Name, end-x-2), head, true)

	if t.Figure == "" {
		p.Text(x+2, y+digits+1, design.Fit(t.Say, n-3), head, false)
	} else {
		end = p.Big(x+2, y+digits, t.Figure, head)
		p.Text(end, y+digits, design.Fit(t.Unit, x+n-end), head, true)
		if design.Width(t.Of) < x+n-end {
			p.Text(end, y+digits+2, t.Of, head, false)
		}
	}
	for j, f := range t.Facts[:min(len(t.Facts), 3)] {
		end := p.Text(x+n+1, y+digits+j, design.Fit(f.Value, w-n-2), ink, true)
		if f.Name != "" && named {
			p.Text(end+1, y+digits+j, f.Name, quiet, false)
		}
	}
}

// --- sections ---

// sectionParts is how a tile of those is shared out: where its rows start,
// beside the block with its name, and where their values do from there.
func sectionParts(list []design.Section) (label, at int) {
	for _, s := range list {
		label = max(label, 2+design.Width(s.Name)+1)
	}
	return label, 2 + design.SectionNames(list) + 1
}

// SectionWidth is a tile with its name beside its rows, where two of those
// fit, or else with its name over them.
func (Design) SectionWidth(w int, list []design.Section) int {
	label, at := sectionParts(list)
	over := at + design.SectionSay + 1
	if w >= 2*(label+over) {
		return label + over
	}
	return over
}

// Sections are a block each in a color of their own, with nothing on it but
// the name, and what's in them on the dark beside that, or under it.
func (Design) Sections(p *design.Pen, y int, rows [][]design.Section) int {
	list := slices.Concat(rows...)
	label, at := sectionParts(list)
	least := label + at + design.SectionSay + 1
	pad := 1
	if p.Short {
		pad = 0
	}
	for i, row := range rows {
		most := 0
		for _, s := range row {
			most = max(most, len(s.Lines(true)))
		}
		h := most + 2*pad
		for j := range row {
			s := &row[j]
			x, w := design.TileSpan(p.W, len(row), j)
			beside := !p.Phone && w >= least
			if !beside {
				h = 1 + most
			}
			on := p.Item(s.ID, x, y, w, h)
			field, ok := s.Color(own)
			if !ok {
				field = raised
			}
			_, title, _ := shades(field)
			back := func(k int) design.RGB { return zebra(k) }
			name, calm, under := idle, idle, even
			if on {
				title, field = lit(field), cream
				back = func(int) design.RGB { return raised }
				name, calm, under = white, white, raised
			}
			if beside {
				// What a wide tile has to spare is shared out.
				more := w - least
				label, at := label+more/6, at+more/6
				p.Rect(x, y, label, h, field)
				p.Rect(x+label, y, w-label, h, back(i+j))
				p.Text(x+2, y+pad, s.Name, title, true)
				p.Settings(x+label+2, x+label+at, x+w-1, y+pad, s.Lines(true), name, calm, under, on)
				continue
			}
			p.Rect(x, y, w, 1, field)
			p.Text(x+2, y, design.Fit(s.Name, w-3), title, true)
			for k := range most {
				p.Rect(x, y+1+k, w, 1, back(k))
			}
			p.Settings(x+2, x+max(at, w/2), x+w-1, y+1, s.Lines(true), name, calm, under, on)
		}
		if y += h; p.Phone {
			y++
		}
	}
	return y
}

// --- tables ---

// columns are where a table's parts are: how wide each is, with the room
// after it.
type columns struct {
	name, main, also, side, about int
	// figure and second are the widest figures of the two amounts, which
	// end under each other; their lines start after that.
	figure, second int
	// measured is whether any row has an amount.
	measured bool
	// sided is whether told rows have their sides in the column for it, and
	// not at the right end.
	sided bool
}

// amounts is how wide the two are together.
func (c columns) amounts() int { return c.main + c.also }

// columnsOf shares the width out: first what has to be read, and the lines
// get what's left, up to a length that can be taken in at a glance.
func columnsOf(p *design.Pen, t *design.Table) columns {
	c := columns{figure: max(least, design.Width(t.Col(0))), second: max(least, design.Width(t.Col(1)))}
	longest, side, told := 0, 0, 0
	boxes := false
	for _, r := range t.Rows {
		if r.Add {
			continue
		}
		longest = max(longest, r.NameWidth())
		boxes = boxes || r.Box != design.NoBox
		side = max(side, design.Width(r.Side), design.Width(r.Tag.Text))
		if r.Main != nil {
			c.measured = true
			c.figure = max(c.figure, design.Width(r.Main.Value))
		}
		if r.Also != nil {
			c.second = max(c.second, design.Width(r.Also.Value))
		}
		if r.Main == nil {
			told = max(told, design.Width(r.Text))
		}
		if r.Sub != "" && !p.Phone && p.W >= wide {
			c.about = 1
		}
	}
	if p.Phone {
		c.name = min(max(longest+4, 14), 18)
		if p.W < 40 {
			c.name = min(c.name, p.W/3+1)
		}
		left := p.W - c.name - 1
		c.main = left / 2
		c.also = left - c.main
		return c
	}
	// The tables of a page keep to the same columns, as far as they can.
	c.name = 22
	longest = max(longest, t.Names)
	most := p.W / 4
	if boxes {
		most = p.W / 2 // what's chosen here are the names
	}
	for c.name < longest+3 && c.name+6 <= most {
		c.name += 6
	}
	if t.Noted {
		c.name = max(c.name, min(longest+3, p.W/3))
		c.main, c.about, c.sided = design.NotedText, p.W-c.name-design.NotedText, true
		return c
	}
	if side > 0 {
		c.side = min(max(side, t.Sides, 14)+2, 24)
	}
	left := p.W - c.name - c.side - 2
	if p.W >= wide {
		// Whatever its side says, so that the next table's is under it.
		left = (p.W - c.name - 18) * 55 / 100
	}
	c.main = left / 2
	c.also = left - c.main
	c.sided = c.about > 0 || c.side > 0 && p.W >= wide && told <= left-2
	if c.about > 0 {
		c.about = p.W - c.name - left - c.side
	}
	return c
}

// least is the room a figure has in any table, so that those of a page are
// under each other.
const least = 6

// wide is the width from which a table has room for a column about each
// row.
const wide = 100

func (Design) Table(p *design.Pen, y int, t *design.Table) int {
	if slices.ContainsFunc(t.Rows, func(r design.Line) bool { return len(r.Limits) > 0 }) {
		return limits(p, y, t)
	}
	w := p.W
	c := columnsOf(p, t)
	alsoX := c.name + c.main
	sideX := c.name + c.amounts()
	aboutX := sideX + c.side

	// The names of the columns are in the title's row, as far as it leaves
	// them room, and over the figures where those end.
	y++
	if t.Title != "" || t.Note != "" || len(t.Cols) > 0 {
		end := p.Text(2, y, design.Fit(t.Title, w-4), cream, true)
		for i, x := range []int{c.name + before(t.Col(0), c.figure), alsoX + before(t.Col(1), c.second), sideX} {
			if s := t.Col(i); s != "" && x > end && (i < 2 || c.side > 0) {
				end = p.Text(x, y, design.Fit(s, w-x), soft, false)
			}
		}
		if note := t.Note; note != "" && end+2+design.Width(note) < w-2 {
			p.Right(w-2, y, note, p.Said(t.Level, t.Fine, soft), false)
		}
		y++
	}
	if len(t.Rows) == 0 {
		return p.Wrapped(2, y, w-4, t.Empty, soft)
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
			back, name = cream, saidLit(r.Level, ground)
		}
		p.Rect(0, y, w, h, back)
		if r.Add {
			p.Text(2, y, design.Fit("+ "+r.Name, w-4), name, true)
			y += h
			continue
		}
		p.Name(2, y, c.name-3, r, name, back, true)
		if on && r.Turns {
			turns(p, y, c, r)
		}
		side, color := r.Side, soft
		if r.Tag.Text != "" {
			side, color = r.Tag.Text, said(r.Tag.Level, straw)
		}
		about := soft
		if on {
			if about = tan; r.Tag.Text == "" {
				color = ground
			}
			color = lit(color)
		}
		if r.Main == nil {
			say := idle
			if on {
				say = ground
			}
			switch say = p.Value(r.Tone, say); {
			case r.New:
				say = straw
			case r.Fine:
				say = mint
			}
			if on {
				say = lit(say)
			}
			// A told row keeps to the columns. Where its table only tells and
			// there's no room for them, its side is at the end.
			room := w - c.name - 2
			switch {
			case t.Noted && r.Sub == "":
			case c.sided || c.measured && c.side > 0 && design.Width(r.Text) <= c.amounts()-2:
				room = c.amounts() - 2
				p.Text(sideX, y, design.Fit(side, c.side-2), color, on && color != ground)
			case side != "" && design.Width(side) < room/2:
				p.Right(w-2, y, side, color, on && color != ground)
				room -= design.Width(side) + 2
			}
			p.Text(c.name, y, design.Fit(r.Text, room), say, on && say != ground && r.Tone != design.Unset)
		} else {
			if r.Wide {
				gap := 0
				if r.Turns {
					gap = 2 // for its arrow
				}
				amount(p, c.name, y, c.amounts(), c.figure, gap, r.Main, on)
			} else {
				amount(p, c.name, y, c.main, c.figure, 0, r.Main, on)
				amount(p, alsoX, y, c.also, c.second, 0, r.Also, on)
			}
			if c.side > 0 {
				p.Text(sideX, y, design.Fit(side, c.side-2), color, on && color != ground)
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

// limits is a table of what has limits: a column for each, with how much of
// it is used, a line as long as that on a track that's all of it, and when
// it starts over. Where the columns don't fit, each limit has a row.
func limits(p *design.Pen, y int, t *design.Table) int {
	const figure, gap = 4, 2
	nameW, capW, tillW, asOf := 0, 0, 0, 0
	for _, r := range t.Rows {
		nameW, asOf = max(nameW, design.Width(r.Name)), max(asOf, design.Width(r.Sub))
		for _, l := range r.Limits {
			capW, tillW = max(capW, design.Width(l.Name)), max(tillW, design.Width(l.Till))
		}
	}
	nameW = min(max(nameW+5, 22), p.W/3)
	least := figure + 1 + 10 + 1 + tillW + gap
	stacked := p.Phone || nameW+least*len(t.Cols) > p.W
	// How old it is goes at the end, where that leaves the lines long.
	end := p.W
	if asOf > 0 && !stacked && nameW+(least+10)*len(t.Cols)+asOf <= p.W {
		end -= asOf + 2
	}
	col := func(i int) (x, w int) {
		x = nameW + i*(end-nameW)/len(t.Cols)
		return x, nameW + (i+1)*(end-nameW)/len(t.Cols) - x
	}

	y++
	at := p.Text(2, y, t.Title, cream, true)
	if !stacked {
		for i, c := range t.Cols {
			x, w := col(i)
			at = p.Text(x, y, design.Fit(c, w-gap), soft, false)
		}
	}
	if at+2+design.Width(t.Note) < p.W-2 {
		p.Right(p.W-2, y, t.Note, soft, false)
	}
	y++
	for i, r := range t.Rows {
		h := 1
		if stacked {
			for _, l := range r.Limits {
				if l.Name != "" {
					h++
				}
			}
		}
		on := p.Item(r.ID, 0, y, p.W, h)
		back, name, say, quiet := zebra(i), white, idle, soft
		if on {
			back, name, say, quiet = cream, ground, ground, tan
		}
		p.Rect(0, y, p.W, h, back)
		if stacked {
			x := p.Text(2, y, design.Fit(r.Name, p.W-4), name, true) + 2
			if len(r.Limits) == 0 {
				p.Text(x, y, design.Fit(r.Text, p.W-2-x), say, false)
			} else if x+design.Width(r.Sub) <= p.W-2 {
				p.Right(p.W-2, y, r.Sub, quiet, false)
			}
			row := y + 1
			for _, l := range r.Limits {
				if l.Name == "" {
					continue
				}
				p.Text(2, row, l.Name, say, false)
				meter(p, 2+capW+2, row, p.W-4-capW-2, figure, tillW, l, back, on)
				row++
			}
			y += h
			continue
		}
		p.Text(2, y, design.Fit(r.Name, nameW-4), name, true)
		if len(r.Limits) == 0 {
			p.Text(nameW, y, design.Fit(r.Text, p.W-nameW-2), say, false)
		}
		for j, l := range r.Limits {
			if x, w := col(j); l.Name != "" {
				meter(p, x, y, w-gap, figure, tillW, l, back, on)
			}
		}
		if end < p.W {
			p.Right(p.W-2, y, r.Sub, quiet, false)
		}
		y++
	}
	return y
}

// meter is one limit, in w columns.
func meter(p *design.Pen, x, y, w, figure, tillW int, l design.Limit, back design.RGB, on bool) {
	ink, quiet, track := white, soft, design.Mix(back, soft, .3)
	u := hues[l.Kind]
	fill := design.Mix(u.fill, u.bright, .25)
	if on {
		ink, quiet, track, fill = ground, tan, design.Mix(back, tan, .3), u.fill
	}
	switch l.Level {
	case design.Warn:
		fill = amber
	case design.Bad:
		fill = coral
	}
	if l.Level != design.Calm {
		if ink = said(l.Level, ink); on {
			fill, ink = design.Mix(fill, black, .25), saidLit(l.Level, ink)
		}
	}
	p.Right(x+figure, y, l.Value, ink, true)
	long := w - figure - 1 - 1 - tillW
	p.Text(x+figure+1, y, strings.Repeat("━", max(long, 0)), track, false)
	p.Text(x+figure+1, y, strings.Repeat("━", filled(l.Part, long)), fill, false)
	p.Text(x+w-tillW, y, l.Till, quiet, false)
}

// turns are the arrows around a value that ← and → change. They're in cells
// that are empty otherwise, and can be tapped.
func turns(p *design.Pen, y int, c columns, r *design.Line) {
	from, to := c.name-2, c.name+design.Width(r.Text)+1
	if r.Main != nil {
		from, to = c.name+before(r.Main.Value, c.figure)-2, c.name+c.figure+1
	}
	if from < 2+min(design.Width(r.Name), c.name-3) {
		from++ // a long name leaves one cell
	}
	for _, a := range []struct {
		x    int
		sign string
		goes bool
		do   design.Do
	}{{from, "<", r.Less, design.Less}, {to, ">", r.More, design.More}} {
		ink := hues[design.CPU].fill
		if !a.goes {
			ink = design.Mix(cream, tan, .35)
		}
		p.Text(a.x, y, a.sign, ink, true)
		p.Tap(a.x-1, y, 3, 1, a.do, r.ID)
	}
}

// amount draws a figure and the line that says how much it is, in w
// columns with the room after it. Figures are in a column figure wide and
// lines start under each other, so both can be compared down the list.
func amount(p *design.Pen, x, y, w, figure, gap int, a *design.Amount, on bool) {
	if a == nil {
		return
	}
	after := 2
	if p.Phone {
		after = 1
	}
	figure = min(figure, w-after)
	ink := white
	switch {
	case a.Off && on:
		ink = lit(coral)
	case on:
		ink = ground
	case a.Off:
		ink = pale
	case a.Part <= 0:
		ink = soft // nothing to look at
	}
	value := design.Fit(a.Value, figure)
	p.Text(x+before(value, figure), y, value, ink, a.Off || a.Part > 0)
	// One of a cell or two would say nothing.
	if long := w - figure - 1 - gap - after; long > 2 && !a.Off {
		u := hues[a.Kind]
		color := u.fill
		if !on {
			color = design.Mix(u.fill, u.bright, inSteps(a.Part)*.7)
		}
		p.Text(x+figure+1+gap, y, line(a.Part, long), color, false)
	}
}

// before is the room before a figure in its column. Figures end under each
// other; where they're phrases, like "90% of 5 hours", they start there.
func before(s string, figure int) int {
	if figure > 10 {
		return 0
	}
	return max(figure-design.Width(s), 0)
}

// The color of a line or a bar goes by how long it is, in steps too small to
// see. Without them all of it would be drawn again for every frame in which
// it grows by a bit.
func inSteps(part float64) float64 { return math.Round(design.Clamp(part)*12) / 12 }

// line is as long as its part of w, to half a cell, and there if it's
// anything at all.
func line(part float64, w int) string {
	if part <= 0 {
		return ""
	}
	halves := max(int(design.Clamp(part)*float64(w)*2+.5), 1)
	return strings.Repeat("━", halves/2) + strings.Repeat("╸", halves%2)
}

// --- the log ---

func (Design) LogLine(p *design.Pen, y, rows int, l *design.LogLine, on bool) (int, design.RGB) {
	// The times are in a gutter, which is where the color of a line is: a
	// block of it is found at a glance, and the text stays easy to read.
	gutter, who := 12, 11
	if p.Phone {
		gutter, who = 9, 7
	} else if p.W >= 120 {
		who = 17
	}
	side, when, source, ink := even, soft, idle, white
	switch l.Level {
	case design.Warn:
		side, when, source, ink = amber, ember, amber, straw
	case design.Bad:
		side, when, source, ink = coral, ember, pale, pale
	}
	if on {
		ink = saidLit(l.Level, ground)
		source = ink
		if l.Level == design.Calm {
			side, when = cream, tan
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

func (Design) Strip(p *design.Pen, x, y, w, h int, l design.Level, of *design.Section) design.RGB {
	back, ink := raised, white
	if c, ok := of.Color(own); ok {
		back = c
		_, ink, _ = shades(c)
	}
	switch l {
	case design.Warn:
		back, ink = amber, ember
	case design.Bad:
		back, ink = coral, ember
	}
	p.Rect(x, y, w, h, back)
	return ink
}

func (Design) Word(p *design.Pen, x, y int, s string, color design.RGB) int {
	return p.Text(x, y, s, design.Readable(color, raised), true)
}

// --- actions ---

// Act is a block that fills up while it's under way, and one color once it's
// over.
func (Design) Act(p *design.Pen, x, y, w, h int, s design.Stage, l design.Level, part float64) (ink, quiet design.RGB) {
	switch {
	case s == design.Asking:
		p.Rect(x, y, w, h, raised)
		return white, idle
	case s == design.Over && l == design.Calm:
		p.Rect(x, y, w, h, mint)
		return pine, pine
	case s == design.Over:
		ink = Design{}.Strip(p, x, y, w, h, l, nil)
		return ink, ink
	}
	p.Rect(x, y, w, h, left)
	p.Rect(x, y, filled(part, w), h, done)
	return white, ice
}

// Step is a block a step: the one it's on is as bright as what's fine gets.
func (Design) Step(p *design.Pen, x, y, w, h, label, i int, s design.StepState) (mark, ink, quiet design.RGB) {
	back, dark := zebra(i), .2
	mark, ink, quiet = idle, idle, soft
	switch s {
	case design.Done:
		back, dark, mark, ink, quiet = past, .14, mint, white, idle
	case design.Running:
		back, dark, mark, ink, quiet = mint, .14, pine, pine, pine
	case design.Failed:
		back, dark, mark, ink, quiet = coral, .14, ember, ember, ember
	}
	p.Rect(x, y, w, h, back)
	p.Rect(x, y, label, h, design.Mix(back, black, dark))
	return mark, ink, quiet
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
		tile(p, 0, y, p.W, n, &c, m, i == last)
		y += n
	}
	return y
}

// Figures are blocks beside each other, each a field in its own color, like
// the label of a chart.
func (Design) Figures(p *design.Pen, x, y, w, h int, list []design.Chart) {
	for i := range list {
		c := &list[i]
		u := hues[c.Kind]
		field, name, figure := u.field, u.bright, white
		switch c.Level {
		case design.Warn:
			field, name, figure = amber, ember, ember
		case design.Bad:
			field, name, figure = coral, ember, ember
		}
		at, wide := design.TileSpan(w, len(list), i)
		p.Rect(x+at, y, wide, h, field)
		in := p.Margin()
		end := p.Text(x+at+in, y+1, design.Fit(c.Name, wide-in-1), name, true) + 2
		if end+design.Width(c.Note)+in <= x+at+wide {
			p.Text(end, y+1, c.Note, name, false)
		}
		p.Reading(x+at, y, wide, h, c, figure)
	}
}

// --- the rest of Overview ---

// Below are sections beside each other, as many as fit: the rankings, what
// happened, and in the columns that are left in the last row what's worth
// knowing. So no list is as wide as the page while others aren't.
func (Design) Below(p *design.Pen, y int, o *design.Overview) int {
	const least, gap = 39, 2
	n := len(o.Behind) + 1
	fit := 1
	if !p.Phone {
		fit = (p.W + gap) / (least + gap)
	}
	cols, rest := design.Sections(n, fit, len(o.Also) > 0)
	span := func(i, k int) (x, w int) {
		x = i * (p.W + gap) / cols
		return x, (i+k)*(p.W+gap)/cols - gap - x
	}
	low := y
	for i := range n {
		if i > 0 && i%cols == 0 {
			y = low
		}
		x, w := span(i%cols, 1)
		if i < len(o.Behind) {
			low = max(low, ranking(p, x, y+1, w, o.Behind[i], o))
		} else {
			low = max(low, events(p, x, y+1, w, o))
		}
	}
	if len(o.Also) == 0 {
		return low
	}
	first := cols - rest
	if first == 0 {
		y = low
	}
	x, _ := span(first, rest)
	p.Text(x+2, y+1, "Worth knowing", cream, true)
	each := (len(o.Also) + rest - 1) / rest
	for i, r := range o.Also {
		x, w := span(first+i/each, 1)
		row := y + 2 + i%each
		on := p.Item(r.ID, x, row, w, 1)
		back, name, say := zebra(i%each), said(r.Level, white), soft
		if on {
			back, name, say = cream, saidLit(r.Level, ground), tan
		}
		p.Rect(x, row, w, 1, back)
		// The name comes first, and what's said gets the room it leaves.
		said := design.Fit(r.Say, max(w-design.Width(r.Name)-6, w/3))
		p.Text(x+2, row, design.Fit(r.Name, w-design.Width(said)-6), name, on)
		p.Right(x+w-2, row, said, say, false)
	}
	return max(low, y+2+each) + 1
}

func ranking(p *design.Pen, x, y, w int, r design.Ranking, o *design.Overview) int {
	title := r.Title
	if !o.Moment.Live {
		title += " at " + o.Moment.When
	}
	p.Text(x+2, y, design.Fit(title, w-3), cream, true)
	y++
	if len(r.Rows) == 0 {
		return p.Wrapped(x+2, y, w-4, r.Empty, soft)
	}
	nameW, figure := min(18, w*2/5), least
	for _, s := range r.Rows {
		figure = max(figure, design.Width(s.Value))
	}
	for i, s := range r.Rows {
		on := p.Item(s.ID, x, y, w, 1)
		row, name := zebra(i), said(s.Level, white)
		if on {
			row, name = cream, saidLit(s.Level, ground)
		}
		p.Rect(x, y, w, 1, row)
		p.Text(x+2, y, design.Fit(s.Name, nameW-3), name, true)
		amount(p, x+nameW, y, w-nameW, figure, 0, &design.Amount{Kind: r.Kind, Value: s.Value, Part: s.Part}, on)
		y++
	}
	return y
}

func events(p *design.Pen, x, y, w int, o *design.Overview) int {
	p.Text(x+2, y, o.Lately, cream, true)
	y++
	if len(o.Events) == 0 {
		return p.Wrapped(x+2, y, w-4, "Nothing happened.", soft)
	}
	at := 2 + o.EventsAt()
	for i, e := range o.Events {
		on := p.Item(e.ID, x, y, w, 1)
		row, when, say := zebra(i), soft, said(e.Level, idle)
		if e.Here {
			row, when, say = raised, white, said(e.Level, white)
		}
		if on {
			row, when, say = cream, tan, saidLit(e.Level, ground)
		}
		p.Rect(x, y, w, 1, row)
		p.Text(x+2, y, e.When, when, false)
		p.Text(x+at, y, design.Fit(e.Say, w-at-1), say, on || e.Here)
		y++
	}
	return y
}
