package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/priv"
)

func BenchmarkLogEntriesAndPage(b *testing.B) {
	base := time.Now().Add(-time.Hour)
	raw := make([]priv.LogEntry, 4000)
	for i := range raw {
		switch i % 4 {
		case 0:
			raw[i] = priv.LogEntry{At: base.Add(time.Duration(i) * time.Second), Of: "ctr:caddy", Who: "caddy", Text: `2026-12-20T04:00:00Z {"level":"info","msg":"handled request","status":200,"duration":0.004}`}
		case 1:
			raw[i] = priv.LogEntry{At: base.Add(time.Duration(i) * time.Second), Who: "kernel", Text: "[UFW BLOCK] IN=eth0 OUT= SRC=203.0.113.9 DST=10.0.0.1 PROTO=TCP DPT=22"}
		case 2:
			raw[i] = priv.LogEntry{At: base.Add(time.Duration(i) * time.Second), Of: "unit:ssh.service", Who: "sshd", Priority: 3, Text: "Failed password for invalid user admin from 203.0.113.9 port 43210 ssh2 [preauth]"}
		default:
			raw[i] = priv.LogEntry{At: base.Add(time.Duration(i) * time.Second), Of: "ctr:app", Who: "app", Text: fmt.Sprintf("2026-12-20 04:00:00 processed job %d in 12ms", i)}
		}
	}
	b.Run("logEntries4k", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = logEntries(raw)
		}
	})
	m := testModel(b)
	m.tab = tabLogs
	m.logs.loaded = true
	m.logs.lines = logEntries(raw)
	m.logs.rev = 1
	b.Run("logPage4k", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = m.logPage()
		}
	})
	b.Run("logLinesRebuild4k", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			m.logs.shownFor = ""
			_ = m.logLines()
		}
	})
}

func BenchmarkOverviewScreen(b *testing.B) {
	m := testModel(b)
	m.width, m.height = 200, 60
	m.env.Config.Graphs = "24h"
	// Populate a full 7-day history (10,080 samples).
	base := m.now.Add(-7 * 24 * time.Hour)
	samples := make([]history.Sample, 7*24*60)
	for i := range samples {
		samples[i] = history.Sample{
			At:    base.Add(time.Duration(i) * time.Minute),
			CPU:   float64(i%80) + 5,
			Mem:   52.0,
			Rx:    100000,
			Tx:    50000,
			IO:    []float64{1024, 2048},
			Disks: map[string]float64{"/": 60},
		}
	}
	m.hist.samples = samples
	m.hist.at = m.now
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		m.made = nil
		_ = m.screen()
	}
}
