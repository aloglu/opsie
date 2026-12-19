package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
)

// theme is what a piece of text is for. In the dashboard each is a role,
// which the design gives its color (see internal/design/roles.go); what
// opsie prints outside it is in the terminal's own colors, see outside.go.
type theme struct {
	// bold stands out, and subtle and dim are ever quieter.
	bold, subtle, dim lipgloss.Style
	// navText is what opens something, and key a key to press.
	navText, key lipgloss.Style
	okText       lipgloss.Style
	infoText     lipgloss.Style
	warnText     lipgloss.Style
	dangerText   lipgloss.Style
}

func newTheme() theme {
	role := func(r design.Role) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(strconv.Itoa(r.Number())))
	}
	return theme{
		bold: role(design.Key), subtle: role(design.Quiet), dim: role(design.Faint),
		navText: role(design.Link), key: role(design.Key),
		okText: role(design.Good), infoText: role(design.Link), warnText: role(design.Caution), dangerText: role(design.Trouble),
	}
}

// statusText is the style of how bad something is.
func (t theme) statusText(s health.Status) lipgloss.Style {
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
func (t theme) levelText(v, warn, crit float64) lipgloss.Style {
	switch {
	case crit > 0 && v >= crit:
		return t.dangerText
	case warn > 0 && v >= warn:
		return t.warnText
	}
	return lipgloss.NewStyle()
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
	if lipgloss.Width(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	if pad := w - lipgloss.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}
