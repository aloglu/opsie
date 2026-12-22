package term

import (
	"bytes"
	"strconv"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	maxPaste   = 1 << 20 // cap single bracketed paste at 1 MiB
)

// fineMsg is the terminal's answer to "\x1b[5n".
type fineMsg struct{}

// parser decodes a stream of terminal input bytes into Msg values.
type parser struct {
	buf       []byte
	inPaste   bool
	pasteBuf  bytes.Buffer
	lastMouse MouseButton
}

// feed appends raw bytes and emits all complete messages. When flushEsc is
// true (after the ESC disambiguation timeout), a trailing lone 0x1b is emitted
// as KeyEscape.
func (p *parser) feed(data []byte, flushEsc bool) []Msg {
	if len(data) > 0 {
		p.buf = append(p.buf, data...)
	}
	var out []Msg
	for len(p.buf) > 0 {
		if p.inPaste {
			idx := bytes.Index(p.buf, []byte(pasteEnd))
			if idx >= 0 {
				p.pasteBuf.Write(p.buf[:idx])
				p.buf = p.buf[idx+len(pasteEnd):]
				p.inPaste = false
				out = append(out, PasteMsg{Content: p.pasteBuf.String()})
				p.pasteBuf.Reset()
				continue
			}
			// Keep up to len(pasteEnd)-1 trailing bytes in case pasteEnd is split.
			keep := len(pasteEnd) - 1
			if len(p.buf) > keep {
				chunk := p.buf[:len(p.buf)-keep]
				if rem := maxPaste - p.pasteBuf.Len(); rem > 0 {
					if len(chunk) > rem {
						chunk = chunk[:rem]
					}
					p.pasteBuf.Write(chunk)
				}
				p.buf = p.buf[len(p.buf)-keep:]
			}
			break
		}

		b0 := p.buf[0]
		if b0 == 0x1b {
			if len(p.buf) == 1 {
				if flushEsc {
					p.buf = p.buf[1:]
					out = append(out, KeyPressMsg{Code: KeyEscape})
				}
				break
			}
			msg, consumed, needMore := p.parseEsc(flushEsc)
			if needMore {
				break
			}
			p.buf = p.buf[consumed:]
			if msg != nil {
				out = append(out, msg)
			}
			continue
		}

		// Single-byte control characters.
		if b0 < 0x20 || b0 == 0x7f {
			p.buf = p.buf[1:]
			out = append(out, parseCtrl(b0))
			continue
		}

		// Printable ASCII fast path.
		if b0 < 0x80 {
			p.buf = p.buf[1:]
			if b0 == ' ' {
				out = append(out, KeyPressMsg{Code: KeySpace, Text: " "})
			} else {
				out = append(out, KeyPressMsg{Code: rune(b0), Text: string(b0)})
			}
			continue
		}

		// Multi-byte UTF-8 rune.
		if !utf8.FullRune(p.buf) {
			if flushEsc || len(p.buf) >= utf8.UTFMax {
				p.buf = p.buf[1:]
				continue
			}
			break
		}
		r, n := utf8.DecodeRune(p.buf)
		p.buf = p.buf[n:]
		out = append(out, KeyPressMsg{Code: r, Text: string(r)})
	}
	if len(p.buf) == 0 && cap(p.buf) > 4096 {
		p.buf = nil
	} else if len(p.buf) > 0 && cap(p.buf) > 4096 && len(p.buf) < 256 {
		p.buf = append([]byte(nil), p.buf...)
	}
	return out
}

func (p *parser) hasPendingEsc() bool {
	return len(p.buf) > 0 && p.buf[0] == 0x1b && !p.inPaste
}

func parseCtrl(b byte) KeyPressMsg {
	switch b {
	case '\r', '\n':
		return KeyPressMsg{Code: KeyEnter}
	case '\t':
		return KeyPressMsg{Code: KeyTab}
	case 0x7f, 0x08:
		return KeyPressMsg{Code: KeyBackspace}
	case 0x00:
		return KeyPressMsg{Code: ' ', Mod: ModCtrl}
	default:
		if b >= 1 && b <= 26 {
			return KeyPressMsg{Code: rune('a' + b - 1), Mod: ModCtrl}
		}
		return KeyPressMsg{Code: rune(b), Mod: ModCtrl}
	}
}

