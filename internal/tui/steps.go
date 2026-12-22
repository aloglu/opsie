package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// Updating an app is several things one after the other: back it up,
// download the new images, start it again, and see that it came up.

// withBackup marks an update that backs the app up first. It's opsie's
// own and never reaches the helper.
const withBackup = "backup-first"

// isUpdate reports whether an action brings an app up to date.
func isUpdate(f health.Fix) bool {
	return f.Op == "compose.update" && (f.Args["mode"] == "pull" || f.Args["mode"] == "build")
}

// updateMeans is what an update means for the app.
func (m *Model) updateMeans(f health.Fix) string {
	who := f.Args["project"]
	if routes := m.routesTo(who, ""); len(routes) > 0 {
		who = routes[0].Host
	}
	means := who + " is offline for a moment when it starts again."
	if f.Args[withBackup] != "" {
		means = who + " is offline while it's copied, and for a moment when it starts again."
	}
	means += " If a step fails, opsie stops there and shows why."
	if f.Confirm != "" {
		means += " " + f.Confirm
	}
	return means
}

// byHand is the same thing typed at a prompt, or nil.
func (m *Model) byHand(f health.Fix) []string {
	if !isUpdate(f) {
		return nil
	}
	dir := m.projectDir(f.Args["project"])
	if dir == "" {
		return nil
	}
	if f.Args["mode"] == "build" {
		return []string{"cd " + tildePath(dir), "docker compose build --pull", "docker compose up -d"}
	}
	return []string{"cd " + tildePath(dir), "docker compose pull", "docker compose up -d"}
}

// otherWay is the second way to go ahead with an action, if it has one: an
// update without a backup first.
func (m *Model) otherWay(f health.Fix) (health.Fix, bool) {
	if f.Args[withBackup] == "" {
		return f, false
	}
	args := map[string]string{}
	for k, v := range f.Args {
		if k != withBackup {
			args[k] = v
		}
	}
	f.Args = args
	return f, true
}

// backupArgs are what the helper needs to back an app up.
func (m *Model) backupArgs(project, stop string) map[string]string {
	cfg := m.env.Config.Backup
	return map[string]string{"project": project, "dir": m.backupDir(), "keep": strconv.Itoa(cfg.Keep),
		"recipient": cfg.EncryptTo, "stop": stop, "version": m.env.Version}
}

// waitUp waits for the services that were running to be running again,
// and healthy when they have a health check.
func waitUp(ctx context.Context, admin priv.Caller, project string, up map[string]bool, say func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	last := ""
	for {
		var list []priv.Container
		if err := admin.Call(ctx, "docker.list", nil, &list); err != nil {
			if last == "" || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("it's done, but opsie couldn't check on it: %w", err)
			}
		} else {
			last = notUp(list, project, up)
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
			return errors.New("it's done, but " + last + ". Its log usually says why")
		case <-time.After(2 * time.Second):
		}
	}
}

// notUp says which of the services that should be up isn't, or "".
func notUp(list []priv.Container, project string, up map[string]bool) string {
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
