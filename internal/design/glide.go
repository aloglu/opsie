package design

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/human"
)

// Glide takes what's measured from what was on the screen to what it is
// now, a little further with every frame, instead of all at once: figures,
// charts, and the lines and bars in lists. Only those move. Names, states
// and colors of how bad something is are always those of now.
//
// It works on the content, before a design draws it, so every design has it
// without doing anything.
type Glide struct {
	lanes map[string]*lane
	spots []spot
}

// lane is one thing that moves: the columns of a chart, or the number in a
// text.
type lane struct {
	from, to, shown []float64
	form            form
	start           time.Time
	took            time.Duration
}

// spot is where in the content a lane is shown.
type spot struct {
	lane   *lane
	num    *float64
	list   *[]float64
	text   *string
	unit   *string // of a figure, which has its unit apart
	is     string  // the text as it is in the end, and its unit
	isUnit string
}

// Aim takes in new content. What was on the screen before and has changed
// glides there over took; what wasn't, such as all of another page, is there
// at once, as is everything when took is 0.
func (g *Glide) Aim(s *Screen, now time.Time, took time.Duration) {
	w := &walk{was: g.lanes, now: now, took: took, lanes: map[string]*lane{}}
	w.screen(s)
	g.lanes, g.spots = w.lanes, w.spots
	g.Move(now)
}

// Move brings the content it was aimed at to where it is by now.
func (g *Glide) Move(now time.Time) {
	for _, l := range g.lanes {
		l.move(now)
	}
	for _, p := range g.spots {
		p.put(now)
	}
}

// Moving reports whether anything isn't where it's going yet.
func (g *Glide) Moving(now time.Time) bool {
	for _, l := range g.lanes {
		if l.moving(now) {
			return true
		}
	}
	return false
}

// Slow reports whether all that's still moving is over halfway there in
// time, which is nearly there in distance.
func (g *Glide) Slow(now time.Time) bool {
	for _, l := range g.lanes {
		if l.moving(now) && now.Sub(l.start) < l.took/2 {
			return false
		}
	}
	return true
}

func (l *lane) moving(now time.Time) bool { return now.Before(l.start.Add(l.took)) }

// near is how far from where it's going a part of 1 can be without anybody
// seeing it.
const near = 1. / 300

// there reports whether what's shown looks like where it's going. The last
// stretch is slow, and no frames are spent on what can't be seen.
func (l *lane) there() bool {
	if l.form.number {
		return l.form.write(l.shown[0]) == l.form.write(l.to[0])
	}
	for i, v := range l.shown {
		if math.Abs(v-l.to[i]) > near {
			return false
		}
	}
	return true
}

// move works out what's shown. It sets off at once and slows down as it
// gets there, so it reads as an answer and not as a delay.
func (l *lane) move(now time.Time) {
	if !l.moving(now) {
		copy(l.shown, l.to)
		return
	}
	left := 1 - Clamp(float64(now.Sub(l.start))/float64(l.took))
	t := 1 - left*left*left
	for i := range l.shown {
		l.shown[i] = l.from[i] + (l.to[i]-l.from[i])*t
	}
	if l.there() {
		l.took = 0
		copy(l.shown, l.to)
	}
}

func (p spot) put(now time.Time) {
	switch {
	case p.num != nil:
		*p.num = p.lane.shown[0]
	case p.list != nil:
		*p.list = p.lane.shown
	case !p.lane.moving(now):
		*p.text = p.is
		if p.unit != nil {
			*p.unit = p.isUnit
		}
	case p.unit != nil:
		*p.text, *p.unit = p.lane.form.figure(p.lane.shown[0])
	default:
		*p.text = p.lane.form.write(p.lane.shown[0])
	}
}

// --- numbers in texts ---

// form is how a text with a number in it is written: "↓ 2.3K/s" is a size
// with something before it and after it.
type form struct {
	before, after string
	// number is set for one in a text, and not for a plain value.
	number bool
	// size is set for one in B, K, M and so on, which can end in another
	// unit than it began. Others keep as many decimals as they have.
	size     bool
	decimals int
}

const sizes = "BKMGTPE"

// parse takes the first number out of a text; ok is false without one.
func parse(s string) (f form, v float64, ok bool) {
	i := strings.IndexAny(s, "0123456789")
	if i < 0 {
		return f, 0, false
	}
	n := strings.IndexFunc(s[i:], func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if n < 0 {
		n = len(s) - i
	}
	number := s[i : i+n]
	v, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return f, 0, false
	}
	f.before, f.after, f.number = s[:i], s[i+n:], true
	if _, part, ok := strings.Cut(number, "."); ok {
		f.decimals = len(part)
	}
	if f.after != "" {
		if u := strings.IndexByte(sizes, f.after[0]); u >= 0 && (len(f.after) == 1 || f.after[1] == '/') {
			v *= math.Pow(1024, float64(u))
			f.size, f.after, f.decimals = true, f.after[1:], 0
		}
	}
	return f, v, true
}

func (f form) write(v float64) string {
	if f.size {
		return f.before + human.Bytes(uint64(max(v, 0)+.5)) + f.after
	}
	return f.before + strconv.FormatFloat(v, 'f', f.decimals, 64) + f.after
}

