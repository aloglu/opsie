package history

import (
	"bytes"
	"encoding/json"
	"os"
	"time"
)

// lineFile is a file of JSON lines, oldest first, that's added to and now and
// then loses what's older than keep.
type lineFile[T any] struct {
	path string
	keep time.Duration
	// trimAt is how many lines it grows to before old ones go: well over
	// what keep comes to, so that's about once a day.
	trimAt int
	at     func(*T) time.Time
	lines  int
}

func (f *lineFile[T]) add(v T) error {
	if f.lines == 0 {
		f.lines = countLines(f.path)
	}
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(f.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = out.Write(append(line, '\n'))
	out.Close()
	if err != nil {
		return err
	}
	f.lines++
	if f.lines <= f.trimAt {
		return nil
	}
	kept, err := readLines(f.path, f.at(&v).Add(-f.keep), f.at)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	for _, v := range kept {
		line, _ := json.Marshal(v)
		b.Write(append(line, '\n'))
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		return err
	}
	// Should that still be a lot, it's not done again for every line.
	f.lines, f.trimAt = len(kept), max(f.trimAt, 2*len(kept))
	return os.Rename(tmp, f.path)
}
