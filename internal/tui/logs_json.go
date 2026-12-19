package tui

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/aloglu/opsie/internal/design"
)

// Many programs write their log as JSON, for other programs. For people
// its message comes first, and then the rest as name=value.

// dull are the fields that say the same on every line, which go last.
var dull = []string{"service", "env", "worker", "pid", "hostname", "host", "name", "logger", "version", "v", "caller"}

// plainJSON is a line that ends in a JSON object with a message in it, as
// text, and its level if it says one.
func plainJSON(line string) (say string, level design.Level, leveled, ok bool) {
	at := strings.IndexByte(line, '{')
	if at < 0 || at > 40 || !strings.HasSuffix(strings.TrimSpace(line), "}") {
		return "", 0, false, false
	}
	dec := json.NewDecoder(strings.NewReader(line[at:]))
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
			// Words, or the numbers of pino and bunyan.
			leveled = true
			switch strings.ToLower(value) {
			case "error", "fatal", "critical", "panic", "err", "50", "60":
				level = design.Bad
			case "warn", "warning", "40":
				level = design.Warn
			}
			continue
		}
		if strings.ContainsAny(value, " \t\n") && text != "" {
			value = string(raw)
		}
		if slices.Contains(dull, strings.ToLower(name)) {
			last = append(last, name+"="+value)
		} else {
			first = append(first, name+"="+value)
		}
	}
	if _, err := dec.Token(); err != nil || msg == "" || dec.More() {
		return "", 0, false, false
	}
	msg = strings.Join(strings.Fields(line[:at]+msg), " ")
	return strings.Join(append(append([]string{msg}, first...), last...), "  "), level, leveled, true
}
