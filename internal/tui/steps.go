package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// Updating an app is several things one after the other: back it up,
// download the new images, start it again, and see that it came up.

// withBackup marks an update that backs the app up first. It's opsie's
// own and never reaches the helper.
const withBackup = "backup-first"

// step is one of the things an action does, for saying so beforehand.
type step struct{ name, about string }

// isUpdate reports whether an action brings an app up to date.
func isUpdate(f health.Fix) bool {
	return f.Op == "compose.update" && (f.Args["mode"] == "pull" || f.Args["mode"] == "build")
}

// stepsOf is what an action does, when that's more than one thing, and
// what it means for the app.
func (m *Model) stepsOf(f health.Fix) (steps []step, after string) {
	if !isUpdate(f) {
		return nil, ""
	}
	name := f.Args["project"]
	n := 0
	for _, c := range m.facts.Containers {
		if c.Project == name {
			n++
		}
	}
	backup := f.Args[withBackup] != ""
	if backup {
		about := name + " stops while its data is copied"
		if s := m.appSizes[name]; s.ok {
			about = name + " stops while its " + human.Bytes(s.bytes) + " is copied"
		}
		steps = append(steps, step{"Back up", about})
	}
	if f.Args["mode"] == "build" {
		steps = append(steps, step{"Build", "new images from the app's own files, which can take a while"})
	} else {
		about := "the newest images there are"
		if list := m.newIn(name); len(list) > 0 {
			about = "new images for " + strings.Join(list, ", ")
		}
		steps = append(steps, step{"Download", about})
	}
	steps = append(steps,
		step{"Start again", human.Plural(n, "container", "containers") + ", keeping the volumes"},
		step{"Check", "every container has to come up, and report healthy if it can"})

	who := name
	if routes := m.routesTo(name, ""); len(routes) > 0 {
		who = routes[0].Host
	}
	after = who + " is offline for a moment when it starts again."
	if backup {
		after = who + " is offline while it's copied, and for a moment when it starts again."
	}
	after += " If a step fails, opsie stops there and shows why."
	if f.Confirm != "" {
		after += " " + f.Confirm
	}
	return steps, after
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

// otherWay is the second way to go ahead with an action, if it has one.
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
	f.Label, f.Args = "Without a backup", args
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
func waitUp(ctx context.Context, admin priv.Caller, project string, up map[string]bool) error {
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
				return nil
			}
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
	for service := range up {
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
