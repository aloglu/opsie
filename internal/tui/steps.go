package tui

import (
	"strconv"

	"github.com/aloglu/opsie/internal/health"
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
