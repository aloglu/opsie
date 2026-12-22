package tui

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// A run is a finished job as it's kept: what it was, each step and how
// long it took, how it went, and what its commands printed. They're kept
// in runs.jsonl beside the audit log, the newest last, up to maxRuns.

const maxRuns = 200

type runStep struct {
	Name  string        `json:"name"`
	About string        `json:"about,omitempty"`
	State string        `json:"state"` // done, failed, skipped
	Took  time.Duration `json:"took,omitempty"`
}

type runRecord struct {
	ID      int64     `json:"id"`
	Title   string    `json:"title"`
	Done    string    `json:"done"`
	Keys    []string  `json:"keys,omitempty"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended"`
	State   string    `json:"state"` // done, failed, stopped
	Err     string    `json:"err,omitempty"`
	Result  string    `json:"result,omitempty"`
	Meant   string    `json:"meant,omitempty"`
	Steps   []runStep `json:"steps"`
	Out     []string  `json:"out,omitempty"`
	// Last is only in runs of before: the end of the log of what didn't come
	// up, which is in Out now.
	Last []string `json:"last_words,omitempty"`
	// Partly is a job that did only some of what it was asked.
	Partly bool `json:"partly,omitempty"`
	// Left is a job that went on after opsie was closed.
	Left bool `json:"left,omitempty"`
}

func (r runRecord) failed() bool { return r.State == "failed" }

func (m *Model) runsFile() string { return filepath.Join(m.env.Paths.State, "runs.jsonl") }

// recordOf is a finished job as a run.
func recordOf(j *job) runRecord {
	j.mu.Lock()
	defer j.mu.Unlock()
	r := runRecord{ID: j.id, Title: j.title, Done: j.done, Keys: j.keys, Started: j.started, Ended: j.ended,
		Err: j.err, Result: j.result, Meant: j.meant, Out: append([]string{}, j.out...), Partly: j.partly, Left: j.left}
	switch j.state {
	case runFailed:
		r.State = "failed"
	case runStopped:
		r.State = "stopped"
	default:
		r.State = "done"
	}
	for _, s := range j.steps {
		st := runStep{Name: s.name, About: cmp.Or(s.note, s.about)}
		switch s.state {
		case stepDone:
			st.State = "done"
		case stepFailed:
			st.State = "failed"
		default:
			st.State = "skipped"
		}
		if !s.started.IsZero() && !s.ended.IsZero() {
			st.Took = s.ended.Sub(s.started)
		}
		r.Steps = append(r.Steps, st)
	}
	return r
}

// saveRun keeps a finished job, here and on disk.
func (m *Model) saveRun(j *job) {
	r := recordOf(j)
	m.loadRuns()
	m.runs = append(m.runs, r)
	if len(m.runs) > maxRuns {
		m.runs = m.runs[len(m.runs)-maxRuns:]
	}
	path := m.runsFile()
	if path == "" || m.env.Paths.State == "" || j.told {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	// Rewritten whole when it's grown past its size; appended otherwise.
	if info, err := os.Stat(path); err == nil && info.Size() > 4<<20 {
		tmp := path + ".tmp"
		if f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			enc := json.NewEncoder(f)
			for _, r := range m.runs {
				_ = enc.Encode(r)
			}
			f.Close()
			_ = os.Rename(tmp, path)
		}
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(r)
}

// loadRuns reads the kept runs, once.
func (m *Model) loadRuns() {
	if m.runsRead {
		return
	}
	m.runsRead = true
	f, err := os.Open(m.runsFile())
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	for sc.Scan() {
		var r runRecord
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.ID != 0 {
			m.runs = append(m.runs, r)
		}
	}
	if len(m.runs) > maxRuns {
		m.runs = m.runs[len(m.runs)-maxRuns:]
	}
}

// runNamed is the kept run with an id, as text.
func (m *Model) runNamed(id string) (runRecord, bool) {
	m.loadRuns()
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return runRecord{}, false
	}
	for i := len(m.runs) - 1; i >= 0; i-- {
		if m.runs[i].ID == n {
			return m.runs[i], true
		}
	}
	return runRecord{}, false
}

func runKey(id int64) string { return fmt.Sprint("run:", id) }
