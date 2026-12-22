package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
)

// host is a server with one app, "photos", whose image can get newer.
type host struct {
	image, version string // what it runs
	next           string // what the registry has
	state, health  string
	// bad are the images that don't work, and full is a disk without room.
	bad  []string
	full bool
	// pull is what goes wrong with the download, and restarts counts up at
	// each look if the app keeps falling over.
	pull     error
	falls    bool
	restarts int
	did      []string
}

func (h *host) Alive() bool { return true }

func (h *host) list() []priv.Container {
	c := priv.Container{Name: "photos-web", Project: "photos", Service: "web", Image: "me/photos:latest", ImageID: h.image, Version: h.version,
		State: h.state, Health: h.health, ConfigFiles: "/home/x/photos/compose.yaml", WorkingDir: "/home/x/photos", Restarts: h.restarts}
	return []priv.Container{c, {Name: "wiki", Project: "wiki", Service: "wiki", State: "running"}}
}

// runs has the app start on an image.
func (h *host) runs(image string) {
	h.image, h.version, h.state, h.health = image, strings.TrimPrefix(image, "sha256:"), "running", "healthy"
	if slices.Contains(h.bad, image) {
		h.health = "unhealthy"
	}
}

func (h *host) Call(_ context.Context, op string, args map[string]string, out any) error {
	switch op {
	case "docker.list":
		if h.falls && h.image != "sha256:1" {
			h.restarts += 3
		}
		*out.(*[]priv.Container) = h.list()
		return nil
	case "docker.preflight":
		*out.(*priv.Preflight) = priv.Preflight{Free: 100 << 30, Images: 1 << 30}
		if h.full {
			*out.(*priv.Preflight) = priv.Preflight{Free: 1 << 30, Images: 1 << 30}
		}
		return nil
	}
	h.did = append(h.did, op)
	switch op {
	case "compose.update":
		if h.pull != nil {
			return h.pull
		}
		h.runs(h.next)
	case "compose.rollback":
		_, id, _ := strings.Cut(args["images"], "=")
		h.runs(id)
	}
	return nil
}

func updatesOn(t *testing.T, h *host) *updates {
	dir := t.TempDir()
	u := &updates{dir: dir, logf: t.Logf, audit: filepath.Join(dir, "audit.log"), admin: h, patience: 10 * time.Millisecond}
	u.look = func(context.Context) facts.Facts {
		return facts.Facts{At: time.Now(), Containers: h.list(), Images: []priv.ImageInfo{{Container: "photos-web", Ref: "me/photos:latest"}, {Container: "wiki", Ref: "wiki:1"}}}
	}
	u.ask = func(_ context.Context, list []priv.ImageInfo) []registry.Check {
		if len(list) != 1 {
			t.Errorf("asks about %+v", list)
		}
		return []registry.Check{{Ref: "me/photos:latest", Container: "photos-web", Remote: h.next, Newer: h.next != h.image}}
	}
	u.answers = func(context.Context, []string) []string { return nil }
	u.backup = func(context.Context, config.Config, string) health.BackupRun {
		h.did = append(h.did, "backup")
		return health.BackupRun{OK: true, Path: "/b/photos.tar.gz"}
	}
	u.note = func(_ string, _ time.Time, over bool) error {
		if over {
			h.did = append(h.did, "over")
		}
		return nil
	}
	return u
}

func night(u *updates, day int) health.UpdateRun {
	cfg := config.Default()
	cfg.Updates.Apps = []string{"photos"}
	u.step(context.Background(), cfg, time.Date(2026, 12, day, 4, 31, 0, 0, time.UTC))
	return u.state().Runs[0]
}

func newHost() *host {
	h := &host{next: "sha256:2"}
	h.runs("sha256:1")
	return h
}

