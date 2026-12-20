package term

import "strings"

// EchoMode controls how a TextInput displays its value.
type EchoMode uint8

const (
	EchoNormal EchoMode = iota
	EchoPassword
)

// TextInput is a lightweight, zero-timer single-line UTF-8 text input
// replacing charm.land/bubbles/v2/textinput.
type TextInput struct {
	Placeholder string
	CharLimit   int
	EchoMode    EchoMode

	runes   []rune
	pos     int
	focused bool
}

// NewTextInput returns an empty TextInput.
func NewTextInput() TextInput { return TextInput{} }

// Value returns the current text.
func (t TextInput) Value() string { return string(t.runes) }

// SetValue replaces the text and moves the cursor to its end.
func (t *TextInput) SetValue(s string) {
	r := []rune(s)
	if t.CharLimit > 0 && len(r) > t.CharLimit {
		r = r[:t.CharLimit]
	}
	t.runes = r
	t.pos = len(r)
}

// Position returns the cursor index in runes.
func (t TextInput) Position() int { return t.pos }

// Focus marks the input focused. Returns nil (no blink timer goroutines).
func (t *TextInput) Focus() Cmd {
	t.focused = true
	return nil
}

// Blur unfocuses the input.
func (t *TextInput) Blur() { t.focused = false }

// Update processes keyboard and paste messages.
func (t TextInput) Update(msg Msg) (TextInput, Cmd) {
	switch msg := msg.(type) {
	case PasteMsg:
		t.insertString(msg.Content)
	case KeyPressMsg:
		switch msg.String() {
		case "left", "ctrl+b":
			if t.pos > 0 {
				t.pos--
			}
		case "right", "ctrl+f":
			if t.pos < len(t.runes) {
				t.pos++
			}
		case "home", "ctrl+a":
			t.pos = 0
		case "end", "ctrl+e":
			t.pos = len(t.runes)
		case "backspace", "ctrl+h":
			if t.pos > 0 {
				t.runes = append(t.runes[:t.pos-1], t.runes[t.pos:]...)
				t.pos--
			}
		case "delete", "ctrl+d":
			if t.pos < len(t.runes) {
				t.runes = append(t.runes[:t.pos], t.runes[t.pos+1:]...)
			}
		case "ctrl+u":
			t.runes = t.runes[t.pos:]
			t.pos = 0
		case "ctrl+k":
			t.runes = t.runes[:t.pos]
		case "ctrl+w", "alt+backspace":
			if t.pos > 0 {
				i := t.pos
				for i > 0 && t.runes[i-1] == ' ' {
					i--
				}
				for i > 0 && t.runes[i-1] != ' ' {
					i--
				}
				t.runes = append(t.runes[:i], t.runes[t.pos:]...)
				t.pos = i
			}
		case "space":
			t.insertRunes([]rune{' '})
		default:
			if msg.Mod&(ModCtrl|ModAlt) == 0 && msg.Text != "" {
				t.insertString(msg.Text)
			} else if msg.Mod&(ModCtrl|ModAlt) == 0 && msg.Code >= ' ' && msg.Code < 0x110000 {
				t.insertRunes([]rune{msg.Code})
			}
		}
	}
	return t, nil
}

func (t *TextInput) insertString(s string) {
	// Strip CR/LF from single-line input pastes.
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	if s == "" {
		return
	}
	t.insertRunes([]rune(s))
}

func (t *TextInput) insertRunes(add []rune) {
	if t.CharLimit > 0 {
		room := t.CharLimit - len(t.runes)
		if room <= 0 {
			return
		}
		if len(add) > room {
			add = add[:room]
		}
	}
	out := make([]rune, 0, len(t.runes)+len(add))
	out = append(out, t.runes[:t.pos]...)
	out = append(out, add...)
	out = append(out, t.runes[t.pos:]...)
	t.runes = out
	t.pos += len(add)
}
