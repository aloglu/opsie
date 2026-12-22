package health

import (
	"slices"
	"strings"
)

// Effect is how much a fix does to the server. What order the buttons of
// something come in, and the color of those that need one, follow from it:
// no button says so itself.
type Effect int

const (
	// Opens only shows something else, and Checks only reads something
	// again or changes what's shown.
	Opens Effect = iota
	Checks
	// Starts turns on something that's off.
	Starts
	// Changes changes something, with nothing interrupted.
	Changes
	// Interrupts stops something for a while, or can shut somebody out.
	Interrupts
	// Ends stops something until it's started or set up again.
	Ends
	// Destroys can't be undone.
	Destroys
)

// Acts reports whether it does anything to the server.
func (e Effect) Acts() bool { return e >= Starts }

// effects is what everything that can be done does: the helper's
// operations, and the specials by how they start. Where it depends on an
// argument, the name is followed by it. Nothing may be missing
// (TestEveryFixHasAnEffect).
var effects = map[string]Effect{
	// Specials.
	"logs": Opens, "shell": Opens, "folder": Opens, "open": Opens, "page": Opens, "tab": Opens, "link": Opens,
	"explore": Opens, "clean": Opens, "backup": Opens, "backupfile": Opens, "backupkey:show": Opens, "mcp:copysecret": Opens,
	"span": Checks, "explore!": Checks, "agents:refresh": Checks, "sites:recheck": Checks, "speedtest:run": Checks, "update:check": Checks,
	"snooze": Checks, "unsnooze": Checks, "notify": Checks,
	"unlock": Starts, "mcp:turnon": Starts, "job:retry": Starts, "job:resume": Starts,
	"config:set": Changes, "config:add": Changes, "config:name": Changes, "config:unset": Changes, "motd": Changes,
	"mcp:newsecret": Changes, "backupkey:new": Changes, "backupcopy": Changes, "move": Changes,
	"quit": Interrupts, "update": Interrupts, "move:pack": Interrupts, "job:stop": Interrupts, "job:back": Interrupts,
	"config:remove": Ends, "job:drop": Ends, "job:dropheld": Ends,
	"backupkey:remove": Destroys,

	// The helper's operations.
	"backup.verify": Checks, "apt.update": Checks,
	"unit.start": Starts, "docker.start": Starts, "docker.project action=start": Starts, "compose.up": Starts,
	"time.ntp-on": Starts, "apt.auto-on": Starts, "fail2ban.install": Starts, "ufw.install": Starts,
	"service.install": Starts, "mcp.service-install": Starts,
	"unit.enable": Changes, "unit.reload": Changes, "unit.reset-failed": Changes, "systemd.reexec": Changes, "service.refresh": Changes,
	"proc.renice": Changes, "time.zone": Changes, "apt.clean": Changes, "docker.prune mode=safe": Changes, "docker.log-limit": Changes,
	"backup.create": Changes, "system.reboot-cancel": Changes, "ufw.allow": Changes, "ufw.deny": Changes,
	"unit.restart": Interrupts, "docker.restart": Interrupts, "docker.project": Interrupts, "restart.stale": Interrupts,
	"compose.update": Interrupts, "compose.rollback": Interrupts, "compose.bindlocal": Interrupts, "compose.mount": Interrupts,
	"backup.create stop=1": Interrupts, "apt.upgrade": Interrupts, "unit.disable": Interrupts,
	"system.reboot": Interrupts, "system.reboot-at": Interrupts,
	"ufw.enable": Interrupts, "ssh.passwords": Interrupts, "ssh.rootlogin": Interrupts, "ssh.key-add": Interrupts, "sudo.passwordless": Interrupts,
	"unit.stop": Ends, "docker.stop": Ends, "docker.project action=stop": Ends, "proc.signal": Ends, "session.terminate": Ends,
	"system.poweroff": Ends, "system.poweroff-at": Ends, "ufw.disable": Ends, "ufw.delete": Ends, "ssh.key-remove": Ends,
	"service.remove": Ends, "mcp.service-remove": Ends, "apt.autoremove": Ends, "docker.prune mode=unused": Ends,
	"proc.signal signal=KILL": Destroys, "docker.prune": Destroys, "docker.remove": Destroys, "docker.log-truncate": Destroys,
	"journal.vacuum": Destroys, "backup.restore": Destroys, "backup.delete": Destroys, "backup.discard": Destroys,
}

// EffectOf is what a fix does. known is false for one that isn't in the
// list, which is then taken to be one to be careful with.
func EffectOf(f Fix) (e Effect, known bool) {
	if f.Op != "" {
		for k, v := range f.Args {
			if e, ok := effects[f.Op+" "+k+"="+v]; ok {
				return e, true
			}
		}
		if e, ok := effects[f.Op]; ok {
			return e, true
		}
		return Interrupts, false
	}
	for name := f.Special; name != ""; {
		if e, ok := effects[name]; ok {
			if f.Danger {
				// It asks first, so there's something to lose.
				e = max(e, Interrupts)
			}
			return e, true
		}
		i := strings.LastIndexByte(name, ':')
		if i < 0 {
			break
		}
		name = name[:i]
	}
	return Interrupts, false
}

// Arrange puts what can be done about something in order: what's called
// for now comes first, and then from what only shows something to what
// can't be undone, so that one wrong key does the least harm. What's alike
// stays in the order it was given.
//
// wrong is whether it isn't as it should be. The one thing that's called
// for is then, unless one says so itself (Wanted), what starts it, or else
// the first that does something and neither ends nor destroys anything, or
// else what it offers first. Where nothing's wrong, it's only what starts
// something that's off.
func Arrange(list []Fix, wrong bool) []Fix {
	out := slices.Clone(list)
	effect := func(f Fix) Effect { e, _ := EffectOf(f); return e }
	if !slices.ContainsFunc(out, func(f Fix) bool { return f.Wanted }) {
		i := slices.IndexFunc(out, func(f Fix) bool { return effect(f) == Starts })
		if i < 0 && wrong {
			i = slices.IndexFunc(out, func(f Fix) bool { e := effect(f); return e.Acts() && e < Ends })
			if i < 0 && len(out) > 0 && effect(out[0]) == Opens {
				i = 0
			}
		}
		if i >= 0 {
			out[i].Wanted = true
		}
	}
	slices.SortStableFunc(out, func(a, b Fix) int {
		switch {
		case a.Wanted && !b.Wanted:
			return -1
		case b.Wanted && !a.Wanted:
			return 1
		}
		return int(effect(a) - effect(b))
	})
	return out
}
