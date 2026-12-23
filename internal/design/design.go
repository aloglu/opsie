// Package design is what opsie's looks have in common: what there is to
// draw (content.go), what it's drawn on (canvas.go) and the frame around a
// page (frame.go).
//
// Each look is a folder of its own beside this file, and internal/design/all
// lists them. A look only draws: what's said, in what order, and what the
// keys do is the same in all of them. README.md in this folder says what
// belongs where, and how to remove a look or add one.
package design

// Design is one look. Each method draws one part of the screen from row y
// down and returns the row after it. They're handed everything they may
// show, and must show all of it: every item, in order, each marked with
// Pen.Item so it can be selected and tapped.
//
// What has to work the same everywhere, such as popups, actions and
// buttons, the frame draws itself, in the design's Palette.
type Design interface {
	// Name is what the setting calls it.
	Name() string
	// Palette colors what the frame draws itself.
	Palette() Palette

	// Nav is the pages: a row across the top, or three along the bottom of
	// a phone. Menu is a phone's other pages, between rows y and end.
	Nav(p *Pen, y int, s *Screen)
	Menu(p *Pen, y, end int, s *Screen)

	// Title says the one thing to know and, away from now, what time it is
	// and what happened then.
	Title(p *Pen, y int, say Note, m Moment) int
	// Charts are the one, two or four at the top of a page.
	Charts(p *Pen, y int, list []Chart, m Moment) int

	// Needs is what needs you, on the first page and on the one each thing
	// is about. Below is the rest of the first page: the
	// rankings, the events and what's worth knowing, in that order, arranged
	// to fill the width: see Sections.
	Needs(p *Pen, y int, list []Need) int
	Below(p *Pen, y int, o *Overview) int

	// Tiles are items in rows (see TileRows), each row over the whole width
	// and each tile in a color of its own. TileWidth is the least one can
	// be on a page w wide: room for the longest readings and for nearly
	// all of the names. It can't depend on the readings themselves, or the
	// tiles would move with them.
	//
	// A design whose tiles are as wide as the page has a list of them.
	Tiles(p *Pen, y int, title string, rows [][]Tile) int
	TileWidth(w int, list []Tile) int
	// Sections are parts of a page to open, each with its name, how things are
	// in it and its first rows, in rows of them over the whole width (see
	// SectionRows). SectionWidth is the least one can be on a page w wide.
	Sections(p *Pen, y int, rows [][]Section) int
	SectionWidth(w int, list []Section) int
	// Table is a table, with an empty row above it.
	Table(p *Pen, y int, t *Table) int
	// LogLine draws a line of the log that's rows tall, all but its text.
	// It returns the column the text goes in, and its color.
	LogLine(p *Pen, y, rows int, l *LogLine, on bool) (x int, ink RGB)

	// Heading is a title within details. Strip is the bar over them, in the
	// color of the section it is, if it's one, and returns the color of the text
	// on it. Word writes on it, when it's calm, a word that has a color, up to
	// two columns wider than the word, and returns where it ended. Inside is
	// their charts, in about as many rows as there are to spare: on a phone
	// over the whole width of the screen, as on its pages, with what's written
	// Pen.Margin from the edge. There row 0 is right under the strip: what's
	// filled starts in it, and anything else leaves it empty. Figures are
	// only their readings, in big digits beside each other: what a card has
	// under its strip.
	Heading(p *Pen, y int, title string) int
	Strip(p *Pen, x, y, w, h int, l Level, of *Section) (ink RGB)
	Word(p *Pen, x, y int, s string, color RGB) int
	Inside(p *Pen, y, rows int, list []Chart, m Moment) int
	Figures(p *Pen, x, y, w, h int, list []Chart)

	// Act is the surface of an action: the head of its screen, the bar on
	// every page and its place on a tile. part of it is done, and while it's
	// Going that much of the width is filled. It returns the color of the
	// text on it, and of the text there that only tells.
	Act(p *Pen, x, y, w, h int, s Stage, l Level, part float64) (ink, quiet RGB)
	// Step is what's behind the i-th step of an action. Its first label
	// columns are for its number or its mark, whose color is mark.
	Step(p *Pen, x, y, w, h, label, i int, s StepState) (mark, ink, quiet RGB)
}

// Palette is the colors of what every design has and the frame draws.
type Palette struct {
	// Ground is behind everything, Panel behind what's over the page, and
	// Foot behind the buttons of that.
	Ground, Panel, Foot RGB
	// Ink is text, and Idle, Soft and Faint are ever quieter.
	Ink, Idle, Soft, Faint RGB
	// Link is text that opens something, and Good what's fine.
	Link, Good RGB
	// Pick is behind what's selected, and OnPick the text on it.
	Pick, OnPick RGB
	// Button is behind a button that isn't lit.
	Button RGB
	// Warn and Bad are the levels as surfaces, with OnLevel as the text on
	// them, and WarnText and BadText are the levels as text.
	Warn, Bad, OnLevel RGB
	WarnText, BadText  RGB
	// Main is the edge of what's called for now, and Own a value of your own.
	Main, Own RGB
	// Kinds are the kinds of readings as text.
	Kinds [Kinds]RGB
}

