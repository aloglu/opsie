package agents

import (
	"bufio"
	"encoding/gob"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"
)

// The agents' logs run to gigabytes and only grow at the end, so each file
// is read once: what it said is kept, and the next reading goes on where
// the last one stopped.

// readerVersion changes when what's kept of a log does; files of another
// version are read again.
const readerVersion = 1

// Reader reads the agents' logs and remembers what it read.
type Reader struct {
	mu    sync.Mutex
	path  string
	ready bool
	files map[string]*fileLog
}

// NewReader makes a reader that keeps what it read in a file, for the next
// launch, or only in memory when path is "".
func NewReader(path string) *Reader { return &Reader{path: path} }

// shared is for Read: one process reading again and again.
var shared = NewReader("")

// Read finds the agents installed for the user whose home this is and adds
// up their logs.
func Read(home string, now time.Time) []Agent { return shared.Read(home, now) }

// event is one answer of a model: when, and what went through it.
type event struct {
	At time.Time
	// Key tells answers that are written more than once apart, or is 0.
	Key uint64
	// Model, Session and Version are places in the file's Names.
	Model, Session, Version uint32
	Tokens                  Tokens
}

// fileLog is what one log file said.
type fileLog struct {
	// Size and Mod are the file's when it was read, and Offset how far.
	Size, Offset int64
	Mod          time.Time
	Names        []string
	Events       []event

	// What Codex says along the way: the count so far, the model now in
	// use, and the last limits.
	Prev      Tokens
	Model     string
	Version   string
	VersionAt time.Time
	Limits    []codexWindow
	LimitsAt  time.Time
	Plan      string
}

// name is a text's place in Names; few different ones come by.
func (f *fileLog) name(s string) uint32 {
	for i, n := range f.Names {
		if n == s {
			return uint32(i)
		}
	}
	f.Names = append(f.Names, s)
	return uint32(len(f.Names) - 1)
}

func fnv64aString(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}

func (f *fileLog) add(at time.Time, key, model, session, version string, t Tokens) {
	e := event{At: at, Model: f.name(model), Session: f.name(session), Version: f.name(version), Tokens: t}
	if key != "" {
		e.Key = fnv64aString(key)
	}
	f.Events = append(f.Events, e)
}

// kept is how the reader's file is written.
type kept struct {
	Version int
	Files   map[string]*fileLog
}

func (r *Reader) load() {
	r.ready, r.files = true, map[string]*fileLog{}
	if r.path == "" {
		return
	}
	f, err := os.Open(r.path)
	if err != nil {
		return
	}
	defer f.Close()
	var k kept
	if gob.NewDecoder(bufio.NewReader(f)).Decode(&k) == nil && k.Version == readerVersion && k.Files != nil {
		r.files = k.Files
	}
}

func (r *Reader) save() {
	if r.path == "" || os.MkdirAll(filepath.Dir(r.path), 0o700) != nil {
		return
	}
	tmp := r.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	w := bufio.NewWriter(f)
	err = gob.NewEncoder(w).Encode(kept{readerVersion, r.files})
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err != nil || cerr != nil {
		_ = os.Remove(tmp)
		return
	}
	_ = os.Rename(tmp, r.path)
}

// agentLogs are an agent's log files and how their lines are read.
type agentLogs struct {
	files []string
	line  func(f *fileLog, line []byte)
}

// Read finds the agents and adds up their logs, reading only what was
// added to them since the last time.
func (r *Reader) Read(home string, now time.Time) []Agent {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.ready {
		r.load()
	}
	var claude, codex, agy agentLogs
	claudeDir, codexDir, agyDirs := filepath.Join(home, ".claude"), filepath.Join(home, ".codex"), antigravityDirs(home)
	haveClaude, haveCodex := isDir(claudeDir), isDir(codexDir)
	if haveClaude {
		claude = agentLogs{recentLogs(filepath.Join(claudeDir, "projects"), now), claudeLine}
	}
	if haveCodex {
		codex = agentLogs{recentLogs(filepath.Join(codexDir, "sessions"), now), codexLine}
	}
	agy.line = antigravityLine
	for _, dir := range agyDirs {
		agy.files = append(agy.files, recentTranscripts(filepath.Join(dir, "brain"), now)...)
	}
	r.update(now, claude, codex, agy)

	var out []Agent
	if haveClaude {
		out = append(out, readClaude(r.logs(claude.files), now))
	}
	if haveCodex {
		out = append(out, readCodex(r.logs(codex.files), now))
	}
	if len(agyDirs) > 0 {
		out = append(out, readAntigravity(home, agyDirs, r.logs(agy.files), now))
	}
	return out
}

func (r *Reader) logs(paths []string) []*fileLog {
	var out []*fileLog
	for _, path := range paths {
		if f := r.files[path]; f != nil {
			out = append(out, f)
		}
	}
	return out
}

// update reads what's new in every file, several at once.
func (r *Reader) update(now time.Time, all ...agentLogs) {
	type job struct {
		path string
		size int64
		log  *fileLog
		line func(*fileLog, []byte)
	}
	var jobs []job
	next := map[string]*fileLog{}
	for _, logs := range all {
		for _, path := range logs.files {
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			f := r.files[path]
			same := f != nil && f.Size == info.Size() && f.Mod.Equal(info.ModTime())
			// A file that didn't grow but changed was written anew.
			if f == nil || !same && info.Size() <= f.Size {
				f = &fileLog{}
			}
			next[path] = f
			if !same {
				f.Mod = info.ModTime()
				jobs = append(jobs, job{path, info.Size() - f.Offset, f, logs.line})
			}
		}
	}
	changed := len(jobs) > 0 || len(next) != len(r.files)
	r.files = next
	// The longest first, so none is left to wait for at the end.
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].size > jobs[j].size })
	queue := make(chan job)
	var wg sync.WaitGroup
	for range min(len(jobs), runtime.GOMAXPROCS(0)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				j.log.read(j.path, j.line)
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()
	// Days that no longer count go.
	for _, f := range r.files {
		old := now.Add(-(Days + 1) * 24 * time.Hour)
		n := 0
		for _, e := range f.Events {
			if !e.At.Before(old) {
				f.Events[n] = e
				n++
			}
		}
		f.Events = f.Events[:n]
	}
	if changed {
		r.save()
	}
}

// read goes on from where the last reading stopped.
func (f *fileLog) read(path string, line func(*fileLog, []byte)) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	if _, err := file.Seek(f.Offset, io.SeekStart); err != nil {
		return
	}
	r := bufio.NewReaderSize(file, 64<<10)
	var long []byte
	for {
		part, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			long = append(long, part...)
			continue
		}
		whole := part
		if len(long) > 0 {
			long = append(long, part...)
			whole = long
		}
		// A last line still being written is left for the next time.
		if err != nil && (len(whole) == 0 || !json.Valid(whole)) {
			break
		}
		line(f, whole)
		f.Offset += int64(len(whole))
		if cap(long) > 1<<20 {
			long = nil // release huge tool-output line buffers promptly
		} else {
			long = long[:0]
		}
		if err != nil {
			break
		}
	}
	f.Size = f.Offset
	if info, err := file.Stat(); err == nil && info.Size() > f.Size {
		f.Size = info.Size()
	}
}
