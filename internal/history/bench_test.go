package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func BenchmarkReadWeek(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, file)
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	base := time.Now().Add(-7 * 24 * time.Hour).Truncate(time.Minute)
	for i := range 7 * 24 * 60 {
		s := Sample{
			At:    base.Add(time.Duration(i) * time.Minute),
			CPU:   float64(i%100) * 0.8,
			Mem:   45.2,
			Swap:  1.1,
			Load:  0.35,
			Rx:    125000,
			Tx:    84000,
			IO:    []float64{4096, 8192},
			Disks: map[string]float64{"/": 62.4},
		}
		line, _ := json.Marshal(s)
		_, _ = f.Write(append(line, '\n'))
	}
	_ = f.Close()

	since := base
	b.Run("JSONL", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := readJSONL(path, since)
			if err != nil || len(got) == 0 {
				b.Fatal(err)
			}
		}
	})
	// Populate the mmap binary ring sidecar once, then benchmark Read().
	if _, err := Read(dir, since); err != nil {
		b.Fatal(err)
	}
	b.Run("MmapRing", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := Read(dir, since)
			if err != nil || len(got) == 0 {
				b.Fatal(err)
			}
		}
	})
	b.Run("MmapRingLast24h", func(b *testing.B) {
		daySince := base.Add(6 * 24 * time.Hour)
		b.ReportAllocs()
		for b.Loop() {
			got, err := Read(dir, daySince)
			if err != nil || len(got) == 0 {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkReadApps24h(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, appsFile)
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	base := time.Now().Add(-24 * time.Hour).Truncate(time.Minute)
	names := []string{"caddy", "postgres", "redis", "api", "worker", "grafana", "prometheus", "loki", "authelia", "immich", "vaultwarden", "n8n", "ollama"}
	for i := range 24 * 60 {
		s := AppSample{
			At:  base.Add(time.Duration(i) * time.Minute),
			CPU: make(map[string]float64, len(names)),
			Mem: make(map[string]float64, len(names)),
			Rx:  make(map[string]float64, len(names)),
			Tx:  make(map[string]float64, len(names)),
		}
		for j, name := range names {
			s.CPU[name] = float64((i+j)%50) * 0.5
			s.Mem[name] = float64((j + 1) * 64 << 20)
			s.Rx[name] = float64((i + j) * 1024)
			s.Tx[name] = float64((i + j) * 512)
		}
		line, _ := json.Marshal(s)
		_, _ = f.Write(append(line, '\n'))
	}
	_ = f.Close()

	b.Run("JSONL", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := readLines(path, base, func(s *AppSample) time.Time { return s.At })
			if err != nil || len(got) == 0 {
				b.Fatal(err)
			}
		}
	})
	if _, err := ReadApps(dir, base); err != nil {
		b.Fatal(err)
	}
	b.Run("MmapBin", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := ReadApps(dir, base)
			if err != nil || len(got) == 0 {
				b.Fatal(err)
			}
		}
	})
}
