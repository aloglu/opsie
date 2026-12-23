package horizon

import (
	"math"
	"slices"
	"sync"

	"github.com/aloglu/opsie/internal/design"
)

// The landscape at the top of a page, and what's written under it.

// The sky over a day, from midnight to midnight: high up, and near the
// ground.
var (
	high = even(through("#0a1020", "#0a1020", "#0b1124", "#141838", "#24396a", "#2b5a8c", "#2f6c9c", "#32709f", "#2f6797", "#2d4f82", "#2a2c5e", "#12162f", "#0a1020"))
	low  = even(through("#16233a", "#18253d", "#262a4c", "#8a5570", "#e0a07e", "#9fc3cc", "#a6cfd6", "#b0d2cf", "#d8c596", "#e58f62", "#80456a", "#242848", "#16233a"))
	mist = design.Hex("#34507c")
)

// even takes the corners out of a day's colors, which would be seen as a line
// down the sky. The day goes round: after its end comes its start.
func even(day *ramp) *ramp {
	const near = 8
	out, n := *day, len(day)-1
	for i := range out {
		var sum [3]int
		for k := -near; k <= near; k++ {
			for j, v := range day[(i+k+n)%n] {
				sum[j] += int(v)
			}
		}
		for j := range sum {
			out[i][j] = uint8(sum[j] / (2*near + 1))
		}
	}
	return &out
}

// How much of the night's ground is mixed into the sky: on the first page
// the sky is clear, and where there's work to do it stays back.
const (
	clear = .25
	hazy  = .5
	far   = .7
	// behind lists the sky is only just there.
	behind = .78
	// weeks have many days beside each other, which would be loud.
	weeks = .85
)

// air is the sky or the water at some height: for each step of the day, the
// color of each half row from the top down. Both stay the same from frame to
// frame, so they're kept.
type air [129][]design.RGB

type airKey struct {
	water bool
	rows  int
	haze  float64
}

var airs sync.Map

var sqrtLUT = func() (out [257]float64) {
	for i := range out {
		out[i] = math.Sqrt(float64(i) / 256)
	}
	return out
}()

func fastSqrt(v float64) float64 {
	return sqrtLUT[int(design.Clamp(v)*256+.5)]
}

type backdropKey struct {
	w, up, down int
	first       bool
	haze        float64
	hourMin     int
	longMin     int
}

var (
	backdropMu sync.RWMutex
	backdrops  = map[backdropKey]*design.Canvas{}
)

func backdropOf(w, up, down int, first bool, haze float64, c *design.Chart, day []int) *design.Canvas {
	long := c.Hours
	if long > float64(w)*3 {
		long = 0
	}
	key := backdropKey{
		w: w, up: up, down: down, first: first, haze: haze,
		hourMin: int(math.Round(c.Hour * 60)),
		longMin: int(math.Round(long * 60)),
	}
	backdropMu.RLock()
	cached := backdrops[key]
	backdropMu.RUnlock()
	if cached != nil {
		return cached
	}
	bg := design.NewCanvas(w, up+down, ground)
	fill := func(y, rows int, a *air) {
		bg.FillHalves(0, y, w, rows, func(col, row int) (design.RGB, design.RGB) {
			colAir := a[day[col]]
			return colAir[row*2], colAir[row*2+1]
		})
	}
	fill(0, up, airOf(airKey{false, up, haze}))
	if down > 0 {
		fill(up, down, airOf(airKey{true, down, haze}))
	}
	if first {
		starsCanvas(bg, 0, 0, w, up/2, day)
	}
	backdropMu.Lock()
	if len(backdrops) >= 32 {
		backdrops = make(map[backdropKey]*design.Canvas, 16)
	}
	backdrops[key] = bg
	backdropMu.Unlock()
	return bg
}

func airOf(key airKey) *air {
	if a, ok := airs.Load(key); ok {
		return a.(*air)
	}
	var out air
	for hour := range out {
		for j := range 2 * key.rows {
			p := (float64(j) + .5) / float64(2*key.rows)
			var c design.RGB
			if key.water {
				c = design.Mix(design.Mix(low[hour], ground, max(.66, key.haze)), ground, p)
			} else {
				c = design.Mix(design.Mix(high[hour], low[hour], math.Pow(p, 2.1)), ground, key.haze)
			}
			out[hour] = append(out[hour], c)
		}
	}
	a, _ := airs.LoadOrStore(key, &out)
	return a.(*air)
}

