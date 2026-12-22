package daemon

import (
	"context"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/notify"
)

// heartbeatEvery is how often the address outside is asked for.
const heartbeatEvery = time.Minute

// heartbeat asks for an address outside the server every minute. Nothing here
// can alert that the server is down: the service behind the address does, when
// this stops. It goes on its own, so a slow check doesn't look like that.
type heartbeat struct {
	logf func(string, ...any)
	// ping is how it's asked for; tests replace it.
	ping func(ctx context.Context, url string) error

	mu  sync.Mutex
	url string
	// at is when it last got through, and err why it didn't since.
	at  time.Time
	err string
	// changed wakes the loop for another address.
	changed chan struct{}
}

func newHeartbeat(logf func(string, ...any)) *heartbeat {
	return &heartbeat{logf: logf, ping: notify.Ping, changed: make(chan struct{}, 1)}
}

// to sets the address, "" for none.
func (h *heartbeat) to(url string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.url == url {
		return
	}
	h.url, h.at, h.err = url, time.Time{}, ""
	select {
	case h.changed <- struct{}{}:
	default:
	}
}

func (h *heartbeat) loop(ctx context.Context) {
	tick := time.NewTicker(heartbeatEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-h.changed:
			tick.Reset(heartbeatEvery)
		}
		h.beat(ctx)
	}
}

// beat asks for it once. What went wrong is logged when it starts, not each
// minute.
func (h *heartbeat) beat(ctx context.Context) {
	h.mu.Lock()
	url, was := h.url, h.err
	h.mu.Unlock()
	if url == "" {
		return
	}
	err := h.ping(ctx, url)
	if ctx.Err() != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.url != url {
		return
	}
	switch {
	case err != nil:
		if h.err = err.Error(); was == "" {
			h.logf("the server-down alert's service can't be told that the server is up: %v", err)
		}
	default:
		h.at, h.err = time.Now(), ""
		if was != "" {
			h.logf("the server-down alert's service answers again")
		}
	}
}

// say puts how it goes in the status.
func (h *heartbeat) say(st *Status) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st.Heartbeat, st.HeartbeatError = h.at, h.err
}
