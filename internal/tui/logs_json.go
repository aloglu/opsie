package tui

import (
	"encoding/json"
	"strings"

	"github.com/aloglu/opsie/internal/design"
)

// Many programs write their log as JSON, for other programs. For people
// its message comes first, and then the rest as name=value.

func isDullKey(name string) bool {
	switch len(name) {
	case 1:
		return strings.EqualFold(name, "v")
	case 3:
		return strings.EqualFold(name, "env") || strings.EqualFold(name, "pid")
	case 4:
		return strings.EqualFold(name, "host") || strings.EqualFold(name, "name")
	case 6:
		return strings.EqualFold(name, "worker") || strings.EqualFold(name, "logger") || strings.EqualFold(name, "caller")
	case 7:
		return strings.EqualFold(name, "service") || strings.EqualFold(name, "version")
	case 8:
		return strings.EqualFold(name, "hostname")
	}
	return false
}

func jsonLevel(value string) design.Level {
	switch len(value) {
	case 2:
		if value == "50" || value == "60" {
			return design.Bad
		}
		if value == "40" {
			return design.Warn
		}
	case 3:
		if strings.EqualFold(value, "err") {
			return design.Bad
		}
	case 4:
		if strings.EqualFold(value, "warn") {
			return design.Warn
		}
	case 5:
		if strings.EqualFold(value, "error") || strings.EqualFold(value, "fatal") || strings.EqualFold(value, "panic") {
			return design.Bad
		}
	case 7:
		if strings.EqualFold(value, "warning") {
			return design.Warn
		}
	case 8:
		if strings.EqualFold(value, "critical") {
			return design.Bad
		}
	}
	return design.Calm
}

// plainJSON is a line that ends in a JSON object with a message in it, as
// text, and its level if it says one.
func plainJSON(line string) (say string, level design.Level, leveled, ok bool) {
	at := strings.IndexByte(line, '{')
	if at < 0 || at > 40 {
		return "", 0, false, false
	}
	trimmed := strings.TrimRight(line[at:], " \t\r\n")
	if len(trimmed) < 2 || trimmed[len(trimmed)-1] != '}' {
		return "", 0, false, false
	}
	if say, level, leveled, handled, ok := plainJSONFast(line[:at], trimmed); handled {
		return say, level, leveled, ok
	}
	return plainJSONSlow(line[:at], trimmed)
}

// plainJSONFast handles common flat JSON log lines (no escapes, no nested
// containers) without allocating a json.Decoder or reflecting.
func plainJSONFast(prefix, obj string) (say string, level design.Level, leveled, handled, ok bool) {
	i := 1 // after '{'
	n := len(obj)
	var msg string
	var first, last [16]string
	nFirst, nLast := 0, 0
	var extraFirst, extraLast []string

	appendKV := func(dull bool, k, v string) {
		kv := k + "=" + v
		if dull {
			if nLast < len(last) {
				last[nLast] = kv
				nLast++
			} else {
				extraLast = append(extraLast, kv)
			}
		} else {
			if nFirst < len(first) {
				first[nFirst] = kv
				nFirst++
			} else {
				extraFirst = append(extraFirst, kv)
			}
		}
	}

	afterComma := false
	for {
		for i < n && (obj[i] == ' ' || obj[i] == '\t') {
			i++
		}
		if i >= n {
			return "", 0, false, true, false
		}
		if obj[i] == '}' {
			if afterComma || i != n-1 || msg == "" {
				return "", 0, false, true, false
			}
			break
		}
		afterComma = false
		if obj[i] != '"' {
			return "", 0, false, true, false
		}
		i++
		kStart := i
		for i < n && obj[i] != '"' {
			if obj[i] == '\\' {
				return "", 0, false, false, false // fallback for escaped keys
			}
			i++
		}
		if i >= n {
			return "", 0, false, true, false
		}
		name := obj[kStart:i]
		i++ // closing '"'
		for i < n && (obj[i] == ' ' || obj[i] == '\t') {
			i++
		}
		if i >= n || obj[i] != ':' {
			return "", 0, false, true, false
		}
		i++
		for i < n && (obj[i] == ' ' || obj[i] == '\t') {
			i++
		}
		if i >= n {
			return "", 0, false, true, false
		}
		var raw, val string
		isStr := false
		if obj[i] == '"' {
			isStr = true
			vRawStart := i
			i++
			vStart := i
			for i < n && obj[i] != '"' {
				if obj[i] == '\\' {
					return "", 0, false, false, false // fallback for escaped strings
				}
				i++
			}
			if i >= n {
				return "", 0, false, true, false
			}
			val = obj[vStart:i]
			i++
			raw = obj[vRawStart:i]
			if val == "" {
				val = raw
			}
		} else if obj[i] == '{' || obj[i] == '[' {
			return "", 0, false, false, false // fallback for nested values
		} else {
			vStart := i
			for i < n && obj[i] != ',' && obj[i] != '}' && obj[i] != ' ' && obj[i] != '\t' {
				i++
			}
			if i == vStart {
				return "", 0, false, true, false
			}
			raw = obj[vStart:i]
			val = raw
			// Validate simple literal (number, true, false, null).
			if raw != "true" && raw != "false" && raw != "null" && !isValidJSONNumber(raw) {
				return "", 0, false, true, false
			}
		}

		switch {
		case strings.EqualFold(name, "msg") || strings.EqualFold(name, "message"):
			msg = val
		case strings.EqualFold(name, "time") || strings.EqualFold(name, "ts") || strings.EqualFold(name, "timestamp") || strings.EqualFold(name, "@timestamp"):
			// in the gutter
		case strings.EqualFold(name, "level") || strings.EqualFold(name, "lvl") || strings.EqualFold(name, "severity"):
			leveled = true
			level = jsonLevel(val)
		default:
			if isStr && val != raw && strings.ContainsAny(val, " \t\n") {
				val = raw
			}
			appendKV(isDullKey(name), name, val)
		}

		for i < n && (obj[i] == ' ' || obj[i] == '\t') {
			i++
		}
		if i < n && obj[i] == ',' {
			afterComma = true
			i++
			continue
		}
		if i < n && obj[i] == '}' {
			if i != n-1 || msg == "" {
				return "", 0, false, true, false
			}
			break
		}
		return "", 0, false, true, false
	}

	var b strings.Builder
	b.Grow(len(prefix) + len(obj))
	if prefix != "" {
		// Normalize prefix + msg whitespace like strings.Join(strings.Fields(prefix+msg), " ").
		writeCollapsed(&b, prefix, msg)
	} else {
		writeCollapsed(&b, msg, "")
	}
	for j := range nFirst {
		b.WriteString("  ")
		b.WriteString(first[j])
	}
	for _, s := range extraFirst {
		b.WriteString("  ")
		b.WriteString(s)
	}
	for j := range nLast {
		b.WriteString("  ")
		b.WriteString(last[j])
	}
	for _, s := range extraLast {
		b.WriteString("  ")
		b.WriteString(s)
	}
	return b.String(), level, leveled, true, true
}