func (p *parser) parseEsc(flush bool) (msg Msg, consumed int, needMore bool) {
	b := p.buf
	if len(b) < 2 {
		return nil, 0, true
	}
	switch b[1] {
	case '[':
		return p.parseCSI(flush)
	case 'O':
		if len(b) < 3 {
			if flush {
				return KeyPressMsg{Code: 'O', Mod: ModAlt}, 2, false
			}
			return nil, 0, true
		}
		switch b[2] {
		case 'A':
			return KeyPressMsg{Code: KeyUp}, 3, false
		case 'B':
			return KeyPressMsg{Code: KeyDown}, 3, false
		case 'C':
			return KeyPressMsg{Code: KeyRight}, 3, false
		case 'D':
			return KeyPressMsg{Code: KeyLeft}, 3, false
		case 'H':
			return KeyPressMsg{Code: KeyHome}, 3, false
		case 'F':
			return KeyPressMsg{Code: KeyEnd}, 3, false
		case 'P':
			return KeyPressMsg{Code: KeyF1}, 3, false
		case 'Q':
			return KeyPressMsg{Code: KeyF2}, 3, false
		case 'R':
			return KeyPressMsg{Code: KeyF3}, 3, false
		case 'S':
			return KeyPressMsg{Code: KeyF4}, 3, false
		default:
			return nil, 3, false
		}
	case ']':
		// OSC sequence (e.g. terminal color responses) — skip until BEL or ST.
		for i := 2; i < len(b); i++ {
			if b[i] == 0x07 {
				return nil, i + 1, false
			}
			if b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\' {
				return nil, i + 2, false
			}
		}
		if flush || len(b) > 256 {
			return nil, len(b), false
		}
		return nil, 0, true
	case 0x1b:
		return KeyPressMsg{Code: KeyEscape}, 1, false
	default:
		// Alt + key
		if b[1] < 0x20 || b[1] == 0x7f {
			k := parseCtrl(b[1])
			k.Mod |= ModAlt
			return k, 2, false
		}
		if b[1] < 0x80 {
			return KeyPressMsg{Code: rune(b[1]), Mod: ModAlt}, 2, false
		}
		if !utf8.FullRune(b[1:]) {
			if flush {
				return KeyPressMsg{Code: KeyEscape}, 1, false
			}
			return nil, 0, true
		}
		r, n := utf8.DecodeRune(b[1:])
		return KeyPressMsg{Code: r, Mod: ModAlt}, 1 + n, false
	}
}

