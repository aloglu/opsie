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
	var s sameFiles
	asked := 0
	var fails error
	get := func() (string, error) {
		return s.get([]string{file}, func() (string, error) { asked++; return "answer", fails })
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
