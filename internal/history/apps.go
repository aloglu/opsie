package history

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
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
	file lineFile[AppSample]
	last time.Time
	prev map[string]Use
}

// Apps records what the apps use, in dir, and Services what the system's
// services do.
func Apps(dir string) *AppRecorder     { return usesIn(filepath.Join(dir, appsFile)) }
func Services(dir string) *AppRecorder { return usesIn(filepath.Join(dir, servicesFile)) }

func usesIn(path string) *AppRecorder {
	return &AppRecorder{file: lineFile[AppSample]{path: path, keep: AppsKeep, trimAt: appsTrimAt, at: func(s *AppSample) time.Time { return s.At }}}
}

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
	var prevSize int64
	if preInfo, err := os.Stat(r.file.path); err == nil {
		prevSize = preInfo.Size()
	}
	if err := r.file.add(s); err != nil {
		return err
	}
	appendAppsBin(r.file.path, s, prevSize)
	return nil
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
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if samples, ok := readAppsBin(path, since, info); ok {
		return samples, nil
	}
	dir := filepath.Dir(path)
	if !since.IsZero() && !dirWritable(dir) {
		return readLines(path, since, func(s *AppSample) time.Time { return s.At })
	}
	all, err := readLines(path, time.Time{}, func(s *AppSample) time.Time { return s.At })
	if err != nil {
		return nil, err
	}
	if dirWritable(dir) {
		_ = writeAppsBin(path, all, info.Size(), info.ModTime().UnixNano())
	}
	if since.IsZero() {
		return all, nil
	}
	start := sort.Search(len(all), func(i int) bool { return !all[i].At.Before(since) })
	if start == 0 {
		return all, nil
	}
	return slices.Clone(all[start:]), nil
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
