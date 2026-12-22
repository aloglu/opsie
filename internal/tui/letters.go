package tui

import (
	"strings"
	"unicode"

	"github.com/aloglu/opsie/internal/health"
)

// usual are the letters of what can be done, so that the same thing has the
// same letter everywhere (TestLettersAreTheSameEverywhere). What isn't here
// goes by its first word: see byWord.
var usual = map[string]string{
	"tunnel logs": "l", "open folder": "o", "without a backup": "w", "stop after this step": "s",
	"live backup": "v", "roll back": "c", "run now": "n", "shut down": "w",
	"schedule shutdown": "n", "force stop": "f", "end session": "e",
	"clean docker": "o", "deep clean": "e", "limit logs": "i", "measure again": "e",
	"up to": "t", "speed test": "t", "send test": "t", "send": "e", "show limits": "i",
	"show key": "w", "show at login": "w", "hide at login": "i", "use own key": "w", "save key": "v",
	"turn on": "n", "turn on checks": "n", "turn off": "f", "lower priority": "w", "normal priority": "n",
	"keys only": "y", "disable passwords": "w", "skip password": "i", "require password": "e",
	"restore settings": "t", "schedule updates": "t", "unschedule updates": "t", "on": "o", "off": "f",
}

// byWord are the letters of what starts with a word, whatever follows: every
// Restart is r, also of three services.
var byWord = map[string]string{
	"logs": "l", "restart": "r", "update": "u", "stop": "s", "start": "a", "shell": "e",
	"remove": "x", "delete": "x", "discard": "x", "backups": "b", "back": "b", "snooze": "z", "unsnooze": "z",
	"retry": "t", "continue": "n", "cancel": "c", "rebuild": "i", "install": "i", "allow": "y", "make": "v",
	"clean": "c", "clear": "c", "trim": "t", "explore": "e", "schedule": "e", "unschedule": "e",
	"verify": "v", "upload": "o", "restore": "e", "fetch": "f", "unlock": "n",
	"check": "c", "refresh": "f", "block": "c", "reload": "e", "reset": "t", "enable": "n", "disable": "i",
	"set": "e", "sync": "y", "at": "t", "change": "c", "add": "y", "rename": "n",
	"generate": "n", "don't": "w", "warn": "w", "replace": "e", "rotate": "t", "copy": "c", "connect": "n", "recreate": "e", "empty": "y",
}

// openPageKey is the letter of what goes to a page, or to something on one.
const openPageKey = "g"

// kept are letters only what they usually do gets: they're on so many cards
// that anything else there would be taken for it.
const kept = "abglrsuxz"

// taken are the letters that do something else in what's open: Details, moving
// around, closing it, another stretch of time, and the bar.
const taken = detailsKey + "hjkmq" + barKey

// letterOf is the letter a fix would like, or "".
func letterOf(f health.Fix) string {
	name := strings.ToLower(f.Label)
	word, _, _ := strings.Cut(name, " ")
	switch {
	case usual[name] != "":
		return usual[name]
	case strings.HasPrefix(name, "up to "):
		return usual["up to"]
	case f.Leaves():
		return openPageKey
	}
	return byWord[word]
}

// letters gives each fix a letter: its own, or else the first of its name that's
// free, or any that is.
func letters(fixes []health.Fix) []string {
	out := make([]string, len(fixes))
	used := map[string]bool{}
	for _, r := range taken {
		used[string(r)] = true
	}
	options := false
	for i, f := range fixes {
		options = options || f.Special == "config:set" && f.Input == nil || f.Label == "on" || f.Label == "off"
		if k := letterOf(f); k != "" && !used[k] {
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
			// Among the options of a setting there's nothing to take one for.
			if k := string(r); r < unicode.MaxASCII && unicode.IsLetter(r) && !used[k] && (options || !strings.Contains(kept, k)) {
				out[i], used[k] = k, true
				break
			}
		}
	}
	return out
}
