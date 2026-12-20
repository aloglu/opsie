package priv

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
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
	case "compose.update", "compose.rollback", "compose.up", "backup.size", "apt.autoremove", "disk.usage", "apt.update", "apt.upgrade", "apt.auto-on", "fail2ban.install", "ufw.install":
		return 30 * time.Minute
	}
	return 3 * time.Minute
}

// Serve answers requests from in until it closes, which happens when the
// dashboard exits. Requests run concurrently.
func Serve(in io.Reader, out io.Writer) error {
	if os.Geteuid() != 0 {
		return errors.New("the helper runs as root; opsie starts it with sudo")
	}
	serveCtx, cancelServe := context.WithCancel(context.Background())
	defer cancelServe()
	dec := json.NewDecoder(bufio.NewReaderSize(in, 64<<10))
	enc := json.NewEncoder(out)
	var (
		wmu sync.Mutex
		wg  sync.WaitGroup
	)
	for {
		var req request
		if err := dec.Decode(&req); err != nil {
			cancelServe()
			wg.Wait()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			// What the operation prints on the way goes back as it
			// prints it, ahead of the answer.
			ctx := WithProgress(serveCtx, func(line string) {
				wmu.Lock()
				_ = enc.Encode(response{ID: req.ID, Progress: line})
				wmu.Unlock()
			})
			resp := handle(ctx, req)
			wmu.Lock()
			_ = enc.Encode(resp)
			wmu.Unlock()
		}()
	}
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
