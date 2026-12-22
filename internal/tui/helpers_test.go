package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
	tea "github.com/aloglu/opsie/internal/term"
)

// bodyText is everything a detail view says, as plain text: a fact is its
// name and value on a line, and a link its name and what it says.
func bodyText(d detail) string {
	c := d.body
	out := append(append([]string{}, c.news...), c.about...)
	for _, ch := range c.charts {
		out = append(out, strings.Join([]string{ch.Name, ch.Figure + ch.Unit, ch.Note}, " "))
		for _, p := range ch.Parts {
			out = append(out, p.Name+" "+p.Value)
		}
	}
	for _, f := range c.facts {
		out = append(out, f.Name+" "+f.Value)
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

// settingTables are the tables of all sections of Settings, in order.
func settingTables(m *Model) []design.Table {
	var out []design.Table
	for _, s := range m.sections() {
		out = append(out, s.tables...)
	}
	return out
}

// settingRows are the rows of those.
func settingRows(m *Model) []design.Line {
	var out []design.Line
	for _, t := range settingTables(m) {
		out = append(out, t.Rows...)
	}
	return out
}

// atSetting opens the section something is in, with its row lit.
func atSetting(t *testing.T, m *Model, id string) {
	t.Helper()
	if m.modal = nil; m.tab != tabSettings {
		m.switchTab(tabSettings)
	}
	in, ok := m.inSection(tabSettings, id)
	if !ok {
		t.Fatalf("%s is in no section", id)
	}
	m.lists[tabSettings].pick(in.key, m.items(tabSettings))
	m.modal = in
	m.render()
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

// litButton is what's lit of what can be done in what's open.
func litButton(m *Model) button { return openButtons(m)[m.modal.focus] }

func openButtons(m *Model) []button { return m.opened(m.modal).btns }

// openButton is the choice in what's open that's called label.
func openButton(t *testing.T, m *Model, label string) button {
	t.Helper()
	for _, b := range openButtons(m) {
		if b.label == label {
			return b
		}
	}
	t.Fatalf("%s has no %q", m.modal.key, label)
	return button{}
}

// asks reports whether a question is open with Cancel lit, or on a phone
// nothing.
func asks(m *Model) bool {
	return m.modal != nil && m.modal.stage == stageConfirm && m.modal.pick == m.firstPick()
}

// actText is everything the open action's screen says, as plain text.
func actText(m *Model) string {
	a := m.act()
	out := append([]string{a.Title, a.Say}, a.About...)
	for i, s := range a.Steps {
		out = append(out, fmt.Sprintf("%d %s %s", i+1, s.Name, s.About))
	}
	for _, r := range a.Next {
		out = append(out, "next: "+r.Name+" "+r.Say)
	}
	for _, l := range a.Output {
		out = append(out, "> "+l.Say)
	}
	for _, c := range a.Choices {
		out = append(out, strings.TrimRight("["+c.Key+"] "+c.Label+" · "+c.Say+" "+c.Tag, " ·"))
	}
	return ansi.Strip(strings.Join(out, "\n"))
}

// choose presses the choice of the open action that's called label.
func choose(t *testing.T, m *Model, label string) {
	t.Helper()
	list := m.choices()
	i := slices.IndexFunc(list, func(c choice) bool { return c.Label == label })
	if i < 0 {
		t.Fatalf("there's no %q:\n%s", label, actText(m))
	}
	if len(list[i].Key) > 1 {
		m.pressChoice(i, true)
		return
	}
	m.pressedAt = time.Time{}
	m.handleKey(tea.KeyPressMsg{Code: rune(list[i].Key[0]), Text: list[i].Key})
}
