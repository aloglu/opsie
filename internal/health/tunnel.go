package health

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// OriginDown reports whether a hostname cloudflared failed to reach is
// still down. Its log only says when requests failed, never that they
// work again, so a failure counts for an hour, unless a visit to the site
// since the last one found it answering. One from while its app was stopped by
// someone, or before the app was started, says nothing.
func OriginDown(o priv.OriginError, t priv.Tunnel, f facts.Facts) bool {
	if o.Recent == 0 || originOff(o, t, f) {
		return false
	}
	for _, s := range f.Sites {
		if s.Host == o.Host && s.Up() && s.At.After(o.Last) {
			return false
		}
	}
	return true
}

// originOff reports whether cloudflared couldn't reach a hostname only because
// what it leads to was off.
func originOff(o priv.OriginError, t priv.Tunnel, f facts.Facts) bool {
	found := false
	for _, r := range t.Routes {
		if !strings.EqualFold(r.Host, o.Host) {
			continue
		}
		c, ok := f.RouteContainer(r)
		if !ok || !f.RouteOff(r) && !(c.State == "running" && o.Last.Before(c.Started)) {
			return false
		}
		found = true
	}
	return found
}

// tunnels checks each Cloudflare Tunnel connector: that it runs, that it's
// connected, and that the apps behind its hostnames answer.
func tunnels(f facts.Facts) []Result {
	if f.TunnelsErr != "" {
		return []Result{{ID: "tunnels", Status: Unknown, Title: "Tunnel", Summary: "unknown", Detail: []string{"cloudflared couldn't be looked for: " + f.TunnelsErr + "."}, Covers: []string{"tunnel:", "site:"}}}
	}
	var out []Result
	for _, t := range f.Tunnels {
		_, backup := pausedNow(f, t.Project)
		r := Result{ID: "tunnel:" + t.Name, Title: "Tunnel", Fixes: TunnelFixes(t)}
		if len(f.Tunnels) > 1 {
			r.Title = "Tunnel " + t.Name
		}
		the := "The tunnel"
		if len(f.Tunnels) > 1 {
			the = r.Title
		}
		r.Over = the + " works again"
		var down []string
		off := false
		for _, o := range t.Origins {
			off = off || o.Recent > 0 && originOff(o, t, f)
			if OriginDown(o, t, f) && !wasPaused(f, t, o.Host, o.Last) {
				down = append(down, o.Host)
			}
		}
		switch {
		case backup && (!t.Running || t.HaveReady && t.Ready == 0):
			r.Status, r.Summary, r.Held = Info, "stopped for its backup", true
			r.Detail = []string{"The sites behind it are unreachable until its backup is done and it's connected again."}
		case !t.Running:
			r.Status, r.Summary = Crit, "stopped"
			r.Says = the + " stopped"
			r.Covers = []string{"site:"} // they aren't visited while it is
			r.Detail = []string{"cloudflared isn't running, so every site behind the tunnel is unreachable from the internet."}
		case t.HaveReady && t.Ready == 0:
			r.Status, r.Summary = Crit, "not connected"
			r.Says = the + " isn't connected"
			r.Detail = []string{"cloudflared runs but has no connection to Cloudflare, so the sites behind it are unreachable. Its log usually says why."}
		case len(down) > 0:
			r.Status = Warn
			r.Summary = down[0] + " is down"
			r.Says, r.Over = r.Summary, down[0]+" is fine again"
			if len(down) > 1 {
				r.Summary = human.Plural(len(down), "site", "sites") + " down"
				r.Says, r.Over = human.Plural(len(down), "site is", "sites are")+" down", "The sites are fine again"
			}
			for _, o := range t.Origins {
				if slices.Contains(down, o.Host) {
					r.Detail = append(r.Detail, fmt.Sprintf("%s: %s (%s in the last hour).", o.Host, o.Error, human.Plural(o.Recent, "failed request", "failed requests")))
				}
			}
		case !t.HaveReady:
			r.Status, r.Summary = Info, "running"
			r.Detail = []string{"cloudflared runs, but its status page didn't answer, so opsie can't tell whether it's connected."}
		default:
			r.Status, r.Summary = OK, human.Plural(t.Ready, "connection", "connections")
			if len(t.Locations) > 0 {
				r.Detail = []string{"Connected to Cloudflare in " + strings.Join(t.Locations, ", ") + "."}
			}
		}
		if r.Status < Warn && !off {
			r.Over = "" // what was wrong says it
		}
		out = append(out, r)
	}
	return out
}

// TunnelFixes are the actions for a tunnel connector.
func TunnelFixes(t priv.Tunnel) []Fix {
	open := Fix{Label: "Open tunnel", Say: "its connections and its sites", Special: "open:network:tunnel:" + t.Name}
	if t.Kind == "service" {
		args := map[string]string{"unit": t.Name}
		return []Fix{open, {Label: "Logs", Special: "logs", Args: args},
			{Label: "Restart", Op: "unit.restart", Args: args, Danger: true, Done: "Restarted the tunnel",
				Confirm: "Restart cloudflared? Every site behind the tunnel drops for a few seconds."}}
	}
	args := map[string]string{"container": t.Name}
	restart := Fix{Label: "Restart", Op: "docker.restart", Args: args, Danger: true, Done: "Restarted the tunnel",
		Confirm: "Restart cloudflared? Every site behind the tunnel drops for a few seconds."}
	if !t.Running {
		restart = Fix{Label: "Start", Op: "docker.start", Args: args, Done: "Started the tunnel"}
	}
	return []Fix{open, {Label: "Logs", Special: "logs", Args: args}, restart}
}

