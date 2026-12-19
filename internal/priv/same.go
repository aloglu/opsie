package priv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// upgradable and numbered are the two commands that take the most of every
// check, though what they say hardly ever changes.
var upgradable, numbered sameFiles

// sameFiles is what a command said, which stays true for as long as the files
// it goes by are the same.
type sameFiles struct {
	mu   sync.Mutex
	key  string
	text string
	at   time.Time
}

// sameFor is how long it's believed at most, should it go by something else
// after all.
const sameFor = time.Hour

func (s *sameFiles) get(files []string, ask func() (string, error)) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Looked at before asking: what changes meanwhile is asked about again.
	key := stateOf(files)
	if key == s.key && time.Since(s.at) < sameFor {
		return s.text, nil
	}
	text, err := ask()
	if err != nil {
		return "", err
	}
	s.key, s.text, s.at = key, text, time.Now()
	return text, nil
}

// stateOf tells files apart from what they were: which there are, how big they
// are, and when each was changed.
func stateOf(files []string) string {
	var b strings.Builder
	for _, f := range files {
		if info, err := os.Stat(f); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", f, info.Size(), info.ModTime().UnixNano())
		}
	}
	return b.String()
}

func globs(patterns ...string) []string {
	var out []string
	for _, p := range patterns {
		list, _ := filepath.Glob(p)
		out = append(out, list...)
	}
	return out
}
