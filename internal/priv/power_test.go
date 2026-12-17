package priv

import (
	"context"
	"testing"
)

// Shutting down is as guarded as restarting; the clock and restarting
// services are changes.
func TestPowerAccess(t *testing.T) {
	for op, want := range map[string]Access{
		"system.reboot": AccessDestructive, "system.reboot-at": AccessDestructive,
		"system.poweroff": AccessDestructive, "system.poweroff-at": AccessDestructive,
		"system.reboot-cancel": AccessMutate, "time.zone": AccessMutate, "restart.stale": AccessMutate,
	} {
		if got, ok := OpAccess(op); !ok || got != want {
			t.Errorf("%s: %v, want %v", op, got, want)
		}
		if _, ok := ops[op]; !ok {
			t.Errorf("%s isn't an operation", op)
		}
	}
}

// A time that isn't one is refused before anything runs.
func TestPoweroffAtChecksTheTime(t *testing.T) {
	for _, at := range []string{"", "25:00", "now", "+5", "-c"} {
		if _, err := opPoweroffAt(context.Background(), map[string]string{"at": at}); err == nil {
			t.Errorf("%q was accepted", at)
		}
	}
}

func TestStaleWay(t *testing.T) {
	for unit, want := range map[string]string{"systemd": "reexec", "dbus.service": "reboot", "systemd-logind.service": "reboot",
		"docker.service": "alone", "containerd.service": "alone", "nginx.service": "restart", "ssh.service": "restart"} {
		if got := StaleWay(unit); got != want {
			t.Errorf("%s: %s, want %s", unit, got, want)
		}
	}
}
