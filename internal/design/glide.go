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
	lanes map[laneKey]*lane
	spots []spot
	gen   uint64
}

// laneKey identifies a moving value without string concatenation allocations.
type laneKey struct {
	scope string // page or detail ID
	id    string // item ID, part name, or ""
	slot  uint16 // chart index or fact index
	kind  uint8  // lane sub-kind (see lk* constants)
	extra uint8  // chart Kind or amount column (0/1)
}

const (
	lkAt uint8 = iota + 1
	lkBehindVal
	lkBehindPart
	lkTileFig
	lkTilePart
	lkTileFactVal
	lkTileFactPart
	lkChartFig
	lkChartLive
	lkChartValues
	lkChartErrors
	lkChartNow
	lkChartPartVal
	lkChartPartPart
	lkTableVal
	lkTablePart
	lkActPart
	lkBarPart
	lkTileNow
)

// lane is one thing that moves: the columns of a chart, or the number in a
// text. Scalar lanes use inline 1-element arrays to avoid heap allocations.
type lane struct {
	from, to, shown []float64
	from1, to1, sh1 [1]float64
	form            form
	first           int64 // the number of a chart's first value
	start           time.Time
	took            time.Duration
	gen             uint64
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
	if g.lanes == nil {
		g.lanes = make(map[laneKey]*lane, 64)
	}
	g.gen++
	w := walk{lanes: g.lanes, spots: g.spots[:0], now: now, took: took, gen: g.gen}
	w.screen(s)
	for k, l := range g.lanes {
		if l.gen != g.gen {
			delete(g.lanes, k)
		}
	}
	g.spots = w.spots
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

func (l *lane) moving(now time.Time) bool { return l.took > 0 && now.Before(l.start.Add(l.took)) }

// near is how far from where it's going a part of 1 can be without anybody
// seeing it.
const near = 1. / 300

var pow10Neg = [...]float64{1, 1e-1, 1e-2, 1e-3, 1e-4, 1e-5, 1e-6}

// there reports whether what's shown looks like where it's going. The last
// stretch is slow, and no frames are spent on what can't be seen.
func (l *lane) there() bool {
	if l.form.number {
		diff := math.Abs(l.shown[0] - l.to[0])
		if !l.form.size {
			step := 1.0
			if l.form.decimals >= 0 && l.form.decimals < len(pow10Neg) {
				step = pow10Neg[l.form.decimals]
			} else if l.form.decimals > 0 {
				step = math.Pow10(-l.form.decimals)
			}
			if diff > step {
				return false
			}
		} else if diff > max(1, math.Abs(l.to[0])*0.01) {
			return false
		}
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
		if l.took > 0 {
			l.took = 0
		}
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
	i := -1
	for j := range len(s) {
		if s[j] >= '0' && s[j] <= '9' {
			i = j
			break
		}
	}
	if i < 0 {
		return f, 0, false
	}
	end := i
	dot := -1
	for end < len(s) {
		c := s[end]
		if c >= '0' && c <= '9' {
			end++
			continue
		}
		if c == '.' {
			if dot < 0 {
				dot = end
			}
			end++
			continue
		}
		break
	}
	number := s[i:end]
	v, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return f, 0, false
	}
	f.before, f.after, f.number = s[:i], s[end:], true
	if dot >= 0 {
		f.decimals = end - dot - 1
	}
	if f.after != "" {
		if u := strings.IndexByte(sizes, f.after[0]); u >= 0 && (len(f.after) == 1 || f.after[1] == '/') {
			v *= float64(uint64(1) << (10 * u))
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
	lanes map[laneKey]*lane
	spots []spot
	now   time.Time
	took  time.Duration
	gen   uint64
}

func newScalarLane(v float64, f form) *lane {
	l := &lane{form: f}
	l.to1[0], l.sh1[0], l.from1[0] = v, v, v
	l.from, l.to, l.shown = l.from1[:], l.to1[:], l.sh1[:]
	return l
}

// scalar is the 1-element lane called key, on its way to v.
func (w *walk) scalar(key laneKey, v float64, f form) *lane {
	l := w.lanes[key]
	switch {
	case l != nil && l.gen == w.gen:
		// Two of one name can't be told apart: neither moves.
		return newScalarLane(v, f)
	case l == nil || len(l.to) != 1 || l.form.before != f.before || l.form.after != f.after || l.form.size != f.size:
		if l == nil {
			l = newScalarLane(v, f)
		} else {
			l.to1[0], l.sh1[0], l.from1[0] = v, v, v
			l.from, l.to, l.shown = l.from1[:], l.to1[:], l.sh1[:]
			l.took = 0
		}
	case l.to[0] != v:
		l.move(w.now)
		l.from1[0] = l.shown[0]
		l.to1[0] = v
		l.from, l.to = l.from1[:], l.to1[:]
		l.start, l.took = w.now, w.took
	}
	l.form = f
	l.gen = w.gen
	w.lanes[key] = l
	return l
}

// lane is the slice lane called key, on its way to to.
func (w *walk) lane(key laneKey, to []float64, f form) *lane {
	l := w.lanes[key]
	switch {
	case l != nil && l.gen == w.gen:
		// Two of one name can't be told apart: neither moves.
		return &lane{to: to, shown: slices.Clone(to), form: f}
	case l == nil || len(l.to) != len(to) || l.form.before != f.before || l.form.after != f.after || l.form.size != f.size:
		l = &lane{to: slices.Clone(to), shown: slices.Clone(to)}
	case !slices.Equal(l.to, to):
		l.move(w.now)
		l.from = append(l.from[:0], l.shown...)
		l.to = append(l.to[:0], to...)
		l.start, l.took = w.now, w.took
	}
	l.form = f
	l.gen = w.gen
	w.lanes[key] = l
	return l
}

func (w *walk) num(key laneKey, v *float64) {
	w.spots = append(w.spots, spot{lane: w.scalar(key, *v, form{}), num: v})
}

func (w *walk) list(key laneKey, v *[]float64) {
	if len(*v) > 0 {
		w.spots = append(w.spots, spot{lane: w.lane(key, *v, form{}), list: v})
	}
}

// along is the values of a chart, the first of which has the number first of
// all there ever were. When there are new ones the others move over, and each
// goes on from what it was itself, not from what's now in its place: a chart
// that only moved over stays as it is. A new reading comes from where the last
// one was, if it's rising from there, and a new step is there at once. It
// returns how many places they moved over.
func (w *walk) along(key laneKey, v *[]float64, first int64, rising bool) int {
	l, n := w.lanes[key], len(*v)
	over := 0
	if l != nil && l.gen != w.gen && l.first != first && len(l.shown) > 0 && n > 0 {
		by := first - l.first
		if had := int64(len(l.shown)); by > -int64(n) && by < had && (rising || had == int64(n)) {
			over = int(by)
			l.move(w.now)
			from := make([]float64, n)
			for i := range from {
				switch j := i + over; {
				case j >= 0 && j < len(l.shown):
					from[i] = l.shown[j]
				case rising && j >= 0:
					from[i] = l.shown[len(l.shown)-1]
				default:
					from[i] = (*v)[i]
				}
			}
			l.from, l.shown, l.to = from, slices.Clone(from), append(l.to[:0], *v...)
			l.start, l.took = w.now, w.took
		} else {
			delete(w.lanes, key) // of another time
		}
	} else if l != nil && l.gen != w.gen && rising && len(l.shown) > 0 && len(l.shown) < n {
		// There's room for more: the new ones are only added.
		l.move(w.now)
		last := l.shown[len(l.shown)-1]
		for len(l.shown) < n {
			l.shown = append(l.shown, last)
		}
		l.from = append(l.from[:0], l.shown...)
		l.to = append(l.to[:0], *v...)
		l.start, l.took = w.now, w.took
	}
	w.list(key, v)
	if l := w.lanes[key]; l != nil {
		l.first = first
	}
	return over
}

func (w *walk) text(key laneKey, s *string) {
	if f, v, ok := parse(*s); ok {
		w.spots = append(w.spots, spot{lane: w.scalar(key, v, f), text: s, is: *s})
	}
}

// parseFigure parses a split number + unit pair without concatenating them.
func parseFigure(number, unit string) (f form, v float64, ok bool) {
	if len(number) == 0 || number[0] < '0' || number[0] > '9' {
		return parse(number + unit)
	}
	dot := -1
	for i := range len(number) {
		c := number[i]
		if c >= '0' && c <= '9' {
			continue
		}
		if c == '.' && dot < 0 {
			dot = i
			continue
		}
		return parse(number + unit)
	}
	var err error
	v, err = strconv.ParseFloat(number, 64)
	if err != nil {
		return f, 0, false
	}
	f.after, f.number = unit, true
	if dot >= 0 {
		f.decimals = len(number) - dot - 1
	}
	if f.after != "" {
		if u := strings.IndexByte(sizes, f.after[0]); u >= 0 && (len(f.after) == 1 || f.after[1] == '/') {
			v *= float64(uint64(1) << (10 * u))
			f.size, f.after, f.decimals = true, f.after[1:], 0
		}
	}
	return f, v, true
}

func (w *walk) figure(key laneKey, number, unit *string) {
	if f, v, ok := parseFigure(*number, *unit); ok && f.before == "" {
		w.spots = append(w.spots, spot{lane: w.scalar(key, v, f), text: number, unit: unit, is: *number, isUnit: *unit})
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
		w.at(page, &o.Moment, w.charts(page, o.Charts))
		for i := range o.Behind {
			r := &o.Behind[i]
			for j := range r.Rows {
				id := r.Rows[j].ID
				w.text(laneKey{scope: page, id: id, kind: lkBehindVal}, &r.Rows[j].Value)
				w.num(laneKey{scope: page, id: id, kind: lkBehindPart}, &r.Rows[j].Part)
			}
		}
	}
	if o := s.Sheet; o != nil {
		w.at(page, &o.Moment, w.charts(page, o.Charts))
		for i := range o.Tiles {
			t := &o.Tiles[i]
			w.figure(laneKey{scope: page, id: t.ID, kind: lkTileFig}, &t.Figure, &t.Unit)
			w.num(laneKey{scope: page, id: t.ID, kind: lkTilePart}, &t.Part)
			if t.Now != nil {
				w.num(laneKey{scope: t.Now.ID, id: t.ID, kind: lkTileNow}, &t.Now.Part)
			}
			for j := range t.Facts {
				w.text(laneKey{scope: page, id: t.ID, slot: uint16(j), kind: lkTileFactVal}, &t.Facts[j].Value)
				w.num(laneKey{scope: page, id: t.ID, slot: uint16(j), kind: lkTileFactPart}, &t.Facts[j].Part)
			}
		}
		w.tables(page, o.Tables)
	}
	if o := s.Log; o != nil && o.Chart != nil {
		w.at(page, &o.Moment, 0)
	}
	if o := s.Detail; o != nil {
		w.at(o.ID, &o.Moment, w.charts(o.ID, o.Charts))
		w.tables(o.ID, o.Tables)
		if o.Stage == Going {
			w.num(laneKey{scope: o.ID, kind: lkActPart}, &o.Part)
		}
	}
	if o := s.Act; o != nil {
		w.num(laneKey{scope: o.ID, kind: lkActPart}, &o.Part)
	}
	if o := s.Bar; o != nil {
		w.num(laneKey{scope: o.ID, kind: lkBarPart}, &o.Part)
	}
}

// at is where the moment shown is along the charts. When they move over, so
// does it.
func (w *walk) at(in string, m *Moment, over float64) {
	key := laneKey{scope: in, kind: lkAt}
	if l := w.lanes[key]; l != nil && over != 0 && l.gen != w.gen {
		l.move(w.now)
		l.from1[0] -= over
		l.to1[0] -= over
		l.sh1[0] -= over
	}
	w.num(key, &m.At)
}

// charts takes in the charts there are, and returns how far those of a time
// moved over, as a part of their width.
func (w *walk) charts(in string, list []Chart) (over float64) {
	for i := range list {
		c := &list[i]
		base := laneKey{scope: in, slot: uint16(i), extra: uint8(c.Kind)}
		k := base
		k.kind = lkChartFig
		w.figure(k, &c.Figure, &c.Unit)
		if c.Rolling {
			k.kind = lkChartLive
			w.along(k, &c.Values, c.First, true)
		} else {
			k.kind = lkChartValues
			if by := w.along(k, &c.Values, c.First, false); by != 0 {
				over = float64(by) / float64(len(c.Values))
			}
		}
		k.kind = lkChartErrors
		w.along(k, &c.Errors, c.First, false)
		k.kind = lkChartNow
		w.num(k, &c.Now)
		for j := range c.Parts {
			p := &c.Parts[j]
			pk := base
			pk.id = p.Name
			pk.kind = lkChartPartVal
			w.text(pk, &p.Value)
			pk.kind = lkChartPartPart
			w.num(pk, &p.Part)
		}
	}
	return over
}

func (w *walk) tables(in string, list []Table) {
	for i := range list {
		for j := range list[i].Rows {
			r := &list[i].Rows[j]
			if r.ID == "" {
				continue
			}
			if a := r.Main; a != nil && !a.Off {
				w.text(laneKey{scope: in, id: r.ID, kind: lkTableVal, extra: 0}, &a.Value)
				w.num(laneKey{scope: in, id: r.ID, kind: lkTablePart, extra: 0}, &a.Part)
			}
			if a := r.Also; a != nil && !a.Off {
				w.text(laneKey{scope: in, id: r.ID, kind: lkTableVal, extra: 1}, &a.Value)
				w.num(laneKey{scope: in, id: r.ID, kind: lkTablePart, extra: 1}, &a.Part)
			}
		}
	}
}
