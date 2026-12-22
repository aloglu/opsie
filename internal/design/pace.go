package design

import (
	"sync"
	"time"
)

// The terminal is often far away. What's written faster than the connection
// takes waits in line, and the answer to the next key waits behind it. So
// after each frame the painter asks the terminal for a sign of life, which
// comes once the frame has arrived. While frames are late the next one waits,
// and since only the newest canvas is painted, nothing old is sent.
const (
	// ask is "how are you?", which every terminal answers with "fine": the
	// device status report.
	ask = "\x1b[5n"
	// slack is how much later than the quickest an answer comes before the
	// connection counts as behind.
	slack = 50 * time.Millisecond
	// most is how many bytes may be on their way at once.
	most = 64 << 10
	// A terminal that says nothing for patience isn't asked any more. Until
	// it has said something, it gets a frame every unsure. One that did
	// answer once has until lost: it may be a connection that dropped.
	patience, unsure, lost = time.Second, 100 * time.Millisecond, 2 * time.Second
	// memory is how long the quickest answer counts for at least.
	memory = 10 * time.Second
)

// pace is what's known of the connection.
type pace struct {
	mu sync.Mutex
	// asks is set for a terminal that can answer, and answers once it did.
	asks, answers bool
	// away is what's on its way, the oldest first, and room how many bytes
	// that may be. heard is closed when an answer comes.
	away  []sent
	room  int
	heard chan struct{}
	// quickest is the quickest answer since a moment, and before the
	// quickest one of the time before that.
	quickest, before time.Duration
	since            time.Time
}

// sent is a frame on its way, and how many bytes were with it.
type sent struct {
	at          time.Time
	bytes, with int
}

// start has the terminal asked from now on.
func (p *pace) start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asks, p.away = true, nil
	if p.heard == nil {
		p.heard, p.room = make(chan struct{}), most
	}
}

// waiting is how many bytes are on their way.
func (p *pace) waiting() int {
	n := 0
	for _, s := range p.away {
		n += s.bytes
	}
	return n
}

// question is what to write after a frame.
func (p *pace) question() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.asks {
		return ask
	}
	return ""
}

// wrote is called before a frame is written that ends with the question.
func (p *pace) wrote(now time.Time, bytes int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.asks {
		return
	}
	p.away = append(p.away, sent{now, bytes, p.waiting() + bytes})
}

// answered is called when the terminal answers: the oldest frame is there.
func (p *pace) answered(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.away) == 0 {
		return
	}
	f := p.away[0]
	p.away = append(p.away[:0], p.away[1:]...)
	took := now.Sub(f.at)
	switch {
	case !p.answers:
		p.answers, p.since, p.quickest, p.before = true, now, took, took
	case now.Sub(p.since) > memory:
		p.since, p.before, p.quickest = now, p.quickest, took
	default:
		p.quickest = min(p.quickest, took)
	}
	if late := took - min(p.quickest, p.before); late > slack {
		// This much gets there in the time there is.
		p.room = int(int64(f.with) * int64(slack) / int64(late))
	} else if f.with >= p.room/2 {
		p.room = min(p.room+f.bytes, most)
	}
	close(p.heard)
	p.heard = make(chan struct{})
}

// wait is how long the next frame waits, unless an answer comes before that.
// It's zero for one that can go now.
func (p *pace) wait(now time.Time) (time.Duration, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.asks || len(p.away) == 0 {
		return 0, nil
	}
	oldest := now.Sub(p.away[0].at)
	if !p.answers {
		if oldest < patience {
			return unsure - now.Sub(p.away[len(p.away)-1].at), p.heard
		}
		p.asks, p.away = false, nil
		return 0, nil
	}
	if oldest >= lost {
		p.away = nil
		return 0, nil
	}
	if p.waiting() < p.room && oldest <= min(p.quickest, p.before)+slack {
		return 0, nil
	}
	return lost - oldest, p.heard
}

// left is how long answers may still come.
func (p *pace) left(now time.Time) (time.Duration, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.asks || len(p.away) == 0 {
		return 0, nil
	}
	limit := lost
	if !p.answers {
		limit = patience
	}
	return limit - now.Sub(p.away[len(p.away)-1].at), p.heard
}

// until waits for as long as how says, and asks it again at every answer.
func until(how func(time.Time) (time.Duration, <-chan struct{})) {
	for {
		d, heard := how(time.Now())
		if d <= 0 {
			return
		}
		late := time.NewTimer(d)
		select {
		case <-heard:
		case <-late.C:
		}
		late.Stop()
	}
}
