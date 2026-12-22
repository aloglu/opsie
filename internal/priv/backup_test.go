package priv

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/backup"
)

// backupsIn makes a folder where backups may go, with the given files.
func backupsIn(t *testing.T, files ...string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	was := backupRoots
	backupRoots = []string{root}
	t.Cleanup(func() { backupRoots = was })
	dir := filepath.Join(root, "backups")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func me(t *testing.T) *user.User {
	t.Helper()
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func describe(t *testing.T, dir, file string, info BackupInfo) {
	t.Helper()
	data, _ := json.Marshal(info)
	if err := os.WriteFile(sidecar(filepath.Join(dir, file)), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Backups are what's named like one, the newest first. One without a
// description goes by its name.
func TestListBackups(t *testing.T) {
	dir := backupsIn(t, "photos-20261201-030000.tar.gz", "photos-20261203-030000.tar.gz.age", "photos-old-20261202-030000.tar.gz",
		"photos.tar.gz", "photos-20261204-030000.tar", "notes.txt", ".hidden-20261201-030000.tar.gz")
	if err := os.Mkdir(filepath.Join(dir, "a-20261201-030000.tar.gz"), 0o700); err != nil {
		t.Fatal(err)
	}
	day := func(d int) time.Time { return time.Date(2026, 12, d, 3, 0, 0, 0, time.Local) }
	// The description says where it was made, but the file is where it is now.
	describe(t, dir, "photos-20261203-030000.tar.gz.age", BackupInfo{Path: "/elsewhere/x.tar.gz", Size: 1, Manifest: backup.Manifest{Project: "photos", Created: day(3), Volumes: []string{"photos_db"}}})
	list := listBackups(dir)
	var got []string
	for _, b := range list {
		got = append(got, b.Project+" "+b.Created.Format("02")+" "+filepath.Base(b.Path))
		if filepath.Dir(b.Path) != dir || b.Size != uint64(len(filepath.Base(b.Path))) {
			t.Errorf("%+v", b)
		}
	}
	if want := []string{"photos 03 photos-20261203-030000.tar.gz.age", "photos-old 02 photos-old-20261202-030000.tar.gz", "photos 01 photos-20261201-030000.tar.gz"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if !list[0].Encrypted() || list[1].Encrypted() || len(list[0].Volumes) != 1 {
		t.Errorf("%+v", list)
	}
	last := LastBackups(dir)
	if len(last) != 2 || !last["photos"].Equal(day(3)) || !last["photos-old"].Equal(day(2)) {
		t.Errorf("last: %v", last)
	}
	if got := listBackups(filepath.Join(dir, "gone")); got != nil {
		t.Errorf("no folder has %v", got)
	}
}

// Only the oldest of the app itself go, with their descriptions.
func TestPruneBackups(t *testing.T) {
	var files []string
	for _, d := range []string{"01", "02", "03", "04"} {
		files = append(files, "photos-202612"+d+"-030000.tar.gz", "photos-old-202612"+d+"-030000.tar.gz")
	}
	dir := backupsIn(t, files...)
	for _, f := range files {
		project, _, _ := strings.Cut(f, "-202612")
		created, _ := time.ParseInLocation("20060102-150405", strings.TrimSuffix(f[len(project)+1:], ".tar.gz"), time.Local)
		describe(t, dir, f, BackupInfo{Manifest: backup.Manifest{Project: project, Created: created}})
	}
	pruneBackups(dir, "photos", 2)
	left, _ := filepath.Glob(filepath.Join(dir, "photos-2*"))
	for i := range left {
		left[i] = filepath.Base(left[i])
	}
	if want := []string{"photos-20261203-030000.json", "photos-20261203-030000.tar.gz", "photos-20261204-030000.json", "photos-20261204-030000.tar.gz"}; !slices.Equal(left, want) {
		t.Errorf("left: %q", left)
	}
	if other, _ := filepath.Glob(filepath.Join(dir, "photos-old-*")); len(other) != 8 {
		t.Errorf("of the other app: %q", other)
	}
}

// The records of what a restore set aside are only read if they're of the app
// they're named for.
func TestReadAside(t *testing.T) {
	dir := backupsIn(t, "broken.set-aside.json")
	for name, project := range map[string]string{"photos": "photos", "wiki": "chat"} {
		data, _ := json.Marshal(SetAside{Project: project})
		if err := os.WriteFile(asideRecord(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := readAside(dir); len(got) != 1 || got[0].Project != "photos" {
		t.Errorf("%+v", got)
	}
}

// Backups only go where they may, however the folder is written.
func TestBackupDir(t *testing.T) {
	account := me(t).Username
	dir := backupsIn(t, "file")
	root := filepath.Dir(dir)
	if err := os.Symlink("/etc", filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "backups", root, "/etc", "/etc/new", "/", root + "/../x", dir + "/", dir + "\n", filepath.Join(root, "out"), filepath.Join(root, "out", "new"), filepath.Join(dir, "file"), root + "-beside"} {
		if got, err := backupDir(bad, account, true); err == nil {
			t.Errorf("%q is let through as %s", bad, got)
		}
	}
	if _, err := backupDir(dir, "nobody-by-this-name", false); err == nil {
		t.Error("it knows someone who isn't there")
	}
	deep := filepath.Join(root, "a", "b")
	if got, err := backupDir(deep, account, false); err != nil || got != deep {
		t.Errorf("%s %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, "a")); err == nil {
		t.Error("only looking made the folder")
	}
	if _, err := backupDir(deep, account, true); err != nil {
		t.Error(err)
	}
	if info, err := os.Stat(deep); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("%v %v", info, err)
	}
}

// Nothing but a backup in the folder is ever read or deleted as one.
func TestBackupFile(t *testing.T) {
	good := "photos-20261201-030000.tar.gz"
	dir := backupsIn(t, good, "notes.txt")
	link := filepath.Join(dir, "link-20261201-030000.tar.gz")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Fatal(err)
	}
	// Through a link, what looks like the folder isn't.
	if err := os.Symlink("/usr/lib", filepath.Join(dir, "away")); err != nil {
		t.Fatal(err)
	}
	args := func(file string) map[string]string {
		return map[string]string{"dir": dir, "file": file, "caller": me(t).Username}
	}
	if _, file, err := backupFile(args(filepath.Join(dir, good))); err != nil || file != filepath.Join(dir, good) {
		t.Errorf("%s %v", file, err)
	}
	for _, bad := range []string{"", good, "/etc/passwd", filepath.Join(dir, "notes.txt"), dir + "/../backups/" + good, dir + "/away/../backups/" + good, link, filepath.Join(dir, "gone-20261201-030000.tar.gz")} {
		if _, _, err := backupFile(args(bad)); err == nil {
			t.Errorf("%q is let through", bad)
		}
	}
}

// The key is what's typed in, or a file in the caller's home, and never
// another one that only root can read.
func TestReadKey(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	u := me(t)
	args := func(file string) map[string]string { return map[string]string{"keyfile": file, "caller": u.Username} }
	if got, err := readKey(map[string]string{"identity": "typed", "keyfile": outside}); got != "typed" || err != nil {
		t.Errorf("typed: %q %v", got, err)
	}
	for _, none := range []string{"", filepath.Join(u.HomeDir, "no-such-folder-here", "key")} {
		if got, err := readKey(args(none)); got != "" || err != nil {
			t.Errorf("%q: %q %v", none, got, err)
		}
	}
	if rel, err := filepath.Rel(u.HomeDir, outside); err == nil && strings.HasPrefix(rel, "..") {
		for _, bad := range []string{outside, u.HomeDir + "/" + rel} {
			if got, err := readKey(args(bad)); err == nil {
				t.Errorf("%s is read as %q", bad, got)
			}
		}
	}
}
