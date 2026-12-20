// Package term is opsie's lean, direct Linux terminal runtime: raw termios,
// VT/ANSI/SGR-mouse/paste/focus input parsing, SIGWINCH handling, and an
// event-driven loop with zero idle timers that drives design.Painter directly.
package term

import (
	"fmt"
	"unicode"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// Msg is any event delivered to a Model's Update method.
type Msg any

// Cmd is an asynchronous action that returns a Msg (or nil).
type Cmd func() Msg

// BatchMsg carries several commands to execute concurrently.
type BatchMsg []Cmd

// Batch runs multiple commands concurrently.
func Batch(cmds ...Cmd) Cmd {
	var valid []Cmd
	for _, c := range cmds {
		if c != nil {
			valid = append(valid, c)
		}
	}
	switch len(valid) {
	case 0:
		return nil
	case 1:
		return valid[0]
	}
	return func() Msg { return BatchMsg(valid) }
}

type sequenceMsg []Cmd

// Sequence runs commands one after another in order.
func Sequence(cmds ...Cmd) Cmd {
	var valid []Cmd
	for _, c := range cmds {
		if c != nil {
			valid = append(valid, c)
		}
	}
	switch len(valid) {
	case 0:
		return nil
	case 1:
		return valid[0]
	}
	return func() Msg { return sequenceMsg(valid) }
}

type quitMsg struct{}

// Quit signals the Program to exit cleanly.
func Quit() Msg { return quitMsg{} }

// KeyMod represents modifier keys held with a key press.
type KeyMod uint8

const (
	ModShift KeyMod = 1 << iota
	ModAlt
	ModCtrl
)

// Special non-printable key codes (outside the Unicode scalar range).
const (
	KeyUp rune = 0x110000 + iota
	KeyDown
	KeyLeft
	KeyRight
	KeyEnter
	KeyEscape
	KeyTab
	KeyBackspace
	KeyDelete
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDown
	KeySpace
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

// KeyPressMsg is a keyboard press event.
type KeyPressMsg struct {
	Code rune
	Text string
	Mod  KeyMod
}

// String returns the canonical key name (e.g. "up", "enter", "ctrl+c", "shift+tab", "a").
func (k KeyPressMsg) String() string {
	var prefix string
	if k.Mod&ModCtrl != 0 {
		prefix += "ctrl+"
	}
	if k.Mod&ModAlt != 0 {
		prefix += "alt+"
	}
	if k.Mod&ModShift != 0 && isSpecialShiftable(k.Code) {
		prefix += "shift+"
	}
	switch k.Code {
	case KeyUp:
		return prefix + "up"
	case KeyDown:
		return prefix + "down"
	case KeyLeft:
		return prefix + "left"
	case KeyRight:
		return prefix + "right"
	case KeyEnter:
		return prefix + "enter"
	case KeyEscape:
		return prefix + "esc"
	case KeyTab:
		return prefix + "tab"
	case KeyBackspace:
		return prefix + "backspace"
	case KeyDelete:
		return prefix + "delete"
	case KeyHome:
		return prefix + "home"
	case KeyEnd:
		return prefix + "end"
	case KeyPgUp:
		return prefix + "pgup"
	case KeyPgDown:
		return prefix + "pgdown"
	case KeySpace, ' ':
		return prefix + "space"
	case KeyF1:
		return prefix + "f1"
	case KeyF2:
		return prefix + "f2"
	case KeyF3:
		return prefix + "f3"
	case KeyF4:
		return prefix + "f4"
	case KeyF5:
		return prefix + "f5"
	case KeyF6:
		return prefix + "f6"
	case KeyF7:
		return prefix + "f7"
	case KeyF8:
		return prefix + "f8"
	case KeyF9:
		return prefix + "f9"
	case KeyF10:
		return prefix + "f10"
	case KeyF11:
		return prefix + "f11"
	case KeyF12:
		return prefix + "f12"
	}
	if k.Text != "" && prefix == "" {
		if k.Text == " " {
			return "space"
		}
		return k.Text
	}
	if k.Code > 0 && k.Code < 0x110000 {
		r := k.Code
		if k.Mod&ModCtrl != 0 {
			r = unicode.ToLower(r)
		}
		return prefix + string(r)
	}
	if k.Text != "" {
		return prefix + k.Text
	}
	return fmt.Sprintf("%s%d", prefix, k.Code)
}

func isSpecialShiftable(code rune) bool {
	switch code {
	case KeyTab, KeyUp, KeyDown, KeyLeft, KeyRight, KeyHome, KeyEnd, KeyPgUp, KeyPgDown, KeyDelete, KeyEnter:
		return true
	}
	return false
}

// PasteMsg delivers text pasted via bracketed paste mode.
type PasteMsg struct {
	Content string
}

// MouseButton identifies a mouse button or wheel direction.
type MouseButton uint8

const (
	MouseNone MouseButton = iota
	MouseLeft
	MouseMiddle
	MouseRight
	MouseWheelUp
	MouseWheelDown
)

// Mouse holds pointer coordinates and button state.
type Mouse struct {
	X, Y   int
	Button MouseButton
}

// MouseMsg is implemented by all mouse events.
type MouseMsg interface {
	Mouse() Mouse
}

// MouseClickMsg is a mouse button press.
type MouseClickMsg struct {
	X, Y   int
	Button MouseButton
}

func (m MouseClickMsg) Mouse() Mouse { return Mouse(m) }

// MouseReleaseMsg is a mouse button release.
type MouseReleaseMsg struct {
	X, Y   int
	Button MouseButton
}

func (m MouseReleaseMsg) Mouse() Mouse { return Mouse(m) }

// MouseMotionMsg is a mouse drag/move event.
type MouseMotionMsg struct {
	X, Y   int
	Button MouseButton
}

func (m MouseMotionMsg) Mouse() Mouse { return Mouse(m) }

// MouseWheelMsg is a mouse wheel scroll event.
type MouseWheelMsg struct {
	X, Y   int
	Button MouseButton
}

func (m MouseWheelMsg) Mouse() Mouse { return Mouse(m) }

// MouseMode configures terminal mouse reporting.
type MouseMode uint8

const (
	MouseModeNone MouseMode = iota
	MouseModeCellMotion
)

// WindowSizeMsg reports the terminal size in cells.
type WindowSizeMsg struct {
	Width, Height int
}

// FocusMsg is sent when the terminal gains focus.
type FocusMsg struct{}

// BlurMsg is sent when the terminal loses focus.
type BlurMsg struct{}

// ColorProfileMsg reports the terminal's color capability.
type ColorProfileMsg struct {
	Profile colorprofile.Profile
}

// ModeReportMsg reports a terminal DEC mode status (such as DEC 2026
// synchronized output).
type ModeReportMsg struct {
	Mode  ansi.Mode
	Value ansi.ModeSetting
}
