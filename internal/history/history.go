// Package history keeps a minute-by-minute record of the server's load,
// memory, network and disks, written by the background checks and drawn
// by the dashboard.
package history

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/aloglu/opsie/internal/metrics"
)

const (
	file = "metrics.jsonl"
	// Every is how often a sample is kept.
	Every = time.Minute
	// Keep is how far back the record goes.
	Keep = 8 * 24 * time.Hour
	// trimAt is how many lines the file grows to before old ones go:
	// a day over Keep, so trimming happens about once a day.
	trimAt = int((Keep + 24*time.Hour) / Every)
)

// Sample is one minute. Percentages are 0–100; Load is per core; Rx, Tx
// and IO (read, then written) are bytes per second.
type Sample struct {
	At   time.Time `json:"t"`
	CPU  float64   `json:"cpu"`
	Mem  float64   `json:"mem"`
	Swap float64   `json:"swap,omitempty"`
	Load float64   `json:"load"`
	Rx   float64   `json:"rx"`
	Tx   float64   `json:"tx"`
	// IO is missing from samples older than the reading.
	IO    []float64          `json:"io,omitempty"`
	Disks map[string]float64 `json:"disks,omitempty"`
}

// FromSnapshot takes a sample's values from a reading.
func FromSnapshot(s metrics.Snapshot) Sample {
	out := Sample{At: s.At, CPU: s.CPU, Mem: s.Mem.Percent, Rx: s.Net.RxRate, Tx: s.Net.TxRate}
	if s.IO.Ready {
		out.IO = []float64{s.IO.ReadRate, s.IO.WriteRate}
	}
	if s.Swap.Total > 0 {
		out.Swap = s.Swap.Percent
	}
	if s.Cores > 0 {
		out.Load = s.Load[0] / float64(s.Cores)
	}
	if len(s.Disks) > 0 {
		out.Disks = map[string]float64{}
		for _, d := range s.Disks {
			out.Disks[d.Mount] = d.Percent
		}
	}
	return out
}

// Recorder appends samples, at most one per Every.
type Recorder struct {
	Dir   string
	last  time.Time
	lines int
}

// Add records s if a minute has passed since the last one.
func (r *Recorder) Add(s Sample) error {
	if !r.last.IsZero() && s.At.Sub(r.last) < Every-5*time.Second {
		return nil
	}
	path := filepath.Join(r.Dir, file)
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
	info, statErr := f.Stat()
	f.Close()
	if err != nil {
		return err
	}
	if statErr == nil {
		prevSize := max(info.Size()-int64(len(line)+1), 0)
		appendRing(r.Dir, s, prevSize, info.Size(), info.ModTime().UnixNano())
	}
	r.last = s.At
	r.lines++
	if r.lines > trimAt {
		return r.trim(path, s.At)
	}
	return nil
}

// trim drops samples older than Keep.
func (r *Recorder) trim(path string, now time.Time) error {
	samples, err := readJSONL(path, now.Add(-Keep))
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
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil {
		_ = writeRing(r.Dir, samples, info.Size(), info.ModTime().UnixNano())
	}
	return nil
}

func countLines(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return bytes.Count(data, []byte("\n"))
}

// Read returns the samples in dir from since on, oldest first. It prefers
// the mmapped metrics.bin sidecar when up to date, falling back to
// metrics.jsonl and populating metrics.bin opportunistically.
func Read(dir string, since time.Time) ([]Sample, error) {
	path := filepath.Join(dir, file)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if samples, ok := readRing(dir, since, info); ok {
		return samples, nil
	}
	// Only read the full file to populate metrics.bin when dir is writable;
	// otherwise avoid parsing discarded prefix lines or pinning their memory.
	if !since.IsZero() && dirWritable(dir) {
		if all, err := readJSONL(path, time.Time{}); err == nil {
			_ = writeRing(dir, all, info.Size(), info.ModTime().UnixNano())
			start := sort.Search(len(all), func(i int) bool { return !all[i].At.Before(since) })
			if start == 0 {
				return all, nil
			}
			return slices.Clone(all[start:]), nil
		}
	}
	samples, err := readJSONL(path, since)
	if err == nil && since.IsZero() && dirWritable(dir) {
		_ = writeRing(dir, samples, info.Size(), info.ModTime().UnixNano())
	}
	return samples, err
}