func hours(c *design.Chart, w int) []int { return hoursInto(nil, c, w) }

// hoursInto is the step of the day each of w columns of a chart is of, reusing
// dst when it has capacity >= w.
func hoursInto(dst []int, c *design.Chart, w int) []int {
	var out []int
	if cap(dst) >= w {
		out = dst[:w]
	} else {
		out = make([]int, w)
	}
	long := c.Hours
	if long > float64(w)*3 {
		long = 0 // days too narrow to tell apart
	}
	for i := range out {
		h := math.Mod(c.Hour+long*(float64(i)+.5)/float64(w), 24)
		out[i] = high.step(h / 24)
	}
	return out
}

// scene says what each chart of a picture is in it.
type scene struct {
	// rise are the hills, with what's far away first. hang is upside down in
	// the water, and shore is where that begins.
	rise        []*design.Chart
	hang, shore *design.Chart
	pair        bool
}

func sceneOf(list []design.Chart) scene {
	var out scene
	out.pair = len(list) == 2 && list[0].Kind == list[1].Kind
	for i := range list {
		c := &list[i]
		switch {
		case out.hang == nil && (out.pair && i == 1 || c.Kind == design.Network && len(list) > 1 && !out.pair):
			out.hang = c
		case out.shore == nil && c.Kind == design.Disk && len(list) == 4:
			out.shore = c
		default:
			out.rise = append(out.rise, c)
		}
	}
	slices.SortStableFunc(out.rise, func(a, b *design.Chart) int {
		behind := func(c *design.Chart) int {
			if c.Kind == design.Memory {
				return 0
			}
			return 1
		}
		return behind(a) - behind(b)
	})
	return out
}

// land draws the charts as one picture. All are of the same time.
func land(p *design.Pen, x, y, w, h int, list []design.Chart, m design.Moment, haze float64) {
	if w < 1 || h < 1 {
		return
	}
	at := sceneOf(list)
	first := haze == clear
	if list[0].Hours > 48 {
		haze = max(haze, weeks)
	}
	up := h
	if at.hang != nil {
		share := .74
		if at.pair {
			share = .62
		}
		up = min(max(int(float64(h)*share+.5), 1), h-1)
	}
	down := h - up
	var dayBuf [512]int
	day := hoursInto(dayBuf[:0], &list[0], w)
	p.Blit(x, y, backdropOf(w, up, down, first, haze, &list[0], day))

	// Some sky is always left.
	room := max(up-1, 1)
	if first && up > 4 {
		room = up - 2
	}
	for _, c := range at.rise {
		hill(p, x, y+up-room, w, room, c, c.Kind == design.Memory && len(at.rise) > 1)
	}
	top := 0
	if at.shore != nil {
		top = 1
		var colBuf [512]float64
		for i, v := range at.shore.ColumnsInto(colBuf[:0], w) {
			v = math.Round(v*16) / 16
			p.Text(x+i, y+up, "▀", design.Mix(ground, ramps[design.Disk].at(.45+.6*v), .3+.7*math.Sqrt(v)), false)
		}
	}
	if at.hang != nil {
		hang(p, x, y+up+top, w, down-top, at.hang, day, airOf(airKey{true, down, haze}), top)
	}
	if !m.Live {
		p.Tint(x+list[0].Col(m.At, w), y, 1, h, ink, .65)
	}
}

// starsCanvas draws stars onto a canvas's night sky, always in the same places.
func starsCanvas(c *design.Canvas, x, y, w, rows int, day []int) {
	if rows < 2 {
		return
	}
	for i := range w {
		n := uint32(i+7) * 2654435761 >> 8
		n ^= n >> 9
		if hour := float64(day[i]) / 128 * 24; hour >= 5.5 && hour <= 19.5 || n%100 >= 22 {
			continue
		}
		row := 1 + int(n/100)%(rows-1)
		c.Text(x+i, y+row, "·", design.Mix(high[day[i]], ink, .25+.45*float64(n/7%100)/100), false)
	}
}

