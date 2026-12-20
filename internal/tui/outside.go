package tui

import (
	tea "github.com/aloglu/opsie/internal/term"
)

// What opsie prints outside the dashboard, when it's installed, updated or
// you log in, is on a terminal whose background it doesn't know. It's in
// the terminal's own colors, so it reads wherever the rest of it does.

func outsideTheme() theme {
	plain := tea.NewStyle()
	of := func(c string) tea.Style { return plain.Foreground(tea.Color(c)) }
	return theme{
		bold: plain.Bold(true), subtle: plain, dim: of("8"),
		navText: of("4"), key: plain.Bold(true),
		okText: of("2"), infoText: of("6"), warnText: of("3"), dangerText: of("1"),
	}
}

// wordmark is the name at the start of the login summary.
func (t theme) wordmark() string { return t.key.Render("opsie") }

// bigWordmark is the two-line logo shown when installing and updating.
func (t theme) bigWordmark() []string {
	return []string{
		t.navText.Render("█▀█ █▀█ █▀▀ █ █▀▀"),
		t.navText.Render("█▄█ █▀▀ ▄▄█ █ ██▄"),
	}
}
