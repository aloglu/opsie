package daemon

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The address is asked for as soon as it's set, and the status says when it
// got through and what's wrong since. Another address starts over.
func TestHeartbeat(t *testing.T) {
	var logged int
	asked := make(chan string, 10)
	fail := make(chan error, 10)
	h := newHeartbeat(func(string, ...any) { logged++ })
	h.ping = func(_ context.Context, url string) error { asked <- url; return <-fail }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.loop(ctx); close(done) }()

	h.to("https://up.example/one")
	h.to("https://up.example/one")
	fail <- nil
	if got := <-asked; got != "https://up.example/one" {
		t.Fatalf("asked for %q", got)
	}
	cancel()
	<-done
	select {
	case url := <-asked:
		t.Errorf("the same address again asked for %s", url)
	default:
	}

	ctx = context.Background()
	fail <- nil
	h.beat(ctx)
	var st Status
	if h.say(&st); time.Since(st.Heartbeat) > time.Minute || st.HeartbeatError != "" || logged != 0 {
		t.Errorf("after one that got through: %+v, %d logged", st, logged)
	}
	for range 3 {
		fail <- errors.New("couldn't reach up.example")
		h.beat(ctx)
	}
	if h.say(&st); st.HeartbeatError == "" || st.Heartbeat.IsZero() || logged != 1 {
		t.Errorf("after ones that didn't: %+v, %d logged", st, logged)
	}
	fail <- nil
	h.beat(ctx)
	if h.say(&st); st.HeartbeatError != "" || logged != 2 {
		t.Errorf("after it's back: %+v, %d logged", st, logged)
	}
	h.to("")
	h.beat(ctx) // asks for nothing, and would wait for an answer
	if h.say(&st); !st.Heartbeat.IsZero() {
		t.Errorf("with none: %+v", st)
	}
}
