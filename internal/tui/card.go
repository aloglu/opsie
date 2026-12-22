package tui

import (
	"slices"
	"strings"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
)

// What opens is a card: the short of something, and what can be done about
// it. The first thing there is Details, which opens all there is to say.
//
//   - What's short enough is all on the card, without Details.
//   - What there's nothing to do about opens as its details right away.
//   - A list, such as the folders on a disk, is shown whole with what can be
//     done under it: its rows are what it was opened for.

const (
	// cardRows is how many rows of text there are at most for a card to say
	// everything. It counts rows of a card on a desktop, so that something
	// is the same on every screen.
	cardRows = 8
	// cardFacts is how many facts there are on one with nothing else to say.
	cardFacts = 4
)

// detailsKey is the letter of Details: nothing else ever gets it.
const detailsKey = "d"

// opened is what an open detail view has on the screen.
type opened struct {
	detail
	// brief is a card, and deep are the details behind one.
	brief, deep bool
	// btns are what can be done, with the way out last.
	btns []button
	// span has the charts show another stretch of time, if they can.
	span *health.Fix
}

func (m *Model) opened(d *modal) opened {
	out := opened{detail: m.detailFor(d.key)}
	var fixes []health.Fix
	for _, f := range out.fixes {
		if f.Special == "span" {
			out.span = &f
			continue
		}
		fixes = append(fixes, f)
	}
	out.fixes = fixes
	var first []button
	switch {
	case out.list || len(fixes) == 0:
	case out.whole, out.short():
		out.brief = true
	case d.deep:
		out.deep, out.fixes, out.headline.text = true, nil, "details"
	default:
		all := out.detail
		out.brief, out.detail, out.span = true, all.card(), nil
		first = []button{{label: "Details", say: all.inside(out.detail), key: detailsKey, press: func(m *Model) tea.Cmd { return m.deepen() }}}
	}
	out.btns = append(first, m.buttonsOf(out.detail)...)
	return out
}

// deepen opens the details behind a card.
func (m *Model) deepen() tea.Cmd {
	d := m.modal
	d.deep, d.arrived, d.link, d.scroll = true, false, "", 0
	return nil
}

// stepBack leaves what's open: the details for the card they're behind, and
// everything else for where it was opened from.
func (m *Model) stepBack() {
	if d := m.modal; d != nil && d.stage == stageView && m.opened(d).deep {
		d.deep, d.arrived, d.link, d.scroll, d.span = false, false, "", 0, span{}
		m.rejoin(d)
		return
	}
	m.closeModal()
}

// onCard reports whether a fact is on the card too: what an action does or
// did, which it opens, and what changed before something went wrong.
func onCard(f design.Fact) bool {
	return f.Name == beforeThis || f.Name != "" && strings.HasPrefix(f.ID, "run:")
}

// short reports whether a card can say all of it.
func (d detail) short() bool {
	c := d.body
	if len(c.charts)+len(c.log)+len(d.tables)+len(d.links) > 0 {
		return false
	}
	rows := 0
	wrapped := func(list []string) {
		if rows > 0 && len(list) > 0 {
			rows++ // what's apart has an empty row between
		}
		for _, s := range list {
			rows += len(design.Wrap(s, design.CardText))
		}
	}
	wrapped(c.about)
	names := 0
	for _, f := range c.facts {
		names = max(names, design.Width(f.Name)+2)
	}
	var values []string
	for _, f := range c.facts {
		switch {
		case onCard(f):
		case f.ID != "":
			return false
		default:
			values = append(values, strings.Repeat("·", names)+f.Value)
		}
	}
	wrapped(values)
	wrapped(c.more)
	return rows <= cardRows
}

// card is the short of a detail: its readings and the first of what it's
// about, or if there's neither, its first facts.
func (d detail) card() detail {
	c := d.body
	out := detail{title: d.title, headline: d.headline, ask: d.ask, fixes: d.fixes}
	out.body.news = c.news
	out.body.charts = c.readings()
	if i := slices.Index(c.about, ""); i >= 0 {
		out.body.about = c.about[:i]
	} else {
		out.body.about = c.about
	}
	plain := cardFacts
	if len(out.body.charts)+len(out.body.about) > 0 {
		plain = 0
	}
	for i, f := range c.facts {
		more := f.Name == "" || i+1 < len(c.facts) && c.facts[i+1].Name == "" // takes several rows
		switch {
		case onCard(f):
			out.body.facts = append(out.body.facts, f)
		case plain > 0 && f.ID == "" && !more:
			plain--
			out.body.facts = append(out.body.facts, f)
		}
	}
	return out
}

// inside says what there is in the details that isn't on the card, the most
// telling first.
func (d detail) inside(card detail) string {
	if d.within != "" {
		return d.within
	}
	c := d.body
	var words []string
	switch len(c.charts) {
	case 0:
	case 1:
		words = append(words, "chart")
	default:
		words = append(words, "charts")
	}
	for i, f := range c.facts {
		switch {
		case f.Name == beforeThis && i+1 < len(c.facts) && c.facts[i+1].Name == "":
			words = append(words, "what else changed")
		case f.ID != "" && !onCard(f):
			words = append(words, factWord(f.Name))
		}
	}
	for _, t := range d.tables {
		words = append(words, lowered(t.Title))
	}
	if len(d.links) > 0 {
		words = append(words, factWord(d.linksTitle))
	}
	if len(c.log) > 0 {
		words = append(words, "last lines")
	}
	for _, f := range c.facts {
		if f.ID == "" && !slices.ContainsFunc(card.body.facts, func(g design.Fact) bool { return g.Name == f.Name }) {
			words = append(words, factWord(f.Name))
		}
	}
	say := ""
	for i, w := range words {
		if w == "" || slices.Contains(words[:i], w) {
			continue
		}
		next := w
		if say != "" {
			next = say + ", " + w
		}
		if design.Width(next) > health.MostSay {
			break
		}
		say = next
	}
	if say == "" {
		return "more about it"
	}
	return say
}

// factWord is what a fact, or a list of links, is called among what the
// details have.
func factWord(name string) string {
	switch name {
	case "Open to":
		return "" // that's what the card is about
	case "Up":
		return "uptime"
	case "Public at", "Leads to":
		return "address"
	case "Directory":
		return "folder"
	case "Runs":
		return "what it runs"
	case "Backed up":
		return "last backup"
	}
	return lowered(name)
}

// lowered is a name in the middle of a sentence: PID stays as it is.
func lowered(s string) string {
	words := strings.Fields(ansi.Strip(s))
	for i, w := range words {
		if len(w) == 1 || w != strings.ToUpper(w) {
			words[i] = strings.ToLower(w)
		}
	}
	return strings.Join(words, " ")
}
