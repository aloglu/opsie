package history

import (
	"github.com/aloglu/opsie/internal/sites"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/metrics"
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
