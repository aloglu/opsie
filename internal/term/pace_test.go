package term

import (
	"testing"
	"time"
)

// The terminal's answers to the painter are nobody's keys, also right behind
// one, and they don't wait in line with them.
func TestAnswersAreNoKeys(t *testing.T) {
	out := make(chan Msg, 1)
	n := 0
	ir := &inputReader{out: out, progDn: make(chan struct{}), arrived: func() { n++ }}
	var p parser
	done := make(chan struct{})
	go func() {
		defer close(done)
		ir.deliver(p.feed([]byte("\x1b[0n\x1b\x1b[0n\x1b[0n"), false))
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("answers wait for someone to take them")
	}
	if n != 3 {
		t.Errorf("%d answers", n)
	}
	if k, ok := (<-out).(KeyPressMsg); !ok || k.Code != KeyEscape || len(out) > 0 {
		t.Errorf("%v, and %d more", k, len(out))
	}
	ir.arrived = nil
	ir.deliver(p.feed([]byte("\x1b[0n"), false))
}
