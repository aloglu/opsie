package tui

import (
	"strings"
	"unicode"

	"github.com/aloglu/opsie/internal/health"
)

// usual are the letters of the actions that come up most, so each is the
// same everywhere.
var usual = map[string]string{
	"logs": "l", "restart": "r", "restart all": "r", "update": "u", "stop": "s", "stop all": "s",
	"start": "a", "start all": "a", "shell": "e", "remove": "x", "delete": "x",
	"backups": "b", "back up": "b", "folder": "o", "snooze": "z", "details": "w", "without a backup": "w",
	"roll back": "c", "retry": "t", "continue": "n", "discard": "d", "discard rest": "d", "stop after this step": "s",
}

// kept are letters only their usual action gets, so they mean the same
// thing on every page and in every detail view.
const kept = "wz"

// taken are the letters that do something else in a detail view: moving
// around, closing it, h for another stretch of time, and the bar.
const taken = "hjkmq" + barKey

// letters gives each action a letter: the usual one, the first of its name
// that's free, or any that is.
func letters(fixes []health.Fix) []string {
	out := make([]string, len(fixes))
	used := map[string]bool{}
	for _, r := range taken {
		used[string(r)] = true
	}
	for i, f := range fixes {
		if f.Special == "span" {
			out[i] = "h"
		} else if k := usual[strings.ToLower(f.Label)]; k != "" && !used[k] {
			out[i], used[k] = k, true
		}
	}
	for i, f := range fixes {
		if out[i] != "" {
			continue
		}
		name := strings.ToLower(f.Label)
		var try []rune
		for _, word := range strings.Fields(name) {
			try = append(try, []rune(word)[0])
		}
		try = append(append(try, []rune(name)...), []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")...)
		for _, r := range try {
			if k := string(r); r < unicode.MaxASCII && unicode.IsLetter(r) && !used[k] && !strings.Contains(kept, k) {
				out[i], used[k] = k, true
				break
			}
		}
	}
	return out
}
