package design

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// link is a connection that takes so many bytes a second, and so long to the
// other end and back.
type link struct {
	rate float64
	way  time.Duration
	free time.Time
	back []time.Time
}

func (l *link) takes(now time.Time, bytes int) {
	if l.free.Before(now) {
		l.free = now
	}
	l.free = l.free.Add(time.Duration(float64(bytes) / l.rate * float64(time.Second)))
	l.back = append(l.back, l.free.Add(l.way))
}

// paced plays frames of so many bytes, one every 16 ms, over a connection. It
// returns the longest line there was, and how many frames were sent.
func paced(p *pace, l *link, from time.Time, frames func(i int) int) (line time.Duration, sent int) {
	for i := range 400 {
		now := from.Add(time.Duration(i) * 16 * time.Millisecond)
		for len(l.back) > 0 && !l.back[0].After(now) {
			p.answered(l.back[0])
			l.back = l.back[1:]
		}
		n := frames(i)
		if d, _ := p.wait(now); n == 0 || d > 0 {
			continue
		}
		p.wrote(now, n)
		l.takes(now, n)
		line, sent = max(line, l.free.Sub(now)), sent+1
	}
	return line, sent
}

// A connection that's behind gets fewer frames, not a line of old ones, and
// one that keeps up gets them all.
func TestPace(t *testing.T) {
	now := time.Now()
	const kb = 1000
	steady := func(int) int { return 3 * kb }
	page := func(i int) int { // a page every now and then, and what moves on it
		if i%60 == 0 {
			return 30 * kb
		}
		return 3 * kb
	}
	for _, c := range []struct {
		what   string
		rate   float64
		way    time.Duration
		frames func(int) int
		line   time.Duration
		sent   int
	}{
		{"near", 100e6, time.Millisecond, page, 2 * time.Millisecond, 390},
		{"far but wide", 10e6, 150 * time.Millisecond, page, 10 * time.Millisecond, 380},
		// The way there and back, a frame on it, and what may be late.
		{"narrow", 60 * kb, 80 * time.Millisecond, steady, 250 * time.Millisecond, 100},
		{"narrow, with pages", 60 * kb, 80 * time.Millisecond, page, 720 * time.Millisecond, 60},
	} {
		p := &pace{}
		p.start()
		l := &link{rate: c.rate, way: c.way}
		paced(p, l, now, steady) // it gets to know the connection
		line, sent := paced(p, l, now.Add(400*16*time.Millisecond), c.frames)
		if line > c.line || sent < c.sent {
			t.Errorf("%s: %v in line and %d frames, not %v and %d", c.what, line, sent, c.line, c.sent)
		}
	}
}

// A terminal that never answers gets every frame after a moment, and one that
// stops answering isn't waited for forever.
func TestPaceWithoutAnswers(t *testing.T) {
	now := time.Now()
	p := &pace{}
	if d, _ := p.wait(now); d != 0 || p.question() != "" {
		t.Error("it's asked without being told to")
	}
	p.start()
	p.wrote(now, 10)
	if d, _ := p.wait(now); d != unsure {
		t.Errorf("the second frame waits %v", d)
	}
	if d, _ := p.wait(now.Add(unsure)); d > 0 {
		t.Errorf("and then %v", d)
	}
	if d, _ := p.wait(now.Add(patience)); d != 0 || p.question() != "" {
		t.Errorf("after a second it waits %v and asks %q", d, p.question())
	}

	p = &pace{}
	p.start()
	p.wrote(now, 10)
	p.answered(now.Add(time.Millisecond))
	p.wrote(now, 10)
	if d, _ := p.wait(now.Add(time.Second)); d != lost-time.Second {
		t.Errorf("without an answer it waits %v", d)
	}
	if d, _ := p.wait(now.Add(lost)); d != 0 || p.question() == "" {
		t.Error("it gave up on a terminal that has answered")
	}
	p.answered(now) // too late, and nothing was asked since
}

// Before the terminal is given to another program, the answers on their way
// are waited for, and nothing is painted after that.
func TestSettle(t *testing.T) {
	from, to, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	p := NewPainter(to)
	p.Paced()
	p.Show(NewCanvas(4, 1, RGB{1, 1, 1}))
	p.EnterAlt(programScreen)
	time.AfterFunc(30*time.Millisecond, p.Arrived)
	start := time.Now()
	p.Settle()
	if took := time.Since(start); took < 20*time.Millisecond || took > 900*time.Millisecond {
		t.Errorf("settled after %v", took)
	}
	p.Show(NewCanvas(4, 1, RGB{99, 9, 9}))
	p.LeaveAlt(shellScreen)
	time.Sleep(20 * time.Millisecond)
	to.Close()
	all, _ := io.ReadAll(from)
	if s := string(all); strings.Count(s, ask) != 1 || !strings.HasSuffix(s, string(shellScreen)) {
		t.Errorf("%q", s)
	}
}
