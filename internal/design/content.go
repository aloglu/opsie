package design

// What the pages say. opsie fills these in from what it knows about the
// server, and every design draws all of it, in this order. There are no
// colors here and nothing about where things go.

// Level is how bad something is.
type Level int

const (
	Calm Level = iota
	Warn
	Bad
)

// Kind is what a reading is of. A design gives each its own look.
type Kind int

const (
	CPU Kind = iota
	Memory
	Network
	Disk
	// Tokens is what agents used, and Seen what was counted: logins tried,
	// lines written.
	Tokens
	Seen
	// The companies behind the agents and the services paid by use, each in
	// its own color as far as a design can: see docs/behaviour.md.
	Claude
	OpenAI
	Google
	OpenRouter
	// Kinds is how many there are.
	Kinds
)

// Screen is everything that's on the screen.
type Screen struct {
	// Pages are the places to go, in the order of their keys.
	Pages []Page
	// Host and Clock are the server's name and time.
	Host, Clock string
	// Bar is the action that's running, or ended and wasn't seen. It's nil if
	// there's none, or while its own screen is open.
	Bar   *Bar
	Hints []Hint
	// Flash is the latest message while it's news; "" if there's none.
	Flash Note
	// Selected is the ID of the selected item.
	Selected string
	// Menu is set while a phone's menu is open, with its selected page.
	Menu     bool
	MenuPage string

	// What's on the page is one of these.
	Overview *Overview
	Sheet    *Sheet
	Log      *Log

	// Detail is the selected item, or what's open; Find is the search. Act
	// is an action, in the place of both.
	Detail *Detail
	Find   *Find
	Act    *Act
}

// Page is a place to go.
type Page struct {
	ID, Key, Name string
	On            bool
	// Main pages are along the bottom of a phone; the rest are in its menu.
	Main bool
	// Say is a few words on how things are there, and Figure its reading,
	// like "58%"; or "". A phone's menu shows them.
	Say, Figure string
}

// Hint is a key that works now. While what it asks for is being typed, Input
// is that, in the place of its label.
type Hint struct {
	Key, Label string
	Input      *Input
}

// Note is a line that says something.
type Note struct {
	Text  string
	Level Level
}

// Overview is the first page: what needs you, the day, who was behind it,
// what happened, and what's merely worth knowing.
type Overview struct {
	// Title says how things are in a sentence.
	Title string
	// Soon is what's coming if nothing changes, such as a disk that's
	// filling up, or "".
	Soon   Note
	Needs  []Need
	Charts []Chart
	Moment Moment
	// Behind is what used the most at the moment shown, a list a reading.
	Behind []Ranking
	// Events are what happened, and Lately in what time: "Last 24 hours".
	Lately string
	Events []Event
	Also   []Row
}

// EventsAt is where along a row what happened starts: after the longest of
// the times.
func (o *Overview) EventsAt() int {
	w := 0
	for _, e := range o.Events {
		w = max(w, Width(e.When))
	}
	return w + 2
}

// Need is something that needs you.
type Need struct {
	ID, Name, Say string
	// More is what there's still to say about it, or "".
	More  string
	Level Level
}

// Lines are what a phone shows of it, w wide: the name, and under it what's
// wrong. Neither is ever cut. More about it follows when all of that fits in
// moreRows; if not, it's in the details, whole.
func (n Need) Lines(w int) (name, say []string) {
	const moreRows = 3
	name, say = Wrap(n.Name, w), Wrap(n.Say, w)
	switch {
	case n.More == "":
	case n.Say == "":
		say = Wrap(n.More, w)
	default:
		if all := Wrap(n.Say+" · "+n.More, w); len(all) <= max(moreRows, len(say)) {
			say = all
		}
	}
	return name, say
}

