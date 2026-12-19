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
	// Kinds is how many there are.
	Kinds
)

// Screen is everything that's on the screen.
type Screen struct {
	// Pages are the places to go, in the order of their keys.
	Pages []Page
	// Host and Clock are the server's name and time.
	Host, Clock string
	// Job is the action that's running, or ended and wasn't seen; "" if none.
	Job   Note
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

	// Detail is the selected item, or what's open; Find is the search. Ask
	// is a question over either.
	Detail *Detail
	Find   *Find
	Ask    *Ask
}

// Page is a place to go.
type Page struct {
	ID, Key, Name string
	On            bool
	Level         Level
	// Main pages are along the bottom of a phone; the rest are in its menu.
	Main bool
	// Say is a few words on how things are there, or "", and Chart its
	// reading, if it has one. A phone's menu shows them.
	Say   string
	Chart *Chart
}

// Hint is a key that works now.
type Hint struct{ Key, Label string }

// Note is a line that says something.
type Note struct {
	Text  string
	Level Level
}

// Overview is the first page: what needs you, the day, who was behind it,
// what happened, and what's merely worth knowing.
type Overview struct {
	// Title says how things are in a sentence.
	Title  string
	Needs  []Need
	Charts []Chart
	Moment Moment
	// Behind is what used the most at the moment shown, a list a reading.
	Behind []Ranking
	Events []Event
	Also   []Row
}

// Need is something that needs you.
type Need struct {
	ID, Name, Say string
	Level         Level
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
	// they aren't 0, is trouble.
	Values    []float64
	Warn, Bad float64
	// Errors are the part of Values that's trouble, if that's counted.
	Errors []float64
	// Ticks are the times under it.
	Ticks []Tick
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
	// Fixed is set when there's no recorded day to move through.
	Fixed bool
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

// Event is something that happened today.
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

// Sheet is a page of tables, under its charts.
type Sheet struct {
	Charts []Chart
	Moment Moment
	// Note is the one thing to know about the page, or "".
	Note   Note
	Tables []Table
}

// Table is a title and the rows under it.
type Table struct {
	Title, Note string
	// Cols name the main amount, the second one and the side; "" or
	// missing for none.
	Cols []string
	Rows []Line
	// Empty is what to say when there are no rows.
	Empty string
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
	// New marks a told row that says something is new.
	New bool
	// Side only tells; Tag, in its place, is about something to do.
	Side string
	Tag  Note
	// Sub is more about it, for when it's selected.
	Sub string
	// Day is its own day, 0 to 1, for a design that draws it in the row.
	Day []float64
	// Add is set on a row that adds something.
	Add bool
}

// Amount is a value and how much that is, 0 to 1.
type Amount struct {
	Kind  Kind
	Value string
	Part  float64
	// Off is set when there's a failure in the place of an amount.
	Off bool
}

// Detail is everything about one thing.
type Detail struct {
	ID string
	// State is how it is in a word or two.
	Title, State string
	Level        Level
	// Open is set when it has the keys. Until then it's only in view beside
	// a list, where there's room for that.
	Open bool
	// Back is set when closing it goes back to another page.
	Back bool

	// What there is to say, in the order it's shown. Text may have roles.
	About  []string
	Charts []Chart
	Moment Moment
	Facts  []Fact
	// Steps are those of an action that runs, or ran.
	Steps    []Step
	Text     []string
	LogTitle string
	Log      []LogLine

	Buttons []Button
	// Picked is the button that's lit.
	Picked int
}

// Fact is a name and what it is. With an ID it's a link, and opens.
type Fact struct{ Name, Value, ID string }

// Step is one step of an action.
type Step struct {
	Say, Took string
	// Last is the last thing it printed, while it's worth knowing.
	Last  string
	State StepState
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

// Button is something to press, with the letter that presses it.
type Button struct{ Key, Label string }

// Ask is a question that has to be answered first.
type Ask struct {
	Title string
	Say   []string
	// Input is a line to type in, if there's something to type.
	Input *Input
	// Wait is said while the answer can't be given yet.
	Wait string
	// No and Yes are the answers. No is selected, unless Sure is set.
	No, Yes string
	Sure    bool
}

// Input is a line to type in. At is where the cursor is, in characters.
type Input struct {
	Value, Hint, Error string
	At                 int
}

// Log is the page of what was written, oldest first.
type Log struct {
	Chart  *Chart
	Moment Moment
	Chips  []Chip
	// Filter is what's being looked for, and Typing is set while it's typed.
	Filter string
	Typing bool
	// Follow says where in the day the page is: following, or a time.
	Follow   string
	Lines    []LogLine
	Selected int
	Empty    string
}

// Chip is one of the ways to narrow a log down.
type Chip struct {
	ID, Label string
	On        bool
}

// LogLine is a line that was written, Times times after each other.
type LogLine struct {
	// When is the time to the second; a phone shows it to the minute.
	When, Who, Say string
	Level          Level
	Times          int
}

// Find is the search over everything.
type Find struct {
	Input  Input
	Groups []Group
	Empty  string
}

// Group is what was found of one kind.
type Group struct {
	Title string
	Rows  []Row
}
