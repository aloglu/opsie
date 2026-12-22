package health

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// The fixes here are shared by the checklist and the Security and Updates
// tabs, so an action looks and behaves the same wherever it's offered.

// PasswordsOn reports whether SSH accepts passwords in any form.
func PasswordsOn(f facts.Facts) bool {
	return f.SSHD["passwordauthentication"] == "yes" || f.SSHD["kbdinteractiveauthentication"] == "yes"
}

// MyKeys is how many keys can log in to the account running opsie.
func MyKeys(f facts.Facts) int {
	for _, k := range f.Keys {
		if k.User == f.User {
			return len(k.Keys)
		}
	}
	return 0
}

// PasswordFixes turn SSH password login on or off.
func PasswordFixes(f facts.Facts) []Fix {
	if f.SSHDErr != "" {
		return nil
	}
	if PasswordsOn(f) {
		if MyKeys(f) == 0 {
			return nil // turning passwords off would lock you out
		}
		return []Fix{{
			Label: "Disable passwords", Full: "Turn off password login", Op: "ssh.passwords", Args: map[string]string{"enabled": "no"}, Danger: true,
			Confirm: "Only SSH keys will work after this. You have " + human.Plural(MyKeys(f), "key", "keys") + ", so you'll still get in; anyone who logs in with a password won't. Sessions already open stay open.",
			Done:    "Password login is off",
		}}
	}
	return []Fix{{
		Label: "Allow passwords", Full: "Allow password login", Op: "ssh.passwords", Args: map[string]string{"enabled": "yes"}, Danger: true,
		Confirm: "Anyone will be able to try passwords over SSH again. Allow it?",
		Done:    "Password login is on",
	}}
}

// RootFixes change how root may log in over SSH.
func RootFixes(f facts.Facts) []Fix {
	if f.SSHDErr != "" {
		return nil
	}
	v := f.SSHD["permitrootlogin"]
	var out []Fix
	if v != "prohibit-password" && v != "without-password" {
		out = append(out, Fix{Label: "Keys only", Full: "Allow root only with a key", Say: "root gets in with a key", Op: "ssh.rootlogin", Args: map[string]string{"value": "prohibit-password"},
			Done: "Root can only log in with a key"})
	}
	if v != "no" && f.User != "root" {
		out = append(out, Fix{Label: "Disable root", Full: "Turn off root login", Op: "ssh.rootlogin", Args: map[string]string{"value": "no"}, Danger: true,
			Confirm: "Nobody will be able to log in as root over SSH, even with a key. You log in as " + f.User + " and use sudo, so that doesn't affect you.",
			Done:    "Root login is off"})
	}
	return out
}

// SudoFixes switch passwordless sudo for the account running opsie.
func SudoFixes(f facts.Facts) []Fix {
	if f.SudoErr != "" || f.User == "root" {
		return nil
	}
	if f.PasswordlessSudo {
		if !f.Sudo.HasPassword {
			return nil // sudo couldn't ask for a password that doesn't exist
		}
		return []Fix{{
			Label: "Require password", Full: "Require a password for sudo", Op: "sudo.passwordless", Args: map[string]string{"user": f.User, "enabled": "no"}, Danger: true,
			Confirm: "sudo will ask for " + f.User + "'s password from now on. opsie will ask for it once each time it starts. Make sure you know the password.",
			Done:    "sudo asks for a password now",
		}}
	}
	return []Fix{{
		Label: "Skip password", Full: "Allow sudo without a password", Op: "sudo.passwordless", Args: map[string]string{"user": f.User, "enabled": "yes"}, Danger: true,
		Confirm: "Anyone who gets into " + f.User + " will get root without knowing its password. Allow it?",
		Done:    "sudo no longer asks for a password",
	}}
}