// Chart is a reading and its last day.
type Chart struct {
	Kind Kind
	Name string
	// Figure and Unit are the reading at the moment shown, such as 37 and %.
	Figure, Unit string
	// Note is what a full chart stands for, or what's left.
	Note string
	// Level is how bad the reading is at the moment shown.
	Level Level
	// Values are the day, oldest first, from 0 to 1. Past Warn and Bad, if
	// they aren't 0, is trouble. First is the number the first one has of all
	// there ever were: when there's a new one, the others move over by it.
	Values    []float64
	First     int64
	Warn, Bad float64
	// Live is set when the last column is of now: Now is the reading itself,
	// where the others are the highest of their stretch. See Columns.
	Live bool
	Now  float64
	// Rolling is set when Values are the latest readings, one after the
	// other: each has a column, and all move over for a new one.
	Rolling bool
	// Errors are the part of Values that's trouble, if that's counted.
	Errors []float64
	// Ticks are the times under it.
	Ticks []Tick
	// Hour is the time of day at its start, 0 to 24, and Hours how many it's
	// long: none if it's live, and all of it is now. For a design that shows
	// what time of day it was.
	Hour, Hours float64
	// Page is the page about it, and Key that page's key; "" for none.
	Page, Key string
	// Parts are drawn in place of Values, if there are any: what something
	// is made of now, such as the CPU's cores.
	Parts []Part
}

// Part is one bar of a chart that isn't of a time. Part is 0 to 1.
type Part struct {
	Name, Value string
	Part        float64
	Level       Level
}

// Moment is the time the page is about.
type Moment struct {
	// Live is now; otherwise At is where it is along the charts, 0 to 1,
	// When its time, and Event what happened then, if anything did.
	Live  bool
	At    float64
	When  string
	Event Note
	// Range is what the graphs show, such as "Live", where you can choose
	// another: a tap on it does.
	Range string
	// Fixed is set when there's no recorded day to move through.
	Fixed bool
	// Marks are where along the charts something happened, for a design that
	// shows it there too.
	Marks []Mark
}

// Mark is something that happened, 0 to 1 along the charts.
type Mark struct {
	At    float64
	Level Level
}

// Tick is a time under the charts and where it is along them, 0 to 1.
type Tick struct {
	At   float64
	Text string
}

// Ranking is what used the most of something.
type Ranking struct {
	Kind  Kind
	Title string
	Rows  []Share
	// Empty is what to say when there are no rows.
	Empty string
}

// Share is one line of a Ranking. Part is how much of the day's highest
// it is, 0 to 1.
type Share struct {
	ID, Name, Value string
	Part            float64
	Level           Level
}

// Event is something that happened lately.
type Event struct {
	ID, When, Say string
	Level         Level
	// Here is set when it happened at the moment shown.
	Here bool
}

// Row is a name and what there is to say about it.
type Row struct {
	ID, Name, Say string
	Level         Level
}

// Sheet is a page of tables, under its charts or its tiles, or a page of
// sections.
type Sheet struct {
	Charts []Chart
	// Tiles are items side by side, in rows that are all full: see TileRows.
	// TilesTitle names them, for a design that has them under each other.
	Tiles      []Tile
	TilesTitle string
	Moment     Moment
	// Note is the one thing to know about the page, or "".
	Note Note
	// Needs is what needs you that the page is about.
	Needs []Need
	// Sections are parts of the page that are opened, side by side in rows that
	// are all full: see SectionRows.
	Sections []Section
	Tables   []Table
}

// Section is a part of a page that's opened for all that's in it: its name,
// how things are in it in a few words, or "", and the first of what it has.
// All are the names of the page's sections, as each has a color of its own:
// see Color.
type Section struct {
	ID, Name, Say string
	Rows          []Line
	All           []string
}

// Tile is one of many things alike, such as an app, with what it uses now.
// A design gives each a color of its own, by its name: see Distinct.
type Tile struct {
	ID, Name string
	Level    Level
	// State is how it is in a word or two, like "up 3h" or "down".
	State string
	// Figure and Unit are what it's about, named Of, and Facts what else is
	// measured, the most telling first, with no name where the value says it. Without a figure there's only Say.
	Figure, Unit, Of string
	Facts            []Fact
	// Now is what's being done to it, or how that went until it's been seen:
	// in the place of how it is, and of the facts. Nil if there's nothing.
	Now *Bar
	// Sum is set when it sums up others. It has no color of its own.
	Sum bool
	Say string
	// Day is what it's about over the last 24 hours, 0 to 1 of the most it
	// was, for a design that draws it; or nil. Less than 0 wasn't recorded.
	Day []float64
	// Hour is the time of day at its start, 0 to 24.
	Hour float64
	// Part is the figure as a part of the most any has, as in a table.
	Part float64
}

