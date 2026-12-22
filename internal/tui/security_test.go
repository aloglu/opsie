package tui

import (
	"testing"

	"github.com/aloglu/opsie/internal/priv"
)

// A port that's only on Tailscale's address isn't open to the internet.
func TestPrivatePortIsNotOpen(t *testing.T) {
	m := testModel(t)
	for addr, want := range map[string]string{"100.101.102.103": "private network only", "10.0.0.5": "private network only", "203.0.113.5": "open", "0.0.0.0": "open", "*": "open"} {
		m.facts.Rules.Active = false
		if got, _ := m.exposure(priv.Listener{Proto: "tcp", Port: 9443, Process: "caddy", Public: true, Addrs: []string{addr}}); got != want {
			t.Errorf("%s: %q, want %q", addr, got, want)
		}
	}
}
