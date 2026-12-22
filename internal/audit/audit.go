// Package audit keeps a record of every change opsie makes to the server.
package audit

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

var logMu sync.Mutex

// RedactArgs hides sensitive arguments before writing to the audit log.
func RedactArgs(args map[string]string) map[string]string {
	if _, ok := args["identity"]; !ok {
		return args
	}
	out := maps.Clone(args)
	out["identity"] = "(hidden)"
	return out
}

// Entry is one line of the audit log.
type Entry struct {
	Time   time.Time         `json:"time"`
	Action string            `json:"action"`
	Args   map[string]string `json:"args,omitempty"`
	// Result is "requested" before an action runs, then "ok" or "failed".
	Result string `json:"result"`
	Error  string `json:"error,omitempty"`
	// Was is what an app ran before it was updated.
	Was []Image `json:"was,omitempty"`
	// By is Schedule for what opsie did by itself, at its time, and
	// "agent:" with its name for an AI agent that isn't on the server.
	By string `json:"by,omitempty"`
}

// Schedule is who did what nobody asked for just then.
const Schedule = "schedule"

// Image is one that a container ran: what it's called, exactly which one that
// was, and its own version, when it has one.
type Image struct {
	Ref     string `json:"ref"`
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
}

// Log appends e to the log at path as a line of JSON.
func Log(path string, e Entry) error {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.Args = RedactArgs(e.Args)
	logMu.Lock()
	defer logMu.Unlock()
	uid, gid := targetOwner(path)
	if err := mkdirAllOwned(filepath.Dir(path), 0o700, uid, gid); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxSize {
		trim(path, uid, gid)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if uid >= 0 {
		_ = f.Chown(uid, gid)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// targetOwner finds the non-root uid/gid that owns path (or its nearest
// existing parent) when the current process is running as root. This keeps
// root-run services (like opsie-mcp.service) from locking a user out of
// their own audit log.
func targetOwner(path string) (int, int) {
	if os.Geteuid() != 0 {
		return -1, -1
	}
	for cur := path; ; {
		if info, err := os.Stat(cur); err == nil {
			if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != 0 {
				return int(st.Uid), int(st.Gid)
			}
			// Stop walking once we hit an existing directory owned by root
			// (e.g. /root or /tmp) unless we haven't checked parents of a
			// nonexistent file yet.
			if cur != path {
				return -1, -1
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return -1, -1
		}
		cur = parent
	}
}

func mkdirAllOwned(dir string, perm os.FileMode, uid, gid int) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	parent := filepath.Dir(dir)
	if parent != dir {
		if err := mkdirAllOwned(parent, perm, uid, gid); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, perm); err != nil && !os.IsExist(err) {
		return err
	}
	if uid >= 0 {
		_ = os.Chown(dir, uid, gid)
	}
	return nil
}

// maxSize is how big the log grows before its older half goes: years of
// normal use.
const maxSize = 2 << 20

// trim keeps the newer half of the log.
func trim(path string, uid, gid int) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	half := data[len(data)/2:]
	if i := strings.IndexByte(string(half), '\n'); i >= 0 {
		half = half[i+1:]
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(half); err != nil {
		tmp.Close()
		return
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return
	}
	if uid >= 0 {
		_ = tmp.Chown(uid, gid)
	}
	if tmp.Close() == nil {
		_ = os.Rename(tmp.Name(), path)
	}
}

// Done is an action with how it ended.
type Done struct {
	Entry
	// Unfinished is an action that started but has no result: opsie was
	// closed or the connection dropped while it ran.
	Unfinished bool
	// Asked is when it began. Time is when it ended.
	Asked time.Time
}

// Decides reports whether an action settled which images an app runs: it was
// updated, or went back. Making its containers again from the images it has
// doesn't, nor does what failed.
func (d Done) Decides() bool {
	return d.Result == "ok" && (d.Action == "compose.rollback" || d.Action == "compose.update" && d.Args["mode"] != "recreate")
}

// Left are the updates that apps were rolled back from, by app: the newest
// images there were then, as "ref=digest" pairs. They aren't wanted again, only
// the ones after them. An app that was updated since has none.
func Left(list []Done) map[string][]string {
	left, decided := map[string][]string{}, map[string]bool{}
	for _, a := range list {
		p := a.Args["project"]
		if p == "" || decided[p] || !a.Decides() {
			continue
		}
		if decided[p] = true; a.Action == "compose.rollback" {
			left[p] = strings.Fields(a.Args["left"])
		}
	}
	return left
}

// Read returns the last n actions, newest first.
func Read(path string, n int) []Done {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var all []Done
	var open []int // indexes of requests without a result yet
	for _, line := range strings.Split(string(data), "\n") {
		var e Entry
		if json.Unmarshal([]byte(line), &e) != nil || e.Action == "" {
			continue
		}
		if e.Result == "requested" {
			open = append(open, len(all))
			all = append(all, Done{Entry: e, Unfinished: true, Asked: e.Time})
			continue
		}
		matched := false
		for i, at := range open {
			if all[at].Action == e.Action && maps.Equal(all[at].Args, e.Args) {
				all[at] = Done{Entry: e, Asked: all[at].Asked}
				open = append(open[:i], open[i+1:]...)
				matched = true
				break
			}
		}
		if !matched {
			all = append(all, Done{Entry: e, Asked: e.Time})
		}
	}
	slices.Reverse(all)
	if len(all) > n {
		all = all[:n]
	}
	return all
}