// Table is a title and the rows under it.
type Table struct {
	Title, Note string
	// Level is how bad what the note says is, and Fine is set when it's good
	// news.
	Level Level
	Fine  bool
	// Cols name the main amount, the second one and the side; "" or
	// missing for none.
	Cols []string
	Rows []Line
	// Empty is what to say when there are no rows.
	Empty string
	// Noted is set where the Sub of its rows is a short note on each. It has a
	// column, with the side in it where a row has that, and where there's no
	// room for one it isn't shown.
	Noted bool
	// Names and Sides are how wide the longest name and side are of all the
	// tables it's drawn with. The frame sets them.
	Names, Sides int
}

// Col is the name of a column, or "".
func (t Table) Col(i int) string {
	if i < len(t.Cols) {
		return t.Cols[i]
	}
	return ""
}

// Line is a row of a table. It's either measured, with a Main amount and
// maybe a second one, or told, with a Text.
type Line struct {
	ID, Name   string
	Level      Level
	Main, Also *Amount
	// Wide gives Main the place of both amounts.
	Wide bool
	Text string
	// Fine is set when the text is good news, not only calm.
	Fine bool
	// New marks a told row that says something is new.
	New bool
	// Tone is how a setting is: it colors the value.
	Tone Tone
	// Box is a box before the name of what can be chosen, several at once.
	Box Box
	// Said is set on a row of a Section that's the same as what it says of how
	// things are. A design has one or the other.
	Said bool
	// Side only tells; Tag, in its place, is about something to do.
	Side string
	Tag  Note
	// Sub is more about it: in a column of its own where there's room, or
	// else under the row while it's selected.
	Sub string
	// Turns is set where ← and → change it. A design shows an arrow on both
	// sides of the value while the row is selected, with the value staying in
	// its place. Less and More are the ways it can go now: a number ends, and
	// that arrow is quiet.
	Turns, Less, More bool
	// Day is its main amount over the last 24 hours, 0 to 1 of the most any in
	// its table was, for a design that draws it in the row; or nil. Less than
	// 0 wasn't recorded.
	Day []float64
	// Add is set on a row that adds something.
	Add bool
	// Limits, in place of all amounts, are how much is used of each, one for
	// every column of the table. Sub then is how old that is.
	Limits []Limit
}

// Limit is how much of a limit is used, 0 to 1, and when it starts over.
// Without a name it's a column this row has nothing in.
type Limit struct {
	Kind        Kind
	Name, Value string
	Part        float64
	Level       Level
	Till        string
}

// Amount is a value and how much that is, 0 to 1.
type Amount struct {
	Kind  Kind
	Value string
	Part  float64
	// Off is set when there's a failure in the place of an amount.
	Off bool
}

// Detail is what's open: a card, which has the short of something and what
// can be done about it, or all there is to say about it.
type Detail struct {
	ID string
	// State is how it is in a word or two, and Tone the color of the first:
	// On is good news, not only calm.
	Title, State string
	Level        Level
	Tone         Tone
	// Place is where it is in the list it was opened from, like "3 of 13",
	// when there are others to go to; or "".
	Place string
	// Back is set when closing it goes back to something else.
	Back bool
	// Section is set when it's one of a page, and its head has the color of
	// that.
	Section *Section
	// Brief is a card. Its charts are only their readings.
	Brief bool
	// Stage is set while what it's about is being measured, and once that's
	// over: its head is that of an action then, and Part how far it is.
	Stage Stage
	Part  float64

	// What there is to say, in the order it's shown. Text may have roles,
	// and "" is an empty row.
	About  []string
	Charts []Chart
	Moment Moment
	// Span is what the charts show next, if that can be chosen.
	Span  string
	Facts []Fact
	Text  []string
	// Tables are lists of things that open, as on a page. Links open other
	// things too, a row each. Lit is the ID of the row or the fact that's
	// lit, or "" while a choice is.
	Tables     []Table
	LinksTitle string
	Links      []Row
	Lit        string

	LogTitle string
	Log      []LogLine

	// Choices are what can be done, in their groups. Picked is the one
	// that's lit while no link is, or after the last of them the way out, or
	// -1 for none.
	Choices []Choice
	Picked  int
}

// Fact is a name and what it is. With an ID it's a link, and opens. On a
// tile, Part is how much it is of the most any has.
type Fact struct {
	Name, Value, ID string
	Part            float64
}

// Tone is what a color says: of a choice what it does, at its edge, and of a
// setting how it is, in its value.
type Tone int

