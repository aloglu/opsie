package audit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	at := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	for i, e := range []Entry{
		{Action: "unit.restart", Args: map[string]string{"unit": "a"}, Result: "requested"},
		{Action: "unit.restart", Args: map[string]string{"unit": "a"}, Result: "ok"},
		{Action: "docker.stop", Args: map[string]string{"container": "x"}, Result: "requested"},
		{Action: "apt.upgrade", Result: "requested"},
		{Action: "apt.upgrade", Result: "failed", Error: "locked"},
	} {
		e.Time = at.Add(time.Duration(i) * time.Minute)
		if err := Log(path, e); err != nil {
			t.Fatal(err)
		}
	}
	got := Read(path, 10)
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Action != "apt.upgrade" || got[0].Result != "failed" || got[0].Error != "locked" {
		t.Errorf("newest %+v", got[0])
	}
	if got[1].Action != "docker.stop" || !got[1].Unfinished {
		t.Errorf("unfinished %+v", got[1])
	}
	if got[2].Result != "ok" {
		t.Errorf("oldest %+v", got[2])
	}
	if len(Read(path, 1)) != 1 {
		t.Error("limit ignored")
	}
}

func TestLogRedactsIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	args := map[string]string{"project": "app", "identity": "AGE-SECRET-KEY-1TOPSECRET"}
	if err := Log(path, Entry{Action: "backup.restore", Args: args, Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	if args["identity"] != "AGE-SECRET-KEY-1TOPSECRET" {
		t.Fatal("Log mutated caller's args map")
	}
	got := Read(path, 1)
	if len(got) != 1 || got[0].Args["identity"] != "(hidden)" {
		t.Fatalf("identity not redacted: %+v", got)
	}
}

// An app that went back leaves the update it went back from, until there's
// another one. Making its containers again isn't one, and nor is an update
// that failed.
func TestLeft(t *testing.T) {
	entry := func(action, result, mode string) Done {
		args := map[string]string{"project": "photos"}
		if mode != "" {
			args["mode"] = mode
		}
		if action == "compose.rollback" {
			args["left"] = "photos:latest=sha256:bad db:16=sha256:worse"
		}
		return Done{Entry: Entry{Action: action, Args: args, Result: result}}
	}
	back := entry("compose.rollback", "ok", "")
	for name, c := range map[string]struct {
		newer []Done // the newest first
		left  int
	}{
		"nothing since":      {nil, 2},
		"updated":            {[]Done{entry("compose.update", "ok", "pull")}, 0},
		"built":              {[]Done{entry("compose.update", "ok", "build")}, 0},
		"made again":         {[]Done{entry("compose.update", "ok", "recreate")}, 2},
		"an update failed":   {[]Done{entry("compose.update", "failed", "pull")}, 2},
		"something else":     {[]Done{entry("docker.project", "ok", "")}, 2},
		"updated, then back": {[]Done{back, entry("compose.update", "ok", "pull")}, 2},
	} {
		list := append(c.newer, back, entry("compose.update", "ok", "pull"))
		if got := Left(list)["photos"]; len(got) != c.left {
			t.Errorf("%s: %q is left", name, got)
		}
	}
	failed := back
	failed.Result = "failed"
	if got := Left([]Done{failed}); len(got) > 0 {
		t.Errorf("it didn't go back, but %q is left", got)
	}
}

// The log doesn't grow without end: the older half goes, at a whole line.
func TestTheLogIsTrimmed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	long := strings.Repeat("x", 1000)
	line, _ := json.Marshal(Entry{Action: "unit.restart", Args: map[string]string{"unit": long}, Result: "ok"})
	if err := os.WriteFile(path, bytes.Repeat(append(line, '\n'), maxSize/len(line)+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Log(path, Entry{Action: "docker.stop", Args: map[string]string{"container": "web"}, Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxSize*6/10 || info.Mode().Perm() != 0o600 {
		t.Fatalf("it's %d bytes, %v", info.Size(), info.Mode())
	}
	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	all := Read(path, 1<<20)
	if len(all) != len(lines) || all[0].Action != "docker.stop" || all[len(all)-1].Args["unit"] != long {
		t.Errorf("of %d lines %d can be read", len(lines), len(all))
	}
}