// hill is an area on the ground. Its color is how high it is: calm at the
// foot and loud at the peaks. Behind another one it's only mist.
func hill(p *design.Pen, x, y, w, h int, c *design.Chart, behind bool) {
	f := ramps[c.Kind]
	var colBuf [512]float64
	p.Area(x, y, w, h, c.ColumnsInto(colBuf[:0], w), func(at, top float64, _ design.RGB, _ int) design.RGB {
		part := at / max(top, .01)
		color := f.at(1.02*at + .06)
		switch {
		case c.Kind == design.CPU: // its own colors end in red
		case c.Bad > 0 && top >= c.Bad:
			color = bad
		case c.Warn > 0 && top >= c.Warn:
			color = warn
		case behind:
			return design.Mix(design.Mix(mist, color, .45), ground, .12+.3*design.Clamp(1-part))
		}
		return design.Mix(ground, color, .5+.5*fastSqrt(part))
	})
	if c.Errors != nil {
		p.Area(x, y, w, h, c.Trouble(w), func(_, _ float64, _ design.RGB, _ int) design.RGB { return bad })
	}
}

var gaps = []string{"", "▁", "▂", "▃", "▄", "▅", "▆", "▇"}

// hang is an area from the waterline down, to an eighth of a row. The water
// shows in what's left of its last row.
func hang(p *design.Pen, x, y, w, h int, c *design.Chart, day []int, under *air, from int) {
	if h < 1 {
		return
	}
	f := ramps[c.Kind]
	var shadeBuf [32]design.RGB
	var shades []design.RGB
	if h > len(shadeBuf) {
		shades = make([]design.RGB, h)
	} else {
		shades = shadeBuf[:h]
	}
	for j := range shades {
		depth := float64(j) / float64(h)
		shades[j] = design.Mix(ground, f.at(1-.6*depth), .85-.4*depth)
	}
	var colBuf [512]float64
	for i, v := range c.ColumnsInto(colBuf[:0], w) {
		long := int(math.Round(design.Clamp(v) * float64(h*8)))
		if v > 0 {
			long = max(long, 1)
		}
		for j := 0; j < h && long > 0; j++ {
			p.Rect(x+i, y+j, 1, 1, shades[j])
			if long < 8 {
				p.Text(x+i, y+j, gaps[8-long], under[day[i]][2*(from+j)+1], false)
			}
			long -= 8
		}
	}
}

// times are under a picture, and away from now the one it's about.
func times(p *design.Pen, x, y, w int, c *design.Chart, m design.Moment) {
	// The moment has its place, and no other time stands in it or against it.
	from, to := 0, 0
	if !m.Live {
		n := min(design.Width(m.When)+2, w)
		from = min(max(c.Col(m.At, w)-n/2, 0), w-n)
		to = from + n
		p.Rect(x+from, y, n, 1, ink)
		p.Text(x+from+1, y, m.When, ground, true)
	}
	// Every one, every other one or every fourth, as there's room.
	every := 1
	for every < 4 && len(c.Ticks) > 1 && (c.Ticks[1].At-c.Ticks[0].At)*float64(w*every) < 7 {
		every *= 2
	}
	for i := 0; i < len(c.Ticks); i += every {
		t := c.Ticks[i]
		n := design.Width(t.Text)
		if at := c.Col(t.At, w) - n/2; at > 0 && at+n < w && (at > to || at+n < from) {
			p.Text(x+at, y, t.Text, soft, false)
		}
	}
}

// view is a picture of h rows with its times under it. Where there are none
// the picture has that row, so it's as tall whatever it shows.
func view(p *design.Pen, x, y, w, h int, list []design.Chart, m design.Moment, haze float64) int {
	tall, foot := h+1, 0
	if len(list[0].Ticks) > 0 || !m.Live {
		tall, foot = h, 1
		times(p, x, y+h, w, &list[0], m)
	}
	land(p, x, y, w, tall, list, m, haze)
	if !m.Fixed {
		p.Timeline(x, y, w, tall+foot, &list[0])
	}
	return y + h + 1
}