// An app is backed up, updated and seen to work, and one that doesn't work
// goes back. Anything that keeps it from being updated leaves it alone.
func TestScheduledUpdates(t *testing.T) {
	all := []string{"backup", "compose.update", "over"}
	back := []string{"backup", "compose.update", "compose.rollback", "over"}
	for _, c := range []struct {
		what  string
		is    func(*host, *updates)
		how   string
		why   string
		image string
		did   []string
	}{
		{"new", nil, health.UpdateDone, "", "sha256:2", all},
		{"nothing new", func(h *host, _ *updates) { h.next = h.image }, health.UpdateNone, "", "sha256:1", nil},
		{"doesn't work", func(h *host, _ *updates) { h.bad = []string{"sha256:2"} }, health.UpdateBack, "photos-web is unhealthy", "sha256:1", back},
		{"keeps falling over", func(h *host, _ *updates) { h.falls = true }, health.UpdateBack, "photos-web keeps restarting", "sha256:1", back},
		{"nothing works", func(h *host, u *updates) {
			u.backup = func(context.Context, config.Config, string) health.BackupRun {
				h.did, h.bad = append(h.did, "backup"), []string{"sha256:1", "sha256:2"}
				return health.BackupRun{OK: true}
			}
		}, health.UpdateBroken, "photos-web is unhealthy", "sha256:1", back},
		{"no download", func(h *host, _ *updates) { h.pull = errors.New("no route") }, health.UpdateSkipped, "no route", "sha256:1", all},
		{"no backup", func(h *host, u *updates) {
			u.backup = func(context.Context, config.Config, string) health.BackupRun {
				return health.BackupRun{Err: "disk full"}
			}
		}, health.UpdateSkipped, "its backup didn't work (disk full)", "sha256:1", nil},
		{"no room", func(h *host, _ *updates) { h.full = true }, health.UpdateSkipped, "there isn't enough free space", "sha256:1", nil},
		{"off", func(h *host, _ *updates) { h.state = "exited" }, health.UpdateSkipped, "it isn't running", "sha256:1", nil},
		{"in trouble already", func(h *host, _ *updates) { h.health = "unhealthy" }, health.UpdateSkipped, "photos-web is unhealthy as it is", "sha256:1", nil},
	} {
		h := newHost()
		u := updatesOn(t, h)
		if c.is != nil {
			c.is(h, u)
		}
		run := night(u, 20)
		if run.How != c.how || run.Why != c.why || h.image != c.image || !slices.Equal(h.did, c.did) {
			t.Errorf("%s: %+v, on %s, after %v", c.what, run, h.image, h.did)
		}
		if s := u.state(); s.Busy || s.Under != nil || (len(s.News) == 1) != (c.how != health.UpdateNone) {
			t.Errorf("%s: left with %+v", c.what, s)
		}
	}
}

// It's once a night, the log says who did it, and an update that didn't work
// isn't tried again, only the next one.
func TestAnUpdateThatWasLeftIsntTriedAgain(t *testing.T) {
	h := newHost()
	h.bad = []string{"sha256:2"}
	u := updatesOn(t, h)
	night(u, 20)
	h.did = nil
	if night(u, 20); len(h.did) > 0 {
		t.Errorf("twice in one night: %v", h.did)
	}
	log := audit.Read(u.audit, 10)
	if len(log) != 2 || log[0].Action != "compose.rollback" || log[0].By != audit.Schedule || log[1].Was[0].ID != "sha256:1" {
		t.Fatalf("the log has %+v", log)
	}
	if run := night(u, 21); run.How != health.UpdateNone || len(h.did) > 0 {
		t.Errorf("the next night: %+v, after %v", run, h.did)
	}
	h.next = "sha256:3"
	if run := night(u, 22); run.How != health.UpdateDone || h.image != "sha256:3" {
		t.Errorf("with a newer one: %+v on %s", run, h.image)
	}
}