func dirWritable(dir string) bool {
	return syscall.Access(dir, 2 /* W_OK */) == nil
}

func readJSONL(path string, since time.Time) ([]Sample, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := make([][]Sample, max(min(runtime.GOMAXPROCS(0), len(data)>>16), 1))
	var wg sync.WaitGroup
	for i := range parts {
		part := data
		if left := len(parts) - i; left > 1 {
			cut := len(data) / left
			if j := bytes.IndexByte(data[cut:], '\n'); j >= 0 {
				cut += j + 1
			} else {
				cut = len(data)
			}
			part, data = data[:cut], data[cut:]
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			est := bytes.Count(part, []byte{'\n'})
			local := make([]Sample, 0, est)
			ioSlab := make([]float64, 0, est*2)
			for len(part) > 0 {
				line := part
				if nl := bytes.IndexByte(part, '\n'); nl >= 0 {
					line, part = part[:nl], part[nl+1:]
				} else {
					part = nil
				}
				if len(line) < 2 {
					continue
				}
				s, keep, ok := parseSampleLine(line, since, &ioSlab)
				if !ok {
					if json.Unmarshal(line, &s) == nil && !s.At.Before(since) {
						local = append(local, s)
					}
					continue
				}
				if keep {
					local = append(local, s)
				}
			}
			parts[i] = local
		}()
	}
	wg.Wait()
	return slices.Concat(parts...), nil
}

// parseSampleLine parses one metrics.jsonl line without reflection. ok is
// false if the line uses uncommon JSON formatting, in which case the caller
// falls back to encoding/json. keep is false when the sample is older than
// since (skipped before allocating Disks or IO).
func parseSampleLine(line []byte, since time.Time, ioSlab *[]float64) (s Sample, keep, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != '{' {
		return s, false, false
	}
	i++
	haveAt := false
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == ',') {
			i++
		}
		if i >= len(line) {
			return s, false, false
		}
		if line[i] == '}' {
			if !haveAt {
				return s, false, false
			}
			return s, !s.At.Before(since), true
		}
		if line[i] != '"' {
			return s, false, false
		}
		i++
		kStart := i
		for i < len(line) && line[i] != '"' {
			if line[i] == '\\' {
				return s, false, false
			}
			i++
		}
		if i >= len(line) {
			return s, false, false
		}
		key := line[kStart:i]
		i++ // closing '"'
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) || line[i] != ':' {
			return s, false, false
		}
		i++
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			return s, false, false
		}
		switch string(key) {
		case "t":
			if line[i] != '"' {
				return s, false, false
			}
			i++
			vStart := i
			for i < len(line) && line[i] != '"' {
				i++
			}
			if i >= len(line) {
				return s, false, false
			}
			at, parsed := parseRFC3339Fast(line[vStart:i])
			if !parsed {
				return s, false, false
			}
			s.At = at
			haveAt = true
			if !since.IsZero() && at.Before(since) {
				return s, false, true
			}
			i++
		case "cpu":
			v, next, parsed := parseJSONFloat(line, i)
			if !parsed {
				return s, false, false
			}
			s.CPU, i = v, next
		case "mem":
			v, next, parsed := parseJSONFloat(line, i)
			if !parsed {
				return s, false, false
			}
			s.Mem, i = v, next
		case "swap":
			v, next, parsed := parseJSONFloat(line, i)
			if !parsed {
				return s, false, false
			}
			s.Swap, i = v, next
		case "load":
			v, next, parsed := parseJSONFloat(line, i)
			if !parsed {
				return s, false, false
			}
			s.Load, i = v, next
		case "rx":
			v, next, parsed := parseJSONFloat(line, i)
			if !parsed {
				return s, false, false
			}
			s.Rx, i = v, next
		case "tx":
			v, next, parsed := parseJSONFloat(line, i)
			if !parsed {
				return s, false, false
			}
			s.Tx, i = v, next
		case "io":
			if line[i] != '[' {
				return s, false, false
			}
			i++
			var arr [2]float64
			n := 0
			for i < len(line) {
				for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == ',') {
					i++
				}
				if i < len(line) && line[i] == ']' {
					i++
					break
				}
				v, next, parsed := parseJSONFloat(line, i)
				if !parsed {
					return s, false, false
				}
				if n < 2 {
					arr[n] = v
					n++
				} else {
					if s.IO == nil {
						s.IO = append([]float64{}, arr[0], arr[1])
					}
					s.IO = append(s.IO, v)
					n++
				}
				i = next
			}
			if s.IO == nil && n > 0 {
				base := len(*ioSlab)
				*ioSlab = append(*ioSlab, arr[:n]...)
				s.IO = (*ioSlab)[base : base+n : base+n]
			}
		case "disks":
			if line[i] != '{' {
				return s, false, false
			}
			i++
			disks := make(map[string]float64, 2)
			for i < len(line) {
				for i < len(line) && (line[i] == ' ' || line[i] == '\t' || line[i] == ',') {
					i++
				}
				if i < len(line) && line[i] == '}' {
					i++
					break
				}
				if i >= len(line) || line[i] != '"' {
					return s, false, false
				}
				i++
				mStart := i
				for i < len(line) && line[i] != '"' {
					if line[i] == '\\' {
						return s, false, false
					}
					i++
				}
				if i >= len(line) {
					return s, false, false
				}
				mntB := line[mStart:i]
				i++
				for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
					i++
				}
				if i >= len(line) || line[i] != ':' {
					return s, false, false
				}
				i++
				v, next, parsed := parseJSONFloat(line, i)
				if !parsed {
					return s, false, false
				}
				mnt := "/"
				if len(mntB) != 1 || mntB[0] != '/' {
					mnt = string(mntB)
				}
				disks[mnt] = v
				i = next
			}
			s.Disks = disks
		default:
			return s, false, false
		}
	}
	return s, false, false
}