// swatch is the color a chart has in the picture.
func swatch(list []design.Chart, i int) design.RGB {
	f := ramps[list[i].Kind]
	switch {
	case len(list) == 2 && list[0].Kind == list[1].Kind:
		return f.at(.45 + .45*float64(i))
	case list[i].Kind == design.CPU:
		return f.at(.3)
	}
	return f.at(.7)
}

// figureOf is a chart's reading as text.
func figureOf(c *design.Chart) string {
	if c.Unit != "" && c.Unit[0] >= 'a' && c.Unit[0] <= 'z' {
		return c.Figure + " " + c.Unit // a word, like "errors"
	}
	return c.Figure + c.Unit
}

// reserved is the room its reading gets, so that nothing beside it moves
// when it changes.
func reserved(c *design.Chart) int {
	least := 4
	if c.Kind == design.Network || c.Kind == design.Disk {
		least = len("1023K/s")
	}
	return max(design.Width(figureOf(c)), least)
}

// reading says in words what a picture shows: each chart with its color,
// beside each other in equal columns.
func reading(p *design.Pen, x, y, w int, list []design.Chart) int {
	x, w = x+margin, w-2*margin
	// The key of its page is after its name, or on a phone that it leads on.
	key := func(c *design.Chart) string {
		switch {
		case c.Page == "" || c.Key == "":
			return ""
		case p.Phone:
			return " ›"
		}
		return " " + c.Key
	}
	need := 0
	for i := range list {
		need = max(need, 2+design.Width(list[i].Name+key(&list[i]))+1+reserved(&list[i]))
	}
	fit := min(max((w+2)/(need+2), 1), len(list))
	if len(list) == 4 && fit == 3 {
		fit = 2
	}
	for i := range list {
		c := &list[i]
		from, to := x+i%fit*w/fit, x+(i%fit+1)*w/fit
		row := y + i/fit
		p.Text(from, row, "■", swatch(list, i), false)
		at := p.Text(from+2, row, design.Fit(c.Name, to-from-3-design.Width(key(c))-reserved(c)), idle, false)
		at = p.Text(at, row, key(c), soft, false) + 1
		p.Text(at, row, figureOf(c), said(c.Level, ink), true)
		if at += reserved(c) + 1; c.Note != "" && at+design.Width(c.Note)+2 <= to {
			p.Text(at, row, c.Note, soft, false)
		}
		if c.Page != "" {
			p.Tap(from, row, to-from-1, 1, design.Go, c.Page)
		}
	}
	return y + (len(list)+fit-1)/fit
}

// bars are what something is made of now: a title, and a meter for each.
func bars(p *design.Pen, x, y, w int, c *design.Chart) int {
	at := p.Text(x, y, design.Fit(c.Name, w), cream, true) + 2
	if s := figureOf(c); s != "" && at+design.Width(s) <= x+w {
		at = p.Text(at, y, s, said(c.Level, ink), true) + 1
		if at+design.Width(c.Note) <= x+w {
			p.Text(at, y, c.Note, soft, false)
		}
	}
	y++
	nameW, valueW := 0, 0
	for _, a := range c.Parts {
		nameW, valueW = max(nameW, design.Width(a.Name)), max(valueW, design.Width(a.Value))
	}
	nameW = min(nameW, w*2/5)
	for _, a := range c.Parts {
		p.Text(x, y, design.Fit(a.Name, nameW), soft, false)
		meter(p, x+nameW+1, y, w-nameW-valueW-2, c.Kind, a.Level, a.Value, a.Part, false)
		p.Right(x+w, y, a.Value, said(a.Level, ink), true)
		y++
	}
	return y
}

// parted sorts charts into pictures, each of charts of the same time, and
// those that aren't of a time.
func parted(list []design.Chart) (views [][]design.Chart, made []design.Chart) {
	for _, c := range list {
		if len(c.Parts) > 0 {
			made = append(made, c)
			continue
		}
		if n := len(views); n > 0 {
			if a := views[n-1][0]; a.Rolling == c.Rolling && a.Hours == c.Hours {
				views[n-1] = append(views[n-1], c)
				continue
			}
		}
		views = append(views, []design.Chart{c})
	}
	return views, made
}

