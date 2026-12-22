package priv

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// Timeout bounds an operation. Backing up or restoring a big app takes
// as long as copying it does, which can be hours. Pulling and building
// images can take a long time on a slow connection; everything else is
// quick.
func Timeout(op string) time.Duration {
	switch op {
	case "backup.create", "backup.restore", "backup.verify":
		return 12 * time.Hour
	case "apt.upgrade", "apt.autoremove":
		// Stopped halfway, these leave packages that don't work.
		return 3 * time.Hour
	case "compose.update", "compose.rollback", "compose.up", "backup.size", "disk.usage", "apt.update", "apt.auto-on", "fail2ban.install", "ufw.install":
		return 30 * time.Minute
	}
	return 3 * time.Minute
}

// Serve answers requests from in until it closes, which happens when the
// dashboard exits. Requests run concurrently.
//
// What's being read then is dropped, but what changes the server is always
// seen through, whether opsie was quit or the connection broke: an update
// that's killed halfway can leave an app, or the packages, in pieces. How it
// went is left for the next dashboard (see Left).
func Serve(in io.Reader, out io.Writer) error {
	if os.Geteuid() != 0 {
		return errors.New("the helper runs as root; opsie starts it with sudo")
	}
	// A broken connection hangs up on the helper, and its output has nowhere
	// to go. Go ends a process for each of these unless they're asked for.
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE, syscall.SIGTERM)
	defer signal.Stop(signals)
	stop := make(chan struct{})
	go func() {
		for s := range signals {
			if s == syscall.SIGTERM {
				close(stop)
				return
			}
		}
	}()
	go func() { _, _ = ResumePaused(context.Background()) }()
	return serve(in, out, stop)
}

// readsEnd is how long what's only being read gets to stop.
const readsEnd = 5 * time.Second

func serve(in io.Reader, out io.Writer, stop <-chan struct{}) error {
	readCtx, dropReads := context.WithCancel(context.Background())
	defer dropReads()
	var (
		wmu sync.Mutex
		enc = json.NewEncoder(out)

		reading, changing sync.WaitGroup

		mu    sync.Mutex
		doing = map[uint64]*Left{} // the changes being made
		alone bool                 // nobody waits for them any more
	)
	answer := func(r response) {
		wmu.Lock()
		_ = enc.Encode(r)
		wmu.Unlock()
	}
	run := func(ctx context.Context, req request) response {
		// What the operation prints on the way goes back as it prints it,
		// ahead of the answer.
		return handle(WithProgress(ctx, func(line string) {
			answer(response{ID: req.ID, Progress: line})
		}), req)
	}
	start := func(req request) {
		if access, ok := OpAccess(req.Op); !ok || access == AccessRead {
			reading.Add(1)
			go func() {
				defer reading.Done()
				answer(run(readCtx, req))
			}()
			return
		}
		l := newLeft(req)
		mu.Lock()
		doing[req.ID] = l
		mu.Unlock()
		changing.Add(1)
		go func() {
			defer changing.Done()
			resp := run(context.Background(), req)
			mu.Lock()
			delete(doing, req.ID)
			left := alone
			mu.Unlock()
			if left {
				l.finish(resp)
				return
			}
			answer(resp)
		}()
	}

	requests, ended := make(chan request), make(chan error, 1)
	go func() {
		dec := json.NewDecoder(bufio.NewReaderSize(in, 64<<10))
		for {
			var req request
			if err := dec.Decode(&req); err != nil {
				ended <- err
				return
			}
			requests <- req
		}
	}()
	var err error
	for open := true; open; {
		select {
		case req := <-requests:
			start(req)
		case err = <-ended:
			open = false
		case <-stop:
			open = false
		}
	}
	dropReads()
	mu.Lock()
	alone = true
	for _, l := range doing {
		l.leave()
	}
	mu.Unlock()
	changing.Wait()
	done := make(chan struct{})
	go func() { reading.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(readsEnd):
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func handle(parent context.Context, req request) (resp response) {
	resp.ID = req.ID
	defer func() {
		if r := recover(); r != nil {
			resp.Err = fmt.Sprintf("helper crashed running %s: %v", req.Op, r)
		}
	}()
	op, ok := ops[req.Op]
	if !ok {
		resp.Err = fmt.Sprintf("unknown operation %q", req.Op)
		return resp
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, Timeout(req.Op))
	defer cancel()
	data, err := op(ctx, req.Args)
	if err != nil {
		resp.Err = err.Error()
		// What was done before it went wrong goes along, like the backup
		// that was made when the app then didn't start again.
		if raw, merr := json.Marshal(data); merr == nil && data != nil {
			resp.Data = raw
		}
		return resp
	}
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			resp.Err = err.Error()
			return resp
		}
		resp.Data = raw
	}
	return resp
}
