// Package speedtest measures the server's internet connection against
// Cloudflare's speed test (speed.cloudflare.com): how long a round trip
// takes, and how fast it downloads and uploads.
package speedtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	base = "https://speed.cloudflare.com"
	// Each direction runs for this long on this many connections, or
	// until it has moved its cap of data: a fast line would otherwise
	// move gigabytes.
	streams  = 4
	duration = 8 * time.Second
	warmup   = time.Second
	downCap  = 500 << 20
	upCap    = 250 << 20
	downPart = 50 << 20
	upPart   = 10 << 20
	// keep is how many results are remembered.
	keep = 20
)

// Result is one finished test.
type Result struct {
	At time.Time `json:"at"`
	// Down and Up are in bits per second.
	Down float64 `json:"down"`
	Up   float64 `json:"up"`
	// Ping is the usual round trip; Jitter is how much it varies.
	Ping   time.Duration `json:"ping"`
	Jitter time.Duration `json:"jitter"`
	// Server is the Cloudflare data center that answered, like "FRA".
	Server string `json:"server,omitempty"`
	// Moved is how much data the test used.
	Moved uint64 `json:"moved"`
}

// every is how often the speed so far is worked out.
const every = 100 * time.Millisecond

// Part is a part of a test.
type Part int

const (
	Latency Part = iota
	Download
	Upload
	Done
)

// Test is a test in progress. What it has found can be read while it runs.
type Test struct {
	mu   sync.Mutex
	res  Result
	part Part
	// far is how far the part it's on is, 0 to 1.
	far float64
	// URL is the server to test against; empty is Cloudflare's.
	URL string
}

// Found is what it has found so far, and the part it's on.
func (t *Test) Found() (Result, Part) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.res, t.part
}

// Far is how much of it is done, 0 to 1. A direction is over when its time or
// its data is up, so it's as far as the one that's closer.
func (t *Test) Far() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	from := [...]float64{0, .1, .55, 1, 1} // where each part starts
	return from[t.part] + t.far*(from[t.part+1]-from[t.part])
}

// along notes how far the part it's on is. It never goes back.
func (t *Test) along(far float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.far = max(t.far, min(far, 1))
}

func (t *Test) note(f func(r *Result)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f(&t.res)
}

func (t *Test) on(p Part) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.part, t.far = p, 0
}

func (t *Test) url(path string) string {
	if t.URL != "" {
		return t.URL + path
	}
	return base + path
}

// Run does the whole test. It takes about twenty seconds.
func (t *Test) Run(ctx context.Context) (Result, error) {
	for _, part := range []func(context.Context) error{t.Latency, t.Download, t.Upload} {
		if err := part(ctx); err != nil {
			r, _ := t.Found()
			return r, err
		}
	}
	r, _ := t.Found()
	return r, nil
}

func newClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		MaxConnsPerHost:     streams * 2,
		MaxIdleConnsPerHost: streams * 2,
		ForceAttemptHTTP2:   false,
		Proxy:               http.ProxyFromEnvironment,
	}}
}

// Latency is the first part: which data center answers, and how fast.
func (t *Test) Latency(ctx context.Context) error {
	client := newClient()
	defer client.CloseIdleConnections()
	t.on(Latency)
	t.note(func(r *Result) { *r = Result{At: time.Now()} })
	server := t.server(ctx, client)
	t.note(func(r *Result) { r.Server = server })
	ping, jitter, err := t.ping(ctx, client)
	if err != nil {
		return fmt.Errorf("couldn't reach the speed test: %w", err)
	}
	t.note(func(r *Result) { r.Ping, r.Jitter = ping, jitter })
	t.on(Download)
	return nil
}