func parseJSONFloat(b []byte, i int) (float64, int, bool) {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	start := i
	if i < len(b) && b[i] == '-' {
		i++
	}
	digits := false
	hasDot := false
	hasExp := false
	for i < len(b) {
		c := b[i]
		if c >= '0' && c <= '9' {
			digits = true
			i++
		} else if c == '.' && !hasDot && !hasExp {
			hasDot = true
			i++
		} else if (c == 'e' || c == 'E') && !hasExp {
			hasExp = true
			i++
			if i < len(b) && (b[i] == '+' || b[i] == '-') {
				i++
			}
		} else {
			break
		}
	}
	if !digits || (i < len(b) && (b[i] == '.' || b[i] == 'e' || b[i] == 'E')) {
		return 0, start, false
	}
	if !hasExp && b[start] != '-' {
		var whole, frac uint64
		scale := 1.0
		dot := false
		for j := start; j < i; j++ {
			c := b[j]
			if c == '.' {
				dot = true
				continue
			}
			if dot {
				frac = frac*10 + uint64(c-'0')
				scale *= 10
			} else {
				whole = whole*10 + uint64(c-'0')
			}
		}
		if whole < 1e15 && scale <= 1e15 {
			return float64(whole) + float64(frac)/scale, i, true
		}
	}
	v, err := strconv.ParseFloat(string(b[start:i]), 64)
	if err != nil {
		return 0, start, false
	}
	return v, i, true
}

// parseRFC3339Fast parses an RFC3339 / RFC3339Nano timestamp without layout
// scanning overhead.
func parseRFC3339Fast(b []byte) (time.Time, bool) {
	// Minimum: "2006-01-02T15:04:05Z" (20 bytes)
	if len(b) < 20 || b[4] != '-' || b[7] != '-' || (b[10] != 'T' && b[10] != 't') || b[13] != ':' || b[16] != ':' {
		return time.Time{}, false
	}
	d2 := func(i int) (int, bool) {
		a, c := b[i]-'0', b[i+1]-'0'
		if a > 9 || c > 9 {
			return 0, false
		}
		return int(a)*10 + int(c), true
	}
	y1, ok1 := d2(0)
	y2, ok2 := d2(2)
	mon, ok3 := d2(5)
	day, ok4 := d2(8)
	hr, ok5 := d2(11)
	mn, ok6 := d2(14)
	sec, ok7 := d2(17)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) ||
		mon < 1 || mon > 12 || day < 1 || day > 31 || hr > 23 || mn > 59 || sec > 59 {
		return time.Time{}, false
	}
	year := y1*100 + y2
	i := 19
	nsec := 0
	if i < len(b) && b[i] == '.' {
		i++
		fracStart := i
		mult := 100_000_000
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			if mult > 0 {
				nsec += int(b[i]-'0') * mult
				mult /= 10
			}
			i++
		}
		if i == fracStart {
			return time.Time{}, false
		}
	}
	if i >= len(b) {
		return time.Time{}, false
	}
	// Fast civil-to-Unix-seconds conversion (avoids time.Date overhead).
	y := year
	if mon <= 2 {
		y--
	}
	era := y / 400
	yoe := y - era*400
	mAdj := mon - 3
	if mon <= 2 {
		mAdj = mon + 9
	}
	doy := (153*mAdj+2)/5 + day - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	days := int64(era*146097 + doe - 719468)
	secUnix := days*86400 + int64(hr*3600+mn*60+sec)
	if b[i] == 'Z' || b[i] == 'z' {
		if i+1 != len(b) {
			return time.Time{}, false
		}
		return time.Unix(secUnix, int64(nsec)).UTC(), true
	}
	if (b[i] == '+' || b[i] == '-') && i+6 == len(b) && b[i+3] == ':' {
		oh, okH := d2(i + 1)
		om, okM := d2(i + 4)
		if !okH || !okM {
			return time.Time{}, false
		}
		off := (oh*60 + om) * 60
		if b[i] == '-' {
			off = -off
		}
		if off == 0 {
			return time.Unix(secUnix, int64(nsec)).UTC(), true
		}
		return time.Unix(secUnix-int64(off), int64(nsec)).In(cachedZone(off)), true
	}
	return time.Time{}, false
}