// FirewallFixes install, turn on or turn off ufw.
func FirewallFixes(f facts.Facts) []Fix {
	if f.RulesErr != "" {
		return nil
	}
	r := f.Rules
	switch {
	case !r.Installed && f.Firewall.Tool == "nftables":
		return nil // someone runs nftables by hand; leave it be
	case !r.Installed:
		return []Fix{{Label: "Install ufw", Full: "Install ufw", Op: "ufw.install", Done: "ufw is installed; turn it on next"}}
	case !r.Active:
		return []Fix{{
			Label: "Turn on", Full: "Turn on firewall", Op: "ufw.enable", Danger: true,
			Confirm: "Everything coming in will be blocked except SSH, which is allowed first so this session stays up, and any ports you've already allowed." + blockedNote(f),
			Done:    "The firewall is on",
		}}
	}
	return []Fix{{
		Label: "Turn off", Full: "Turn off firewall", Op: "ufw.disable", Danger: true,
		Confirm: "Every listening port will be reachable from the internet. Turn the firewall off?",
		Done:    "The firewall is off",
	}}
}

// blockedNote names the public ports that turning ufw on would close.
func blockedNote(f facts.Facts) string {
	var ports []string
	for _, l := range f.Listen {
		if l.Public && !l.Docker && l.Process != "sshd" && !priv.AllowsPort(f.Rules.Rules, l.Port, l.Proto) {
			ports = append(ports, fmt.Sprintf("%d/%s (%s)", l.Port, l.Proto, l.Process))
		}
	}
	if len(ports) == 0 {
		return ""
	}
	return " These would be closed: " + strings.Join(ports, ", ") + "."
}

// Fail2banFixes install or start fail2ban.
func Fail2banFixes(f facts.Facts) []Fix {
	switch {
	case f.Fail2banErr != "":
		return nil
	case !f.Fail2ban.Installed:
		return []Fix{{Label: "Install fail2ban", Full: "Install fail2ban", Op: "fail2ban.install", Done: "fail2ban is watching SSH"}}
	case !f.Fail2ban.Running:
		return []Fix{{Label: "Start fail2ban", Full: "Start fail2ban", Op: "unit.restart", Args: map[string]string{"unit": "fail2ban.service"}, Done: "fail2ban is running"}}
	}
	return nil
}

// BlockFix blocks an address in the firewall.
func BlockFix(f facts.Facts, ip string) []Fix {
	if !f.Rules.Active || ip == f.Session.IP {
		return nil
	}
	return []Fix{{Label: "Block", Full: "Block " + ip, Op: "ufw.deny", Args: map[string]string{"ip": ip, "caller_ip": f.Session.IP},
		Done: "Blocked " + ip}}
}

// AutoFixes turn on automatic security updates.
func AutoFixes(f facts.Facts) []Fix {
	if f.AptErr != "" || f.Apt.AutoOn {
		return nil
	}
	return []Fix{{Label: "Turn on", Full: "Turn on automatic updates", Op: "apt.auto-on", Done: "Security updates will install themselves"}}
}

// CheckFix downloads fresh package lists.
func CheckFix() Fix {
	return Fix{Label: "Check now", Full: "Check for updates", Op: "apt.update", Done: "Package lists are up to date"}
}

// InstallAllFix installs every pending update.
func InstallAllFix(f facts.Facts) []Fix {
	n := len(f.Apt.Packages)
	if n == 0 {
		return nil
	}
	return []Fix{{
		Label: "Install all", Full: "Install " + human.Plural(n, "update", "updates"), Op: "apt.upgrade", Danger: true, Wanted: true,
		Confirm: "Install " + human.Plural(n, "update", "updates") + " now? Services that get updated restart on their own; this can take a few minutes. Nothing is removed.",
		Done:    "Updates installed",
	}}
}

// RebootFix restarts the server, after a countdown.
// RestartAt is when "Restart tonight" restarts the server.
const RestartAt = "04:00"

// RestartFixes are the ways to restart: now, or at a time, or cancelling a
// restart that's set.
func RestartFixes(f facts.Facts) []Fix {
	if !f.Scheduled.At.IsZero() && !f.Scheduled.Off() {
		return []Fix{cancelFix("restart"), RebootFix()}
	}
	return []Fix{
		RebootFix(),
		{Label: "At " + RestartAt, Full: "Restart at " + RestartAt, Say: "once, when it's quiet", Op: "system.reboot-at", Args: map[string]string{"at": RestartAt}, Danger: true, Done: "The server restarts at " + RestartAt,
			Confirm: "Restart the server at " + RestartAt + "? New logins are refused for the five minutes before, and everyone connected then gets disconnected. You can cancel it until then."},
		{Label: "Schedule", Full: "Schedule restart", Op: "system.reboot-at", Done: "The server restarts at {at}", Danger: true,
			Confirm: "Restart the server at {at}? New logins are refused for the five minutes before, and everyone connected then gets disconnected. You can cancel it until then.",
			Input:   &Input{Prompt: "Time", Arg: "at", Placeholder: "04:00", Kind: "clock"}},
	}
}

