package tui

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/priv"
)

// A launch shows what the last one found at once, says how old it is,
// and drops the note once both steps of the checks are in.
func TestLaunchShowsLastSeen(t *testing.T) {
	m := testModel(t)
	m.facts.At = time.Now().Add(-2 * time.Hour)
	m.facts.Containers = []priv.Container{{Name: "kept-from-last-time", State: "running"}}
	m.facts.Sites = nil
	if cmd := m.saveLastSeen(); cmd != nil {
		cmd()
	}
	if _, err := os.Stat(m.lastSeenFile()); err != nil {
		t.Fatal(err)
	}
	n := testModel(t)
	n.env = m.env
	n.facts, n.haveFacts, n.flash = facts.Facts{}, false, flash{}
	n.loadLastSeen()
	if !n.haveFacts || !n.oldFacts || len(n.facts.Containers) != 1 || n.facts.Containers[0].Name != "kept-from-last-time" {
		t.Fatalf("last seen not shown: have=%v old=%v %v", n.haveFacts, n.oldFacts, n.facts.Containers)
	}
	if !strings.HasPrefix(n.flash.text, "Last seen 2h") {
		t.Fatalf("flash = %q", n.flash.text)
	}
	// The admin helper coming up doesn't talk over it.
	n.Update(adminMsg{})
	if !strings.HasPrefix(n.flash.text, "Last seen") {
		t.Fatalf("flash replaced by %q", n.flash.text)
	}
	n.Update(factsMsg(facts.Facts{At: time.Now()}))
	if !n.oldFacts || !strings.HasPrefix(n.flash.text, "Last seen") {
		t.Fatal("the note went before the second step was in")
	}
	n.checkingOnline = true
	n.Update(onlineMsg(facts.Facts{}))
	if n.oldFacts || n.flash.text != "" {
		t.Fatalf("note still there: %v %q", n.oldFacts, n.flash.text)
	}
}

// A file that isn't what opsie wrote is left alone.
func TestLastSeenIgnoresOtherFiles(t *testing.T) {
	m := testModel(t)
	m.haveFacts, m.facts = false, facts.Facts{}
	os.WriteFile(m.lastSeenFile(), []byte(`{"version":99,"facts":{"At":"2026-01-01T00:00:00Z"}}`), 0o600)
	m.loadLastSeen()
	if m.haveFacts || m.oldFacts {
		t.Fatal("read a file of another version")
	}
}

// The launch after shows what every page showed, not only the checks: what
// containers use, the services, the agents, the backups and the folders.
func TestEveryPageIsRemembered(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.facts.At = time.Now()
	m.agents.limits = map[string]liveLimits{"claude": {at: time.Now(), source: "Anthropic", plan: "max", limits: []agents.Window{{Name: "Week", Used: 12}}}}
	m.agents.reader = nil
	m.saveLastSeen()()
	fresh := New(m.env)
	fresh.loadLastSeen()
	for what, pair := range map[string][2]any{
		"container use": {m.dock.stats, fresh.dock.stats},
		"services":      {len(m.svc.units), len(fresh.svc.units)},
		"agents":        {len(m.agents.list), len(fresh.agents.list)},
		"limits":        {m.agents.limits["claude"].limits, fresh.agents.limits["claude"].limits},
		"clean-up":      {m.clean.c, fresh.clean.c},
		"backups":       {len(m.bk.b.List), len(fresh.bk.b.List)},
		"folders":       {len(m.du), len(fresh.du)},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s: %v became %v", what, pair[0], pair[1])
		}
	}
	// Limits asked for a moment ago aren't asked for again.
	if cmd := fresh.askLimits("claude", "Anthropic", false, nil); cmd != nil {
		t.Error("the limits are asked for at every launch")
	}
	// What's old is never saved over something newer.
	if fresh.saveLastSeen() != nil {
		t.Error("saved what it had only read")
	}
}

// Measuring a folder again leaves the last measurement in sight.
func TestMeasuringKeepsTheLast(t *testing.T) {
	m := testModel(t)
	m.admin = &priv.Client{}
	m.du = map[string]duEntry{"/": {at: time.Now().Add(-time.Hour), u: priv.DirUsage{Path: "/", Size: 5 << 30}}}
	if e := m.du["/"]; e.waiting() {
		t.Fatal("waiting for something it has")
	}
	m.loadDu("/")
	if e := m.du["/"]; e.waiting() || e.u.Size != 5<<30 {
		t.Errorf("%+v", e)
	}
}
