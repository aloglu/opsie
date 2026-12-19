package facts

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/aloglu/opsie/internal/priv"
)

type callFunc func(op string, out any) error

func (f callFunc) Call(_ context.Context, op string, _ map[string]string, out any) error {
	return f(op, out)
}
func (f callFunc) Alive() bool { return true }

// A reading that was under way while something was changed is of before, and
// isn't given again.
func TestReadingsFromBeforeAChangeAreNotKept(t *testing.T) {
	g, calls := NewGatherer(), 0
	admin := callFunc(func(string, any) error {
		if calls++; calls == 1 {
			g.Invalidate()
		}
		return nil
	})
	var out []string
	for range 3 {
		g.cachedCall(context.Background(), admin, "restart.needed", &out)
	}
	if calls != 2 {
		t.Errorf("read %d times, not 2", calls)
	}
}

// ufw says all there is to say with its rules, and isn't asked twice.
func TestFirewallComesWithItsRules(t *testing.T) {
	rules := priv.RuleSet{Installed: true, Active: true, Default: "deny (incoming)", Rules: []priv.Rule{{Num: 1}, {Num: 2}}}
	var asked []string
	admin := callFunc(func(op string, out any) error {
		asked = append(asked, op)
		switch out := out.(type) {
		case *priv.RuleSet:
			*out = rules
		case *priv.Firewall:
			*out = priv.Firewall{Tool: "nftables", Active: true}
		}
		return nil
	})
	var one sync.Mutex
	gather := func() Facts {
		asked = nil
		return NewGatherer().GatherDomains(context.Background(), callFunc(func(op string, out any) error {
			one.Lock()
			defer one.Unlock()
			return admin(op, out)
		}), nil, "someone", DomainSecurity)
	}
	if f := gather(); f.Firewall != (priv.Firewall{Tool: "ufw", Active: true, Default: "deny (incoming)", Rules: 2}) || slices.Contains(asked, "firewall.status") {
		t.Errorf("%+v, asked %v", f.Firewall, asked)
	}
	rules = priv.RuleSet{}
	if f := gather(); f.Firewall.Tool != "nftables" {
		t.Errorf("without ufw: %+v", f.Firewall)
	}
}