func (p *parser) parseCSI(flush bool) (msg Msg, consumed int, needMore bool) {
	b := p.buf
	if len(b) < 3 {
		if flush {
			return KeyPressMsg{Code: '[', Mod: ModAlt}, 2, false
		}
		return nil, 0, true
	}

	// X10 normal mouse: ESC [ M <btn> <x> <y>
	if b[2] == 'M' {
		if len(b) < 6 {
			if flush {
				return nil, len(b), false
			}
			return nil, 0, true
		}
		return p.parseX10Mouse(b[3], b[4], b[5]), 6, false
	}

	// Find CSI final byte (0x40..0x7e).
	end := -1
	for i := 2; i < len(b); i++ {
		if b[i] >= 0x40 && b[i] <= 0x7e {
			end = i
			break
		}
		if i > 64 {
			return nil, i + 1, false
		}
	}
	if end < 0 {
		if flush {
			return nil, len(b), false
		}
		return nil, 0, true
	}

	final := b[end]
	params := string(b[2:end])
	consumed = end + 1

	// Bracketed paste start.
	if final == '~' && params == "200" {
		p.inPaste = true
		p.pasteBuf.Reset()
		return nil, consumed, false
	}

	// Focus reporting.
	if params == "" && final == 'I' {
		return FocusMsg{}, consumed, false
	}
	if params == "" && final == 'O' {
		return BlurMsg{}, consumed, false
	}

	// SGR 1006 mouse: ESC [ < b ; x ; y (M|m)
	if len(params) > 0 && params[0] == '<' && (final == 'M' || final == 'm') {
		return p.parseSGRMouse(params[1:], final == 'm'), consumed, false
	}

	// DEC mode report (DECRPM): ESC [ ? <mode> ; <val> $ y
	if len(params) > 2 && params[0] == '?' && final == 'y' && params[len(params)-1] == '$' {
		body := params[1 : len(params)-1]
		if semi := bytes.IndexByte([]byte(body), ';'); semi > 0 {
			m, err1 := strconv.Atoi(body[:semi])
			v, err2 := strconv.Atoi(body[semi+1:])
			if err1 == nil && err2 == nil {
				return ModeReportMsg{Mode: ansi.DECMode(m), Value: ansi.ModeSetting(v)}, consumed, false
			}
		}
		return nil, consumed, false
	}

	// Device status report: ESC [ 0 n
	if final == 'n' {
		return fineMsg{}, consumed, false
	}

	// Kitty keyboard protocol: CSI <codepoint>[:...][;<mod>[:...]] u
	if final == 'u' {
		return parseKittyKey(params), consumed, false
	}

	// Parse semicolon-separated numeric parameters.
	nums := splitInts(params)
	mod := KeyMod(0)
	if len(nums) >= 2 {
		mod = decodeCSIMod(nums[1])
	}

	switch final {
	case 'A':
		return KeyPressMsg{Code: KeyUp, Mod: mod}, consumed, false
	case 'B':
		return KeyPressMsg{Code: KeyDown, Mod: mod}, consumed, false
	case 'C':
		return KeyPressMsg{Code: KeyRight, Mod: mod}, consumed, false
	case 'D':
		return KeyPressMsg{Code: KeyLeft, Mod: mod}, consumed, false
	case 'H':
		return KeyPressMsg{Code: KeyHome, Mod: mod}, consumed, false
	case 'F':
		return KeyPressMsg{Code: KeyEnd, Mod: mod}, consumed, false
	case 'Z':
		return KeyPressMsg{Code: KeyTab, Mod: ModShift}, consumed, false
	case 'P':
		return KeyPressMsg{Code: KeyF1, Mod: mod}, consumed, false
	case 'Q':
		return KeyPressMsg{Code: KeyF2, Mod: mod}, consumed, false
	case 'R':
		// Cursor position report (CPR) has 2+ params with no modifier semantics;
		// ignore CPR, keep F3 only when params are empty or 1;mod.
		if len(nums) == 0 || (len(nums) == 2 && nums[0] == 1) {
			return KeyPressMsg{Code: KeyF3, Mod: mod}, consumed, false
		}
		return nil, consumed, false
	case 'S':
		return KeyPressMsg{Code: KeyF4, Mod: mod}, consumed, false
	case '~':
		if len(nums) == 0 {
			return nil, consumed, false
		}
		// xterm modifyOtherKeys: CSI 27 ; <mod> ; <key> ~
		if nums[0] == 27 && len(nums) >= 3 {
			return keyFromCodepoint(rune(nums[2]), decodeCSIMod(nums[1])), consumed, false
		}
		switch nums[0] {
		case 1, 7:
			return KeyPressMsg{Code: KeyHome, Mod: mod}, consumed, false
		case 3:
			return KeyPressMsg{Code: KeyDelete, Mod: mod}, consumed, false
		case 4, 8:
			return KeyPressMsg{Code: KeyEnd, Mod: mod}, consumed, false
		case 5:
			return KeyPressMsg{Code: KeyPgUp, Mod: mod}, consumed, false
		case 6:
			return KeyPressMsg{Code: KeyPgDown, Mod: mod}, consumed, false
		case 15:
			return KeyPressMsg{Code: KeyF5, Mod: mod}, consumed, false
		case 17:
			return KeyPressMsg{Code: KeyF6, Mod: mod}, consumed, false
		case 18:
			return KeyPressMsg{Code: KeyF7, Mod: mod}, consumed, false
		case 19:
			return KeyPressMsg{Code: KeyF8, Mod: mod}, consumed, false
		case 20:
			return KeyPressMsg{Code: KeyF9, Mod: mod}, consumed, false
		case 21:
			return KeyPressMsg{Code: KeyF10, Mod: mod}, consumed, false
		case 23:
			return KeyPressMsg{Code: KeyF11, Mod: mod}, consumed, false
		case 24:
			return KeyPressMsg{Code: KeyF12, Mod: mod}, consumed, false
		}
	}
	return nil, consumed, false
}

func (p *parser) parseSGRMouse(params string, release bool) Msg {
	nums := splitInts(params)
	if len(nums) < 3 {
		return nil
	}
	b, x, y := nums[0], max(nums[1]-1, 0), max(nums[2]-1, 0)
	motion := b&32 != 0
	wheel := b&64 != 0
	code := b & 3

	if wheel {
		if code == 0 {
			return MouseWheelMsg{X: x, Y: y, Button: MouseWheelUp}
		}
		if code == 1 {
			return MouseWheelMsg{X: x, Y: y, Button: MouseWheelDown}
		}
		return nil
	}
	btn := MouseNone
	switch code {
	case 0:
		btn = MouseLeft
	case 1:
		btn = MouseMiddle
	case 2:
		btn = MouseRight
	}
	if release {
		p.lastMouse = MouseNone
		return MouseReleaseMsg{X: x, Y: y, Button: btn}
	}
	if motion {
		return MouseMotionMsg{X: x, Y: y, Button: btn}
	}
	p.lastMouse = btn
	return MouseClickMsg{X: x, Y: y, Button: btn}
}

