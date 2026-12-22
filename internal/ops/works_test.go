package ops

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/priv"
)

// slow is a helper whose answers change with every look.
type slow struct {
	containers [][]priv.Container
	tunnels    [][]priv.Tunnel
	fails      int // so many looks fail first
	looks      int
}

func (s *slow) Alive() bool { return true }
func (s *slow) Call(ctx context.Context, op string, _ map[string]string, out any) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if s.looks++; s.looks <= s.fails {
		return errors.New("docker is starting")
	}
	i := s.looks - s.fails - 1
	switch op {
	case "docker.list":
		*out.(*[]priv.Container) = s.containers[min(i, len(s.containers)-1)]
	case "tunnel.status":
		*out.(*[]priv.Tunnel) = s.tunnels[min(i, len(s.tunnels)-1)]
	}
	return nil
}

// quick has it look again at once.
func quick(t *testing.T) {
	was := lookEvery
	lookEvery = time.Millisecond
	t.Cleanup(func() { lookEvery = was })
}

func web(state, health string) []priv.Container {
	return []priv.Container{{Name: "app-web-1", Project: "app", Service: "web", State: state, Health: health}, {Name: "other", Project: "blog", Service: "web", State: "exited"}}
}

// Something counts as working once all that ran before runs again, and is
// healthy if it can say so. Until then it's said what isn't.
func TestWaitUp(t *testing.T) {
	quick(t)
	up := map[string]bool{"web": true}
	s := &slow{containers: [][]priv.Container{nil, web("created", ""), web("running", "starting"), web("running", "healthy")}}
	var said []string
	if err := WaitUp(context.Background(), s, "app", up, time.Minute, func(l string) { said = append(said, l) }); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(said, "|"); got != "web has no container|app-web-1 isn't running|app-web-1 is starting|app-web-1 is healthy" {
		t.Error(got)
	}

	var not NotUpError
	err := WaitUp(context.Background(), &slow{containers: [][]priv.Container{web("running", "unhealthy")}}, "app", up, 20*time.Millisecond, func(string) {})
	if !errors.As(err, &not) || not.What != "app-web-1 is unhealthy" {
		t.Errorf("it doesn't come up: %v", err)
	}
	// It was done, but nobody knows how that went.
	if err = WaitUp(context.Background(), &slow{fails: 1}, "app", up, time.Minute, func(string) {}); err == nil || errors.As(err, &not) || !strings.Contains(err.Error(), "couldn't check") {
		t.Errorf("Docker can't be asked: %v", err)
	}
}

func TestWaitContainer(t *testing.T) {
	quick(t)
	s := &slow{fails: 1, containers: [][]priv.Container{nil, web("restarting", ""), web("running", "starting"), web("running", "")}}
	last := ""
	if err := WaitContainer(context.Background(), s, "app-web-1", func(l string) { last = l }); err != nil || last != "app-web-1 is running" || s.looks != 5 {
		t.Errorf("%v, said %q after %d looks", err, last, s.looks)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := WaitContainer(ctx, &slow{containers: [][]priv.Container{web("exited", "")}}, "app-web-1", func(string) {}); err == nil || err.Error() != "app-web-1 isn't running. Its log usually says why" {
		t.Error(err)
	}
}

// A tunnel works once it's connected. One that doesn't say is taken at its
// word that it runs.
func TestWaitTunnel(t *testing.T) {
	quick(t)
	tunnel := func(have bool, ready int) []priv.Tunnel {
		return []priv.Tunnel{{Name: "home", HaveReady: have, Ready: ready}}
	}
	last := ""
	say := func(l string) { last = l }
	if n, err := WaitTunnel(context.Background(), &slow{tunnels: [][]priv.Tunnel{nil, tunnel(true, 0), tunnel(true, 4)}}, "home", say); n != 4 || err != nil || last != "home has 4 connections to Cloudflare" {
		t.Errorf("%d, %v, said %q", n, err, last)
	}
	if n, err := WaitTunnel(context.Background(), &slow{tunnels: [][]priv.Tunnel{tunnel(false, 0)}}, "home", say); n != 0 || err != nil {
		t.Errorf("without a status page: %d, %v", n, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := WaitTunnel(ctx, &slow{tunnels: [][]priv.Tunnel{tunnel(true, 0)}}, "home", say); err == nil {
		t.Error("it never connected")
	}
}

// Sites are visited until all of them answer. When the time is up in the
// middle of a visit, one that was fine isn't named.
func TestWaitSites(t *testing.T) {
	quick(t)
	var visits atomic.Int32
	late := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if visits.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer late.Close()
	fine := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer fine.Close()
	last := ""
	if ok, bad, err := WaitSites(context.Background(), []string{late.URL, fine.URL}, time.Minute, func(l string) { last = l }); ok != 2 || len(bad) > 0 || err != nil || last != "all 2 sites answer" {
		t.Errorf("%d answer, %q don't, %v, said %q", ok, bad, err, last)
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer down.Close()
	visits.Store(0)
	stuck := make(chan struct{})
	once := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		if visits.Add(1) > 1 {
			<-stuck // the time runs out while it's asked again
		}
	}))
	defer once.Close()
	defer close(stuck)
	if ok, bad, _ := WaitSites(context.Background(), []string{down.URL, once.URL}, 300*time.Millisecond, func(string) {}); ok != 1 || len(bad) != 1 {
		t.Errorf("%d answer, and %q don't", ok, bad)
	}
}
