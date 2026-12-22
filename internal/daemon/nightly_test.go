package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/watch"
)

// The nightly backups are made once a night, one after the other. Each is
// checked right away, and one that fails doesn't keep the rest from it.
func TestNightlyBackups(t *testing.T) {
	var did []string
	n := &nightly{opt: Options{StateDir: t.TempDir(), ConfigPath: "/home/x/.config/opsie/config.toml", User: "x", Version: "1.2"}, logf: t.Logf}
	n.call = func(_ context.Context, op string, args map[string]string, out any) error {
		switch op {
		case "backup.create":
			did = append(did, "make "+args["project"])
			if args["dir"] != "/srv/backups" || args["keep"] != "5" || args["stop"] != "1" || args["caller"] != "x" || args["version"] != "1.2" {
				t.Errorf("asks for %v", args)
			}
			if args["project"] == "chat" {
				return errors.New("the disk is full")
			}
			*out.(*priv.BackupInfo) = priv.BackupInfo{Path: "/srv/backups/" + args["project"] + ".tar.gz", Size: 4096}
		case "backup.verify":
			did = append(did, "check "+filepath.Base(args["file"]))
			if args["keyfile"] != "/home/x/.config/opsie/backup-key.txt" {
				t.Errorf("checks with %v", args)
			}
			if strings.Contains(args["file"], "wiki") {
				return errors.New("this backup is damaged")
			}
			*out.(*priv.VerifyResult) = priv.VerifyResult{Opened: true}
		}
		return nil
	}
	cfg := config.Default()
	cfg.Backup.Dir, cfg.Backup.Keep, cfg.Backup.At = "/srv/backups", 5, "03:30"
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 31, 0, 0, time.UTC) }
	if n.step(context.Background(), cfg, at(20, 3)); len(did) > 0 {
		t.Errorf("nothing was asked for, but it did %q", did)
	}
	cfg.Backup.Nightly = []string{"photos", "chat", "wiki"}
	n.step(context.Background(), cfg, at(20, 2))
	n.step(context.Background(), cfg, at(20, 3))
	n.step(context.Background(), cfg, at(20, 4))
	if want := []string{"make photos", "check photos.tar.gz", "make chat", "make wiki", "check wiki.tar.gz"}; !slices.Equal(did, want) {
		t.Errorf("it did %q", did)
	}
	runs := ReadBackups(n.opt.StateDir)
	if len(runs) != 3 || runs[2].Project != "photos" || !runs[2].OK || runs[2].Size != 4096 || !runs[2].Opened ||
		runs[1].OK || runs[1].Err != "the disk is full" || runs[0].OK || runs[0].Err != "made, but the check failed: this backup is damaged" {
		t.Errorf("%+v", runs)
	}
	// The next night each has its newest run only.
	cfg.Backup.Nightly = []string{"photos"}
	n.step(context.Background(), cfg, at(21, 3))
	if runs = ReadBackups(n.opt.StateDir); len(runs) != 3 || runs[0].Project != "photos" {
		t.Errorf("the night after: %+v", runs)
	}
	// When opsie is told to stop, a backup that was cut short isn't one that
	// failed.
	ctx, stop := context.WithCancel(context.Background())
	n.call = func(context.Context, string, map[string]string, any) error { stop(); return context.Canceled }
	n.step(ctx, cfg, at(22, 3))
	if runs = ReadBackups(n.opt.StateDir); !runs[0].OK {
		t.Errorf("cut short: %+v", runs[0])
	}
}

// What the checks found is kept, the newest first, and the older half goes
// when there's too much of it.
func TestHistoryIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, historyFile)
	event := func(i int) watch.Event {
		return watch.Event{At: time.Unix(int64(i), 0).UTC(), ID: "disk", Title: "Disk /", Kind: "problem"}
	}
	if got := ReadHistory(dir, 5); got != nil {
		t.Errorf("without a file: %+v", got)
	}
	appendHistory(path, nil)
	if _, err := os.Stat(path); err == nil {
		t.Error("nothing happened, but there's a file")
	}
	appendHistory(path, []watch.Event{event(1), event(2)})
	appendHistory(path, []watch.Event{event(3)})
	if got := ReadHistory(dir, 2); len(got) != 2 || got[0].At.Unix() != 3 || got[1].At.Unix() != 2 {
		t.Errorf("%+v", got)
	}
	line, _ := json.Marshal(event(4))
	if err := os.WriteFile(path, bytes.Repeat(append(line, '\n'), historyMax/len(line)+2), 0o644); err != nil {
		t.Fatal(err)
	}
	appendHistory(path, []watch.Event{event(5)})
	info, _ := os.Stat(path)
	got := ReadHistory(dir, 1<<20)
	if info.Size() > historyMax*6/10 || len(got) != int(info.Size())/len(append(line, '\n')) || got[0].At.Unix() != 5 || got[len(got)-1] != event(4) {
		t.Errorf("%d bytes with %d events", info.Size(), len(got))
	}
}

// The week's summary goes out once a week.
func TestWeeklyGoesOutOnce(t *testing.T) {
	dir, sent := t.TempDir(), 0
	sunday := time.Date(2026, 11, 15, 18, 5, 0, 0, time.UTC)
	step := func(now time.Time) {
		weeklyStep(dir, "sun 18:00", now, func() notify.Message { return notify.Message{} }, func(notify.Message) { sent++ })
	}
	for _, c := range []struct {
		after time.Duration
		sent  int
	}{{-time.Hour, 0}, {0, 1}, {30 * time.Second, 1}, {time.Hour, 1}, {3 * 24 * time.Hour, 1}, {7 * 24 * time.Hour, 2}} {
		if step(sunday.Add(c.after)); sent != c.sent {
			t.Errorf("%v after the first it's been sent %d times", c.after, sent)
		}
	}
}
