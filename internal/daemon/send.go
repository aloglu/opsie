package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/watch"
)

const (
	unsentFile = "unsent.json"
	// unsentFor is how long a message waits for a target that can't be
	// reached, and unsentMost how many do.
	unsentFor  = 24 * time.Hour
	unsentMost = 50
	// sendWait is how long one target gets.
	sendWait = 20 * time.Second
)

// unsent is a message about something that happened once, like a login, that
// one target hasn't had yet. The checks' alerts don't wait here: they're made
// again from how things are when the target is back.
type unsent struct {
	Target  string         `json:"target"`
	At      time.Time      `json:"at"`
	Message notify.Message `json:"message"`
}

// sender delivers messages, each target on its own: one that fails doesn't
// make the rest hear a message twice.
type sender struct {
	dir  string
	logf func(string, ...any)
	// to is how one target is sent to; tests replace it.
	to func(ctx context.Context, target string, n config.Notify, m notify.Message) error

	mu      sync.Mutex
	waiting []unsent
	loaded  bool
	// sent and errs are how this round went.
	sent bool
	errs []error
}

func newSender(dir string, logf func(string, ...any)) *sender {
	return &sender{dir: dir, logf: logf, to: notify.SendTo}
}

// one delivers m to one target, and says whether it got there.
func (s *sender) one(ctx context.Context, target string, n config.Notify, m notify.Message) bool {
	ctx, cancel := context.WithTimeout(ctx, sendWait)
	defer cancel()
	err := s.to(ctx, target, n, m)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.errs = append(s.errs, err)
		s.logf("couldn't send: %v", err)
		return false
	}
	s.sent = true
	return true
}

// alerts delivers the checks' alerts, to every target at once. What doesn't
// arrive is made again next round.
func (s *sender) alerts(ctx context.Context, n config.Notify, list []watch.Alert) {
	arrived := make([]bool, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			arrived[i] = s.one(ctx, a.Target, n, a.Message)
		}()
	}
	wg.Wait()
	for i, a := range list {
		if arrived[i] {
			a.Sent()
		}
	}
}

// tell sends m to every target. For one that can't be reached, or that older
// messages still wait for, it waits.
func (s *sender) tell(ctx context.Context, n config.Notify, m notify.Message, now time.Time) {
	s.load()
	for _, target := range notify.Targets(n) {
		s.waiting = append(s.waiting, unsent{Target: target, At: now, Message: m})
	}
	s.flush(ctx, n, now)
}

// flush sends what waits, the oldest first. A target that fails is left for
// the next round.
func (s *sender) flush(ctx context.Context, n config.Notify, now time.Time) {
	s.load()
	if len(s.waiting) == 0 {
		return
	}
	left := make([][]unsent, 0, 3)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, target := range notify.Targets(n) {
		var mine []unsent
		for _, u := range s.waiting {
			if u.Target == target && now.Sub(u.At) < unsentFor {
				mine = append(mine, u)
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for len(mine) > 0 && s.one(ctx, target, n, mine[0].Message) {
				mine = mine[1:]
			}
			mu.Lock()
			left = append(left, mine)
			mu.Unlock()
		}()
	}
	wg.Wait()
	s.waiting = nil
	for _, mine := range left {
		s.waiting = append(s.waiting, mine[max(len(mine)-unsentMost, 0):]...)
	}
	path := filepath.Join(s.dir, unsentFile)
	if len(s.waiting) == 0 {
		_ = os.Remove(path)
		return
	}
	saveJSON(path, s.waiting, 0o600)
}

func (s *sender) load() {
	if s.loaded {
		return
	}
	s.loaded = true
	if data, err := os.ReadFile(filepath.Join(s.dir, unsentFile)); err == nil {
		_ = json.Unmarshal(data, &s.waiting)
	}
}

// round says how sending went since it was last asked, for the status.
func (s *sender) round(st *Status, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sent {
		st.LastSent, st.SendError = now, ""
	}
	if len(s.errs) > 0 {
		st.SendError = strings.ReplaceAll(errors.Join(s.errs...).Error(), "\n", "; ")
	}
	s.sent, s.errs = false, nil
}