// Level is the color of how bad something is, with calm for what's fine.
func (p Palette) Level(l Level, calm RGB) RGB {
	switch l {
	case Warn:
		return p.Warn
	case Bad:
		return p.Bad
	}
	return calm
}

// Do is what a tap does.
type Do int

const (
	// Open opens the item ID.
	Open Do = iota
	// Go goes to the page ID.
	Go
	// Range shows the next range in the graphs.
	Range
	// Travel moves the page to At, 0 to 1 along the charts.
	Travel
	// Now goes back to now.
	Now
	// OpenMenu opens a phone's menu, or closes it.
	OpenMenu
	// OpenAct opens the action in the bar.
	OpenAct
	// Press presses the key ID, from the hints.
	Press
	// Dismiss clears the message.
	Dismiss
	// PressButton does what the key ID does in what's open, and FollowLink
	// opens the link ID in it.
	PressButton
	FollowLink
	// Close closes what's open. Stay does nothing: it's the rest of a popup.
	Close
	Stay
	// Less and More change the item ID to the value before, or the next.
	Less
	More
	// Choose is the choice of an action whose key is ID.
	Choose
	// Narrow presses the log's chip ID.
	Narrow
	// Jump goes to the next item while details are open, or with the ID
	// "back" to the one before.
	Jump
	// ReadLine selects the log's line ID, which is its number.
	ReadLine
	// PickFound opens ID, which was found.
	PickFound
	// ScrollTo scrolls what's open to row ID of it.
	ScrollTo
)

// Target is a rectangle that can be tapped.
type Target struct {
	X, Y, W, H int
	Do         Do
	ID         string
	At         float64
}

// Said is the color of a word for how something is: what's wrong or fine has
// that color, and everything else is calm.
func (p Palette) Said(l Level, fine bool, calm RGB) RGB {
	switch {
	case l == Warn:
		return p.WarnText
	case l == Bad:
		return p.BadText
	case fine:
		return p.Good
	}
	return calm
}

// Edge is the color at the edge of a choice, if it has one.
func (p Palette) Edge(t Tone) (RGB, bool) {
	switch t {
	case Main:
		return p.Main, true
	case Careful:
		return p.Warn, true
	case Drastic:
		return p.Bad, true
	case On:
		return p.Good, true
	case Off:
		return p.Bad, true
	case Own:
		return p.Own, true
	}
	return RGB{}, false
}

// Value is the color of what a setting is, or calm if it's as it comes.
func (p Palette) Value(t Tone, calm RGB) RGB {
	switch t {
	case Careful:
		return p.WarnText
	case Drastic:
		return p.BadText
	case On:
		return p.Good
	case Off:
		return p.Bad
	case Unset:
		return p.Soft
	case Own:
		return p.Own
	}
	return calm
}

// Pen is what a design draws with: a canvas that remembers what can be
// tapped, and knows what's selected.
type Pen struct {
	*Canvas
	// Phone is the narrow layout, and Short a screen without rows to spare.
	Phone, Short bool

	pal      Palette
	selected string
	targets  []Target
	// picked is where the selected item was drawn: its first row and the
	// row after it.
	picked [2]int
}

// Said is the palette's.
func (p *Pen) Said(l Level, fine bool, calm RGB) RGB { return p.pal.Said(l, fine, calm) }

// Value is the palette's.
func (p *Pen) Value(t Tone, calm RGB) RGB { return p.pal.Value(t, calm) }

// Name writes the name of a row in as much of w columns as it takes, after
// its box if it has one. back is what it's on.
func (p *Pen) Name(x, y, w int, r *Line, ink, back RGB, bold bool) {
	if r.Box != NoBox {
		p.Text(x, y, "[ ]", Mix(back, ink, .75), false)
		if r.Box == Ticked {
			p.Text(x+1, y, "✓", Readable(p.pal.Good, back), true)
		}
		x, w = x+boxWidth, w-boxWidth
	}
	p.Text(x, y, Fit(r.Name, w), ink, bold)
}

// NameWidth is how wide it is.
func (r *Line) NameWidth() int {
	if r.Box != NoBox {
		return boxWidth + Width(r.Name)
	}
	return Width(r.Name)
}

// boxWidth is a box and the column after it.
const boxWidth = 4

// Picked reports whether an item is the selected one, before it's drawn.
func (p *Pen) Picked(id string) bool { return id == p.selected }

// Item marks a rectangle as an item, and says whether it's selected.
func (p *Pen) Item(id string, x, y, w, h int) bool {
	p.targets = append(p.targets, Target{X: x, Y: y, W: w, H: h, Do: Open, ID: id})
	if id == "" || id != p.selected {
		return false
	}
	p.picked = [2]int{y, y + h}
	return true
}

// Tap marks a rectangle as something to tap that isn't an item.
func (p *Pen) Tap(x, y, w, h int, do Do, id string) {
	p.targets = append(p.targets, Target{X: x, Y: y, W: w, H: h, Do: do, ID: id})
}
