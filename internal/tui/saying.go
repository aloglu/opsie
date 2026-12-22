package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// An action has one title, "Update photos", from which follows what it's
// called while it's done, "Updating photos", and after, "Updated photos" or
// "Couldn't update photos".

// verbs are how what actions start with is said while it's done, and after.
// Nothing an action starts with may be missing (TestEveryActionCanBeSaid).
var verbs = map[string][2]string{
	"add": {"Adding", "Added"}, "allow": {"Allowing", "Allowed"}, "back": {"Backing", "Backed"}, "block": {"Blocking", "Blocked"},
	"cancel": {"Cancelling", "Cancelled"}, "check": {"Checking", "Checked"}, "clean": {"Cleaning", "Cleaned"}, "clear": {"Clearing", "Cleared"}, "connect": {"Connecting", "Connected"},
	"copy": {"Copying", "Copied"}, "delete": {"Deleting", "Deleted"}, "empty": {"Emptying", "Emptied"}, "end": {"Ending", "Ended"},
	"fetch": {"Fetching", "Fetched"}, "free": {"Freeing", "Freed"}, "give": {"Giving", "Gave"}, "install": {"Installing", "Installed"},
	"keep": {"Keeping", "Kept"}, "limit": {"Limiting", "Limited"}, "lower": {"Lowering", "Lowered"}, "make": {"Making", "Made"},
	"pack": {"Packing", "Packed"}, "raise": {"Raising", "Raised"}, "rebuild": {"Rebuilding", "Rebuilt"}, "recreate": {"Recreating", "Recreated"},
	"reload": {"Reloading", "Reloaded"}, "remove": {"Removing", "Removed"}, "require": {"Requiring", "Required"}, "reset": {"Resetting", "Reset"},
	"restart": {"Restarting", "Restarted"}, "restore": {"Restoring", "Restored"}, "roll": {"Rolling", "Rolled"}, "run": {"Running", "Ran"},
	"schedule": {"Scheduling", "Scheduled"}, "send": {"Sending", "Sent"}, "set": {"Setting", "Set"}, "shut": {"Shutting", "Shut"},
	"start": {"Starting", "Started"}, "stop": {"Stopping", "Stopped"}, "sync": {"Syncing", "Synced"}, "trim": {"Trimming", "Trimmed"},
	"turn": {"Turning", "Turned"}, "update": {"Updating", "Updated"}, "verify": {"Verifying", "Verified"},
}

// before a verb, these say how it's done.
var adverbs = map[string]bool{"force": true, "deep": true}

// said is a title with its verb in another form, 0 while it's done and 1
// after, or as it is if it has none that's known.
func said(title string, form int) (string, bool) {
	first, rest, _ := strings.Cut(title, " ")
	how := ""
	if adverbs[strings.ToLower(first)] {
		how = first + "-"
		first, rest, _ = strings.Cut(rest, " ")
	}
	v, ok := verbs[strings.ToLower(first)]
	if !ok {
		return title, false
	}
	out := v[form]
	if how != "" {
		out = how + strings.ToLower(out)
	}
	return strings.TrimSpace(out + " " + rest), true
}

// doing is a title while it's done.
func doing(title string) string {
	if s, ok := said(title, 0); ok {
		return s
	}
	return title + "…"
}

// did is a title once it's done.
func did(title string) string {
	if s, ok := said(title, 1); ok {
		return s
	}
	return title + ": done"
}

// couldNot is a title when it failed.
func couldNot(title string) string {
	if _, ok := said(title, 0); ok {
		return "Couldn't " + lowerFirst(title)
	}
	return title + ": failed"
}

func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToLower(r)) + s[n:]
}

// clock is how long something takes, as a clock says it.
func clock(d time.Duration) string {
	s := int(max(d, 0).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// inWords is a small number as a word.
func inWords(n int) string {
	if words := []string{"no", "one", "two", "three", "four", "five", "six"}; n >= 0 && n < len(words) {
		return words[n]
	}
	return fmt.Sprint(n)
}
