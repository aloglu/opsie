package health

import "strings"

// Sentence is what's wrong, to be read on its own.
func (r Result) Sentence() string {
	switch {
	case r.Says != "":
		return r.Says
	case r.Summary != "":
		return r.Title + ": " + r.Summary
	}
	return r.Title
}

// Settled is what's said once it isn't so any more.
func (r Result) Settled() string {
	if r.Over != "" {
		return r.Over
	}
	return r.Title + " is fine again"
}

// Offers are what opsie can do about it, by name: not the ones that only lead
// to a page.
func (r Result) Offers() []string {
	var out []string
	for _, f := range r.Fixes {
		page := strings.HasPrefix(f.Special, "open:") || strings.HasPrefix(f.Special, "tab:")
		if !page && f.Label != "" {
			out = append(out, f.Label)
		}
	}
	return out
}
