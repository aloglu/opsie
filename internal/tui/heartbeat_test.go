package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// The setting for the service that alerts when the server is down says how it
// goes, offers a test, and warns about an address that goes down with it.
func TestServerDownAlert(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.watcher.HaveStatus = false
	d := m.detailFor("set:" + heartbeatKey)
	if len(d.fixes) != 1 || d.fixes[0].Label != "Set" {
		t.Errorf("not set, it offers %+v", d.fixes)
	}
	m.env.Config.Notify.HeartbeatURL = "https://hc-ping.example/a-secret"
	hasAll(t, bodyText(m.detailFor("set:"+heartbeatKey)), "they're off")
	m.watcher.HaveStatus, m.watcher.Checked, m.watcher.Heartbeat = true, m.now, m.now.Add(-20*time.Second)
	d = m.detailFor("set:" + heartbeatKey)
	hasAll(t, bodyText(d), "Last ping", "20s ago")
	if !slices.ContainsFunc(d.fixes, func(f health.Fix) bool { return f.Special == "notify:ping" }) {
		t.Errorf("no test: %+v", d.fixes)
	}
	m.watcher.HeartbeatError = "couldn't reach hc-ping.example: timeout"
	hasAll(t, bodyText(m.detailFor("set:"+heartbeatKey)), "timeout")

	m.facts.Tunnels = []priv.Tunnel{{Name: "t", Routes: []priv.Route{{Host: "up.example.com"}}}}
	for host, here := range map[string]bool{"up.example.com": true, "localhost": true, "127.0.0.1": true, "203.0.113.50": true, "hc-ping.com": false, "198.51.100.9": false} {
		if m.isHere(host) != here {
			t.Errorf("%s is here: %v", host, !here)
		}
	}
	m.env.Config.Notify.HeartbeatURL = "https://up.example.com/api/push/x"
	hasAll(t, bodyText(m.detailFor("set:"+heartbeatKey)), "goes down with it")
}
