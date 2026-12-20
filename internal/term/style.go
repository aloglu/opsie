package term

import (
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// ColorValue is an ANSI color number string (such as "201" for design roles or
// "1".."8" for terminal colors).
type ColorValue string

// Color creates a ColorValue from an ANSI color number string.
func Color(s string) ColorValue { return ColorValue(s) }

// Style is a minimal ANSI text style replacing charm.land/lipgloss/v2.
type Style struct {
	fg       ColorValue
	bold     bool
	maxWidth int
}

// NewStyle returns an unstyled Style.
func NewStyle() Style { return Style{} }

// Foreground sets the foreground color.
func (s Style) Foreground(c ColorValue) Style {
	s.fg = c
	return s
}

// Bold enables or disables bold weight.
func (s Style) Bold(b bool) Style {
	s.bold = b
	return s
}

// MaxWidth truncates rendered lines to at most w cells.
func (s Style) MaxWidth(w int) Style {
	s.maxWidth = w
	return s
}

// Render applies the style to text.
func (s Style) Render(text string) string {
	if s.maxWidth > 0 {
		lines := strings.Split(text, "\n")
		for i, l := range lines {
			if ansi.StringWidth(l) > s.maxWidth {
				lines[i] = ansi.Truncate(l, s.maxWidth, "")
			}
		}
		text = strings.Join(lines, "\n")
	}
	if text == "" || (s.fg == "" && !s.bold) {
		return text
	}
	var open strings.Builder
	open.WriteString("\x1b[")
	if s.bold {
		open.WriteString("1")
		if s.fg != "" {
			open.WriteByte(';')
		}
	}
	if s.fg != "" {
		open.WriteString("38;5;")
		open.WriteString(string(s.fg))
	}
	open.WriteByte('m')
	prefix := open.String()
	if !strings.ContainsRune(text, '\n') {
		return prefix + text + "\x1b[m"
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l + "\x1b[m"
		}
	}
	return strings.Join(lines, "\n")
}

// Width returns the terminal cell width of s, ignoring ANSI escape sequences.
func Width(s string) int { return ansi.StringWidth(s) }

// Fprint writes s to w, downgrading ANSI colors to match the terminal's
// color profile (just like lipgloss.Fprint).
func Fprint(w io.Writer, s string) (int, error) {
	cw := colorprofile.NewWriter(w, os.Environ())
	return io.WriteString(cw, s)
}
