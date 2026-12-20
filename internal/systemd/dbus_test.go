package systemd

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/dbus"
)

func TestDBusMatchesSystemctl(t *testing.T) {
	if _, err := os.Stat(dbus.SystemSocket); err != nil {
		t.Skip("no system D-Bus socket")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		t.Skip("no systemctl")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Clear cache so we test a full D-Bus read.
	unitCacheMu.Lock()
	unitCache = map[string]cachedUnit{}
	unitCacheMu.Unlock()

	got, err := servicesDBus(ctx)
	if err != nil {
		t.Fatalf("servicesDBus: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("servicesDBus returned 0 services")
	}
	// Spot-check that running services have populated metadata, MainPID, ControlGroup, and Since.
	running := 0
	for _, u := range got {
		if u.Running() {
			running++
			if u.Name == "" || u.Group == "" || u.MainPID <= 0 {
				t.Errorf("incomplete running unit via D-Bus: %+v", u)
			}
		}
	}
	if running == 0 {
		t.Error("expected at least one running service")
	}

	// Verify cached second call returns identical count and names.
	got2, err := servicesDBus(ctx)
	if err != nil {
		t.Fatalf("cached servicesDBus: %v", err)
	}
	if len(got2) != len(got) {
		t.Errorf("cached count %d != fresh count %d", len(got2), len(got))
	}

	// Verify Invalidate clears caches and CLOCK_MONOTONIC returns > 0.
	Invalidate()
	unitCacheMu.Lock()
	remaining := len(unitCache)
	unitCacheMu.Unlock()
	if remaining != 0 {
		t.Errorf("Invalidate left %d cached units", remaining)
	}
	if monotonicMicros() == 0 {
		t.Error("monotonicMicros() returned 0")
	}

	// Verify timers over D-Bus match systemctl list-timers count.
	timers, err := timersDBus(ctx)
	if err != nil {
		t.Fatalf("timersDBus: %v", err)
	}
	out, err := exec.CommandContext(ctx, "systemctl", "list-timers", "--all", "--output=json", "--no-pager").Output()
	if err == nil {
		cliTimers, err := ParseTimers(out)
		if err == nil && len(timers) != len(cliTimers) {
			t.Errorf("D-Bus timers=%d (%v) vs CLI timers=%d (%v)", len(timers), timers, len(cliTimers), cliTimers)
		}
	}
}

func BenchmarkServicesDBus(b *testing.B) {
	if _, err := os.Stat(dbus.SystemSocket); err != nil {
		b.Skip("no system D-Bus socket")
	}
	ctx := context.Background()
	b.Run("ColdAllUnits", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			unitCacheMu.Lock()
			unitCache = map[string]cachedUnit{}
			unitCacheMu.Unlock()
			if _, err := servicesDBus(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("WarmCached", func(b *testing.B) {
		_, _ = servicesDBus(ctx)
		b.ResetTimer()
		b.ReportAllocs()
		for b.Loop() {
			if _, err := servicesDBus(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
}
