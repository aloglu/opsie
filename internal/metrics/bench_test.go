package metrics

import (
	"context"
	"testing"
)

func BenchmarkCollectorCollect(b *testing.B) {
	c := NewCollector()
	ctx := context.Background()
	c.Collect(ctx)
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		_ = c.Collect(ctx)
	}
}

func BenchmarkProcSamplerSample(b *testing.B) {
	s := NewProcSampler()
	s.NoKernel = true
	s.Sample()
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		_ = s.Sample()
	}
}

func BenchmarkParseStat(b *testing.B) {
	line := []byte("734 (sshd (a) b) S 1 734 734 0 -1 4194560 2296 0 0 0 30 20 0 0 20 5 1 0 456 12000000 2300 18446744073709551615")
	b.ReportAllocs()
	for b.Loop() {
		_, _, _ = parseStat(line, "")
	}
}

func BenchmarkParseCgroup(b *testing.B) {
	cg := []byte("0::/system.slice/docker-4f1c0e2b9a8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e0d9c8b7a6f5e4d3c2b.scope\n")
	b.ReportAllocs()
	for b.Loop() {
		_, _ = parseCgroupBytes(cg)
	}
}
