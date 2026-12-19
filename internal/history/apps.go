package history

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"
)

// What each app and each of the system's services used is kept apart from the
// server's readings, and for a day only: a line names every one of them, so
// eight days would make the server's own history slow to read for charts few
// people open.
const (
	appsFile     = "apps.jsonl"
	servicesFile = "services.jsonl"
	// AppsKeep is how far back those records go.
	AppsKeep   = 25 * time.Hour
	appsTrimAt = int((AppsKeep + 24*time.Hour) / Every)
)

// AppSample is a minute of what each app used: its CPU, where 100% is one
// core, the bytes of memory it held at the end, and the bytes a second it
// received and sent. An app is a Compose project, or a container on its own.
// The system's services are kept the same way, without a network.
//
// Who isn't in a map wasn't measured, which isn't the same as 0: it didn't
// run, its readings can't be had, or an older opsie recorded only the CPU.
type AppSample struct {
	At  time.Time          `json:"t"`
	CPU map[string]float64 `json:"cpu"`
	Mem map[string]float64 `json:"mem,omitempty"`
	Rx  map[string]float64 `json:"rx,omitempty"`
	Tx  map[string]float64 `json:"tx,omitempty"`
}

// Use is what a container has used, and the app it belongs to: the CPU time
// and the bytes over the network since it started, and its memory now.
type Use struct {
	App     string
	Usec    uint64
	Mem     uint64
	HaveMem bool
	Rx, Tx  uint64
	HaveNet bool
}

// AppRecorder turns readings of what each container has used into what each
// app did in the minute between them.
type AppRecorder struct {
	dir, file string
	last      time.Time
	prev      map[string]Use
	lines     int
}

// Apps records what the apps use, in dir, and Services what the system's
// services do.
func Apps(dir string) *AppRecorder     { return &AppRecorder{dir: dir, file: appsFile} }
func Services(dir string) *AppRecorder { return &AppRecorder{dir: dir, file: servicesFile} }

// Due reports whether a minute has passed since the last reading kept, so
// nothing has to be read for Add to leave it.
func (r *AppRecorder) Due(now time.Time) bool {
	return r.prev == nil || now.Sub(r.last) >= Every-5*time.Second
}

// Add takes a reading, by container ID, and records the minute since the
// last one kept once a minute has passed. A container that has only just
// started, or started again, counts from the next reading.
func (r *AppRecorder) Add(now time.Time, used map[string]Use) error {
	if !r.Due(now) {
		return nil
	}
	prev, last := r.prev, r.last
	r.prev, r.last = used, now
	if used == nil {
		r.prev = map[string]Use{}
	}
	if prev == nil {
		return nil
	}
	span := now.Sub(last)
	if span <= 0 || span > 10*Every {
		// Too long between readings to say when it was used.
		return nil
	}
	s := AppSample{At: now, CPU: map[string]float64{}, Mem: map[string]float64{}, Rx: map[string]float64{}, Tx: map[string]float64{}}
	for id, u := range used {
		if u.HaveMem {
			s.Mem[u.App] += float64(u.Mem)
		}
		was, ok := prev[id]
		if !ok || u.Usec < was.Usec {
			continue
		}
		s.CPU[u.App] += float64(u.Usec-was.Usec) / float64(span.Microseconds()) * 100
		if u.HaveNet && was.HaveNet && u.Rx >= was.Rx && u.Tx >= was.Tx {
			s.Rx[u.App] += float64(u.Rx-was.Rx) / span.Seconds()
			s.Tx[u.App] += float64(u.Tx-was.Tx) / span.Seconds()
		}
	}
	for app, v := range s.CPU {
		s.CPU[app] = math.Round(v*100) / 100
	}
	for _, rates := range []map[string]float64{s.Rx, s.Tx} {
		for app, v := range rates {
			rates[app] = math.Round(v)
		}
	}
	return r.write(s)
}

func (r *AppRecorder) write(s AppSample) error {
	path := filepath.Join(r.dir, r.file)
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

// ReadServices is the same for the system's services, by name without
// ".service".
func ReadServices(dir string, since time.Time) ([]AppSample, error) {
	return readApps(filepath.Join(dir, servicesFile), since)
}

func readApps(path string, since time.Time) ([]AppSample, error) {
	return readLines(path, since, func(s *AppSample) time.Time { return s.At })
}

// AppSamples are one app's minutes as samples, so Buckets and Stats work on
// them, with what pick returns where the server's CPU is. A minute in which
// pick has nothing is left out.
func AppSamples(list []AppSample, app string, pick func(s *AppSample, app string) (float64, bool)) []Sample {
	var out []Sample
	for i := range list {
		if v, ok := pick(&list[i], app); ok {
			out = append(out, Sample{At: list[i].At, CPU: v})
		}
	}
	return out
}