// figure writes a number and its unit apart. Four digits are too many for a
// big figure: 1010K is 1.0M there.
func (f form) figure(v float64) (number, unit string) {
	s := f.write(v)
	i := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if i < 0 {
		return s, ""
	}
	number, unit = s[:i], s[i:]
	if f.size && len(number) > 3 && !strings.Contains(number, ".") {
		if u := strings.IndexByte(sizes, unit[0]); u < len(sizes)-1 {
			number, unit = "1.0", sizes[u+1:u+2]+unit[1:]
		}
	}
	return number, unit
}

// --- what moves ---

// walk goes through the content and finds what's measured in it.
type walk struct {
	was, lanes map[string]*lane
	spots      []spot
	now        time.Time
	took       time.Duration
}

// lane is the one called key, on its way to to.
func (w *walk) lane(key string, to []float64, f form) *lane {
	l := w.was[key]
	switch {
	case w.lanes[key] != nil:
		// Two of one name can't be told apart: neither moves.
		return &lane{to: to, shown: slices.Clone(to), form: f}
	case l == nil || len(l.to) != len(to) || l.form.before != f.before || l.form.after != f.after || l.form.size != f.size:
		l = &lane{to: to, shown: slices.Clone(to)}
	case !slices.Equal(l.to, to):
		l.move(w.now)
		l.from, l.to, l.start, l.took = slices.Clone(l.shown), to, w.now, w.took
	}
	l.form = f
	w.lanes[key] = l
	return l
}

func (w *walk) num(key string, v *float64) {
	w.spots = append(w.spots, spot{lane: w.lane(key, []float64{*v}, form{}), num: v})
}

func (w *walk) list(key string, v *[]float64) {
	if len(*v) > 0 {
		w.spots = append(w.spots, spot{lane: w.lane(key, *v, form{}), list: v})
	}
}

// rolling is the latest readings. A new one makes the others move over, so
// each goes on from where it was, and the new one from where the last was.
func (w *walk) rolling(key string, v *[]float64) {
	l, n := w.was[key], len(*v)
	if l != nil && len(l.shown) > 0 && (len(l.to) == n || len(l.to) == n-1) && !slices.Equal(l.to, *v) {
		l.move(w.now)
		from := append(slices.Clone(l.shown), l.shown[len(l.shown)-1])
		from = from[len(from)-n:]
		w.was[key] = &lane{from: from, shown: slices.Clone(from), to: *v, start: w.now, took: w.took}
	}
	w.list(key, v)
}

func (w *walk) text(key string, s *string) {
	if f, v, ok := parse(*s); ok {
		w.spots = append(w.spots, spot{lane: w.lane(key, []float64{v}, f), text: s, is: *s})
	}
}

func (w *walk) figure(key string, number, unit *string) {
	if f, v, ok := parse(*number + *unit); ok && f.before == "" {
		w.spots = append(w.spots, spot{lane: w.lane(key, []float64{v}, f), text: number, unit: unit, is: *number, isUnit: *unit})
	}
}

func (w *walk) screen(s *Screen) {
	page := ""
	for _, p := range s.Pages {
		if p.On {
			page = p.ID
		}
	}
	if o := s.Overview; o != nil {
		w.charts(page, o.Charts)
		w.num(page+"/at", &o.Moment.At)
		for i := range o.Behind {
			r := &o.Behind[i]
			for j := range r.Rows {
				key := page + "/" + r.Rows[j].ID
				w.text(key, &r.Rows[j].Value)
				w.num(key+"/part", &r.Rows[j].Part)
			}
		}
	}
	if o := s.Sheet; o != nil {
		w.charts(page, o.Charts)
		w.num(page+"/at", &o.Moment.At)
		for i := range o.Tiles {
			t := &o.Tiles[i]
			key := page + "/" + t.ID
			w.figure(key, &t.Figure, &t.Unit)
			w.num(key+"/part", &t.Part)
			for j := range t.Facts {
				w.text(key+"/"+strconv.Itoa(j), &t.Facts[j].Value)
				w.num(key+"/"+strconv.Itoa(j)+"/part", &t.Facts[j].Part)
			}
		}
		w.tables(page, o.Tables)
	}
	if o := s.Log; o != nil && o.Chart != nil {
		w.num(page+"/at", &o.Moment.At)
	}
	if o := s.Detail; o != nil {
		w.charts(o.ID, o.Charts)
		w.num(o.ID+"/at", &o.Moment.At)
		w.tables(o.ID, o.Tables)
	}
}

func (w *walk) charts(in string, list []Chart) {
	for i := range list {
		c := &list[i]
		key := in + "/chart" + strconv.Itoa(i) + "/" + strconv.Itoa(int(c.Kind))
		w.figure(key, &c.Figure, &c.Unit)
		if c.Rolling {
			w.rolling(key+"/live", &c.Values)
		} else {
			w.list(key+"/values", &c.Values)
		}
		w.list(key+"/errors", &c.Errors)
		w.num(key+"/now", &c.Now)
		for j := range c.Parts {
			p := &c.Parts[j]
			w.text(key+"/"+p.Name, &p.Value)
			w.num(key+"/"+p.Name+"/part", &p.Part)
		}
	}
}

func (w *walk) tables(in string, list []Table) {
	for i := range list {
		for j := range list[i].Rows {
			r := &list[i].Rows[j]
			if r.ID == "" {
				continue
			}
			for k, a := range []*Amount{r.Main, r.Also} {
				if a != nil && !a.Off {
					key := in + "/" + r.ID + "/" + strconv.Itoa(k)
					w.text(key, &a.Value)
					w.num(key+"/part", &a.Part)
				}
			}
		}
	}
}