var fixedZones sync.Map

func cachedZone(off int) *time.Location {
	if z, ok := fixedZones.Load(off); ok {
		return z.(*time.Location)
	}
	z := time.FixedZone("", off)
	fixedZones.Store(off, z)
	return z
}

// readLines reads a file of JSON lines, oldest first, leaving out what's
// from before since. The history is the first thing opsie shows, so its
// lines are decoded on every core.
func readLines[T any](path string, since time.Time, at func(*T) time.Time) ([]T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := make([][]T, max(min(runtime.GOMAXPROCS(0), len(data)>>16), 1))
	var wg sync.WaitGroup
	for i := range parts {
		// Each takes its share, to the end of a line.
		part := data
		if left := len(parts) - i; left > 1 {
			cut := len(data) / left
			if j := bytes.IndexByte(data[cut:], '\n'); j >= 0 {
				cut += j + 1
			} else {
				cut = len(data)
			}
			part, data = data[:cut], data[cut:]
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for line := range bytes.Lines(part) {
				var s T
				if json.Unmarshal(line, &s) == nil && !at(&s).Before(since) {
					parts[i] = append(parts[i], s)
				}
			}
		}()
	}
	wg.Wait()
	return slices.Concat(parts...), nil
}

// Bucket is the samples in one stretch of time.
type Bucket struct {
	Avg, Max float64
	N        int
}

// Buckets splits [from, to) into n equal stretches and summarizes what
// pick returns for the samples in each; pick's false skips a sample.
func Buckets(samples []Sample, from, to time.Time, n int, pick func(Sample) (float64, bool)) []Bucket {
	if n <= 0 {
		return nil
	}
	out := make([]Bucket, n)
	if !to.After(from) {
		return out
	}
	span := to.Sub(from)
	start := sort.Search(len(samples), func(i int) bool { return !samples[i].At.Before(from) })
	for j := start; j < len(samples); j++ {
		s := samples[j]
		if !s.At.Before(to) {
			break
		}
		v, ok := pick(s)
		if !ok {
			continue
		}
		i := int(float64(s.At.Sub(from)) / float64(span) * float64(n))
		i = min(max(i, 0), n-1)
		b := &out[i]
		b.Avg = (b.Avg*float64(b.N) + v) / float64(b.N+1)
		b.Max = max(b.Max, v)
		b.N++
	}
	return out
}

// Stats are the lowest, average and highest of what pick returns.
func Stats(samples []Sample, since time.Time, pick func(Sample) (float64, bool)) (low, avg, high float64, n int) {
	start := sort.Search(len(samples), func(i int) bool { return !samples[i].At.Before(since) })
	for j := start; j < len(samples); j++ {
		s := samples[j]
		v, ok := pick(s)
		if !ok {
			continue
		}
		if n == 0 || v < low {
			low = v
		}
		high = max(high, v)
		avg = (avg*float64(n) + v) / float64(n+1)
		n++
	}
	return low, avg, high, n
}
