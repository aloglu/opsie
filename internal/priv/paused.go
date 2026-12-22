package priv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Paused is an app that was stopped to back it up. It's written down before
// the app is stopped, so that whatever happens to the backup, whoever looks
// next (the background service, or the next helper) starts the app again.
// It's kept for a while after, as what broke meanwhile broke because of it.
type Paused struct {
	Project    string   `json:"project"`
	Containers []string `json:"containers"` // IDs of what ran
	// Since is when it was stopped, and Until when it was started again.
	Since time.Time `json:"since"`
	Until time.Time `json:"until,omitzero"`
	// Partial is the backup being written, which is no use unfinished.
	Partial string `json:"partial,omitempty"`
	// Err is why it couldn't be started again.
	Err string `json:"err,omitempty"`
	// Update is set while it's updated on schedule instead: the background
	// service sees to it, and nothing else starts it.
	Update bool `json:"update,omitempty"`
}

const (
	// pausedSettle is how long an app gets to be itself again.
	pausedSettle = 2 * time.Minute
	// pausedKept is how long a pause that's over is remembered: a tunnel's
	// log says for an hour that it couldn't reach an app.
	pausedKept = 2 * time.Hour
)

// Now reports whether the app is stopped for its backup, or only just back.
func (p Paused) Now(at time.Time) bool {
	return p.Err == "" && (p.Until.IsZero() || at.Sub(p.Until) < pausedSettle)
}

// Covers reports whether something that went wrong at a time did because the
// app was stopped.
func (p Paused) Covers(at time.Time) bool {
	return !at.Before(p.Since.Truncate(time.Second)) && (p.Until.IsZero() || at.Sub(p.Until) < pausedSettle)
}

// stateDir is where root keeps what has to outlive the process; tests put it
// somewhere else.
var stateDir = ServiceDir

func pausedDir() string { return filepath.Join(stateDir, "paused") }

func (p Paused) file() string { return filepath.Join(pausedDir(), p.Project+".json") }

func (p Paused) save() error {
	if err := os.MkdirAll(pausedDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p.file(), data, 0o644)
}

// ReadPaused lists the apps that are stopped for a backup, or were lately.
func ReadPaused() []Paused {
	files, _ := filepath.Glob(filepath.Join(pausedDir(), "*.json"))
	var out []Paused
	for _, f := range files {
		var p Paused
		data, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(data, &p) != nil || !ValidProject(p.Project) || p.file() != f {
			continue
		}
		if !p.Until.IsZero() && time.Since(p.Until) > pausedKept {
			continue
		}
		out = append(out, p)
	}
	return out
}

// resume starts a paused app again and says so in its record.
func (p Paused) resume(start func([]string) error) error {
	err := start(p.Containers)
	if err != nil {
		p.Err = err.Error()
	} else {
		p.Until, p.Err, p.Partial = time.Now(), "", ""
	}
	if serr := p.save(); serr != nil {
		// Better no record than one that has it started again later.
		_ = os.Remove(p.file())
	}
	return err
}

// Updating notes down that an app is being updated on schedule since a time, or
// that it's over, so that what it doesn't answer meanwhile isn't a problem.
func Updating(project string, since time.Time, over bool) error {
	if !ValidProject(project) {
		return fmt.Errorf("%q isn't a project name", project)
	}
	p := Paused{Project: project, Since: since, Update: true}
	if over {
		p.Until = time.Now()
	}
	return p.save()
}

// ResumePaused starts the apps whose backup was cut short, and says which. It
// does nothing while a backup is being made, as those are stopped on purpose.
func ResumePaused(ctx context.Context) (started []string, err error) {
	return resumePaused(func(ids []string) error { return startThere(ctx, ids) })
}

func resumePaused(start func([]string) error) (started []string, err error) {
	// Hardly ever is there one, and then nothing needs the lock.
	if !slices.ContainsFunc(ReadPaused(), func(p Paused) bool { return p.Until.IsZero() && !p.Update }) {
		return nil, nil
	}
	if !backupMu.TryLock() {
		return nil, nil
	}
	defer backupMu.Unlock()
	unlock, ok, err := lockFile(backupLock())
	if !ok || err != nil {
		return nil, err
	}
	defer unlock()
	var errs []error
	for _, p := range ReadPaused() {
		if !p.Until.IsZero() || p.Update {
			continue
		}
		if p.Partial != "" && strings.HasSuffix(p.Partial, ".partial") {
			_ = os.Remove(p.Partial)
		}
		if err := p.resume(start); err != nil {
			errs = append(errs, fmt.Errorf("%s didn't start again after its backup was cut short: %w", p.Project, err))
			continue
		}
		started = append(started, p.Project)
	}
	return started, errors.Join(errs...)
}

// startThere starts the containers that are still there: one that was removed
// or made again since isn't this backup's to start.
func startThere(ctx context.Context, ids []string) error {
	all, err := output(ctx, "docker", "ps", "-aq", "--no-trunc")
	if err != nil {
		return err
	}
	there := strings.Fields(all)
	return startAgain(slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !slices.Contains(there, id) }))
}

// --- one backup at a time ---

var backupMu sync.Mutex

func backupLock() string { return filepath.Join(stateDir, "backup.lock") }

// lockBackups waits until no other backup, restore or removal goes on, in
// this process or in another: the dashboard's helper, the background service
// and the MCP server can each make one.
func lockBackups(ctx context.Context) (unlock func(), err error) {
	said := false
	wait := func() error {
		if say := progressOf(ctx); say != nil && !said {
			say("Waiting for another backup to finish")
		}
		said = true
		select {
		case <-ctx.Done():
			return errors.New("another backup is still going")
		case <-time.After(500 * time.Millisecond):
			return nil
		}
	}
	for !backupMu.TryLock() {
		if err := wait(); err != nil {
			return nil, err
		}
	}
	for {
		release, ok, err := lockFile(backupLock())
		if err != nil {
			backupMu.Unlock()
			return nil, err
		}
		if ok {
			return func() { release(); backupMu.Unlock() }, nil
		}
		if err := wait(); err != nil {
			backupMu.Unlock()
			return nil, err
		}
	}
}

// lockFile takes the lock on a file, which goes when its holder does, however
// it ends. ok is false when another process has it.
func lockFile(path string) (unlock func(), ok bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() { f.Close() }, true, nil
}
