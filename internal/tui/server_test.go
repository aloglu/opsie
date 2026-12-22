package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/design"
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

// Restarting and shutting down are settings of their own, each with only its
// own ways. Doing either now counts down, and all of them ask first.
func TestRestartAndShutDownAreSeparate(t *testing.T) {
	m := testModel(t)
	m.facts.Scheduled = priv.Scheduled{}
	if items := settingItems(m); !slices.Contains(items, "restart") || !slices.Contains(items, "shutdown") {
		t.Errorf("not both in Settings: %v", items)
	}
	labels := func(key string) (out []string) {
		for _, f := range m.detailFor(key).fixes {
			out = append(out, f.Name())
			if !f.Danger || f.Confirm == "" {
				t.Errorf("%s must ask first", f.Name())
			}
			if (f.Op == "system.reboot" || f.Op == "system.poweroff") && f.Countdown == 0 {
				t.Errorf("%s must count down", f.Name())
			}
		}
		return out
	}
	restart := []string{"Restart server", "Restart at " + health.RestartAt, "Schedule restart"}
	for _, key := range []string{"restart", "reboot"} {
		if got := labels(key); !slices.Equal(got, restart) {
			t.Errorf("%s: %q", key, got)
		}
	}
	if got := labels("shutdown"); !slices.Equal(got, []string{"Shut down server", "Schedule shutdown"}) {
		t.Errorf("shutdown: %q", got)
	}
	// What the server is, is said nowhere else.
	m.snap.Host.OS, m.snap.Host.Kernel = "Debian 13", "6.12.1"
	hasAll(t, bodyText(m.detailFor("restart")), "Debian 13", "6.12.1", "2 cores")
	if fix := health.PoweroffFix(); !strings.Contains(fix.Confirm, "control panel") {
		t.Errorf("shutting down should say what turns it back on: %q", fix.Confirm)
	}
}

// What's scheduled says so on its own setting, and is the one to cancel. The
// other says that scheduling it takes its place.
func TestWhatsScheduledShows(t *testing.T) {
	for _, c := range []struct{ mode, key, other, cancel, short string }{
		{"poweroff", "shutdown", "restart", "Cancel shutdown", "Shutdown"},
		{"reboot", "restart", "shutdown", "Cancel restart", "Restart"},
	} {
		m := testModel(t)
		m.width, m.height = 140, 60
		m.facts.Scheduled, m.facts.RebootRequired = priv.Scheduled{At: m.now.Add(3 * time.Hour), Mode: c.mode}, false
		m.evaluate()
		at := "at " + m.facts.Scheduled.At.Local().Format("15:04")
		for _, key := range []string{c.key, "reboot", "result:reboot"} {
			d := m.detailFor(key)
			if !slices.ContainsFunc(d.fixes, func(f health.Fix) bool { return f.Label == c.cancel }) || d.title != m.detailFor(c.key).title {
				t.Errorf("%s, %s: %q, %+v", c.mode, key, d.title, d.fixes)
			}
		}
		if d := m.detailFor(c.other); slices.ContainsFunc(d.fixes, func(f health.Fix) bool { return f.Op == "system.reboot-cancel" }) || !strings.Contains(bodyText(d), "replaces that") {
			t.Errorf("%s, %s: %+v", c.mode, c.other, d.fixes)
		}
		for _, r := range m.serverTable(design.Table{}).Rows {
			if r.ID == c.key && r.Text != at || r.ID == c.other && r.Text != "not scheduled" {
				t.Errorf("%s: %+v", c.mode, r)
			}
		}
		if r := m.upLine(); r.Name != c.short || r.Text != at {
			t.Errorf("its section says %+v on the page", r)
		}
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
func TestNowOpensRestartAndClock(t *testing.T) {
	m := testModel(t)
	m.facts.Time.Known, m.facts.Time.NTP, m.facts.Time.Synced = true, true, true
	m.evaluate()
	for id, title := range map[string]string{"reboot": "Restart", "clock": "Clock"} {
		now, sys := m.detailFor("result:"+id), m.detailFor(map[string]string{"reboot": "restart", "clock": "clock"}[id])
		if now.title != title || sys.title != title || len(now.fixes) < len(sys.fixes) {
			t.Errorf("%s: Now opens %q with %d actions, System %q with %d", id, now.title, len(now.fixes), sys.title, len(sys.fixes))
		}
	}
}
