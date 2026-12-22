package history

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/sites"
)

func TestRecordReadAndTrim(t *testing.T) {
	dir := t.TempDir()
	r := &Recorder{Dir: dir}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	// Ten days, one sample a minute, offered every 30 seconds.
	for i := 0; i < 10*24*60*2; i++ {
		at := start.Add(time.Duration(i) * 30 * time.Second)
		if err := r.Add(Sample{At: at, CPU: float64(i % 100), Disks: map[string]float64{"/": 50}}); err != nil {
			t.Fatal(err)
		}
	}
	end := start.Add(10 * 24 * time.Hour)
	all, err := Read(dir, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if oldest := end.Sub(all[0].At); oldest > Keep+25*time.Hour || oldest < Keep {
		t.Errorf("oldest sample is %v old", oldest)
	}
	if gap := all[1].At.Sub(all[0].At); gap != time.Minute {
		t.Errorf("samples %v apart", gap)
	}
	if info, _ := os.Stat(filepath.Join(dir, file)); info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
	day, _ := Read(dir, end.Add(-24*time.Hour))
	if len(day) < 1430 || len(day) > 1441 {
		t.Errorf("%d samples in a day", len(day))
	}
}

func TestBucketsAndStats(t *testing.T) {
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	var s []Sample
	for i := 0; i < 60; i++ {
		s = append(s, Sample{At: from.Add(time.Duration(i) * time.Minute), CPU: float64(i)})
	}
	cpu := func(x Sample) (float64, bool) { return x.CPU, true }
	b := Buckets(s, from, from.Add(time.Hour), 6, cpu)
	if b[0].N != 10 || b[0].Avg != 4.5 || b[0].Max != 9 || b[5].Max != 59 {
		t.Errorf("%+v", b)
	}
	// A stretch with nothing in it stays empty.
	b = Buckets(s, from, from.Add(2*time.Hour), 4, cpu)
	if b[3].N != 0 {
		t.Errorf("%+v", b[3])
	}
	low, avg, high, n := Stats(s, from.Add(30*time.Minute), cpu)
	if low != 30 || high != 59 || avg != 44.5 || n != 30 {
		t.Error(low, avg, high, n)
	}
}

func TestFromSnapshot(t *testing.T) {
	s := FromSnapshot(metrics.Snapshot{CPU: 40, Cores: 2, Load: [3]float64{3, 0, 0}, Mem: metrics.Memory{Percent: 60},
		Disks: []metrics.Disk{{Mount: "/", Percent: 47}}})
	if s.Load != 1.5 || s.Disks["/"] != 47 || s.Swap != 0 {
		t.Errorf("%+v", s)
	}
}

func TestAppRecorder(t *testing.T) {
	dir := t.TempDir()
	r := Apps(dir)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	minute := uint64(time.Minute.Microseconds())
	// Two days of readings every 30 seconds: web uses a whole core, in two
	// containers of half a core each; db a tenth of one.
	for i := 0; i < 2*24*60*2; i++ {
		at := start.Add(time.Duration(i) * 30 * time.Second)
		n := uint64(i)
		used := map[string]Use{
			"w1": {App: "web", Usec: n * minute / 4},
			"w2": {App: "web", Usec: n * minute / 4},
			"d1": {App: "db", Usec: n * minute / 20},
		}
		if i == 100 {
			// db started again: its time counts from zero.
			used["d1"] = Use{App: "db", Usec: 0}
		}
		if err := r.Add(at, used); err != nil {
			t.Fatal(err)
		}
	}
	end := start.Add(2 * 24 * time.Hour)
	all, err := ReadApps(dir, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if oldest := end.Sub(all[0].At); oldest > AppsKeep+25*time.Hour || oldest < AppsKeep {
		t.Errorf("oldest minute is %v old", oldest)
	}
	last := all[len(all)-1]
	if last.CPU["web"] != 100 || last.CPU["db"] != 10 {
		t.Errorf("last minute %v, want web 100 and db 10", last.CPU)
	}
	cpu := func(s *AppSample, app string) (float64, bool) { v, ok := s.CPU[app]; return v, ok }
	web := AppSamples(all, "web", cpu)
	if len(web) != len(all) || web[0].CPU != 100 {
		t.Errorf("web's samples: %d of %d, first %v", len(web), len(all), web[0].CPU)
	}
	if len(AppSamples(all, "gone", cpu)) != 0 {
		t.Error("an app that never ran has no samples")
	}
}

// Memory is what was held at the end of the minute, and the network what
// came and went in it. What can't be read isn't 0, and neither is what an
// older opsie didn't record.
func TestAppsMemoryAndNetwork(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	old := `{"t":"2026-10-31T23:59:00Z","cpu":{"web":1.5}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "apps.jsonl"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Apps(dir)
	for i, used := range []map[string]Use{
		{
			"w1": {App: "web", Mem: 100, HaveMem: true, Rx: 1000, Tx: 500, HaveNet: true},
			"w2": {App: "web", Mem: 50, HaveMem: true, Rx: 0, Tx: 0, HaveNet: true},
			"h":  {App: "host", Mem: 7, HaveMem: true},
			"v1": {App: "old", Usec: 1},
		},
		{
			"w1": {App: "web", Mem: 200, HaveMem: true, Rx: 1000 + 60*10, Tx: 500 + 60*4, HaveNet: true},
			"w2": {App: "web", Mem: 60, HaveMem: true, Rx: 60 * 5, Tx: 0, HaveNet: true},
			"h":  {App: "host", Mem: 8, HaveMem: true},
			"v1": {App: "old", Usec: 1},
			"n":  {App: "new", Mem: 9, HaveMem: true, Rx: 1 << 30, Tx: 1 << 30, HaveNet: true},
		},
		{
			// w1's network counts from zero again.
			"w1": {App: "web", Mem: 200, HaveMem: true, Rx: 5, Tx: 5, HaveNet: true},
		},
	} {
		if err := r.Add(start.Add(time.Duration(i)*time.Minute), used); err != nil {
			t.Fatal(err)
		}
	}
	all, err := ReadApps(dir, time.Time{})
	if err != nil || len(all) != 3 {
		t.Fatalf("%d minutes, %v", len(all), err)
	}
	if all[0].Mem != nil || all[0].Rx != nil || all[0].CPU["web"] != 1.5 {
		t.Errorf("an older opsie's minute is %+v", all[0])
	}
	s := all[1]
	if s.Mem["web"] != 260 || s.Rx["web"] != 15 || s.Tx["web"] != 4 {
		t.Errorf("web is %v, ↓ %v ↑ %v", s.Mem["web"], s.Rx["web"], s.Tx["web"])
	}
	if _, ok := s.Rx["host"]; ok || s.Mem["host"] != 8 {
		t.Errorf("an app on the server's network: %+v", s)
	}
	if _, ok := s.Mem["old"]; ok {
		t.Error("memory that couldn't be read was recorded")
	}
	if _, ok := s.Rx["new"]; ok || s.Mem["new"] != 9 {
		t.Errorf("one that only just started: %+v", s)
	}
	if _, ok := all[2].Rx["web"]; ok {
		t.Errorf("a network that started again: %+v", all[2])
	}

	// Services have a file of their own.
	sv := Services(dir)
	for i := range 2 {
		at := start.Add(time.Duration(i) * time.Minute)
		if !sv.Due(at) {
			t.Error("a minute later there's nothing due")
		}
		if err := sv.Add(at, map[string]Use{"ssh": {App: "ssh", Usec: uint64(i) * 6e5, Mem: 5, HaveMem: true}}); err != nil {
			t.Fatal(err)
		}
	}
	if sv.Due(start.Add(90 * time.Second)) {
		t.Error("due again within the minute")
	}
	if got, _ := ReadServices(dir, time.Time{}); len(got) != 1 || got[0].CPU["ssh"] != 1 || got[0].Mem["ssh"] != 5 {
		t.Errorf("services: %+v", got)
	}
}

// Each visit is kept once, however often the checks go on with what it found.
func TestSites(t *testing.T) {
	dir := t.TempDir()
	r := Sites(dir)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	a := sites.Result{URL: "https://a.example.com", At: start, Status: 200, Took: 123456 * time.Microsecond}
	b := sites.Result{URL: "https://b.example.com", At: start.Add(time.Second), Status: 502}
	for _, round := range [][]sites.Result{{a, b}, {a, b}, nil} {
		if err := r.Add(round); err != nil {
			t.Fatal(err)
		}
	}
	b.At = b.At.Add(time.Minute)
	r.Add([]sites.Result{a, b})
	all, err := ReadSites(dir, time.Time{})
	if err != nil || len(all) != 2 {
		t.Fatalf("%d rounds, %v", len(all), err)
	}
	if s := all[0]; s.Took[a.URL] != 123.5 || s.Down[b.URL] == "" || !s.At.Equal(start.Add(time.Second)) {
		t.Errorf("the first round is %+v", s)
	}
	if s := all[1]; len(s.Took) != 0 || len(s.Down) != 1 {
		t.Errorf("only b was visited again: %+v", s)
	}
}

// What's old goes, and a file that stays big isn't trimmed for every line.
func TestLineFileTrims(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.jsonl")
	f := lineFile[SiteSample]{path: path, keep: 10 * time.Minute, trimAt: 15, at: func(s *SiteSample) time.Time { return s.At }}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	most := 0
	for i := range 100 {
		if err := f.add(SiteSample{At: start.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
		if n := countLines(path); n != f.lines {
			t.Fatalf("%d lines, not %d", n, f.lines)
		}
		most = max(most, f.lines)
	}
	if most > 22 || f.lines < 10 {
		t.Errorf("it grew to %d lines and has %d", most, f.lines)
	}
}

func TestRingStaleSidecarAndLosslessFloat64(t *testing.T) {
	dir := t.TempDir()
	rec := &Recorder{Dir: dir}
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	s1 := Sample{At: t0, CPU: 12.5, Mem: 45.25, Rx: 1234567890.5, Tx: 987654321.25, IO: []float64{1024.5, 2048.75}, Disks: map[string]float64{"/": 33.33}}
	if err := rec.Add(s1); err != nil {
		t.Fatal(err)
	}
	// Simulate an external writer appending directly to metrics.jsonl (making
	// metrics.bin stale before the next Recorder.Add).
	s2 := Sample{At: t0.Add(time.Minute), CPU: 77.7, Mem: 50, Disks: map[string]float64{"/": 34}}
	line, _ := json.Marshal(s2)
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()

	s3 := Sample{At: t0.Add(2 * time.Minute), CPU: 25, Mem: 55, Disks: map[string]float64{"/": 35}}
	if err := rec.Add(s3); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d samples, want 3 (stale ring dropped external sample): %+v", len(got), got)
	}
	if got[0].Rx != s1.Rx || got[0].Tx != s1.Tx || got[0].IO[0] != s1.IO[0] || got[0].IO[1] != s1.IO[1] {
		t.Errorf("float64 precision lost: got %+v, want %+v", got[0], s1)
	}
	if got[1].CPU != s2.CPU {
		t.Errorf("middle sample CPU=%v, want %v", got[1].CPU, s2.CPU)
	}
	// A long mount path (>63 bytes) must not be silently dropped: sidecar falls back to JSONL.
	longMount := "/" + strings.Repeat("a", 80)
	s4 := Sample{At: t0.Add(3 * time.Minute), CPU: 30, Disks: map[string]float64{"/": 35, longMount: 42}}
	if err := rec.Add(s4); err != nil {
		t.Fatal(err)
	}
	got, err = Read(dir, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[3].Disks[longMount] != 42 {
		t.Fatalf("long mount disk dropped: %+v", got[len(got)-1].Disks)
	}
}

func TestAppsBinLongNamesAndStaleRecovery(t *testing.T) {
	dir := t.TempDir()
	rec := Services(dir)
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	longSvc := strings.Repeat("systemd-long-service-name-", 4) + "svc"
	_ = rec.Add(t0, map[string]Use{"a": {App: longSvc, Usec: 1000, Mem: 1024, HaveMem: true}})
	if err := rec.Add(t0.Add(time.Minute), map[string]Use{"a": {App: longSvc, Usec: 2000, Mem: 2048, HaveMem: true}}); err != nil {
		t.Fatal(err)
	}
	// External append to services.jsonl so services.bin falls behind.
	ext := AppSample{At: t0.Add(2 * time.Minute), CPU: map[string]float64{longSvc: 12.5}, Mem: map[string]float64{longSvc: 3072}}
	line, _ := json.Marshal(ext)
	f, err := os.OpenFile(filepath.Join(dir, servicesFile), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()

	if err := rec.Add(t0.Add(3*time.Minute), map[string]Use{"a": {App: longSvc, Usec: 4000, Mem: 4096, HaveMem: true}}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadServices(dir, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[1].CPU[longSvc] != 12.5 || got[2].Mem[longSvc] != 4096 {
		t.Fatalf("unexpected services samples (%d): %+v", len(got), got)
	}
}

func TestFastParsersRejectMalformed(t *testing.T) {
	if _, _, ok := parseJSONFloat([]byte("1.2.3"), 0); ok {
		t.Error("parseJSONFloat accepted 1.2.3")
	}
	for _, bad := range []string{
		"2026-13-01T00:00:00Z",
		"2026-01-32T00:00:00Z",
		"2026-01-01T25:00:00Z",
		"2026-01-01T00:00:00.Z",
	} {
		if _, ok := parseRFC3339Fast([]byte(bad)); ok {
			t.Errorf("parseRFC3339Fast accepted %q", bad)
		}
	}
}

// Times are read by hand, as there are very many of them, and come out as Go
// would read them.
func TestTimesAreReadRight(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	zones := []*time.Location{time.UTC, time.FixedZone("", 3*3600), time.FixedZone("", -(9*3600 + 1800)), time.FixedZone("", 5*3600+45*60)}
	for range 5000 {
		at := time.Unix(r.Int63n(4e9)-1e9, r.Int63n(1e9)).In(zones[r.Intn(len(zones))])
		for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02T15:04:05.000Z07:00"} {
			text := at.Format(layout)
			want, err := time.Parse(time.RFC3339Nano, text)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := parseRFC3339Fast([]byte(text))
			if !ok || !got.Equal(want) {
				t.Fatalf("%s is read as %v", text, got)
			}
			_, a := got.Zone()
			if _, b := want.Zone(); a != b {
				t.Fatalf("%s is read as %v, another zone", text, got)
			}
		}
	}
	for _, day := range []string{"2024-02-29", "2000-02-29", "2100-03-01", "1970-01-01", "1969-12-31"} {
		text := day + "T23:59:59Z"
		if got, ok := parseRFC3339Fast([]byte(text)); !ok || got.Format(time.RFC3339) != text {
			t.Errorf("%s is read as %v", text, got)
		}
	}
	for _, bad := range []string{"", "2026-01-01", "2026-01-01T00:00:00", "2026-01-01T00:00:00+0300", "2026-01-01T00:00:00+0a:00", "2026-01-01 00:00:00Z", "2026-01-01T00:00:00Zx", "202x-01-01T00:00:00Z"} {
		if got, ok := parseRFC3339Fast([]byte(bad)); ok {
			t.Errorf("%q is read as %v", bad, got)
		}
	}
}

// What the apps did is in lines anyone can read, with a file beside it that's
// quicker. Without that one, or with one of before, the lines count.
func TestAppsWithoutTheQuickFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, appsFile)
	start := time.Now().UTC().Truncate(time.Minute).Add(-10 * time.Minute)
	var lines []string
	for i := range 10 {
		line, _ := json.Marshal(AppSample{At: start.Add(time.Duration(i) * time.Minute), CPU: map[string]float64{"photos": float64(i)}})
		lines = append(lines, string(line))
	}
	write := func(n int) {
		if err := os.WriteFile(path, []byte(strings.Join(lines[:n], "\n")+"\nnot a line\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	look := func(since time.Time) []AppSample {
		t.Helper()
		got, err := ReadApps(dir, since)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	write(6)
	if got := look(time.Time{}); len(got) != 6 || got[5].CPU["photos"] != 5 {
		t.Fatalf("%+v", got)
	}
	// It wrote the quick one, and reads that.
	if got := look(start.Add(4 * time.Minute)); len(got) != 2 || !got[0].At.Equal(start.Add(4*time.Minute)) {
		t.Errorf("from the fourth minute on it's %+v", got)
	}
	write(10)
	if got := look(start.Add(8 * time.Minute)); len(got) != 2 || got[1].CPU["photos"] != 9 {
		t.Errorf("with more lines it's %+v", got)
	}
	if got := look(time.Now().Add(time.Hour)); len(got) != 0 {
		t.Errorf("from later on it's %+v", got)
	}
	if _, err := ReadServices(dir, time.Time{}); !os.IsNotExist(err) {
		t.Errorf("with no file: %v", err)
	}
}
