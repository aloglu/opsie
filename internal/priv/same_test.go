package priv

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSameFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "status")
	write := func(text string) {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var s SameFiles
	asked := 0
	var fails error
	get := func() (string, error) {
		return s.Get([]string{file}, func() (string, error) { asked++; return "answer", fails })
	}
	want := func(n int, when string) {
		t.Helper()
		if text, err := get(); err != nil || text != "answer" || asked != n {
			t.Errorf("%s: %q %v, asked %d times and not %d", when, text, err, asked, n)
		}
	}
	write("a")
	want(1, "at first")
	want(1, "again")
	write("ab")
	want(2, "after a change")
	if err := os.Chtimes(file, time.Now(), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	want(3, "written again")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	want(4, "without the file")
	s.at = s.at.Add(-2 * sameFor)
	want(5, "after a long while")
	write("abc")
	fails = errors.New("no")
	if _, err := get(); err == nil {
		t.Error("a failure is passed off as the last answer")
	}
	fails = nil
	want(7, "after a failure")
}

// What's said right after a change isn't believed for long, as the command may
// be behind it, and some answers never are.
func TestSameFilesIsAskedAgain(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ufw.conf")
	if err := os.WriteFile(file, []byte("ENABLED=yes"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := 0
	get := func(s *SameFiles) { _, _ = s.Get([]string{file}, func() (string, error) { asked++; return "", nil }) }
	var s SameFiles
	get(&s)
	s.at = s.at.Add(-2 * justChanged)
	if get(&s); asked != 2 {
		t.Errorf("asked %d times; want again soon after a change", asked)
	}
	long := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(file, long, long); err != nil {
		t.Fatal(err)
	}
	s, asked = SameFiles{most: 5 * time.Minute}, 0
	get(&s)
	s.at = s.at.Add(-2 * time.Minute)
	if get(&s); asked != 1 {
		t.Errorf("asked %d times with nothing changed", asked)
	}
	s.at = s.at.Add(-4 * time.Minute)
	if get(&s); asked != 2 {
		t.Errorf("asked %d times; want again after its longest", asked)
	}
}