const (
	// Usual is like any other, which has none.
	Usual Tone = iota
	// Main is what's called for now.
	Main
	// Careful is what interrupts something or could shut you out, and
	// Drastic what ends something or can't be undone.
	Careful
	Drastic
	// On is what's on, and Off what isn't: green and red. Own is a value of
	// your own, where opsie has one too, and Unset is where there's none.
	On
	Off
	Own
	Unset
)

// Box is whether something is chosen, where several can be.
type Box int

const (
	NoBox Box = iota
	Empty
	Ticked
)

// Act is an action on one screen, from the question before it to how it
// went. What it's called, its steps and its choices stay in their places
// all along.
type Act struct {
	// ID tells it from other actions.
	ID string
	// Title is what it does, is doing or did, such as "Updating photos", and
	// Say how far it is or how things are now.
	Title, Say string
	Stage      Stage
	// Level is how it went: Calm is as it should, Warn only partly, and Bad
	// is that it failed.
	Level Level
	// Part is how much of it is done, 0 to 1, and Clock how long it's been
	// at it, like "0:41".
	Part  float64
	Clock string

	Steps []Step
	// About is what it means, which may have roles, and "" is an empty row.
	About []string
	// Input is a line to type in, if there's something to type.
	Input *Input
	// Next are the actions that wait for it.
	Next []Row
	// Output is what it printed. With Prints it has its place before there
	// is any, so that nothing moves once there is.
	Output []LogLine
	Prints bool

	// Choices are what can be done, the harmless one first. Picked is the
	// one that's lit, or -1 for none, as on a phone until it's chosen.
	Choices []Choice
	Picked  int
}

// Stage is where an action is: it's still a question, it's under way, or
// it's over.
type Stage int

const (
	Asking Stage = iota
	Going
	Over
)

// Step is one step of an action: what it's called, what it does or why it
// failed, and how long it took.
type Step struct {
	Name, About, Took string
	State             StepState
}

// StepState is how far a step is.
type StepState int

const (
	Waiting StepState = iota
	Running
	Done
	Failed
	Skipped
)

// Choice is something to choose, with the key that does and a few words on
// what comes of it. Tag says why to choose it, if there's a reason. Those of
// another Group than the one before stand apart from it.
type Choice struct {
	Key, Label, Say, Tag string
	Tone                 Tone
	Group                int
}

// Bar is an action in a line or a few words, wherever its own screen isn't
// open.
type Bar struct {
	// ID, Title, Say, Stage, Level, Part and Clock are as in Act.
	ID, Title, Say string
	Stage          Stage
	Level          Level
	Part           float64
	Clock          string
	// Wait is how many wait for it, like "2 waiting", or "".
	Wait string
	// Key is the key that opens it.
	Key string
}

// Input is a line to type in. At is where the cursor is, in characters.
type Input struct {
	Value, Hint, Error string
	// Note is what opsie makes of what's typed, while nothing's wrong.
	Note string
	At   int
}

// Log is the page of what was written, newest first.
type Log struct {
	// Chart is when the lines were written, and Moment where in that the
	// selected one is.
	Chart  *Chart
	Moment Moment
	// Title says which lines these are, and Note where among them you are.
	// On a phone, which has no line of keys, there are Chips in their place.
	Title, Note string
	Chips       []Chip
	// Filter is what's being looked for, which is marked in the lines. While
	// it's typed, Input is that, for a phone: elsewhere it's in the hints.
	Filter string
	Input  *Input
	Lines  []LogLine
	// Following is set while it keeps up with the newest line, and then none
	// is lit. Otherwise Selected is, and shown whole.
	Following bool
	Selected  int
	Empty     string
}

// Chip is a button over a phone's log.
type Chip struct {
	ID, Label string
	On        bool
}

// LogLine is a line that was written, Times times after each other.
type LogLine struct {
	// When is the time to the second; a phone shows it to the minute.
	When, Who, Say string
	// Mark is set on a line that isn't one: the day the next ones are of,
	// or nothing, over that.
	Mark  bool
	Level Level
	Times int
	// Rest is where in Say, in characters, the fields after the message
	// begin, which are quieter; 0 for none.
	Rest int
}

// Find is the search over everything.
type Find struct {
	Input  Input
	Groups []Group
	// Selected is the ID of the lit row.
	Selected string
	Empty    string
}

// Group is what was found of one kind.
type Group struct {
	Title string
	Rows  []Row
}
