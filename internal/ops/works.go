package ops

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// Seeing that something works after it was started: the dashboard does it at
// the end of what you do, and the background service after a scheduled update.
// Each says what it sees while it waits.

// How long something gets to work while someone looks on.
const (
	UpWithin      = 2 * time.Minute
	AnswersWithin = time.Minute
)

// lookEvery is how long it waits before it looks again; tests don't.
var lookEvery = 2 * time.Second

// NotUpError is that something didn't come up.
type NotUpError struct {
	What string // like "web-1 is unhealthy"
}

func (e NotUpError) Error() string { return "it's done, but " + e.What + ". Its log usually says why" }

// WaitUp waits for the services that were running to be running again,
// and healthy when they have a health check.
func WaitUp(ctx context.Context, admin priv.Caller, project string, up map[string]bool, within time.Duration, say func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	last := ""
	for {
		var list []priv.Container
		if err := admin.Call(ctx, "docker.list", nil, &list); err != nil {
			if last == "" || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("it's done, but opsie couldn't check on it: %w", err)
			}
		} else {
			last = NotUp(list, project, up)
			if last == "" {
				for _, c := range list {
					if c.Project == project && up[c.Service] {
						say(c.Name + " is " + cmp.Or(c.Health, c.State))
					}
				}
				return nil
			}
			say(last)
		}
		select {
		case <-ctx.Done():
			return NotUpError{last}
		case <-time.After(lookEvery):
		}
	}
}

// NotUp says which of the services that should be up isn't, or "".
func NotUp(list []priv.Container, project string, up map[string]bool) string {
	for _, service := range slices.Sorted(maps.Keys(up)) {
		found := false
		for _, c := range list {
			if c.Project != project || c.Service != service {
				continue
			}
			found = true
			switch {
			case c.State != "running":
				return c.Name + " isn't running"
			case c.Health != "" && c.Health != "healthy":
				return c.Name + " is " + c.Health
			}
		}
		if !found {
			return service + " has no container"
		}
	}
	return ""
}

// WaitContainer waits for a container to be running, and healthy when it
// has a check.
func WaitContainer(ctx context.Context, admin priv.Caller, name string, say func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, UpWithin)
	defer cancel()
	last := name + " didn't start"
	for {
		var list []priv.Container
		if err := admin.Call(ctx, "docker.list", nil, &list); err == nil {
			last = name + " has no container"
			for _, c := range list {
				if c.Name != name {
					continue
				}
				switch {
				case c.State != "running":
					last = name + " isn't running"
				case c.Health != "" && c.Health != "healthy":
					last = name + " is " + c.Health
				default:
					say(name + " is " + cmp.Or(c.Health, "running"))
					return nil
				}
			}
			say(last)
		}
		select {
		case <-ctx.Done():
			return errors.New(last + ". Its log usually says why")
		case <-time.After(lookEvery):
		}
	}
}

// WaitTunnel waits for a tunnel connector to be connected to Cloudflare,
// and says on how many connections.
func WaitTunnel(ctx context.Context, admin priv.Caller, name string, say func(string)) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for {
		var list []priv.Tunnel
		if err := admin.Call(ctx, "tunnel.status", nil, &list); err == nil {
			for _, t := range list {
				if t.Name != name {
					continue
				}
				if !t.HaveReady {
					// Its status page isn't open: running is all there is to see.
					return 0, nil
				}
				if t.Ready > 0 {
					say(name + " has " + human.Plural(t.Ready, "connection", "connections") + " to Cloudflare")
					return t.Ready, nil
				}
				say(name + " isn't connected to Cloudflare yet")
			}
		}
		select {
		case <-ctx.Done():
			return 0, errors.New("it's running, but the tunnel didn't connect to Cloudflare")
		case <-time.After(lookEvery):
		}
	}
}

// WaitSites visits each address until they all answer, or the time is
// up, and says how many did and what's wrong with the rest.
func WaitSites(ctx context.Context, urls []string, within time.Duration, say func(string)) (ok int, bad []string, err error) {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	targets := make([]sites.Target, len(urls))
	for i, u := range urls {
		targets[i] = sites.Target{URL: u, Route: true}
	}
	for first := true; ; first = false {
		results := sites.Check(ctx, targets, sites.Options{})
		if ctx.Err() != nil && !first {
			return ok, bad, nil // cut short: what the last whole round found stands
		}
		ok, bad = 0, nil
		for _, r := range results {
			if r.Up() {
				ok++
			} else {
				bad = append(bad, r.Host+" ("+r.Problem()+")")
			}
		}
		if len(bad) == 0 {
			if len(urls) == 1 {
				say(results[0].Host + " answers")
			} else {
				say(fmt.Sprintf("all %d sites answer", ok))
			}
			return ok, nil, nil
		}
		say("no answer yet: " + strings.Join(bad, ", "))
		select {
		case <-ctx.Done():
			return ok, bad, nil
		case <-time.After(lookEvery):
		}
	}
}
