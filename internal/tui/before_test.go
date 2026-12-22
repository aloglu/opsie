package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/past"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/watch"
)

// before are the lines of what changed before something, and the names of
// what they open.
func before(d detail) (lines, opens []string) {
	i := slices.IndexFunc(d.body.facts, func(f design.Fact) bool { return f.Name == beforeThis })
	if i < 0 {
		return nil, nil
	}
	for j, f := range d.body.facts[i:] {
		if j > 0 && f.Name != "" {
			break
		}
		lines, opens = append(lines, ansi.Strip(f.Value)), append(opens, f.ID)
	}
	return lines, opens
}

// What went wrong says what changed in the hour before: what was done to the
// same thing first, then the latest.
func TestWhatChangedBefore(t *testing.T) {
	m := testModel(t)
	m.now = time.Now()
	start := m.now.Add(-30 * time.Minute)
	m.results = []health.Result{{ID: "ctr:web", Status: health.Crit, Title: "web", Summary: "unhealthy"}}
	m.history = []watch.Event{
		{At: start.Add(10 * time.Minute), ID: "ctr:web", Kind: "still"},
		{At: start, ID: "ctr:web", Kind: "problem", Status: health.Crit},
		{At: start.Add(-2 * time.Hour), ID: "ctr:web", Kind: "recovered"},
		{At: start.Add(-3 * time.Hour), ID: "ctr:web", Kind: "problem"},
	}
	if at := m.began("ctr:web"); !at.Equal(start) {
		t.Fatalf("it began at %v, not %v", at, start)
	}

	// An AI agent's update of its app, over MCP.
	logged(t, m, audit.Entry{Time: start.Add(-6 * time.Minute), Action: "compose.update", Args: map[string]string{"project": "site", "mode": "pull"}, Result: "requested"})
	logged(t, m, audit.Entry{Time: start.Add(-4 * time.Minute), Action: "compose.update", Args: map[string]string{"project": "site", "mode": "pull"}})
	logged(t, m, audit.Entry{Time: start.Add(-2 * time.Minute), Action: "docker.restart", Args: map[string]string{"container": "worker"}})
	logged(t, m, audit.Entry{Time: start.Add(-time.Minute), Action: "apt.update"})                                                     // changes nothing
	logged(t, m, audit.Entry{Time: start.Add(5 * time.Minute), Action: "docker.restart", Args: map[string]string{"container": "web"}}) // after it
	logged(t, m, audit.Entry{Time: start.Add(-2 * time.Hour), Action: "docker.stop", Args: map[string]string{"container": "web"}})     // long before
	m.past.installs = []past.Install{{At: start.Add(-20 * time.Minute), End: start.Add(-19 * time.Minute), Updated: []string{"libc6"}}}

	want := []string{"Updated site · 4m earlier", "Restarted worker · 2m earlier", "Updated libc6 · 19m earlier"}
	for _, key := range []string{"result:ctr:web", "ctr:web", "proj:site"} {
		if got, _ := before(m.detailFor(key)); !slices.Equal(got, want) {
			t.Errorf("%s says\n%q, not\n%q", key, got, want)
		}
		// The card has the first, and Details says there's more.
		m.modal = &modal{key: key}
		o := m.opened(m.modal)
		if got, _ := before(o.detail); !o.brief || !slices.Equal(got, want[:1]) {
			t.Errorf("the card of %s says %q", key, got)
		}
	}
	m.modal = nil

	// A site is of the app behind it.
	const url = "site:https://site.example.com"
	m.results = []health.Result{{ID: url, Status: health.Crit, Title: "site.example.com"}}
	m.history = []watch.Event{{At: start, ID: url, Kind: "problem"}}
	for _, key := range []string{"result:" + url, url} {
		if got, _ := before(m.detailFor(key)); !slices.Equal(got, want) {
			t.Errorf("%s says\n%q, not\n%q", key, got, want)
		}
	}

	// What's fine has nothing before it.
	m.results = nil
	if got, _ := before(m.detailFor("ctr:web")); got != nil {
		t.Errorf("it's fine, and says %q", got)
	}
}

// What's only a finding, such as updates that wait, has nothing to do with
// what changed before it.
func TestFindingsHaveNothingBefore(t *testing.T) {
	m := testModel(t)
	at := time.Now().Add(-time.Hour)
	logged(t, m, audit.Entry{Time: at.Add(-time.Minute), Action: "docker.restart", Args: map[string]string{"container": "worker"}})
	for _, id := range []string{"updates", "backups", "nobackup", "images", "spend"} {
		m.results = []health.Result{{ID: id, Status: health.Warn, Title: id}}
		m.history = []watch.Event{{At: at, ID: id, Kind: "problem"}}
		if got, _ := before(m.detailFor("result:" + id)); got != nil {
			t.Errorf("%s says %q", id, got)
		}
	}
}

// Without the background checks, a container that stopped says itself when.
// It can stop while the server goes down.
func TestBeforeAStoppedContainer(t *testing.T) {
	m := testModel(t)
	stopped := time.Now().Add(-3 * time.Hour)
	m.history = nil
	m.past.boots = []past.Boot{{At: stopped.Add(-240 * time.Hour)}, {At: stopped.Add(5 * time.Minute), Off: 4 * time.Minute}}
	i := slices.IndexFunc(m.facts.Containers, func(c priv.Container) bool { return c.Name == "worker" })
	m.facts.Containers[i].Finished = stopped
	m.results = []health.Result{{ID: "ctr:worker", Status: health.Warn, Title: "worker"}}
	lines, opens := before(m.detailFor("result:ctr:worker"))
	if !slices.Equal(lines, []string{"The server was off for 4m · at the same time"}) || !slices.Equal(opens, []string{"events"}) {
		t.Errorf("it says %q, which opens %q", lines, opens)
	}
}

// An action from here opens with its steps. One that only talked to
// something else, like a test alert, isn't there.
func TestBeforeOpensTheAction(t *testing.T) {
	m, _ := jobModel(t)
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	finishJob(t, m)
	j := m.jobs[len(m.jobs)-1]
	m.jobs = nil // as after opening opsie again
	m.loadRuns()
	quiet := m.runs[len(m.runs)-1]
	quiet.ID, quiet.Done, quiet.Started, quiet.Ended = 7, "Sent a test alert", quiet.Started.Add(-20*time.Minute), quiet.Ended.Add(-19*time.Minute)
	m.runs = append(m.runs, quiet)

	m.now = time.Now()
	for i := range m.facts.Containers {
		m.facts.Containers[i].Finished = time.Time{}
	}
	m.results = []health.Result{{ID: "ctr:worker", Status: health.Crit, Title: "worker"}}
	m.history = []watch.Event{{At: j.ended.Add(30 * time.Second), ID: "ctr:worker", Kind: "problem"}}
	lines, opens := before(m.detailFor("ctr:worker"))
	if !slices.Equal(opens, []string{runKey(j.id)}) || !strings.HasPrefix(lines[0], "Restarted worker · just before") {
		t.Errorf("it says %q, which opens %q", lines, opens)
	}
}