// sitesCheck reports on the public websites: one line for each that's
// down or slow, so a second site failing alerts too, or one line saying
// they're all fine.
func sitesCheck(f facts.Facts, cfg config.Sites) []Result {
	var off []string
	if cfg.Check {
		off = f.SitesOff()
	}
	if len(f.Sites)+len(off) == 0 {
		return nil
	}
	slow := cfg.Slow()
	after := cfg.AlertAfter()
	var out []Result
	var up []string
	for _, s := range f.Sites {
		if slices.Contains(off, s.URL) {
			continue // the visit is from before
		}
		if s.Up() {
			up = append(up, fmt.Sprintf("%s: %d in %s.", s.Host, s.Status, human.Seconds(s.Took)))
		}
		r := Result{ID: "site:" + s.URL, Title: s.Host, Fixes: siteFixes(s)}
		days := 0
		if !s.CertExpires.IsZero() {
			days = int(time.Until(s.CertExpires).Hours() / 24)
		}
		app, backup := "", false
		if s.Bad() {
			app, backup = pausedBehind(f, s)
		}
		switch {
		case backup:
			r.Status, r.Summary, r.Held = Info, "waiting for a backup", true
			r.Detail = []string{s.URL + " doesn't answer as it should while " + app + " is backed up. It counts as a problem if it's still so once that's done."}
		case s.Bad() && s.BadFor() < after:
			// A bad visit is usually a blip, so it's visited again soon
			// and only counts once the trouble has lasted. It's timed
			// rather than counted, since visits come with the checks.
			// Until then it's no news either way.
			r.Status, r.Held = Info, true
			r.Summary = "slow · checking again"
			r.Detail = []string{fmt.Sprintf("It took %s to answer; more than %s counts as slow.", human.Seconds(s.Took), human.Seconds(slow))}
			if !s.Up() {
				r.Summary = "didn't answer · checking again"
				r.Detail = []string{s.URL + " didn't work on the last visit: " + s.Problem() + "."}
			}
			r.Detail = append(r.Detail, "That's often a moment's blip, so opsie visits again every "+human.Duration(sites.Recheck)+" and only counts it as a problem once it's lasted "+human.Duration(after)+".")
		case !s.Up():
			r.Status, r.Summary = Crit, "down"
			r.Says = s.Host + " is down"
			r.Detail = []string{s.URL + " doesn't work for visitors: " + s.Problem() + "."}
		case !s.CertExpires.IsZero() && days < 14:
			r.Status, r.Summary = Warn, "certificate expires in "+human.Plural(max(days, 0), "day", "days")
			r.Says, r.Over = s.Host+"'s certificate runs out in "+human.Plural(max(days, 0), "day", "days"), s.Host+" has a new certificate"
			r.Alike, r.Of = "certificates run out soon", s.Host
			r.Detail = []string{"Visitors get a warning once it runs out. Cloudflare renews its own, so this is usually a site not behind it."}
		case s.Took > slow:
			r.Status, r.Summary = Warn, "slow · "+human.Seconds(s.Took)
			r.Says = s.Host + " is slow"
			r.Alike, r.Of = "sites are slow", s.Host
			r.Detail = []string{fmt.Sprintf("It took %s to answer; more than %s counts as slow.", human.Seconds(s.Took), human.Seconds(slow))}
		default:
			continue
		}
		out = append(out, r)
	}
	if len(out) > 0 && len(off) == 0 {
		return out
	}
	// An app that you stopped isn't a problem, and so its site isn't either.
	r := Result{ID: "sites", Status: OK, Title: "Sites", Detail: up}
	var parts []string
	if len(up) > 0 {
		parts = append(parts, human.Plural(len(up), "site answers", "sites answer"))
	}
	if len(off) > 0 {
		parts = append(parts, human.Plural(len(off), "app stopped", "apps stopped"))
	}
	r.Summary = strings.Join(parts, " · ")
	for _, u := range off {
		r.Detail = append(r.Detail, strings.TrimPrefix(u, "https://")+": its app was stopped, so it isn't visited.")
		r.Covers = append(r.Covers, "site:"+u)
	}
	return append(out, r)
}

func siteFixes(s sites.Result) []Fix {
	if s.Route {
		return []Fix{{Label: "Open in Network", Say: "what's behind it", Special: "open:network:route:" + strings.TrimPrefix(s.URL, "https://")}}
	}
	return []Fix{{Label: "Open in Network", Say: "what's behind it", Special: "open:network:site:" + s.URL}}
}

// images says which containers have a newer image waiting. It's news, not
// a problem, so it never alerts.
func images(f facts.Facts) []Result {
	var newer []string
	seen := map[string]bool{}
	for _, c := range f.ImageChecks {
		if c.Newer && !seen[c.Ref] {
			seen[c.Ref] = true
			newer = append(newer, c.Ref)
		}
	}
	if len(newer) == 0 {
		return nil
	}
	return []Result{{ID: "images", Status: Info, Title: "New images", Summary: human.Plural(len(newer), "image", "images"),
		Detail: []string{"Newer versions are out for " + strings.Join(newer, ", ") + ". Update on the app's page installs one; the app restarts for a moment."},
		Fixes:  []Fix{{Label: "Open Services", Say: "every app and service", Special: "tab:services"}}}}
}
