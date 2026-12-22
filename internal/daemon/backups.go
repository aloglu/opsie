package daemon

import (
	"context"
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
)

const backupsFile = "backups.json"

// window is how late a missed nightly backup may still start: a server
// that was off at 03:30 catches up when it's back soon after, but doesn't
// stop apps in the middle of the day.
const window = 2 * time.Hour

// nightlyState is what the nightly backups last did, by app.
type nightlyState struct {
	// Day is the last day they ran, like "2026-11-10".
	Day  string             `json:"day"`
	Runs []health.BackupRun `json:"runs"`
}

// ReadBackups reads what the nightly backups last did.
func ReadBackups(dir string) []health.BackupRun {
	var s nightlyState
	if data, err := os.ReadFile(filepath.Join(dir, backupsFile)); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s.Runs
}

// dueDay reports whether the nightly backups should start now, and for which
// day: it's their time of day (including catch-up windows crossing midnight),
// and every days have gone by since the day they last ran.
func dueDay(now time.Time, at, lastDay string, every int) (string, bool) {
	t, err := time.ParseInLocation("15:04", at, now.Location())
	if err != nil {
		return "", false
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if now.Before(start) {
		// Check yesterday's slot in case the catch-up window crosses midnight.
		start = start.AddDate(0, 0, -1)
	}
	if now.Before(start) || now.Sub(start) >= window {
		return "", false
	}
	slotDay := start.Format("2006-01-02")
	if lastDay == slotDay {
		return "", false
	}
	if last, err := time.ParseInLocation("2006-01-02", lastDay, now.Location()); err == nil && every > 1 {
		slot := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, now.Location())
		// Whole days, however long a day with a clock change in it is.
		if int(slot.Sub(last).Hours()/24+0.5) < every {
			return "", false
		}
	}
	return slotDay, true
}

// BackupsDir is where backups go for account, by the settings.
func BackupsDir(cfg config.Config, account string, dev bool) string {
	home := "/root"
	if u, err := user.Lookup(account); err == nil {
		home = u.HomeDir
	}
	if d := strings.TrimSpace(cfg.Backup.Dir); d != "" {
		return config.Expand(d, home)
	}
	name := "opsie-backups"
	if dev {
		name = "opsie-dev-backups"
	}
	return filepath.Join(home, name)
}

// nightly runs the nightly backups when they're due, until ctx ends.
type nightly struct {
	opt  Options
	call func(ctx context.Context, op string, args map[string]string, out any) error
	logf func(string, ...any)
	// resumeErr is why an app couldn't be started again, as last said.
	resumeErr string
	// updates come after the backups, so that no two of them are about the
	// same app at once.
	updates *updates
}

func (n *nightly) loop(ctx context.Context) {
	n.resume(ctx)
	n.updates.resume(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		n.resume(ctx)
		cfg, err := config.Load(n.opt.ConfigPath)
		if err != nil {
			continue
		}
		n.step(ctx, cfg, time.Now())
		if ctx.Err() == nil {
			n.updates.step(ctx, cfg, time.Now())
		}
	}
}

// step makes the backups if it's their time.
func (n *nightly) step(ctx context.Context, cfg config.Config, now time.Time) {
	if len(cfg.Backup.Nightly) == 0 {
		return
	}
	path := filepath.Join(n.opt.StateDir, backupsFile)
	var s nightlyState
	readJSON(path, &s)
	slotDay, ok := dueDay(now, cfg.Backup.At, s.Day, cfg.Backup.EveryDays)
	if !ok {
		return
	}
	s.Day = slotDay
	saveJSON(path, s, 0o644) // once a day, even if one fails midway
	for _, app := range cfg.Backup.Nightly {
		if ctx.Err() != nil {
			return
		}
		run := n.backup(ctx, cfg, app)
		if ctx.Err() != nil && !run.OK {
			return
		}
		n.logf("nightly backup of %s: ok=%v %s", app, run.OK, run.Err)
		kept := []health.BackupRun{run}
		for _, r := range s.Runs {
			if r.Project != app {
				kept = append(kept, r)
			}
		}
		s.Runs = kept
		saveJSON(path, s, 0o644)
	}
}

// resume starts the apps that a backup which was cut short left stopped, as
// when the server restarted during one, whoever made it.
func (n *nightly) resume(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	started, err := priv.ResumePaused(ctx)
	for _, app := range started {
		n.logf("started %s again: its backup was cut short", app)
	}
	said := ""
	if err != nil {
		said = err.Error()
	}
	if said != n.resumeErr && said != "" {
		n.logf("%s", said) // once, not every time it's tried
	}
	n.resumeErr = said
}

func (n *nightly) backup(ctx context.Context, cfg config.Config, app string) health.BackupRun {
	run := health.BackupRun{Project: app, At: time.Now()}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Hour)
	defer cancel()
	dir := BackupsDir(cfg, n.opt.User, n.opt.Dev)
	stop := ""
	if cfg.Backup.Stop {
		stop = "1"
	}
	var info priv.BackupInfo
	err := n.call(ctx, "backup.create", map[string]string{"project": app, "dir": dir, "keep": strconv.Itoa(cfg.Backup.Keep),
		"recipient": cfg.Backup.EncryptTo, "stop": stop, "version": n.opt.Version, "caller": n.opt.User}, &info)
	if err != nil {
		run.Err = err.Error()
		return run
	}
	run.Path, run.Size = info.Path, info.Size
	// Check it right away, with the key if it's on the server.
	var v priv.VerifyResult
	err = n.call(ctx, "backup.verify", map[string]string{"file": info.Path, "dir": dir, "caller": n.opt.User,
		"keyfile": filepath.Join(filepath.Dir(n.opt.ConfigPath), "backup-key.txt")}, &v)
	if err != nil {
		run.Err = "made, but the check failed: " + err.Error()
		return run
	}
	run.OK, run.Opened, run.Files = true, v.Opened, v.Files
	if offsite.Configured(cfg.Backup) {
		if err := offsite.CopyWithSidecar(ctx, cfg.Backup, info.Path, n.opt.User); err != nil {
			run.CopyErr = err.Error()
		} else {
			run.Copied = true
		}
	}
	return run
}
