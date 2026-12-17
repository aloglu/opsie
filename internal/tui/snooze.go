package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/health"
)

// snoozeFor is how long "Tomorrow" puts a warning off.
const snoozeFor = 24 * time.Hour

// snoozes are the warnings that were put off, by result, and until when.
// Only the dashboard leaves them out; alerts and the checks themselves go
// on as before.
type snoozes map[string]time.Time

func (s snoozes) until(id string) time.Time { return s[id] }

func (m *Model) snoozeFile() string { return filepath.Join(m.env.Paths.State, "snoozed.json") }

func (m *Model) loadSnoozes() {
	m.snooze = snoozes{}
	if data, err := os.ReadFile(m.snoozeFile()); err == nil {
		_ = json.Unmarshal(data, &m.snooze)
	}
	if m.snooze == nil {
		m.snooze = snoozes{}
	}
}

// snoozed reports whether a result is put off. Problems never are: one
// that was put off as a warning is back as soon as it's worse.
func (m *Model) snoozed(r health.Result) bool {
	return r.Status == health.Warn && m.now.Before(m.snooze[r.ID])
}

// setSnooze puts a warning off until at, or brings it back when at is
// zero.
func (m *Model) setSnooze(id string, at time.Time) tea.Cmd {
	next := snoozes{}
	for k, v := range m.snooze {
		if m.now.Before(v) && k != id {
			next[k] = v
		}
	}
	if !at.IsZero() {
		next[id] = at
	}
	data, err := json.Marshal(next)
	if err == nil {
		err = os.MkdirAll(m.env.Paths.State, 0o700)
	}
	if err == nil {
		err = os.WriteFile(m.snoozeFile(), data, 0o600)
	}
	if err != nil {
		return m.setFlash("Couldn't save that: "+err.Error(), flashError, 5*time.Second)
	}
	m.snooze, m.modal = next, nil
	m.lists[tabNow].moved = false
	m.syncLists()
	if at.IsZero() {
		return m.setFlash("It's back on Now", flashOK, 4*time.Second)
	}
	return m.setFlash("Put off until "+at.Local().Format("Mon 15:04")+". Alerts still arrive", flashOK, 5*time.Second)
}

// issues counts what needs looking at, without what was put off.
func (m *Model) issues() (crit, warn int) {
	for _, r := range m.results {
		switch {
		case r.Status == health.Crit:
			crit++
		case r.Status == health.Warn && !m.snoozed(r):
			warn++
		}
	}
	return crit, warn
}
