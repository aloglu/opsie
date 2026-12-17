package priv

import (
	"bytes"
	"context"
	"strings"
	"sync"
)

type progressKey struct{}

// WithProgress has the operations run with ctx tell say what the commands
// that change things print, a line at a time, as they print it. say is
// called from other goroutines and mustn't block for long.
func WithProgress(ctx context.Context, say func(line string)) context.Context {
	return context.WithValue(ctx, progressKey{}, say)
}

// progressOf is the say a context carries, or nil.
func progressOf(ctx context.Context) func(string) {
	say, _ := ctx.Value(progressKey{}).(func(string))
	return say
}

// lineWriter hands what's written to it to say a line at a time. A
// carriage return ends a line too, as progress bars redraw with one.
type lineWriter struct {
	mu  sync.Mutex
	say func(string)
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexAny(w.buf, "\r\n")
		if i < 0 {
			break
		}
		w.emit(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
	// A line that never ends still gets told, in pieces.
	if len(w.buf) > 4096 {
		w.emit(string(w.buf))
		w.buf = w.buf[:0]
	}
	return len(p), nil
}

func (w *lineWriter) emit(line string) {
	if line = strings.TrimSpace(stripControls(line)); line != "" {
		w.say(line)
	}
}

// flush tells what's left after the last line ended.
func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emit(string(w.buf))
	w.buf = nil
}

// stripControls drops terminal escapes and other control characters, so
// a line shows as the words in it.
func stripControls(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0x1b {
			// ESC [ ... final byte
			j := i + 1
			if j < len(s) && s[j] == '[' {
				j++
				for j < len(s) && (s[j] < '@' || s[j] > '~') {
					j++
				}
			}
			i = j
			continue
		}
		if c < 0x20 && c != '\t' {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
