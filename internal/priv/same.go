package priv

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// upgradable, numbered and verbose are the commands that take the most of
// every check, though what they say hardly ever changes. Whether the firewall
// is on is asked more often than the rest: it can be taken down without its
// files changing.
var (
	upgradable, numbered SameFiles
	verbose              = SameFiles{most: 5 * time.Minute}
)

// SameFiles is what a command said, which stays true for as long as the files
// it goes by are the same.
type SameFiles struct {
	mu   sync.Mutex
	key  string
	text string
	at   time.Time
	// good is how long that's believed, and most the longest it ever is,
	// when it isn't sameFor.
	good, most time.Duration
}

const (
	// sameFor is how long it's believed at most, should it go by something
	// else after all.
	sameFor = time.Hour
	// justChanged is how long after a change to a file the command may still
	// be behind it: ufw writes down that it's on before it is. What it says
	// then is believed no longer than that.
	justChanged = 10 * time.Second
)

func (s *SameFiles) Get(files []string, ask func() (string, error)) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Looked at before asking: what changes meanwhile is asked about again.
	key, changed := stateOf(files)
	if key == s.key && time.Since(s.at) < s.good {
		return s.text, nil
	}
	text, err := ask()
	if err != nil {
		return "", err
	}
	s.key, s.text, s.at, s.good = key, text, time.Now(), cmp.Or(s.most, sameFor)
	if time.Since(changed) < justChanged {
		s.good = justChanged
	}
	return text, nil
}

// stateOf tells files apart from what they were: which there are, how big they
// are, and when each was changed. changed is the last of those.
func stateOf(files []string) (key string, changed time.Time) {
	var b strings.Builder
	for _, f := range files {
		if info, err := os.Stat(f); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", f, info.Size(), info.ModTime().UnixNano())
			if info.ModTime().After(changed) {
				changed = info.ModTime()
			}
		}
	}
	return b.String(), changed
}

func globs(patterns ...string) []string {
	var out []string
	for _, p := range patterns {
		list, _ := filepath.Glob(p)
		out = append(out, list...)
	}
	return out
}
