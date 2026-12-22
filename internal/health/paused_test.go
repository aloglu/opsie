package health

import (
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// One that was told to stop isn't a problem, whatever code it ends with. One
// that ended by itself with an error is.
func TestStoppedIsNotCrashed(t *testing.T) {
	f := baseFacts()
	f.Containers = []priv.Container{
		{Name: "told", State: "exited", Exit: 137, Stopped: true},
		{Name: "asked", State: "exited", Exit: 143, Stopped: true},
		{Name: "crashed", State: "exited", Exit: 1},
	}
	results := eval(f, metrics.Snapshot{})
	for _, id := range []string{"ctr:told", "ctr:asked"} {
		if r, ok := find(results, id); ok {
			t.Errorf("%s is a problem: %+v", id, r)
		}
	}
	if r, ok := find(results, "ctr:crashed"); !ok || r.Status != Warn {
		t.Errorf("one that crashed isn't: %+v", r)
	}
}

// pausedFacts is an app behind a tunnel, stopped for its backup.
func pausedFacts(at time.Time) facts.Facts {
	f := baseFacts()
	f.At = at
	f.Containers = []priv.Container{{Name: "wiki", Project: "wiki", State: "exited", Exit: 137}, {Name: "cloudflared", Project: "edge", State: "running"}}
	f.Tunnels = []priv.Tunnel{{Name: "cloudflared", Project: "edge", Running: true, HaveReady: true, Ready: 4,
		Routes:  []priv.Route{{Host: "wiki.example.com", Service: "http://wiki:3000"}},
		Origins: []priv.OriginError{{Host: "wiki.example.com", Count: 9, Recent: 9, Last: at.Add(-10 * time.Second), Error: "nothing is listening on the app's port"}}}}
	f.Sites = []sites.Result{{URL: "https://wiki.example.com", Host: "wiki.example.com", At: at.Add(-20 * time.Second), BadSince: at.Add(-50 * time.Second), Status: 502, Route: true}}
	f.Paused = []priv.Paused{{Project: "wiki", Containers: []string{"a"}, Since: at.Add(-time.Minute)}}
	return f
}

// An app that's stopped for its backup isn't a problem, and neither is what
// doesn't answer because of it. It's a problem when it's still so afterwards.
func TestBackupIsNotAProblem(t *testing.T) {
	now := time.Now()
	f := pausedFacts(now)
	results := eval(f, metrics.Snapshot{})
	if crit, warn := Issues(results); crit+warn != 0 {
		t.Errorf("%d problems and %d warnings while it's backed up: %+v", crit, warn, results[0])
	}
	r, ok := find(results, "paused:wiki")
	if !ok || r.Status != Info || r.Summary != "being backed up" {
		t.Errorf("what it's doing isn't said: %+v", r)
	}
	if len(r.Covers) == 0 {
		t.Error("that its container isn't checked would count as it being fine again")
	}
	f.Paused[0].Update = true
	if r, ok := find(eval(f, metrics.Snapshot{}), "paused:wiki"); !ok || r.Status != Info || r.Summary != "being updated" {
		t.Errorf("while it's updated: %+v", r)
	}
	f.Paused[0].Update = false
	site, ok := find(results, "site:https://wiki.example.com")
	if !ok {
		for _, r := range results {
			t.Log(r.ID, r.Status, r.Summary)
		}
		t.Fatal("its site isn't there")
	}
	if site.Status != Info || !site.Held {
		t.Errorf("its site: %+v", site)
	}

	// Started again a while ago, and still nothing.
	f.Paused[0].Until = now.Add(-10 * time.Minute)
	f.Tunnels[0].Origins[0].Last = now
	f.Sites[0].BadSince = now.Add(-10 * time.Minute)
	results = eval(f, metrics.Snapshot{})
	for _, id := range []string{"ctr:wiki", site.ID} {
		if r, ok := find(results, id); !ok || r.Status < Warn {
			t.Errorf("%s long after the backup: %+v; want a problem", id, r)
		}
	}
}

// An app that didn't start again after its backup is one, and can be started.
func TestDidNotStartAfterBackup(t *testing.T) {
	f := pausedFacts(time.Now())
	f.Paused[0].Err = "port is already allocated"
	r, ok := find(eval(f, metrics.Snapshot{}), "paused:wiki")
	if !ok || r.Status != Crit || !hasFix(r, "docker.project", false) {
		t.Errorf("%+v", r)
	}
}

// Docker not answering is one problem, not everything being fine.
func TestDockerDown(t *testing.T) {
	f := baseFacts()
	f.DockerErr = "Cannot connect to the Docker daemon"
	if crit, _ := Issues(eval(f, metrics.Snapshot{})); crit != 0 {
		t.Error("Docker that's off on purpose is a problem")
	}
	f.DockerDown = true
	r, ok := find(eval(f, metrics.Snapshot{}), "docker:down")
	if !ok || r.Status != Crit || !hasFix(r, "unit.restart", true) {
		t.Fatalf("%+v", r)
	}
	covers := map[string]bool{}
	for _, c := range r.Covers {
		covers[c] = true
	}
	if !covers["ctr:"] || !covers["site:"] || !covers["tunnel:"] {
		t.Errorf("it stands in for %v; want the containers, the tunnel and the sites", r.Covers)
	}
}

// A network drive that doesn't answer is told as that.
func TestStuckDisk(t *testing.T) {
	s := metrics.Snapshot{Stuck: []metrics.StuckDisk{{Mount: "/mnt/nas", Device: "nas:/data", FSType: "nfs4", Err: "isn't answering"}}}
	if r, ok := find(eval(baseFacts(), s), "disk:/mnt/nas"); !ok || r.Status != Crit || r.Summary != "isn't answering" {
		t.Errorf("%+v", r)
	}
}

// What couldn't be read is unknown, which isn't the same as fine.
func TestUnreadIsUnknown(t *testing.T) {
	f := baseFacts()
	f.AptErr, f.FailuresErr, f.TunnelsErr = "timed out", "timed out", "timed out"
	results := eval(f, metrics.Snapshot{})
	for _, id := range []string{"updates", "logins", "tunnels"} {
		if r, ok := find(results, id); !ok || r.Status != Unknown {
			t.Errorf("%s: %+v; want unknown", id, r)
		}
	}
}
