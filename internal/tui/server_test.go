package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// A time zone can be typed as its name in any case, or as its city; a
// city with an old name as well (Asia/Istanbul) is the zone itself.
func TestFindZone(t *testing.T) {
	known := []string{"Asia/Istanbul", "Europe/Istanbul", "America/New_York", "Nowhere/Springfield", "Elsewhere/Springfield", "UTC"}
	for typed, want := range map[string]string{
		"Europe/Istanbul": "Europe/Istanbul", "europe/istanbul": "Europe/Istanbul",
		"istanbul": "Europe/Istanbul", "new york": "America/New_York", "utc": "UTC", "mars": "",
	} {
		if got, _ := findZone(typed, known); got != want {
			t.Errorf("%q: got %q, want %q", typed, got, want)
		}
	}
	if got, could := findZone("springfield", known); got != "" || len(could) != 2 {
		t.Errorf("two cities called Springfield should be listed, not picked: %q %v", got, could)
	}
}

// Power is the same wherever it opens: from Settings, and from the
// restart that's waiting. Restarting and shutting down now count down.
func TestPowerIsTheSameEverywhere(t *testing.T) {
	m := testModel(t)
	m.facts.Scheduled = priv.Scheduled{}
	a, b := m.detailFor("power"), m.detailFor("reboot")
	if a.title != "Power" || len(a.fixes) != len(b.fixes) {
		t.Fatalf("power %q %d, reboot %q %d", a.title, len(a.fixes), b.title, len(b.fixes))
	}
	// What the server is, is said nowhere else.
	m.snap.Host.OS, m.snap.Host.Kernel = "Debian 13", "6.12.1"
	hasAll(t, bodyText(m.detailFor("power")), "Debian 13", "6.12.1", "2 cores")
	var labels []string
	for i, f := range a.fixes {
		labels = append(labels, f.Label)
		if f.Label != b.fixes[i].Label {
			t.Errorf("%d: %q here, %q there", i, f.Label, b.fixes[i].Label)
		}
		if !f.Danger || f.Confirm == "" {
			t.Errorf("%s must ask first", f.Label)
		}
		if (f.Op == "system.reboot" || f.Op == "system.poweroff") && f.Countdown == 0 {
			t.Errorf("%s must count down", f.Label)
		}
	}
	if !slices.Contains(labels, "Shut down") || !slices.Contains(labels, "Schedule shutdown") {
		t.Errorf("no way to shut down: %v", labels)
	}
	if fix := health.PoweroffFix(); !strings.Contains(fix.Confirm, "control panel") {
		t.Errorf("shutting down should say what turns it back on: %q", fix.Confirm)
	}
}

// A shutdown that's set says so, and is the one to cancel.
func TestSetShutdownShows(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 60
	m.facts.Scheduled = priv.Scheduled{At: m.now.Add(3 * time.Hour), Mode: "poweroff"}
	m.evaluate()
	d := m.detailFor("power")
	if len(d.fixes) == 0 || d.fixes[0].Label != "Cancel shutdown" || d.fixes[0].Done != "The shutdown is cancelled" {
		t.Fatalf("fixes: %+v", d.fixes)
	}
	m.switchTab(tabSettings)
	if page := rowsText(settingTables(m)); !strings.Contains(page, "shuts down at "+m.facts.Scheduled.At.Local().Format("15:04")) {
		t.Errorf("Settings doesn't say the server shuts down")
	}
	if r := m.upLine(); r.Name != "Shutdown" || r.Text != "at "+m.facts.Scheduled.At.Local().Format("15:04") {
		t.Errorf("its section says %+v on the page", r)
	}
}

// Restarting everything leaves out what's only restarted on its own or
// only updates with the server.
func TestRestartAllLeavesOutDocker(t *testing.T) {
	m := testModel(t)
	m.facts.Stale = []priv.Stale{{Unit: "cron.service"}, {Unit: "docker.service"}, {Unit: "nginx.service"}, {Unit: "dbus.service"}, {Unit: "systemd"},
		{Unit: "cloudflared.service"}, {Unit: "wg-quick@wg0.service"}}
	fixes := health.RestartAllFix(m.facts)
	if len(fixes) != 1 || fixes[0].Label != "Restart 3 services" || fixes[0].Op != "restart.stale" || !fixes[0].Danger {
		t.Fatalf("fixes: %+v", fixes)
	}
	body := bodyText(m.detailFor("stale:all"))
	if !strings.Contains(body, "docker is left out") || !strings.Contains(body, "dbus only updates") || !strings.Contains(body, "cloudflared, wg-quick@wg0 are left out: connections") {
		t.Errorf("detail doesn't say what's left out:\n%s", body)
	}
	// What connections go through is restarted on its own, asking first.
	if f := health.StaleFixes("cloudflared.service"); len(f) != 1 || !f[0].Danger || f[0].Op != "unit.restart" {
		t.Errorf("cloudflared on its own: %+v", f)
	}
	if !slices.Contains(settingItems(m), "stale:all") {
		t.Errorf("Settings has no line to restart them all: %v", settingItems(m))
	}
}

// The clock changes the time zone, asking first.
func TestClockChangesTheZone(t *testing.T) {
	m := testModel(t)
	m.facts.Time.Known, m.facts.Time.NTP, m.facts.Time.Synced, m.facts.Time.Timezone = true, true, true, "UTC"
	d := m.detailFor("clock")
	if len(d.fixes) != 1 || d.fixes[0].Op != "time.zone" || !d.fixes[0].Danger || d.fixes[0].Input == nil || d.fixes[0].Input.Kind != "timezone" {
		t.Fatalf("fixes: %+v", d.fixes)
	}
}

// Opened from Now's checks, the restart and the clock are the same
// details as in Settings.
func TestNowOpensPowerAndClock(t *testing.T) {
	m := testModel(t)
	m.facts.Time.Known, m.facts.Time.NTP, m.facts.Time.Synced = true, true, true
	m.evaluate()
	for id, title := range map[string]string{"reboot": "Power", "clock": "Clock"} {
		now, sys := m.detailFor("result:"+id), m.detailFor(map[string]string{"reboot": "power", "clock": "clock"}[id])
		if now.title != title || sys.title != title || len(now.fixes) < len(sys.fixes) {
			t.Errorf("%s: Now opens %q with %d actions, System %q with %d", id, now.title, len(now.fixes), sys.title, len(sys.fixes))
		}
	}
}
