package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/health"
)

// snoozeFor is how long "Snooze" puts a warning off.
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
// zero: all of them, when it's a row of several that are alike.
func (m *Model) setSnooze(id string, at time.Time) tea.Cmd {
	next := snoozes{}
	for k, v := range m.snooze {
		if m.now.Before(v) {
			next[k] = v
		}
	}
	ids := []string{id}
	if list := m.alikeTo(id); len(list) > 0 {
		ids = nil
		for _, r := range list {
			ids = append(ids, r.ID)
		}
	}
	for _, id := range ids {
		delete(next, id)
		if !at.IsZero() {
			next[id] = at
		}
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
		return m.setFlash("Back on Overview", flashOK, 4*time.Second)
	}
	return m.setFlash("Put off until "+at.Local().Format("Mon 15:04")+". Alerts still arrive", flashOK, 5*time.Second)
}
