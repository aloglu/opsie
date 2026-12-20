package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/systemd"
)

// What opsie found last time is kept, so the next launch can show it at
// once while the checks run again. It's marked as old until they're done.

// lastSeenVersion changes when what's kept no longer reads back right;
// a file of another version is left unread.
const lastSeenVersion = 2

type lastSeen struct {
	Version int         `json:"version"`
	Facts   facts.Facts `json:"facts"`
	// The rest is what the pages showed besides.
	Stats     map[string]priv.Stats  `json:"stats"`
	DiskUsage []priv.DiskUsage       `json:"disk_usage"`
	Unused    []priv.UnusedImage     `json:"unused"`
	Units     []systemd.Unit         `json:"units"`
	Timers    []systemd.Timer        `json:"timers"`
	Cron      priv.CronTable         `json:"cron"`
	Agents    []agents.Agent         `json:"agents"`
	Limits    map[string]keptLimits  `json:"limits"`
	Backups   readAt[priv.Backups]   `json:"backups"`
	Clean     readAt[priv.Cleanable] `json:"clean"`
	Folders   map[string]keptFolder  `json:"folders"`
}

// readAt is something with the time it was read.
type readAt[T any] struct {
	At time.Time `json:"at"`
	Is T         `json:"is"`
}

type keptFolder = readAt[priv.DirUsage]

// keptLimits are an agent's plan limits. Kept, they aren't asked for again
// at every launch.
type keptLimits struct {
	At      time.Time       `json:"at"`
	Limits  []agents.Window `json:"limits"`
	Plan    string          `json:"plan"`
	Version string          `json:"version"`
	Source  string          `json:"source"`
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
	m.recall(last)
	m.evaluate()
	if m.flash.text != "" {
		return nil // something more pressing is being said
	}
	cmd := m.setFlash("Last seen "+human.Duration(max(time.Since(last.Facts.At), 0))+" ago, checking again…", flashInfo, time.Minute)
	m.oldFlash = m.flash.id
	return cmd
}

// recall fills the pages with what they showed last time. Each is read
// again as usual; until then this stands.
func (m *Model) recall(last lastSeen) {
	m.dock.stats, m.dock.df, m.dock.unused = last.Stats, last.DiskUsage, last.Unused
	if len(last.Units) > 0 {
		m.svc.units, m.svc.timers, m.svc.loaded = last.Units, last.Timers, true
	}
	m.cron.tab = last.Cron
	m.agents.list = last.Agents
	m.agents.limits = map[string]liveLimits{}
	for id, l := range last.Limits {
		m.agents.limits[id] = liveLimits{limits: l.Limits, plan: l.Plan, version: l.Version, source: l.Source, at: l.At}
	}
	if !last.Backups.At.IsZero() {
		m.bk = backupsState{at: last.Backups.At, b: last.Backups.Is}
	}
	if !last.Clean.At.IsZero() {
		m.clean = cleanState{at: last.Clean.At, c: last.Clean.Is}
	}
	m.du = map[string]duEntry{}
	for path, f := range last.Folders {
		m.du[path] = duEntry{at: f.At, u: f.Is}
	}
}

// lastSeen is what's known now.
func (m *Model) lastSeen() lastSeen {
	l := lastSeen{Version: lastSeenVersion, Facts: m.facts,
		Stats: m.dock.stats, DiskUsage: m.dock.df, Unused: m.dock.unused,
		Units: m.svc.units, Timers: m.svc.timers, Cron: m.cron.tab,
		Agents: m.agents.list, Limits: map[string]keptLimits{}, Folders: map[string]keptFolder{}}
	for id, s := range m.agents.limits {
		if s.err == "" {
			l.Limits[id] = keptLimits{s.at, s.limits, s.plan, s.version, s.source}
		}
	}
	if m.bk.err == "" {
		l.Backups = readAt[priv.Backups]{m.bk.at, m.bk.b}
	}
	if m.clean.err == "" {
		l.Clean = readAt[priv.Cleanable]{m.clean.at, m.clean.c}
	}
	for path, e := range m.du {
		if e.err == "" && !e.at.IsZero() {
			l.Folders[path] = keptFolder{e.at, e.u}
		}
	}
	return l
}

// saveLastSeen keeps what the checks found for the next launch.
func (m *Model) saveLastSeen() tea.Cmd {
	if !m.haveFacts || m.oldFacts {
		return nil // nothing newer than what's kept
	}
	data, err := json.Marshal(m.lastSeen())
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