// An update that the service was stopped in is seen through when it's back.
func TestAnUpdateIsSeenThrough(t *testing.T) {
	for _, c := range []struct {
		image string
		bad   []string
		how   string
		ends  string
	}{
		{"sha256:2", nil, health.UpdateDone, "sha256:2"},
		{"sha256:2", []string{"sha256:2"}, health.UpdateBack, "sha256:1"},
		{"sha256:1", nil, health.UpdateSkipped, "sha256:1"},
	} {
		h := newHost()
		h.bad = c.bad
		u := updatesOn(t, h)
		u.change(func(s *updatesState) {
			s.Busy, s.Under = true, &under{Run: health.UpdateRun{Project: "photos", At: time.Now()}, Up: []string{"web"}, Back: []string{"me/photos:latest=sha256:1"}}
		})
		h.runs(c.image)
		// It's stopped once more while it looks.
		ctx, stop := context.WithCancel(context.Background())
		stop()
		if u.resume(ctx); u.state().Under == nil || slices.Contains(h.did, "over") {
			t.Error("forgot about it")
		}
		u.resume(context.Background())
		s := u.state()
		if s.Busy || s.Under != nil || len(s.Runs) != 1 || s.Runs[0].How != c.how || h.image != c.ends {
			t.Errorf("%+v: %+v on %s", c, s, h.image)
		}
	}
}

// A night's updates are one message, after the quiet hours unless something
// is broken. What keeps an app from being updated is told once.
func TestUpdatesAreOneMessage(t *testing.T) {
	u := updatesOn(t, newHost())
	n := config.Notify{Level: "warn", QuietHours: "23:00-08:00"}
	early, late := time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC), time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	at := time.Date(2026, 12, 20, 4, 31, 0, 0, time.UTC)
	good := health.UpdateRun{Project: "photos", At: at, How: health.UpdateDone, From: "2.3", To: "2.4"}
	back := health.UpdateRun{Project: "wiki", At: at, How: health.UpdateBack, From: "1.0", Why: "wiki is unhealthy"}
	broken := health.UpdateRun{Project: "chat", At: at, How: health.UpdateBroken, Why: "chat is unhealthy", Backup: "/b/chat.tar.gz"}
	skipped := health.UpdateRun{Project: "sync", At: at, How: health.UpdateSkipped, Why: "it isn't running"}

	u.done(good)
	u.done(back)
	u.done(health.UpdateRun{Project: "old", At: at, How: health.UpdateNone})
	if m := u.message(n, "harbor.example", early); m != nil {
		t.Errorf("in the quiet hours: %v", m)
	}
	m := u.message(n, "harbor.example", late)
	want := "wiki's update was undone\nIt didn't work: wiki is unhealthy.\n🟢 photos was updated\n" +
		"It's back on 1.0, and works.\n\nphotos was updated\nFrom 2.3 to 2.4, at " + at.Local().Format("15:04") + "."
	if m == nil || m.Level != notify.LevelWarn || m.Host != "harbor.example" || strings.Join(append(append([]string{m.Title}, m.Lines...), m.More...), "\n") != want {
		t.Fatalf("told %+v", m)
	}
	if m := u.message(n, "harbor.example", late); m != nil {
		t.Errorf("told twice: %+v", m)
	}

	u.done(skipped)
	if m := u.message(n, "harbor.example", late); m == nil || m.Title != "sync wasn't updated" || m.Lines[0] != "It isn't running." {
		t.Errorf("never told what keeps it: %+v", m)
	}
	u.done(skipped)
	if m := u.message(n, "harbor.example", late); m != nil {
		t.Errorf("told every night: %+v", m)
	}

	u.done(good)
	u.done(broken)
	n.Level = "crit"
	m = u.message(n, "harbor.example", early)
	if m == nil || m.Level != notify.LevelCrit || m.Title != "chat doesn't work after its update" || !strings.Contains(m.Text(), "Its backup from "+at.Local().Format("15:04")) {
		t.Errorf("with only problems told: %+v", m)
	}
	u.change(func(s *updatesState) { s.Busy = true })
	u.done(good)
	if m := u.message(config.Notify{}, "harbor.example", late); m != nil {
		t.Errorf("before the night is over: %+v", m)
	}
}
