package priv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"syscall"
	"time"

	"github.com/aloglu/opsie/internal/audit"
)

// Job says what an operation is part of, for showing it as that again when
// the dashboard that asked for it is gone.
type Job struct {
	Title string `json:"title"`
	Done  string `json:"done,omitempty"`
	// Label, Op and Args are the action, which may be more than the one
	// operation.
	Label string            `json:"label,omitempty"`
	Op    string            `json:"op,omitempty"`
	Args  map[string]string `json:"args,omitempty"`
	Keys  []string          `json:"keys,omitempty"`
	// Steps are its steps by name, and At the one this is.
	Steps []string `json:"steps,omitempty"`
	At    int      `json:"at,omitempty"`
	// Back and BackTo are what going back needs, after an update.
	Back   string `json:"back,omitempty"`
	BackTo string `json:"back_to,omitempty"`
}

type jobKey struct{}

// WithJob has the operations run with ctx know what they're part of.
func WithJob(ctx context.Context, j Job) context.Context { return context.WithValue(ctx, jobKey{}, &j) }

func jobOf(ctx context.Context) *Job {
	j, _ := ctx.Value(jobKey{}).(*Job)
	return j
}

// Left is a change that was still being made when the dashboard that asked
// for it was closed or lost its connection. The helper sees it through and
// writes down how it went, for the next dashboard to tell.
type Left struct {
	ID   string            `json:"id"`
	User string            `json:"user"`
	Op   string            `json:"op"`
	Args map[string]string `json:"args,omitempty"`
	Job  *Job              `json:"job,omitempty"`

	Started time.Time       `json:"started"`
	Ended   time.Time       `json:"ended,omitzero"`
	Err     string          `json:"err,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	// Running is whether it's still going, as of being read.
	Running bool `json:"running,omitempty"`
	// Told is when a dashboard first heard how it went.
	Told time.Time `json:"told,omitzero"`

	// lock is held for as long as it's going, however it ends.
	lock *os.File
}

func leftDir() string { return filepath.Join(stateDir, "left") }

func (l *Left) file() string { return filepath.Join(leftDir(), l.ID+".json") }

func newLeft(req request) *Left {
	now := time.Now()
	l := &Left{ID: strconv.FormatInt(now.UnixNano(), 10) + "-" + strconv.FormatUint(req.ID, 10), User: caller(req.Args),
		Op: req.Op, Args: audit.RedactArgs(req.Args), Started: now}
	if req.Job != nil {
		j := *req.Job
		j.Args = audit.RedactArgs(j.Args)
		l.Job = &j
	}
	return l
}

// leave writes down that it's going on without anyone waiting for it.
func (l *Left) leave() {
	if os.MkdirAll(leftDir(), 0o700) != nil {
		return
	}
	// Locked before it has its name, so it's never seen without.
	tmp, err := os.CreateTemp(leftDir(), ".left-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if syscall.Flock(int(tmp.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil || json.NewEncoder(tmp).Encode(l) != nil ||
		os.Rename(tmp.Name(), l.file()) != nil {
		tmp.Close()
		return
	}
	l.lock = tmp
}

// finish writes down how it went.
func (l *Left) finish(r response) {
	l.Ended, l.Err, l.Data = time.Now(), r.Err, r.Data
	if data, err := json.Marshal(l); err == nil {
		_ = writeFileAtomic(l.file(), data, 0o600)
	}
	if l.lock != nil {
		l.lock.Close()
	}
}

// errCutShort is what became of one that never got to say.
const errCutShort = "it was cut short, as when the server restarts, so it may be half done"

const (
	// leftKept is how long one is kept that nobody came back to, and toldKept
	// how long once it's told: two dashboards may be waiting for it.
	leftKept = 30 * 24 * time.Hour
	toldKept = time.Hour
)

func readLeft(path string) (Left, bool) {
	var l Left
	f, err := os.Open(path)
	if err != nil {
		return l, false
	}
	defer f.Close()
	if json.NewDecoder(f).Decode(&l) != nil || l.file() != path {
		return l, false
	}
	if l.Ended.IsZero() {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
			l.Running = true
			return l, true
		}
		// It may have ended between the two.
		if again, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(again, &l)
		}
		if l.Ended.IsZero() {
			l.Ended, l.Err = l.Started, errCutShort
		}
	}
	return l, true
}

// opLeft lists the changes that were left to finish by themselves, the
// oldest first. With an id it's that one, which isn't listed again once it's
// over: whoever asks by name tells how it went.
func opLeft(_ context.Context, args map[string]string) (any, error) {
	files, _ := filepath.Glob(filepath.Join(leftDir(), "*.json"))
	out := []Left{}
	for _, path := range files {
		l, ok := readLeft(path)
		if !ok || l.User != caller(args) {
			continue
		}
		if !l.Running && time.Since(l.Ended) > leftKept || !l.Told.IsZero() && time.Since(l.Told) > toldKept {
			_ = os.Remove(path)
			continue
		}
		if id := args["id"]; id != "" {
			if l.ID != id {
				continue
			}
			if !l.Running && l.Told.IsZero() {
				told := l
				told.Told = time.Now()
				if data, err := json.Marshal(told); err != nil || writeFileAtomic(path, data, 0o600) != nil {
					_ = os.Remove(path) // told twice is worse than once
				}
			}
		} else if !l.Told.IsZero() {
			continue
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out, nil
}
