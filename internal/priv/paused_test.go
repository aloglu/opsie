package priv

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/backup"
)

// An app whose backup was cut short is started again by whoever looks next,
// and the unfinished backup goes. That's done once.
func TestCutShortBackupStartsItsApp(t *testing.T) {
	inTempState(t)
	partial := filepath.Join(t.TempDir(), ".wiki-20261110-033000.tar.gz.partial")
	if err := os.WriteFile(partial, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := Paused{Project: "wiki", Containers: []string{"a", "b"}, Since: time.Now().Add(-time.Hour), Partial: partial}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	var asked []string
	start := func(ids []string) error { asked = append(asked, ids...); return nil }
	started, err := resumePaused(start)
	if err != nil || !slices.Equal(started, []string{"wiki"}) || !slices.Equal(asked, []string{"a", "b"}) {
		t.Fatalf("started %v, containers %v, %v", started, asked, err)
	}
	if _, err := os.Stat(partial); err == nil {
		t.Error("the unfinished backup is still there")
	}
	if started, _ := resumePaused(start); len(started) != 0 || len(asked) != 2 {
		t.Error("it's started a second time")
	}
	list := ReadPaused()
	if len(list) != 1 || !list[0].Now(time.Now()) || list[0].Now(time.Now().Add(pausedSettle)) {
		t.Errorf("just after: %+v", list)
	}
}

// One that doesn't start is tried again, and says why.
func TestAppThatDoesNotStartIsTriedAgain(t *testing.T) {
	inTempState(t)
	if err := (Paused{Project: "wiki", Containers: []string{"a"}, Since: time.Now()}).save(); err != nil {
		t.Fatal(err)
	}
	if _, err := resumePaused(func([]string) error { return errors.New("port is taken") }); err == nil || !strings.Contains(err.Error(), "wiki") {
		t.Errorf("error %v", err)
	}
	if l := ReadPaused(); len(l) != 1 || l[0].Err != "port is taken" || l[0].Now(time.Now()) {
		t.Fatalf("%+v", l)
	}
	if started, err := resumePaused(func([]string) error { return nil }); err != nil || len(started) != 1 {
		t.Errorf("not tried again: %v %v", started, err)
	}
	if l := ReadPaused(); len(l) != 1 || l[0].Err != "" {
		t.Errorf("%+v", l)
	}
}

// While a backup is being made, its app stays stopped, whichever process
// makes it, and a second one waits its turn.
func TestOneBackupAtATime(t *testing.T) {
	inTempState(t)
	if err := (Paused{Project: "wiki", Containers: []string{"a"}, Since: time.Now()}).save(); err != nil {
		t.Fatal(err)
	}
	never := func([]string) error { t.Error("started in the middle of its backup"); return nil }

	// In this process.
	unlock, err := lockBackups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resumePaused(never); err != nil {
		t.Error(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := lockBackups(ctx); err == nil {
		t.Error("two backups at once")
	}
	unlock()

	// In another: the file is locked, though nothing here is.
	release, ok, err := lockFile(backupLock())
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := resumePaused(never); err != nil {
		t.Error(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := lockBackups(ctx); err == nil {
		t.Error("two backups at once, in two processes")
	}
	release()
	unlock, err = lockBackups(context.Background())
	if err != nil {
		t.Fatalf("it stays locked: %v", err)
	}
	unlock()
}

// A backup that's told to stop stops copying.
func TestBackupStopsWhenTold(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data"), bytes.Repeat([]byte("x"), 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(t.TempDir(), "b.tar.gz")
	if _, err := writeFile(ctx, path, backup.Manifest{Project: "wiki"}, []backup.Tree{{Prefix: "folder", Path: dir}}, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v; want that it was cancelled", err)
	}
}

// Docker's own word on whether a container was told to stop counts, and
// without it what its exit code says.
func TestStoppedByHand(t *testing.T) {
	dir := t.TempDir()
	hosts := filepath.Join(dir, "hosts")
	conf := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "config.v2.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		conf string
		c    Container
		want bool
	}{
		{`{"HasBeenManuallyStopped":true}`, Container{Exit: 1, hosts: hosts}, true},
		{`{"HasBeenManuallyStopped":false}`, Container{Exit: 143, hosts: hosts}, false},
		{`{}`, Container{Exit: 143, hosts: hosts}, true},
		{"", Container{Exit: 143}, true},
		{"", Container{Exit: 137, Policy: "unless-stopped"}, true},
		{"", Container{Exit: 137, Policy: "unless-stopped", OOM: true}, false},
		{"", Container{Exit: 137, Policy: "no"}, false},
		{"", Container{Exit: 1, Policy: "always"}, false},
		{`{"HasBeenManuallyStopped":true}`, Container{hosts: hosts}, true},
		{`{"HasBeenManuallyStopped":false}`, Container{hosts: hosts, Policy: "always"}, false},
		{"", Container{Policy: "always"}, true},
		{"", Container{Policy: "on-failure"}, false},
		{"", Container{Policy: "no"}, false},
	} {
		conf(c.conf)
		if got := stoppedByHand(c.c); got != c.want {
			t.Errorf("%s %+v: %v", c.conf, c.c, got)
		}
	}
}

// Docker sends a log in pieces with a head on each, or as it is.
func TestPlainLog(t *testing.T) {
	var b bytes.Buffer
	for i, text := range []string{"one\n", "two\n", ""} {
		head := [8]byte{byte(i%2 + 1)}
		binary.BigEndian.PutUint32(head[4:], uint32(len(text)))
		b.Write(head[:])
		b.WriteString(text)
	}
	if got := plainLog(bytes.NewReader(b.Bytes())); got != "one\ntwo\n" {
		t.Errorf("in pieces: %q", got)
	}
	if got := plainLog(bytes.NewReader(b.Bytes()[:15])); got != "one\n" {
		t.Errorf("cut off: %q", got)
	}
	if got := plainLog(strings.NewReader("2026-11-10T03:30:00Z INF hello\n")); got != "2026-11-10T03:30:00Z INF hello\n" {
		t.Errorf("as it is: %q", got)
	}
	if got := plainLog(strings.NewReader("")); got != "" {
		t.Errorf("empty: %q", got)
	}
}

// An app that's being updated on schedule isn't started by whoever looks for
// backups that were cut short, and what it doesn't answer is held meanwhile.
func TestUpdatingIsNoBackup(t *testing.T) {
	inTempState(t)
	since := time.Now().Add(-5 * time.Minute)
	if err := Updating("wiki", since, false); err != nil {
		t.Fatal(err)
	}
	if started, err := resumePaused(func([]string) error { t.Error("started"); return nil }); err != nil || len(started) != 0 {
		t.Errorf("%v, %v", started, err)
	}
	if l := ReadPaused(); len(l) != 1 || !l[0].Update || !l[0].Now(time.Now()) || !l[0].Covers(since.Add(time.Minute)) {
		t.Fatalf("%+v", l)
	}
	if err := Updating("wiki", since, true); err != nil {
		t.Fatal(err)
	}
	if l := ReadPaused(); len(l) != 1 || !l[0].Now(time.Now()) || l[0].Now(time.Now().Add(pausedSettle)) {
		t.Errorf("after it: %+v", l)
	}
	if Updating("../x", since, false) == nil {
		t.Error("that's no app")
	}
}
