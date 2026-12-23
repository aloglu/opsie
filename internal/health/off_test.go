package health

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// The site of an app that you stopped isn't a problem, as the app itself
// isn't. That of one that ended by itself is, and so is one that doesn't
// answer once its app was started again.
func TestSiteOfAStoppedApp(t *testing.T) {
	now := time.Now()
	set := config.Sites{Check: true, SlowSeconds: 5, AlertAfterMinutes: 2}
	check := func(f facts.Facts) (all []Result, site, tunnel, summary Result) {
		all = Evaluate(Readings{Snap: metrics.Snapshot{Cores: 1}, HaveSnap: true, Facts: f, HaveFacts: true, Thresholds: config.Default().Thresholds, Sites: set})
		site, _ = find(all, "site:https://wiki.example.com")
		tunnel, _ = find(all, "tunnel:cloudflared")
		summary, _ = find(all, "sites")
		return
	}
	f := pausedFacts(now)
	f.Paused = nil
	f.Sites[0].BadSince = now.Add(-10 * time.Minute)
	f.Sites = append(f.Sites, sites.Result{URL: "https://blog.example.com", Host: "blog.example.com", At: now, Status: 200, Route: true})

	// It ended by itself.
	if all, site, tunnel, _ := check(f); site.Status != Crit || tunnel.Status != Warn {
		t.Fatalf("crashed: %+v, %+v in %+v", site, tunnel, all)
	}
	// You stopped it.
	f.Containers[0].Stopped = true
	all, site, tunnel, sum := check(f)
	if crit, warn := Issues(all); crit+warn != 0 || site.ID != "" || tunnel.Status != OK {
		t.Fatalf("stopped: %d problems, %d warnings, %+v, %+v", crit, warn, site, tunnel)
	}
	if sum.Status != OK || sum.Summary != "1 site answers · 1 app stopped" || len(sum.Covers) != 1 || sum.Covers[0] != "site:https://wiki.example.com" {
		t.Errorf("that it's stopped is said as %+v", sum)
	}
	if off := f.SitesOff(); len(off) != 1 || len(sites.Targets(f.Tunnels, off, nil)) != 0 {
		t.Errorf("it's still visited: %v", off)
	}
	// Another that's down is told as always, beside it.
	f.Sites[1].Status, f.Sites[1].BadSince = 502, now.Add(-10*time.Minute)
	if all, _, _, sum := check(f); sum.Summary != "1 app stopped" || len(sum.Covers) != 1 {
		t.Errorf("%+v in %+v", sum, all)
	} else if r, _ := find(all, "site:https://blog.example.com"); r.Status != Crit {
		t.Errorf("another: %+v", r)
	}
	f.Sites = f.Sites[:1]

	// One that didn't start again after its backup wasn't stopped by you.
	f.Paused = []priv.Paused{{Project: "wiki", Since: now.Add(-time.Hour), Err: "port is already allocated"}}
	if _, site, _, _ := check(f); site.Status != Crit {
		t.Errorf("after its backup: %+v", site)
	}
	f.Paused = nil

	// Started again: what failed before that says nothing, and the site gets
	// as long as any to answer.
	f.Containers[0] = priv.Container{Name: "wiki", Project: "wiki", State: "running", Started: now}
	f.Sites[0].BadSince = f.Sites[0].At
	if _, site, tunnel, _ := check(f); site.Status != Info || !site.Held || tunnel.Status != OK {
		t.Errorf("just started: %+v, %+v", site, tunnel)
	}
	f.Tunnels[0].Origins[0].Last = now.Add(4 * time.Minute)
	f.Sites[0].At = now.Add(5 * time.Minute)
	if _, site, tunnel, _ := check(f); site.Status != Crit || tunnel.Status != Warn || !strings.Contains(tunnel.Summary, "down") {
		t.Errorf("still not answering: %+v, %+v", site, tunnel)
	}
}

// The same goes for an app that the tunnel reaches by another name it has on
// their network. Where two share that name, it's off only if neither runs.
func TestSiteOfAStoppedAppByItsAlias(t *testing.T) {
	now := time.Now()
	f := pausedFacts(now)
	f.Paused = nil
	f.Sites[0].BadSince = now.Add(-10 * time.Minute)
	f.Tunnels[0].Routes[0].Service = "http://wiki-proxy:3000"
	status := func() Status {
		r, _ := find(Evaluate(Readings{Snap: metrics.Snapshot{Cores: 1}, HaveSnap: true, Facts: f, HaveFacts: true, Thresholds: config.Default().Thresholds,
			Sites: config.Sites{Check: true, SlowSeconds: 5, AlertAfterMinutes: 2}}), "site:https://wiki.example.com")
		return r.Status
	}
	f.Containers[0].Stopped = true
	if status() != Crit {
		t.Error("nothing leads there, and that it's down isn't told")
	}
	f.Containers[0].Aliases = []string{"wiki-proxy"}
	if status() == Crit || len(f.SitesOff()) != 1 {
		t.Errorf("it's told as down, though its app was stopped: %v", f.SitesOff())
	}
	for _, at := range []int{0, len(f.Containers)} {
		g := f
		g.Containers = slices.Insert(slices.Clone(f.Containers), at, priv.Container{Name: "wiki-2", Project: "wiki", State: "running", Aliases: []string{"wiki-proxy"}})
		if off := g.SitesOff(); len(off) != 0 {
			t.Errorf("one that shares its name runs, and %v is off", off)
		}
	}
}