func (p *parser) parseX10Mouse(cb, cx, cy byte) Msg {
	b := int(cb) - 32
	x, y := max(int(cx)-33, 0), max(int(cy)-33, 0)
	if b < 0 {
		return nil
	}
	motion := b&32 != 0
	wheel := b&64 != 0
	code := b & 3
	if wheel {
		if code == 0 {
			return MouseWheelMsg{X: x, Y: y, Button: MouseWheelUp}
		}
		if code == 1 {
			return MouseWheelMsg{X: x, Y: y, Button: MouseWheelDown}
		}
		return nil
	}
	if code == 3 {
		btn := p.lastMouse
		p.lastMouse = MouseNone
		if motion {
			return MouseMotionMsg{X: x, Y: y, Button: MouseNone}
		}
		return MouseReleaseMsg{X: x, Y: y, Button: btn}
	}
	btn := MouseLeft
	switch code {
	case 1:
		btn = MouseMiddle
	case 2:
		btn = MouseRight
	}
	if motion {
		return MouseMotionMsg{X: x, Y: y, Button: btn}
	}
	p.lastMouse = btn
	return MouseClickMsg{X: x, Y: y, Button: btn}
}

func parseKittyKey(params string) Msg {
	var codePart, modPart string
	if semi := bytes.IndexByte([]byte(params), ';'); semi >= 0 {
		codePart, modPart = params[:semi], params[semi+1:]
	} else {
		codePart = params
	}
	var shiftedPart string
	if colon := bytes.IndexByte([]byte(codePart), ':'); colon >= 0 {
		rest := codePart[colon+1:]
		codePart = codePart[:colon]
		if c2 := bytes.IndexByte([]byte(rest), ':'); c2 >= 0 {
			shiftedPart = rest[:c2]
		} else {
			shiftedPart = rest
		}
	}
	if colon := bytes.IndexByte([]byte(modPart), ':'); colon >= 0 {
		evType := modPart[colon+1:]
		modPart = modPart[:colon]
		// Kitty event_type 3 is key release; ignore so releases never double-fire.
		if evType == "3" {
			return nil
		}
	}
	cp, err := strconv.Atoi(codePart)
	if err != nil {
		return nil
	}
	var mod KeyMod
	if modPart != "" {
		if m, err := strconv.Atoi(modPart); err == nil {
			mod = decodeCSIMod(m)
		}
	}
	r := rune(cp)
	if mod&ModShift != 0 && mod&(ModCtrl|ModAlt) == 0 {
		if shiftedPart != "" {
			if sc, err := strconv.Atoi(shiftedPart); err == nil && sc > 0 {
				r = rune(sc)
			}
		} else if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
	}
	return keyFromCodepoint(r, mod)
}

func keyFromCodepoint(r rune, mod KeyMod) KeyPressMsg {
	switch r {
	case 13:
		return KeyPressMsg{Code: KeyEnter, Mod: mod}
	case 27:
		return KeyPressMsg{Code: KeyEscape, Mod: mod}
	case 9:
		return KeyPressMsg{Code: KeyTab, Mod: mod}
	case 127, 8:
		return KeyPressMsg{Code: KeyBackspace, Mod: mod}
	case ' ':
		return KeyPressMsg{Code: KeySpace, Text: " ", Mod: mod}
	default:
		text := ""
		if mod&(ModCtrl|ModAlt) == 0 {
			text = string(r)
		}
		return KeyPressMsg{Code: r, Text: text, Mod: mod}
	}
}

func decodeCSIMod(v int) KeyMod {
	if v <= 1 {
		return 0
	}
	bits := v - 1
	var m KeyMod
	if bits&1 != 0 {
		m |= ModShift
	}
	if bits&2 != 0 {
		m |= ModAlt
	}
	if bits&4 != 0 {
		m |= ModCtrl
	}
	return m
}

func splitInts(s string) []int {
	if s == "" {
		return nil
	}
	var out [8]int
	n := 0
	start := 0
	for i := 0; i <= len(s) && n < len(out); i++ {
		if i == len(s) || s[i] == ';' {
			if i > start {
				v, err := strconv.Atoi(s[start:i])
				if err == nil {
					out[n] = v
					n++
				}
			} else {
				out[n] = 0
				n++
			}
			start = i + 1
		}
	}
	return out[:n]
}
