package tui

import (
	"strconv"
	"strings"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
)

// theme is what a piece of text is for. In the dashboard each is a role,
// which the design gives its color (see internal/design/roles.go); what
// opsie prints outside it is in the terminal's own colors, see outside.go.
type theme struct {
	// bold stands out, and subtle and dim are ever quieter.
	bold, subtle, dim tea.Style
	// navText is what opens something, and key a key to press.
	navText, key tea.Style
	okText       tea.Style
	infoText     tea.Style
	warnText     tea.Style
	dangerText   tea.Style
	// yours is a value you set yourself.
	yours tea.Style
}

func newTheme() theme {
	role := func(r design.Role) tea.Style {
		return tea.NewStyle().Foreground(tea.Color(strconv.Itoa(r.Number())))
	}
	return theme{
		bold: role(design.Key), subtle: role(design.Quiet), dim: role(design.Faint),
		navText: role(design.Link), key: role(design.Key),
		okText: role(design.Good), infoText: role(design.Link), warnText: role(design.Caution), dangerText: role(design.Trouble),
		yours: role(design.Chosen),
	}
}

// statusText is the style of how bad something is.
func (t theme) statusText(s health.Status) tea.Style {
	switch s {
	case health.Crit:
		return t.dangerText
	case health.Warn:
		return t.warnText
	case health.Info:
		return t.infoText
	case health.Unknown:
		return t.dim
	}
	return t.okText
}

// statusIcon is the mark in front of a line. Each status has its own shape
// as well as color, so it reads without color too.
func (t theme) statusIcon(s health.Status) string {
	icon := "✓"
	switch s {
	case health.Crit:
		icon = "✗"
	case health.Warn:
		icon = "▲"
	case health.Unknown:
		icon = "?"
	case health.Info:
		icon = "●"
	}
	return t.statusText(s).Bold(s >= health.Warn).Render(icon)
}

// levelText is the style of a reading's number: the text's own until it
// passes the warning, then a warning's, then a problem's.
func (t theme) levelText(v, warn, crit float64) tea.Style {
	switch {
	case crit > 0 && v >= crit:
		return t.dangerText
	case warn > 0 && v >= warn:
		return t.warnText
	}
	return tea.NewStyle()
}

// levelOf is a status as a design draws it.
func levelOf(s health.Status) design.Level {
	switch s {
	case health.Warn:
		return design.Warn
	case health.Crit:
		return design.Bad
	}
	return design.Calm
}

// fit truncates or pads s to exactly w cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if tea.Width(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	if pad := w - tea.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// levelAt is how bad a reading is that's a warning from warn and a problem
// from crit.
func levelAt(v, warn, crit float64) design.Level {
	switch {
	case v >= crit:
		return design.Bad
	case v >= warn:
		return design.Warn
	}
	return design.Calm
}
