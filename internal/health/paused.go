package health

import (
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// While an app is stopped for its backup or a scheduled update, what doesn't
// answer because of it isn't a problem: it's shown as what it is, and alerts
// leave it as it was before. An app that didn't come back is one.

// pausedNow is the pause an app is in, if it is.
func pausedNow(f facts.Facts, project string) (priv.Paused, bool) {
	for _, p := range f.Paused {
		if project != "" && p.Project == project && p.Now(f.At) {
			return p, true
		}
	}
	return priv.Paused{}, false
}

// paused says which apps are stopped for a backup.
func paused(f facts.Facts) []Result {
	var out []Result
	for _, p := range f.Paused {
		if p.Err != "" {
			out = append(out, Result{ID: "paused:" + p.Project, Status: Crit, Title: p.Project, Summary: "didn't start again", Says: p.Project + " didn't start again",
				Detail: []string{"opsie stopped it for a backup or a restore, and Docker couldn't start it again: " + p.Err + ".", "opsie keeps trying."},
				Fixes:  []Fix{{Label: "Start", Op: "docker.project", Args: map[string]string{"project": p.Project, "action": "start"}, Done: "Started " + p.Project}}})
			continue
		}
		if !p.Now(f.At) {
			continue
		}
		r := Result{ID: "paused:" + p.Project, Status: Info, Title: p.Project, Summary: "being backed up",
			Detail: []string{"Stopped since " + p.Since.Local().Format("15:04") + " while it's backed up. It starts again when that's done."}}
		if p.Update {
			r.Summary, r.Detail = "being updated", []string{"Its scheduled update began at " + p.Since.Local().Format("15:04") + "."}
		}
		if !p.Until.IsZero() {
			r.Summary = "starting again"
			r.Detail = []string{"It was started again at " + p.Until.Local().Format("15:04") + "."}
		}
		// What its containers don't show while they're stopped isn't fixed.
		for _, c := range f.Containers {
			if c.Project == p.Project {
				r.Covers = append(r.Covers, "ctr:"+c.Name, "ports:"+c.Name)
			}
		}
		for _, t := range f.Tunnels {
			if t.Project == p.Project {
				r.Covers = append(r.Covers, "tunnel:"+t.Name, "site:")
			}
		}
		out = append(out, r)
	}
	return out
}

// pausedBehind is the app whose backup a site doesn't answer for: the one it
// leads to, or the tunnel's. What's behind a site from the settings isn't
// known, so for those it's any.
func pausedBehind(f facts.Facts, s sites.Result) (string, bool) {
	if !s.Route {
		for _, p := range f.Paused {
			if p.Now(f.At) {
				return p.Project, true
			}
		}
		return "", false
	}
	for _, t := range f.Tunnels {
		for _, r := range t.Routes {
			if "https://"+r.Host+r.Path != s.URL {
				continue
			}
			if p, ok := pausedNow(f, t.Project); ok {
				return p.Project, true
			}
			if c, ok := f.RouteContainer(r); ok {
				if p, ok := pausedNow(f, c.Project); ok {
					return p.Project, true
				}
			}
		}
	}
	return "", false
}

// wasPaused reports whether the app behind a tunnel's hostname was stopped
// for its backup at a time.
func wasPaused(f facts.Facts, t priv.Tunnel, host string, at time.Time) bool {
	for _, r := range t.Routes {
		if !strings.EqualFold(r.Host, host) {
			continue
		}
		c, ok := f.RouteContainer(r)
		if !ok {
			continue
		}
		for _, p := range f.Paused {
			if c.Project != "" && p.Project == c.Project && p.Covers(at) {
				return true
			}
		}
	}
	return false
}
