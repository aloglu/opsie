package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"
)

// Each app's CPU is kept apart from the server's readings, and for a day
// only: a line names every app, so eight days of them would make the
// server's own history slow to read for a chart few people open.
const (
	appsFile = "apps.jsonl"
	// AppsKeep is how far back each app's record goes.
	AppsKeep   = 25 * time.Hour
	appsTrimAt = int((AppsKeep + 24*time.Hour) / Every)
)

// AppSample is a minute of each app's CPU, as Docker counts it: 100% is
// one core. An app is a Compose project, or a container on its own.
type AppSample struct {
	At  time.Time          `json:"t"`
	CPU map[string]float64 `json:"cpu"`
}

// Use is the CPU time a container has used since it started, and the app
// it belongs to.
type Use struct {
	App  string
	Usec uint64
}

// AppRecorder turns readings of how much CPU time each container has used
// into each app's share of the server over the minute between them.
type AppRecorder struct {
	Dir   string
	last  time.Time
	prev  map[string]uint64
	lines int
}

// Add takes a reading, by container ID, and records the minute since the
// last one kept once a minute has passed. A container that has only just
// started, or started again, counts from the next reading.
func (r *AppRecorder) Add(now time.Time, used map[string]Use) error {
	if r.prev != nil && now.Sub(r.last) < Every-5*time.Second {
		return nil
	}
	prev, last := r.prev, r.last
	r.prev, r.last = map[string]uint64{}, now
	for id, u := range used {
		r.prev[id] = u.Usec
	}
	if prev == nil {
		return nil
	}
	span := now.Sub(last)
	if span <= 0 || span > 10*Every {
		// Too long between readings to say when the time was used.
		return nil
	}
	s := AppSample{At: now, CPU: map[string]float64{}}
	for id, u := range used {
		was, ok := prev[id]
		if !ok || u.Usec < was {
			continue
		}
		s.CPU[u.App] += float64(u.Usec-was) / float64(span.Microseconds()) * 100
	}
	for app, v := range s.CPU {
		s.CPU[app] = math.Round(v*100) / 100
	}
	return r.write(s)
}

func (r *AppRecorder) write(s AppSample) error {
	path := filepath.Join(r.Dir, appsFile)
	if r.lines == 0 {
		r.lines = countLines(path)
	}
	line, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	f.Close()
	if err != nil {
		return err
	}
	r.lines++
	if r.lines <= appsTrimAt {
		return nil
	}
	samples, err := readApps(path, s.At.Add(-AppsKeep))
	if err != nil {
		return err
	}
	var b bytes.Buffer
	for _, s := range samples {
		line, _ := json.Marshal(s)
		b.Write(append(line, '\n'))
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		return err
	}
	r.lines = len(samples)
	return os.Rename(tmp, path)
}

// ReadApps returns each app's minutes in dir from since on, oldest first.
func ReadApps(dir string, since time.Time) ([]AppSample, error) {
	return readApps(filepath.Join(dir, appsFile), since)
}

func readApps(path string, since time.Time) ([]AppSample, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []AppSample
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var s AppSample
		if json.Unmarshal(sc.Bytes(), &s) != nil || s.At.Before(since) {
			continue
		}
		out = append(out, s)
	}
	return out, sc.Err()
}

// AppSamples are one app's minutes as samples, with its CPU where the
// server's is, so Buckets and Stats work on them; a minute it wasn't
// running is left out.
func AppSamples(list []AppSample, app string) []Sample {
	var out []Sample
	for _, s := range list {
		if v, ok := s.CPU[app]; ok {
			out = append(out, Sample{At: s.At, CPU: v})
		}
	}
	return out
}
