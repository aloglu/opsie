package design

import "slices"

// TileRows puts tiles in rows that all have as many of them, over the whole
// width, whatever that is. The design says how narrow a tile can be and
// still be read; from that follows how many fit beside each other. There
// are as many in a row as fit and go into their number.
//
// A number like 13 only goes into rows of one: see TileSpares.
func TileRows(d Design, w int, list []Tile) [][]Tile {
	if len(list) == 0 {
		return nil
	}
	return slices.Collect(slices.Chunk(list, perRow(len(list), tileFit(d, w, list))))
}

// SectionRows puts the sections of a page in rows the same way. On a phone
// they're under each other.
func SectionRows(d Design, w int, list []Section) [][]Section {
	if len(list) == 0 {
		return nil
	}
	fit := 1
	if !IsPhone(w) {
		fit = max(w/max(d.SectionWidth(w, list), 1), 1)
	}
	return slices.Collect(slices.Chunk(list, perRow(len(list), fit)))
}

// SectionSay is how long a value on a section's tile can be: "127.0.0.1:7337".
// What's longer is cut there, and said in full once the section is open.
const SectionSay = 14

// SectionNames is how wide the names of all rows of some sections are.
func SectionNames(list []Section) (w int) {
	for _, s := range list {
		for _, r := range s.Rows {
			w = max(w, Width(r.Name))
		}
	}
	return w
}

// Lines are the rows its tile has. A design that draws what the section says
// leaves out the row that says the same.
func (s *Section) Lines(said bool) []Line {
	if said {
		return s.Rows
	}
	return slices.DeleteFunc(slices.Clone(s.Rows), func(r Line) bool { return r.Said })
}

// Settings writes the rows of a section's tile under each other: the names
// from x on, and how each is from column at to end. That has its color, as it
// can be read on back, and is bold where it's more than how it's set. On a
// tile that's selected all that's colored is.
func (p *Pen) Settings(x, at, end, y int, rows []Line, name, calm, back RGB, on bool) {
	for i := range rows {
		r := &rows[i]
		say, bold := p.Value(r.Tone, calm), r.Level != Calm || r.New
		switch {
		case bold:
			say = p.Said(r.Level, false, p.pal.Pick)
		case r.Fine:
			say = p.pal.Good
		}
		p.Text(x, y+i, Fit(r.Name, at-x-1), name, false)
		p.Text(at, y+i, Fit(r.Text, end-at), Readable(say, back), bold || on && say != calm && r.Tone != Unset)
	}
}

// TileSpares is how many tiles to add to a list, of at most so many there
// are to spare, for the fewest rows, and for those the fewest of them. With
// one to spare, any number makes rows of two, and with two, rows of three.
func TileSpares(d Design, w int, list []Tile, most int) int {
	if len(list) == 0 {
		return 0
	}
	fit := tileFit(d, w, list)
	best, fewest := 0, 0
	for add := 0; add <= most; add++ {
		n := len(list) + add
		if rows := n / perRow(n, fit); add == 0 || rows < fewest {
			best, fewest = add, rows
		}
	}
	return best
}

// tileFit is how many tiles fit beside each other. What sums up the others
// doesn't count for how wide they have to be.
func tileFit(d Design, w int, list []Tile) int {
	list = slices.DeleteFunc(slices.Clone(list), func(t Tile) bool { return t.Sum })
	return max(w/max(d.TileWidth(w, list), 1), 1)
}

// perRow is the most that n divides into, up to fit.
func perRow(n, fit int) int {
	for k := min(fit, n); k > 1; k-- {
		if n%k == 0 {
			return k
		}
	}
	return 1
}

// Sections is how many columns to put n sections of a page in, when fit are
// wide enough, and how many of those are left for one last section that can
// be as wide as it likes: the rest of the last row, or a row of its own. With
// no such section every row is full.
func Sections(n, fit int, last bool) (cols, rest int) {
	if !last {
		return perRow(n, fit), 0
	}
	cols = min(max(fit, 1), n+1)
	return cols, cols - n%cols
}

// TileSpan is where the i-th of n tiles in a row w wide starts, or anything
// else that shares those columns, and how wide it is.
func TileSpan(w, n, i int) (x, width int) {
	x = i * w / n
	return x, (i+1)*w/n - x
}

// Most is what nearly all of some widths need: one thing with a very long
// name doesn't decide for the rest.
func Most(widths []int) int {
	if len(widths) == 0 {
		return 0
	}
	widths = slices.Sorted(slices.Values(widths))
	return widths[(len(widths)-1)*8/10]
}