// isValidJSONNumber reports whether s is a syntactically valid JSON number.
func isValidJSONNumber(s string) bool {
	i, n := 0, len(s)
	if i < n && s[i] == '-' {
		i++
	}
	if i >= n {
		return false
	}
	if s[i] == '0' {
		i++
	} else if s[i] >= '1' && s[i] <= '9' {
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	} else {
		return false
	}
	if i < n && s[i] == '.' {
		i++
		if i >= n || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < n && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if i >= n || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i == n
}

// writeCollapsed writes strings.Join(strings.Fields(a+b), " ") into dst.
func writeCollapsed(dst *strings.Builder, a, b string) {
	if a == "" && b == "" {
		return
	}
	// Fast path when a has no leading/trailing/double whitespace and b is empty.
	if b == "" && !needsCollapse(a) {
		dst.WriteString(a)
		return
	}
	// If a and b meet without whitespace between them, join first so adjacent
	// non-space characters stay in the same field (matching strings.Fields(a+b)).
	if a != "" && b != "" && !isASCIIWS(a[len(a)-1]) && !isASCIIWS(b[0]) {
		for idx, f := range strings.Fields(a + b) {
			if idx > 0 {
				dst.WriteByte(' ')
			}
			dst.WriteString(f)
		}
		return
	}
	first := true
	for _, s := range [2]string{a, b} {
		for _, f := range strings.Fields(s) {
			if !first {
				dst.WriteByte(' ')
			}
			dst.WriteString(f)
			first = false
		}
	}
}

func isASCIIWS(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

func needsCollapse(s string) bool {
	if len(s) == 0 {
		return false
	}
	if s[0] <= ' ' || s[len(s)-1] <= ' ' {
		return true
	}
	prevSpace := false
	for i := range len(s) {
		c := s[i]
		if c == ' ' {
			if prevSpace {
				return true
			}
			prevSpace = true
		} else if c < ' ' || c >= 0x80 {
			return true
		} else {
			prevSpace = false
		}
	}
	return false
}

func plainJSONSlow(prefix, obj string) (say string, level design.Level, leveled, ok bool) {
	dec := json.NewDecoder(strings.NewReader(obj))
	dec.UseNumber()
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return "", 0, false, false
	}
	var msg string
	var first, last []string
	for dec.More() {
		t, err := dec.Token()
		name, isName := t.(string)
		if err != nil || !isName {
			return "", 0, false, false
		}
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			return "", 0, false, false
		}
		value := string(raw)
		var text string
		if json.Unmarshal(raw, &text) == nil && text != "" {
			value = text
		}
		switch strings.ToLower(name) {
		case "msg", "message":
			msg = value
			continue
		case "time", "ts", "timestamp", "@timestamp":
			continue // it's in the gutter
		case "level", "lvl", "severity":
			leveled = true
			level = jsonLevel(value)
			continue
		}
		if strings.ContainsAny(value, " \t\n") && text != "" {
			value = string(raw)
		}
		if isDullKey(name) {
			last = append(last, name+"="+value)
		} else {
			first = append(first, name+"="+value)
		}
	}
	if _, err := dec.Token(); err != nil || msg == "" || dec.More() {
		return "", 0, false, false
	}
	msg = strings.Join(strings.Fields(prefix+msg), " ")
	return strings.Join(append(append([]string{msg}, first...), last...), "  "), level, leveled, true
}
