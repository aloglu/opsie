package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
)

// bodyText is everything a detail view says, as plain text: a fact is its
// name and value on a line, and a link its name and what it says.
func bodyText(d detail) string {
	c := d.body
	out := append([]string{}, c.about...)
	for _, ch := range c.charts {
		out = append(out, strings.Join([]string{ch.Name, ch.Figure + ch.Unit, ch.Note}, " "))
		for _, p := range ch.Parts {
			out = append(out, p.Name+" "+p.Value)
		}
	}
	for _, f := range c.facts {
		out = append(out, f.Name+" "+f.Value)
	}
	if c.stepsTitle != "" {
		out = append(out, c.stepsTitle)
	}
	for _, s := range c.steps {
		out = append(out, strings.Join([]string{s.Say, s.Took, s.Last}, " "))
	}
	out = append(out, c.more...)
	if len(d.tables) > 0 {
		out = append(out, rowsText(d.tables))
	}
	if len(d.links) > 0 {
		out = append(out, d.linksTitle)
	}
	for _, l := range d.links {
		out = append(out, l.name+" "+l.say)
	}
	if len(c.log) > 0 {
		out = append(out, c.logTitle)
	}
	for _, l := range c.log {
		out = append(out, l.When+" "+l.Say)
	}
	return ansi.Strip(strings.Join(out, "\n"))
}

// rowsText is a page's tables as plain text, a row a line.
func rowsText(tables []design.Table) string {
	var out []string
	amount := func(a *design.Amount) string {
		if a == nil {
			return ""
		}
		return a.Value
	}
	for _, t := range tables {
		out = append(out, "# "+t.Title+" "+t.Note+" "+t.Empty)
		for _, r := range t.Rows {
			out = append(out, strings.Join([]string{r.Name, amount(r.Main), amount(r.Also), r.Text, r.Side, r.Tag.Text, r.Sub}, " "))
		}
	}
	return ansi.Strip(strings.Join(out, "\n"))
}

// rowOf is the row an item has on a page.
func rowOf(m *Model, tab tabID, id string) (design.Line, bool) {
	if tab == tabServices {
		for _, a := range m.appRows() {
			if a.row.ID == id {
				return a.row, true
			}
		}
	}
	for _, t := range m.tables(tab) {
		for _, r := range t.Rows {
			if r.ID == id {
				return r, true
			}
		}
	}
	return design.Line{}, false
}

// settingRows are the rows of every section of Settings, in order.
func settingRows(m *Model) []design.Line {
	var out []design.Line
	for _, g := range m.sections() {
		for _, s := range g.sections {
			for _, t := range s.tables {
				out = append(out, t.Rows...)
			}
		}
	}
	return out
}

func settingItems(m *Model) []string {
	var out []string
	for _, r := range settingRows(m) {
		out = append(out, r.ID)
	}
	return out
}

// settingRow is the row something has in its section.
func settingRow(m *Model, id string) (design.Line, bool) {
	for _, r := range settingRows(m) {
		if r.ID == id {
			return r, true
		}
	}
	return design.Line{}, false
}

// litButton is the button that's lit in the open details.
func litButton(m *Model) button { return openButtons(m)[m.modal.focus] }

func openButtons(m *Model) []button { return m.buttonsOf(m.detailFor(m.modal.key)) }

// asks reports whether a question is open with Cancel lit, or on a phone
// nothing.
func asks(m *Model) bool {
	return m.modal != nil && m.modal.stage == stageConfirm && m.modal.answer == m.firstReply()
}