func (Design) Charts(p *design.Pen, y int, list []design.Chart, m design.Moment) int {
	views, made := parted(list)
	if len(views) == 0 {
		return columns(p, y, made)
	}
	if !p.Short && y > 0 {
		y-- // the sky goes on up to the pages' names
	}
	first := len(list) == 4 && len(made) == 0
	h, haze := 9, hazy
	switch {
	case first && p.Phone:
		h, haze = 11, clear
	case first && p.Short:
		h, haze = 7, clear
	case first:
		h, haze = 14, clear
	case p.Phone:
		h = 7
	case p.Short || list[0].Errors != nil:
		h = 6
	}
	draw := func(x, y, w, h int, v []design.Chart) int {
		end := view(p, x, y, w, h, v, m, haze)
		if first && !p.Short {
			for _, e := range m.Marks {
				p.Text(x+v[0].Col(e.At, w), y, "▾", said(e.Level, ink), true)
			}
		}
		return reading(p, x, end, w, v)
	}
	if p.Phone {
		for i, v := range views {
			if i > 0 {
				y++
			}
			y = draw(0, y, p.W, h, v)
		}
		for i := range made {
			y = bars(p, margin, y+1, p.W-2*margin, &made[i])
		}
		return y
	}
	// What's made of parts stands beside the picture, as tall as that.
	side := 0
	if len(made) > 0 {
		side = min(p.W*38/100/len(made), 44)
		for _, c := range made {
			h = max(h, len(c.Parts))
		}
	}
	const gap = 2
	wide := p.W - side*len(made)
	end := y
	for i, v := range views {
		from, to := i*(wide+gap)/len(views), (i+1)*(wide+gap)/len(views)-gap
		end = max(end, draw(from, y, to-from, h, v))
	}
	for i := range made {
		x := wide + i*side
		p.Rect(x, y, side, end-y, panel)
		bars(p, x+2, y+1, side-4, &made[i])
	}
	return end
}

// columns are charts without a picture, as many beside each other as fit.
func columns(p *design.Pen, y int, list []design.Chart) int {
	const least, gap = 34, 4
	w := p.W - 2*margin
	fit := min(max((w+gap)/(least+gap), 1), len(list))
	if p.Phone {
		fit = 1
	}
	low := y
	for i := range list {
		if i > 0 && i%fit == 0 {
			y = low + 1
		}
		from, to := i%fit*(w+gap)/fit, (i%fit+1)*(w+gap)/fit-gap
		low = max(low, bars(p, margin+from, y, to-from, &list[i]))
	}
	return low
}

// Inside is one small picture of all there is about something, with a row
// for each chart over it.
func (Design) Inside(p *design.Pen, y, rows int, list []design.Chart, m design.Moment) int {
	in := 0
	if p.Phone {
		in = margin // only the picture goes on to the edge
		if y == 0 {
			y, rows = 1, rows-1 // the names are apart from the strip
		}
	}
	views, made := parted(list)
	for n, v := range views {
		if n > 0 {
			y++
		}
		nameW, figureW := 0, 0
		for i := range v {
			nameW, figureW = max(nameW, design.Width(v[i].Name)), max(figureW, reserved(&v[i]))
		}
		for i := range v {
			c := &v[i]
			p.Text(in, y, "■", swatch(v, i), false)
			p.Text(in+2, y, design.Fit(c.Name, p.W/2), idle, false)
			p.Text(in+nameW+4, y, figureOf(c), said(c.Level, ink), true)
			p.Right(p.W-in, y, design.Fit(c.Note, p.W-2*in-nameW-figureW-6), soft, false)
			y++
		}
		h := min(max(rows/len(views)-len(v)-2, 4), 10)
		y = view(p, 0, y, p.W, h, v, m, far)
	}
	for i := range made {
		if i > 0 || len(views) > 0 {
			y++
		}
		y = bars(p, in, y, p.W-2*in, &made[i])
	}
	return y
}