// ShutdownFixes are the ways to shut down, as RestartFixes are for a restart.
func ShutdownFixes(f facts.Facts) []Fix {
	if f.Scheduled.Off() {
		return []Fix{cancelFix("shutdown"), PoweroffFix()}
	}
	return []Fix{
		PoweroffFix(),
		{Label: "Schedule", Full: "Schedule shutdown", Op: "system.poweroff-at", Done: "The server shuts down at {at}", Danger: true,
			Confirm: "Shut the server down at {at}? New logins are refused for the five minutes before. " + OffForGood + " You can cancel it until then.",
			Input:   &Input{Prompt: "Time", Arg: "at", Placeholder: "23:00", Kind: "clock"}},
	}
}

func cancelFix(what string) Fix {
	return Fix{Label: "Cancel " + what, Op: "system.reboot-cancel", Wanted: true, Done: "The " + what + " is cancelled"}
}

// OffForGood is what's different about shutting down: nothing here can
// turn it back on.
const OffForGood = "Every app stops, and on most servers you rent, only the provider's control panel can turn it back on."

func RebootFix() Fix {
	return Fix{
		Label: "Restart", Full: "Restart server", Op: "system.reboot", Danger: true, Countdown: 10,
		Confirm: "Restart the server now? Every session, including this one, will disconnect.",
		Done:    "Restarting…",
	}
}

// PoweroffFix shuts the server down, after a countdown.
func PoweroffFix() Fix {
	return Fix{
		Label: "Shut down", Full: "Shut down server", Op: "system.poweroff", Danger: true, Countdown: 10,
		Confirm: "Shut the server down now? Every session, including this one, will disconnect. " + OffForGood,
		Done:    "Shutting down…",
	}
}

