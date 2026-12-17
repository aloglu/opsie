package tui

import (
	"os"
	"strings"
	"testing"
	"time"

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