// Download is the second part.
func (t *Test) Download(ctx context.Context) error {
	client := newClient()
	defer client.CloseIdleConnections()
	down, moved, err := t.measure(ctx, downCap, func(r *Result, bps float64) { r.Down = bps }, func(ctx context.Context, count func(int)) error {
		req, err := http.NewRequestWithContext(ctx, "GET", t.url(fmt.Sprintf("/__down?bytes=%d", downPart)), nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "opsie")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("the speed test answered %s", resp.Status)
		}
		buf := make([]byte, 64<<10)
		for {
			n, err := resp.Body.Read(buf)
			count(n)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	t.note(func(r *Result) { r.Down, r.Moved = down, r.Moved+moved })
	t.on(Upload)
	return nil
}

// Upload is the last part.
func (t *Test) Upload(ctx context.Context) error {
	client := newClient()
	defer client.CloseIdleConnections()
	up, moved, err := t.measure(ctx, upCap, func(r *Result, bps float64) { r.Up = bps }, func(ctx context.Context, count func(int)) error {
		req, err := http.NewRequestWithContext(ctx, "POST", t.url("/__up"), &zeros{left: upPart, count: count})
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "opsie")
		req.Header.Set("Content-Type", "application/octet-stream")
		req.ContentLength = upPart
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		if resp.StatusCode != 200 {
			return fmt.Errorf("the speed test answered %s", resp.Status)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("upload: %w", err)
	}
	t.note(func(r *Result) { r.Up, r.Moved = up, r.Moved+moved })
	t.on(Done)
	return nil
}

// server asks which data center is answering; "" when it won't say.
func (t *Test) server(ctx context.Context, client *http.Client) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", t.url("/cdn-cgi/trace"), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "opsie")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	for _, line := range strings.Split(string(body), "\n") {
		if v, ok := strings.CutPrefix(line, "colo="); ok && len(v) <= 8 {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ping times a few empty requests on one connection. The first opens the
// connection, so it isn't counted.
func (t *Test) ping(ctx context.Context, client *http.Client) (ping, jitter time.Duration, err error) {
	var times []time.Duration
	const pings = 9
	for i := range pings {
		t.along(float64(i) / pings)
		rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		req, err := http.NewRequestWithContext(rctx, "GET", t.url("/__down?bytes=0"), nil)
		if err != nil {
			cancel()
			return 0, 0, err
		}
		req.Header.Set("User-Agent", "opsie")
		start := time.Now()
		resp, rerr := client.Do(req)
		if rerr == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				rerr = fmt.Errorf("it answered %s", resp.Status)
			}
		}
		took := time.Since(start)
		cancel()
		if rerr != nil {
			err = rerr
			continue
		}
		if i > 0 {
			times = append(times, took)
			t.note(func(r *Result) { r.Ping = median(times) })
		}
	}
	if len(times) == 0 {
		if err == nil {
			err = errors.New("no answer")
		}
		return 0, 0, err
	}
	var diff time.Duration
	for i := 1; i < len(times); i++ {
		d := times[i] - times[i-1]
		if d < 0 {
			d = -d
		}
		diff += d
	}
	if len(times) > 1 {
		jitter = diff / time.Duration(len(times)-1)
	}
	return median(times), jitter, nil
}

func median(times []time.Duration) time.Duration {
	times = slices.Sorted(slices.Values(times))
	return times[len(times)/2]
}

// measure runs one transfer after another on each stream until the time
// or the data is up, and returns the speed in bits per second, not
// counting the first second while the connections get up to speed.
func (t *Test) measure(ctx context.Context, limit uint64, found func(r *Result, bps float64), one func(ctx context.Context, count func(int)) error) (bps float64, moved uint64, err error) {
	ctx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	var total atomic.Uint64
	start := time.Now()
	var warm atomic.Uint64 // what had moved when the warm-up ended
	timer := time.AfterFunc(warmup, func() { warm.Store(total.Load()) })
	defer timer.Stop()
	count := func(n int) {
		if n <= 0 {
			return
		}
		if total.Add(uint64(n)) >= limit {
			cancel()
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for i := 0; i < streams; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				if e := one(ctx, count); e != nil && ctx.Err() == nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = e
					}
					mu.Unlock()
					return
				}
			}
		}()
	}
	// speed is what it comes to so far.
	speed := func() float64 {
		elapsed, all, before := time.Since(start), total.Load(), warm.Load()
		if elapsed > 2*warmup && before > 0 && before < all {
			return float64(all-before) * 8 / (elapsed - warmup).Seconds()
		}
		return float64(all) * 8 / elapsed.Seconds()
	}
	ended, noted := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(noted)
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-ended:
				return
			case <-tick.C:
				t.note(func(r *Result) { found(r, speed()) })
				t.along(max(float64(time.Since(start))/float64(duration), float64(total.Load())/float64(limit)))
			}
		}
	}()
	wg.Wait()
	moved, bps = total.Load(), speed()
	close(ended)
	<-noted
	if moved == 0 {
		if firstErr == nil {
			firstErr = errors.New("nothing got through")
		}
		return 0, 0, firstErr
	}
	return bps, moved, nil
}

// zeros is an upload body of left zero bytes.
type zeros struct {
	left  int
	count func(int)
}

func (z *zeros) Read(p []byte) (int, error) {
	if z.left <= 0 {
		return 0, io.EOF
	}
	n := min(len(p), z.left)
	clear(p[:n])
	z.left -= n
	z.count(n)
	return n, nil
}

// Load reads the remembered results, newest first.
func Load(path string) []Result {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []Result
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

// Save remembers a result along with the earlier ones.
func Save(path string, r Result) ([]Result, error) {
	list := append([]Result{r}, Load(path)...)
	if len(list) > keep {
		list = list[:keep]
	}
	data, err := json.Marshal(list)
	if err != nil {
		return list, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return list, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return list, err
	}
	return list, os.Rename(tmp, path)
}