// RestartAllFix restarts every service still running replaced code that
// can be restarted safely.
func RestartAllFix(f facts.Facts) []Fix {
	n := 0
	for _, st := range f.Stale {
		if way := priv.StaleWay(st.Unit); way == "restart" || way == "reexec" {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return []Fix{{Label: "Restart " + human.Plural(n, "service", "services"), Op: "restart.stale", Danger: true,
		Confirm: "Restart " + human.Plural(n, "service", "services") + " now, one after another? Each is gone for a moment while it restarts. Your connection stays.",
		Done:    "Restarted {restarted}"}}
}

// StaleFixes restart a service so it loads its updated libraries.
func StaleFixes(unit string) []Fix {
	switch priv.StaleWay(unit) {
	case "reexec":
		return []Fix{{Label: "Reload systemd", Full: "Reload systemd", Op: "systemd.reexec", Done: "systemd reloaded itself"}}
	case "reboot":
		return nil // restarting these upsets everything; a reboot is the way
	case "alone":
		return []Fix{{Label: "Restart " + strings.TrimSuffix(unit, ".service"), Op: "unit.restart", Args: map[string]string{"unit": unit}, Danger: true,
			Confirm: "Restarting " + unit + " stops every container for a moment; ones set to restart come back on their own.",
			Done:    "Restarted " + unit}}
	case "link":
		return []Fix{{Label: "Restart " + strings.TrimSuffix(unit, ".service"), Op: "unit.restart", Args: map[string]string{"unit": unit}, Danger: true,
			Confirm: "Connections to the server can go through " + unit + ", maybe yours: restarting it can drop them for a moment. Restart it?",
			Done:    "Restarted " + unit}}
	}
	return []Fix{{Label: "Restart " + strings.TrimSuffix(unit, ".service"), Op: "unit.restart", Args: map[string]string{"unit": unit}, Done: "Restarted " + unit}}
}

// --- checks ---

// unread reports whether something that's there couldn't be read, rather than
// it not being there, or being read only with admin access.
func unread(f facts.Facts, err string) bool {
	return f.Admin.Available && !strings.HasSuffix(err, "isn't installed")
}

func updates(f facts.Facts, now time.Time) []Result {
	if f.AptErr != "" {
		if !unread(f, f.AptErr) {
			return nil
		}
		return []Result{{ID: "updates", Status: Unknown, Title: "Updates", Summary: "unknown", Detail: []string{"apt couldn't be asked: " + f.AptErr + "."}, Covers: []string{"updates:"}}}
	}
	a := f.Apt
	var out []Result
	sec := 0
	for _, p := range a.Packages {
		if p.Security {
			sec++
		}
	}
	tab := Fix{Label: "See them", Say: "each update, in Settings", Special: "open:settings:apt:all"}
	switch {
	case sec > 0:
		out = append(out, Result{ID: "updates", Status: Warn, Title: "Security updates", Summary: fmt.Sprintf("%d waiting", sec),
			Says: human.Plural(sec, "security update is", "security updates are") + " waiting", Over: "The security updates are in",
			Detail: []string{fmt.Sprintf("%s fix security problems, and %s waiting in total.", human.Plural(sec, "update", "updates"), human.Plural(len(a.Packages), "is", "are")),
				"Install them soon; most take effect right away, a kernel update after a restart."},
			Fixes: append(InstallAllFix(f), tab)})
	case len(a.Packages) > 0:
		out = append(out, Result{ID: "updates", Status: Info, Title: "Updates", Summary: fmt.Sprintf("%d waiting", len(a.Packages)),
			Detail: []string{human.Plural(len(a.Packages), "package has", "packages have") + " a newer version. None of them are security fixes."},
			Fixes:  append(InstallAllFix(f), tab)})
	default:
		out = append(out, Result{ID: "updates", Status: OK, Title: "Updates", Summary: "up to date",
			Detail: []string{"Every installed package is the newest version apt knows about."}, Fixes: []Fix{CheckFix()}})
	}
	if !a.ListsAt.IsZero() && now.Sub(a.ListsAt) > 7*24*time.Hour {
		check := CheckFix()
		check.Wanted = true
		out = append(out, Result{ID: "updates:lists", Status: Warn, Title: "Package lists", Summary: human.Duration(now.Sub(a.ListsAt)) + " old",
			Says: "Nothing has checked for updates in " + human.Duration(now.Sub(a.ListsAt)), Over: "Updates are checked for again",
			Detail: []string{"apt hasn't checked for updates in " + human.Duration(now.Sub(a.ListsAt)) + ", so new security fixes won't show up."},
			Fixes:  []Fix{check}})
	}
	if !a.AutoOn {
		out = append(out, Result{ID: "updates:auto", Status: Warn, Title: "Automatic updates", Summary: "off",
			Says: "Automatic updates are off", Over: "Automatic updates are on",
			Detail: []string{"Security fixes only install when you do it. Turned on, they install every day on their own, without restarting the server."},
			Fixes:  AutoFixes(f)})
	}
	if n := len(f.Stale); n > 0 && f.StaleErr == "" {
		var units []string
		for _, s := range f.Stale {
			units = append(units, strings.TrimSuffix(s.Unit, ".service"))
		}
		out = append(out, Result{ID: "updates:stale", Status: Info, Title: "Services to restart", Summary: strconv.Itoa(n),
			Detail: []string{"These still run code from before an update replaced it, so they don't have its fixes yet: " + strings.Join(units, ", ") + ".",
				"Restart them on the Settings page, or restart the server."},
			Fixes: []Fix{{Label: "See them", Say: "and restart them, in Settings", Special: "open:settings:stale:all"}}})
	}
	return out
}

func logins(f facts.Facts) []Result {
	if f.FailuresErr != "" {
		if !unread(f, f.FailuresErr) {
			return nil
		}
		return []Result{{ID: "logins", Status: Unknown, Title: "Failed logins", Summary: "unknown", Detail: []string{"SSH's log couldn't be read: " + f.FailuresErr + "."}}}
	}
	n := f.Failures.Total
	tab := Fix{Label: "Open Security", Say: "who tries, and what stops them", Special: "tab:security"}
	r := Result{ID: "logins", Status: OK, Title: "Failed logins", Summary: "none today",
		Detail: []string{"Nobody has failed to log in over SSH in the last day."}}
	if n > 0 {
		r.Status, r.Summary = Info, fmt.Sprintf("%d today", n)
		r.Detail = []string{fmt.Sprintf("%s to log in over SSH failed in the last day, from %s. That's normal for a server on the internet: bots try common usernames all day.",
			human.Plural(n, "attempt", "attempts"), human.Plural(f.Failures.IPs, "address", "addresses"))}
		r.Fixes = []Fix{tab}
		if PasswordsOn(f) && !f.Fail2ban.Running {
			r.Status, r.Says, r.Over = Warn, "Nothing stops password guessing over SSH", "SSH logins are fine again"
			r.Detail = append(r.Detail, "Password login is on and nothing slows guessing. Turn passwords off, or install fail2ban.")
			r.Fixes = append(append(PasswordFixes(f), Fail2banFixes(f)...), tab)
		} else if PasswordsOn(f) {
			r.Detail = append(r.Detail, "Password login is on; fail2ban bans guessers, but turning passwords off is safer.")
			r.Fixes = append(PasswordFixes(f), tab)
		} else {
			r.Detail = append(r.Detail, "Password login is off, so guessing can't get in.")
		}
	}
	return []Result{r}
}

// dockerPorts flags ports Docker publishes to the internet, which ufw
// doesn't filter because Docker writes its own rules.
// PublishedPort is a container port published on the server's network.
type PublishedPort struct {
	Host     string // "*" for every address
	HostPort string
	Port     string // in the container, like "5432/tcp"
	Proto    string
}

// Key names it for the public_ports setting, like "game-server:27015/udp".
func (p PublishedPort) Key(container string) string {
	return container + ":" + p.HostPort + "/" + p.Proto
}

// PublicPorts are the ports a container publishes to the internet: on
// every address, or on a public one. Ports on 127.0.0.1 or a private
// network aren't.
func PublicPorts(c priv.Container) []PublishedPort {
	var out []PublishedPort
	seen := map[string]bool{}
	for _, s := range c.Ports {
		left, port, ok := strings.Cut(s, " → ")
		i := strings.LastIndex(left, ":")
		if !ok || i < 0 {
			continue
		}
		p := PublishedPort{Host: left[:i], HostPort: left[i+1:], Port: port, Proto: "tcp"}
		if _, proto, ok := strings.Cut(port, "/"); ok {
			p.Proto = proto
		}
		if p.Host != "*" {
			// Tailscale's addresses are of a private network too, though Go
			// doesn't count them.
			ip := net.ParseIP(strings.Trim(p.Host, "[]"))
			if ip == nil || ip.IsLoopback() || config.PrivateAddr(ip) {
				continue
			}
		}
		if k := p.HostPort + "/" + p.Proto; !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// riskyPorts are what databases and admin interfaces listen on: things
// that shouldn't face the internet.
var riskyPorts = map[string]string{
	"5432": "PostgreSQL", "3306": "MySQL", "6379": "Redis", "27017": "MongoDB", "9200": "Elasticsearch",
	"5984": "CouchDB", "2375": "the Docker API", "2376": "the Docker API", "11211": "Memcached", "8086": "InfluxDB",
	"5672": "RabbitMQ", "15672": "RabbitMQ's admin page", "9090": "Prometheus", "1433": "SQL Server",
}

func dockerPorts(f facts.Facts, ok []string) []Result {
	var out []Result
	var meant []string
	for _, c := range f.Containers {
		if c.State != "running" {
			continue
		}
		var open []PublishedPort
		for _, p := range PublicPorts(c) {
			if slices.Contains(ok, p.Key(c.Name)) {
				meant = append(meant, c.Name+" "+p.HostPort+"/"+p.Proto)
			} else {
				open = append(open, p)
			}
		}
		if len(open) == 0 {
			continue
		}
		var names []string
		risky := ""
		for _, p := range open {
			names = append(names, p.HostPort+"/"+p.Proto)
			if what, ok := riskyPorts[strings.TrimSuffix(strings.TrimSuffix(p.Port, "/tcp"), "/udp")]; ok && risky == "" {
				risky = what
			}
		}
		// The first paragraph is all there is on its card.
		r := Result{ID: "ports:" + c.Name, Status: Warn, Title: c.Name + " is open to the internet", Summary: strings.Join(names, ", "),
			Says: c.Name + " is open to the internet", Over: c.Name + " is no longer open to the internet"}
		which := "port " + open[0].HostPort
		if len(open) > 1 {
			which = "ports " + strings.Join(names, ", ")
		}
		say := "Anyone can connect to " + which + "."
		if risky != "" {
			r.Status = Crit
			say += " That's " + risky + ", which should only be reached from this server: exposed ones are found and attacked within hours."
		}
		if f.Rules.Active {
			say += " The firewall doesn't stop it, as Docker goes past it."
		}
		r.Detail = append(r.Detail, say, "Allow it if that's meant to be, as for a game server: it's then in Allowed ports in Settings. Make it private if only this server or the tunnel needs it: it's then published on 127.0.0.1.")
		r.Alike, r.Of = "containers are open to the internet", c.Name
		if len(open) == 1 {
			r.Ask = "Is it meant to be open?"
		}
		for _, p := range open {
			label := "Make private"
			if len(open) > 1 {
				label += " " + p.HostPort + "/" + p.Proto
			}
			if c.Project != "" && c.ConfigFiles != "" {
				r.Fixes = append(r.Fixes, Fix{Label: label, Answer: "No, make it private", Full: "Make port " + p.HostPort + " of " + c.Name + " private", Op: "compose.bindlocal",
					Args: map[string]string{"project": c.Project, "service": c.Service, "port": p.HostPort, "proto": p.Proto}, Danger: true,
					Done:    "Port " + p.HostPort + " is only open to this server now",
					Confirm: "Change port " + p.HostPort + " in " + c.Project + "'s compose file to 127.0.0.1, then recreate " + c.Name + "? It's down for a few seconds, and from then on only this server and the tunnel reach it. The old file is kept next to it."})
			}
		}
		for _, p := range open {
			label := "Allow"
			if len(open) > 1 {
				label += " " + p.HostPort + "/" + p.Proto
			}
			r.Fixes = append(r.Fixes, Fix{Label: label, Answer: "Yes, allow it", Say: "opsie stops warning about it", Special: "config:add", Args: map[string]string{"key": "docker.public_ports", "value": p.Key(c.Name)},
				Done: "opsie won't warn about " + p.HostPort + "/" + p.Proto + " anymore"})
		}
		if c.WorkingDir != "" {
			r.Fixes = append(r.Fixes, Fix{Label: "Open folder", Special: "folder", Args: map[string]string{"dir": c.WorkingDir}})
		}
		out = append(out, r)
	}
	if len(meant) > 0 {
		out = append(out, Result{ID: "ports:public", Status: Info, Title: "Allowed ports", Summary: strings.Join(meant, ", "),
			Detail: []string{"You marked these container ports as meant to be public: " + strings.Join(meant, ", ") + ". Anyone on the internet can reach them; the firewall doesn't apply to them."},
			Fixes:  []Fix{{Label: "Reset", Special: "config:unset", Args: map[string]string{"key": "docker.public_ports"}}}})
	}
	return out
}

// Container logs bigger than these are worth a warning.
const (
	bigLog      = 1 << 30
	bigLogTotal = 5 << 30
	emptyLogAt  = 100 << 20
)

func dockerLogs(f facts.Facts) []Result {
	if f.NoDocker || len(f.Containers) == 0 {
		return nil
	}
	var total uint64
	var unlimited, big []priv.Container
	for _, c := range f.Containers {
		total += c.LogSize
		if c.LogUnlimited() {
			unlimited = append(unlimited, c)
		}
		if c.LogSize >= emptyLogAt {
			big = append(big, c)
		}
	}
	sort.Slice(big, func(i, j int) bool { return big[i].LogSize > big[j].LogSize })
	limited := f.HaveLogDefault && f.LogDefault.Limited
	if len(unlimited) == 0 && total < bigLogTotal && (len(big) == 0 || big[0].LogSize < bigLog) {
		return nil
	}
	r := Result{ID: "docker-logs", Status: Info, Title: "Container logs", Summary: human.Bytes(total)}
	if len(big) > 0 && big[0].LogSize >= bigLog || total >= bigLogTotal {
		r.Status = Warn
		r.Summary = human.Bytes(total) + " and growing"
		r.Says, r.Over = "Container logs take up "+human.Bytes(total), "Container logs are small again"
	} else if len(unlimited) > 0 {
		r.Summary = "no size limit"
	}
	r.Detail = append(r.Detail, "Docker keeps everything containers print in log files, "+human.Bytes(total)+" so far.")
	if len(unlimited) > 0 {
		var names []string
		for _, c := range unlimited {
			names = append(names, c.Name)
		}
		what := human.Plural(len(unlimited), "container has", "containers have") + " no limit on its log (" + strings.Join(names, ", ") + "), so it grows until the disk is full."
		if len(unlimited) > 1 {
			what = human.Plural(len(unlimited), "container has", "containers have") + " no limit on their logs (" + strings.Join(names, ", ") + "), so they grow until the disk is full."
		}
		r.Detail = append(r.Detail, what+" Docker's default is to never trim them.")
	}
	// Docker can't change an existing container's log settings, so the
	// limit takes three steps: save it, restart Docker, recreate the
	// containers. Each step is offered once the one before is done.
	switch {
	case !limited && f.HaveLogDefault:
		r.Detail = append(r.Detail, "Keeps at most 30 MB of logs per container, the newest. Three steps: save the limit, restart Docker, then recreate each app.")
		r.Fixes = append(r.Fixes, Fix{Label: "Limit logs", Op: "docker.log-limit",
			Done: "The limit is saved; Docker uses it once it restarts"})
	case limited && f.LogDefault.Pending:
		r.Detail = append(r.Detail, "Saved; Docker reads it when it starts. Restarting Docker stops every container for a moment. Then recreate each app.")
		r.Fixes = append(r.Fixes, Fix{Label: "Restart Docker", Op: "unit.restart", Args: map[string]string{"unit": "docker.service"}, Danger: true,
			Confirm: "Restart Docker now? Every container stops for a moment; ones set to restart come back on their own.",
			Done:    "Docker restarted with the log limit"})
	case limited && len(unlimited) > 0:
		r.Detail = append(r.Detail, "New containers get the limit. Those above keep growing until they're recreated, which keeps their volumes.")
		seen := map[string]bool{}
		var loose []string
		for _, c := range unlimited {
			if c.Project == "" || c.ConfigFiles == "" {
				loose = append(loose, c.Name)
				continue
			}
			if seen[c.Project] {
				continue
			}
			seen[c.Project] = true
			r.Fixes = append(r.Fixes, Fix{Label: "Recreate " + c.Project, Say: "off for a few seconds", Op: "compose.update", Args: map[string]string{"project": c.Project, "mode": "recreate"}, Danger: true,
				Confirm: "Recreate " + c.Project + "'s containers? It's down for a few seconds. Its volumes and files stay as they are.",
				Done:    c.Project + "'s logs are limited now"})
		}
		if len(loose) > 0 {
			r.Detail = append(r.Detail, strings.Join(loose, ", ")+" weren't started with docker compose, so opsie can't recreate them; make them again the way you first did.")
		}
	}
	for _, c := range big {
		r.Fixes = append(r.Fixes, Fix{Label: "Empty " + c.Name, Full: "Empty " + c.Name + "'s log", Op: "docker.log-truncate",
			Args: map[string]string{"container": c.Name}, Danger: true, Done: "Emptied " + c.Name + "'s log",
			Confirm: "Delete everything in " + c.Name + "'s log? `docker logs` and the log viewer start from now on. It keeps running."})
	}
	r.Fixes = append(r.Fixes, Fix{Label: "Docker service", Say: "what runs the containers", Special: "open:services:unit:docker.service"})
	return []Result{r}
}
