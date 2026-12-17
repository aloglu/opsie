package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/registry"
	"github.com/aloglu/opsie/internal/sites"
)

// What opsie found last time is kept, so the next launch can show it at
// once while the checks run again. It's marked as old until they're done.

// lastSeenVersion changes when what's kept no longer reads back right;
// a file of another version is left unread.
const lastSeenVersion = 1

type lastSeen struct {
	Version int         `json:"version"`
	Facts   facts.Facts `json:"facts"`
}

func (m *Model) lastSeenFile() string { return filepath.Join(m.env.Paths.State, "last-seen.json") }

// loadLastSeen shows what was found last time, until the checks bring
// something newer, and says how old it is.
func (m *Model) loadLastSeen() tea.Cmd {
	data, err := os.ReadFile(m.lastSeenFile())
	if err != nil {
		return nil
	}
	var last lastSeen
	if json.Unmarshal(data, &last) != nil || last.Version != lastSeenVersion || last.Facts.At.IsZero() {
		return nil
	}
	// The sites and registries asked recently aren't asked again until
	// their time is up, the same as when opsie is left running.
	sites.Remember(last.Facts.Sites)
	registry.Remember(last.Facts.ImageChecks)
	if m.haveFacts {
		return nil
	}
	m.facts, m.haveFacts, m.oldFacts = last.Facts, true, true
	m.evaluate()
	if m.flash.text != "" {
		return nil // something more pressing is being said
	}
	cmd := m.setFlash("Last seen "+human.Duration(max(time.Since(last.Facts.At), 0))+" ago, checking again…", flashInfo, time.Minute)
	m.oldFlash = m.flash.id
	return cmd
}

// saveLastSeen keeps what the checks found for the next launch.
func (m *Model) saveLastSeen() tea.Cmd {
	data, err := json.Marshal(lastSeen{Version: lastSeenVersion, Facts: m.facts})
	if err != nil {
		return nil
	}
	dir, path := m.env.Paths.State, m.lastSeenFile()
	return func() tea.Msg {
		if os.MkdirAll(dir, 0o700) != nil {
			return nil
		}
		tmp := path + ".tmp"
		if os.WriteFile(tmp, data, 0o600) == nil {
			_ = os.Rename(tmp, path)
		}
		return nil
	}
}

// freshFacts ends the mark on what was found last time.
func (m *Model) freshFacts() {
	if !m.oldFacts {
		return
	}
	m.oldFacts = false
	if m.flash.id == m.oldFlash {
		m.flash = flash{id: m.flash.id}
	}
}
