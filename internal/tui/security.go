package tui

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// --- pages ---

// triedChart is how often a login failed over the day.
func (m *Model) triedChart() design.Chart {
	f := m.facts.Failures
	s := daySpan
	c := design.Chart{Kind: design.Seen, Name: "Failed logins", Figure: fmt.Sprint(f.Total), Note: "in 24 hours", Ticks: m.ticks(s)}
	from, _ := m.window(s)
	c.Hour, c.Hours = hourOf(from), s.d.Hours()
	counts := make([]int, s.steps())
	top := 0
	for at, n := range f.Times {
		if i := int(time.Unix(at, 0).Sub(from) / s.step); i >= 0 && i < len(counts) && !time.Unix(at, 0).Before(from) {
			counts[i] += n
			top = max(top, counts[i])
		}
	}
	for _, n := range counts {
		c.Values = append(c.Values, float64(n)/float64(max(top, 10)))
	}
	if m.timed() && !m.live() {
		n := 0
		first, last := m.thenSteps(s)
		for _, k := range counts[first : last+1] {
			n += k
		}
		c.Figure, c.Note = fmt.Sprint(n), "in those 10 minutes"
	}
	return c
}

func (m *Model) securityCharts() []design.Chart {
	if !m.haveFacts || !m.facts.Admin.Available || m.facts.FailuresErr != "" {
		return nil
	}
	return []design.Chart{m.triedChart()}
}

// securityNote says who got in over the last day.
func (m *Model) securityNote() design.Note {
	f := m.facts
	if !m.haveFacts || !f.Admin.Available || f.FailuresErr != "" {
		return design.Note{}
	}
	for _, l := range f.Failures.Accepted {
		if !m.knownKey(l) {
			how := daemon.KeyName(f, l)
			if how == "" {
				how = "a key that isn't here any more"
			}
			return design.Note{Text: l.User + " logged in from " + l.From + " with " + how, Level: design.Warn}
		}
	}
	if len(f.Failures.Accepted) == 0 {
		return design.Note{Text: "Nobody logged in over SSH in the last 24 hours"}
	}
	return design.Note{Text: "Nobody got in but with a key listed here"}
}

// knownKey reports whether a login used one of the keys that can log in.
func (m *Model) knownKey(l priv.Login) bool {
	for _, set := range m.facts.Keys {
		for _, k := range set.Keys {
			if k.Fingerprint == l.Fingerprint && l.Fingerprint != "" {
				return true
			}
		}
	}
	return false
}

func (m *Model) securityTables() []design.Table {
	f := m.facts
	if !m.haveFacts {
		return []design.Table{{Title: "Protection", Empty: "Checking…"}}
	}
	if !f.Admin.Available {
		return locked("Protection", "SSH, firewall and sudo settings can only be read with admin access")
	}
	out := []design.Table{m.tryingTable(), m.gotInTable(), m.keysTable(), m.protectionTable()}
	// What can be reached, and what decides that.
	out = append(out, m.portsTable())
	if t := m.rulesTable(); len(t.Rows) > 0 {
		out = append(out, t)
	}
	return out
}

// tryingTable is where failed logins come from.
func (m *Model) tryingTable() design.Table {
	t := design.Table{Title: "Who's trying", Note: "in 24 hours", Cols: []string{"Tries"}, Empty: "Nobody in the last 24 hours."}
	if m.facts.FailuresErr != "" {
		t.Empty = "Couldn't read the SSH log: " + m.facts.FailuresErr
		return t
	}
	fl := m.facts.Failures
	var counts []float64
	for _, c := range fl.Top {
		counts = append(counts, float64(c.Count))
	}
	part := scaled(10, counts...)
	for _, c := range fl.Top {
		row := design.Line{ID: "ip:" + c.IP, Name: c.IP, Wide: true, Main: &design.Amount{Kind: design.Seen, Value: fmt.Sprint(c.Count), Part: part(float64(c.Count))},
			Side: human.Duration(m.now.Sub(c.Last)) + " ago"}
		if c.User != "" {
			row.Sub = "last as " + c.User
		}
		t.Rows = append(t.Rows, row)
	}
	if n := fl.IPs - len(fl.Top); n > 0 {
		t.Note = fmt.Sprintf("%d more addresses", n)
	}
	return t
}

// gotInShown is how many of the day's logins are listed.
const gotInShown = 6

func loginID(l priv.Login) string { return fmt.Sprintf("login:%d:%s", l.At.Unix(), l.From) }

// gotInTable is who's logged in now, and the last who logged in.
func (m *Model) gotInTable() design.Table {
	t := design.Table{Title: "Who got in", Note: "alerts for logins from new addresses", Empty: "Nobody in the last 24 hours."}
	switch m.env.Config.Notify.Logins {
	case "all":
		t.Note = "alerts for every login"
	case "off":
		t.Note = "login alerts are off"
	}
	for _, ss := range m.snap.Sessions {
		if ss.ID == "" {
			continue
		}
		row := design.Line{ID: "sess:" + ss.ID, Name: ss.User, Text: from(ss.From, "here now"), Side: human.Duration(m.now.Sub(ss.Started))}
		if ss.ID == m.facts.Session.ID {
			row.Text = from(ss.From, "that's you")
		}
		t.Rows = append(t.Rows, row)
	}
	list := m.facts.Failures.Accepted
	seen := map[string]bool{}
	for i := len(list) - 1; i >= 0 && i >= len(list)-gotInShown; i-- {
		l := list[i]
		if seen[loginID(l)] {
			continue
		}
		seen[loginID(l)] = true
		row := design.Line{ID: loginID(l), Name: l.User, Text: l.From, Side: human.Duration(m.now.Sub(l.At)) + " ago", New: !m.knownKey(l)}
		if k := daemon.KeyName(m.facts, l); k != "" {
			row.Text += " with " + k
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// from puts where someone is before what there is to say about them: it's
// what tells them apart, and stays where there's little room. Someone at the
// server itself is nowhere else.
func from(where, say string) string {
	if where == "" {
		return say
	}
	return where + ", " + say
}

// keysTable is the keys that can log in, and when each last did.
func (m *Model) keysTable() design.Table {
	f := m.facts
	t := design.Table{Title: "Keys", Empty: "No keys can log in, so SSH relies on passwords."}
	if f.KeysErr != "" {
		t.Empty = f.KeysErr
		return t
	}
	used := map[string]time.Time{}
	for _, l := range f.Failures.Accepted {
		used[l.Fingerprint] = l.At
	}
	for _, set := range f.Keys {
		for _, k := range set.Keys {
			name := k.Comment
			if name == "" {
				name = shortPrint(k.Fingerprint)
			}
			row := design.Line{ID: "key:" + set.User + ":" + k.Fingerprint, Name: name, Text: shortType(k.Type) + ", logs in as " + set.User, Side: shortPrint(k.Fingerprint)}
			at, ok := used[k.Fingerprint]
			switch {
			case k.Fingerprint == f.SessionKey:
				row.Side = "this session"
			case ok:
				row.Side = "used " + human.Duration(m.now.Sub(at)) + " ago"
			case k.Comment == "":
				row.Side = "" // that's its name already
			}
			t.Rows = append(t.Rows, row)
		}
	}
	t.Note = human.Plural(len(t.Rows), "key", "keys")
	if f.User != "" {
		t.Rows = append(t.Rows, adding("do:keyadd:"+f.User, "Add key for "+f.User))
	}
	return t
}

// protectionTable is what keeps others out, and how it's set.
func (m *Model) protectionTable() design.Table {
	f := m.facts
	t := design.Table{Title: "Protection"}
	const (
		neither = iota // good nor bad
		safe
		open
	)
	add := func(id, name, text string, how int) {
		row := design.Line{ID: id, Name: name, Text: text, Fine: how == safe}
		if how == open {
			row.Level = design.Warn
		}
		t.Rows = append(t.Rows, row)
	}
	closed := func(is bool) int {
		if is {
			return safe
		}
		return open
	}
	r := f.Rules
	switch {
	case f.RulesErr != "":
		add("fw", "Firewall", f.RulesErr, neither)
	case !r.Installed && f.Firewall.Tool == "nftables":
		add("fw", "Firewall", "nftables, which opsie doesn't change", neither)
	case !r.Installed:
		add("fw", "Firewall", "none", open)
	case !r.Active:
		add("fw", "Firewall", "off", open)
	default:
		add("fw", "Firewall", "on, "+strings.TrimSuffix(firstPolicy(r.Default), " (incoming)")+" incoming", safe)
	}
	if f.SSHDErr != "" {
		add("ssh:passwords", "Password login", f.SSHDErr, neither)
	} else {
		on := health.PasswordsOn(f)
		add("ssh:passwords", "Password login", map[bool]string{true: "on", false: "off"}[on], closed(!on))
		root := f.SSHD["permitrootlogin"]
		add("ssh:root", "Root login", rootWord(root), closed(root != "yes"))
	}
	if f.PasswordlessSudo {
		add("sudo", "sudo", "needs no password", neither)
	} else {
		add("sudo", "sudo", "asks for a password", safe)
	}
	if f.Fail2banErr == "" {
		switch f2b := f.Fail2ban; {
		case f2b.Running:
			banned := 0
			for _, j := range f2b.Jails {
				banned += len(j.Banned)
			}
			add("f2b", "fail2ban", fmt.Sprintf("on, %d blocked", banned), safe)
		case f2b.Installed:
			add("f2b", "fail2ban", "stopped", open)
		default:
			add("f2b", "fail2ban", "not installed", neither)
		}
	}
	return t
}

// rulesTable is the firewall's rules, if opsie manages it.
func (m *Model) rulesTable() design.Table {
	r := m.facts.Rules
	if !r.Installed || !r.Active || m.facts.RulesErr != "" {
		return design.Table{}
	}
	t := design.Table{Title: "Firewall rules", Note: human.Plural(len(r.Rules), "rule", "rules")}
	seen := map[string]bool{}
	for _, rule := range r.Rules {
		if seen[rule.Text()] {
			continue
		}
		seen[rule.Text()] = true
		t.Rows = append(t.Rows, design.Line{ID: "rule:" + rule.Text(), Name: rule.To, Text: strings.ToLower(strings.TrimSuffix(rule.Action, " IN")) + " from " + rule.From})
	}
	t.Rows = append(t.Rows, adding("do:fw:deny", "Block address"))
	return t
}

func rootWord(v string) string {
	switch v {
	case "prohibit-password", "without-password":
		return "keys only"
	case "no":
		return "off"
	case "yes":
		return "with password"
	case "forced-commands-only":
		return "commands only"
	}
	return orDash(v)
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func shortType(t string) string {
	t = strings.TrimPrefix(t, "ssh-")
	t = strings.TrimPrefix(t, "sk-ssh-")
	if strings.HasPrefix(t, "ecdsa") {
		return "ecdsa"
	}
	return strings.TrimSuffix(t, "@openssh.com")
}

// shortPrint is the tail of a fingerprint, enough to tell keys apart.
func shortPrint(fp string) string {
	fp = strings.TrimPrefix(fp, "SHA256:")
	if len(fp) > 8 {
		return "…" + fp[len(fp)-8:]
	}
	return fp
}

// firstPolicy is ufw's incoming policy from its default line.
func firstPolicy(d string) string {
	first, _, _ := strings.Cut(d, ",")
	return strings.TrimSpace(first)
}

// privateOnly reports whether a listener is only on addresses of a private
// network, like the one Tailscale gives the server.
func privateOnly(l priv.Listener) bool {
	return len(l.Addrs) > 0 && !slices.ContainsFunc(l.Addrs, func(a string) bool {
		ip := net.ParseIP(a)
		return ip == nil || !ip.IsLoopback() && !config.PrivateAddr(ip)
	})
}

// exposure says who can reach a listener.
func (m *Model) exposure(l priv.Listener) (string, health.Status) {
	r := m.facts.Rules
	switch {
	case !l.Public:
		return "this server only", health.OK
	case privateOnly(l):
		return "private network only", health.OK
	case l.Docker:
		return "open, past the firewall by Docker", health.Info
	case !r.Active:
		return "open", health.Info
	case priv.AllowsPort(r.Rules, l.Port, l.Proto):
		return "open", health.OK
	}
	return "blocked", health.OK
}

// portsTable is what listens, and who can reach it.
func (m *Model) portsTable() design.Table {
	f := m.facts
	t := design.Table{Title: "Open ports", Empty: "Nothing listens."}
	if f.ListenErr != "" {
		t.Empty = f.ListenErr
		return t
	}
	open := 0
	var out, in []design.Line
	seen := map[string]bool{}
	for _, l := range f.Listen {
		word, st := m.exposure(l)
		row := design.Line{ID: fmt.Sprintf("port:%s:%d:%s", l.Proto, l.Port, l.Process), Name: fmt.Sprintf("%d/%s", l.Port, l.Proto), Text: word, Side: l.Process}
		if seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		if strings.HasPrefix(word, "open") {
			open++
			row.New = st == health.Info
			out = append(out, row)
			continue
		}
		in = append(in, row)
	}
	t.Note, t.Rows = fmt.Sprintf("%d open to anyone", open), append(out, in...)
	if f.Rules.Active && f.Rules.Installed {
		t.Rows = append(t.Rows, adding("do:fw:allow", "Open port"))
	}
	return t
}

// --- details ---

func (m *Model) securityDetail(key string, b *detailBuilder) (detail, bool) {
	t := m.th
	f := m.facts
	plain := tea.NewStyle()
	kind, arg, _ := strings.Cut(key, ":")
	switch kind {
	case "ssh":
		if arg == "passwords" {
			on := health.PasswordsOn(f)
			st, word := health.OK, "off"
			if on {
				st, word = health.Warn, "on"
				b.text("Bots try passwords over SSH all day. With an SSH key you don't need them.", plain)
				if health.MyKeys(f) == 0 {
					b.text("You don't have a key yet, so turning passwords off would lock you out. Add one in SSH keys first.", t.warnText)
				}
			} else {
				b.text("Only SSH keys can log in.", plain)
			}
			b.kv("Password", f.SSHD["passwordauthentication"])
			b.kv("Keyboard", f.SSHD["kbdinteractiveauthentication"])
			b.kv("Your keys", strconv.Itoa(health.MyKeys(f)))
			b.text("Checked with sshd -t before reloading, and undone if anything fails.", t.subtle)
			return detail{title: "Password login", headline: headline(t, st, word, ""), body: b.body, fixes: health.PasswordFixes(f)}, true
		}
		v := f.SSHD["permitrootlogin"]
		st := health.OK
		if v == "yes" {
			st = health.Warn
		}
		about := map[string]string{
			"yes":                  "Root can log in with a password. Root is the first username every bot tries.",
			"prohibit-password":    "Root can log in, but only with a key.",
			"without-password":     "Root can log in, but only with a key.",
			"no":                   "Nobody can log in as root over SSH. Log in as yourself and use sudo.",
			"forced-commands-only": "Root can only log in with a key that's limited to a set command.",
		}[v]
		if about == "" {
			about = "sshd didn't say whether root can log in."
		}
		b.text(about, plain)
		return detail{title: "Root login", headline: headline(t, st, rootWord(v), ""), body: b.body, fixes: health.RootFixes(f)}, true

	case "sudo":
		st, word := health.OK, "asks for a password"
		if f.PasswordlessSudo {
			st, word = health.Info, "no password"
			b.text(f.User+" can run anything as root without a password, so anyone who gets into this account gets root.", plain)
			if !f.Sudo.HasPassword {
				b.text(f.User+" has no password, so sudo couldn't ask for one. Set one with passwd first.", t.warnText)
			}
		} else {
			b.text("sudo asks for "+f.User+"'s password, so a stolen SSH key alone doesn't give root.", plain)
		}
		for _, src := range f.Sudo.Sources {
			b.kv("Allowed by", src)
		}
		if f.Sudo.Override {
			b.kv("Override", "/etc/sudoers.d/99-zz-opsie-"+f.User)
		}
		return detail{title: "sudo", headline: headline(t, st, word, ""), body: b.body, fixes: health.SudoFixes(f)}, true

	case "key":
		user, fp, _ := strings.Cut(arg, ":")
		for _, set := range f.Keys {
			if set.User != user {
				continue
			}
			for _, k := range set.Keys {
				if k.Fingerprint != fp {
					continue
				}
				b.kv("User", user)
				b.kv("Type", k.Type)
				b.kv("Comment", orDash(k.Comment))
				b.kv("Print", k.Fingerprint)
				b.kv("File", set.File)
				var fixes []health.Fix
				switch {
				case fp == f.SessionKey:
					b.text("You're logged in with this key, so it can't be removed from here.", t.subtle)
				case k.Options:
					b.text("This key has options in front of it; edit "+set.File+" to change it.", t.subtle)
				default:
					fixes = []health.Fix{{
						Label: "Remove key", Full: "Remove a key of " + user, Op: "ssh.key-remove", Danger: true,
						Args:    map[string]string{"user": user, "fingerprint": fp, "session_key": f.SessionKey},
						Confirm: "Whoever has this key won't be able to log in as " + user + " anymore.",
						Done:    "Key removed",
					}}
				}
				return detail{title: "SSH key", headline: headline(t, health.Info, shortType(k.Type), k.Comment), body: b.body, fixes: fixes}, true
			}
		}

	case "do":
		sub, rest, _ := strings.Cut(arg, ":")
		switch sub {
		case "keyadd":
			b.text("Paste a public key: the line in a .pub file. `cat ~/.ssh/id_ed25519.pub` prints yours.", plain)
			b.text("Termius: Keychain › your key › Export to host, or copy its public key.", t.subtle)
			return detail{title: "Add an SSH key", body: b.body, fixes: []health.Fix{{
				Label: "Add key", Full: "Add a key for " + rest, Op: "ssh.key-add", Args: map[string]string{"user": rest}, Done: "Added the key for " + rest,
				Input: &health.Input{Prompt: "Public key for " + rest, Arg: "key", Placeholder: "ssh-ed25519 AAAA…", Kind: "key"},
			}}}, true
		case "fw":
			if rest == "allow" {
				b.text("Without a protocol, both tcp and udp.", plain)
				return detail{title: "Allow a port", body: b.body, fixes: []health.Fix{{
					Label: "Allow", Full: "Allow port {port}", Op: "ufw.allow", Done: "Allowed port {port}",
					Input: &health.Input{Prompt: "Port", Arg: "port", Placeholder: "443/tcp", Kind: "port"},
				}}}, true
			}
			b.text("An address or range, ahead of every other rule.", plain)
			if f.Session.IP != "" {
				b.kv("You're at", f.Session.IP)
			}
			return detail{title: "Block an address", body: b.body, fixes: []health.Fix{{
				Label: "Block", Full: "Block {ip}", Op: "ufw.deny", Args: map[string]string{"caller_ip": f.Session.IP}, Done: "Blocked {ip}",
				Input: &health.Input{Prompt: "Address", Arg: "ip", Placeholder: "203.0.113.7", Kind: "ip"},
			}}}, true
		}

	case "login":
		for _, l := range f.Failures.Accepted {
			if loginID(l) != key {
				continue
			}
			b.kv("User", l.User)
			b.kv("From", l.From)
			b.kv("When", l.At.Local().Format("Mon 2 Jan 15:04")+" · "+human.Duration(m.now.Sub(l.At))+" ago")
			b.kv("With", orDash(daemon.KeyName(f, l)))
			st, word := health.OK, "a key listed here"
			if !m.knownKey(l) {
				st, word = health.Warn, "not a key listed here"
				b.text("If that wasn't you, change what can log in, and look at what's running.", plain)
			}
			var links []link
			for _, set := range f.Keys {
				for _, k := range set.Keys {
					if k.Fingerprint == l.Fingerprint && l.Fingerprint != "" {
						links = append(links, link{key: "key:" + set.User + ":" + k.Fingerprint, name: orDash(k.Comment), say: shortType(k.Type)})
					}
				}
			}
			return detail{title: "Login", headline: headline(t, st, word, ""), body: b.body, links: links, linksTitle: "The key"}, true
		}

	case "sess":
		for _, ss := range m.snap.Sessions {
			if ss.ID != arg {
				continue
			}
			b.kv("User", ss.User)
			b.kv("From", orDash(ss.From))
			b.kv("Terminal", orDash(ss.Terminal))
			b.kv("Since", ss.Started.Local().Format("Mon 2 Jan 15:04")+" · "+human.Duration(m.now.Sub(ss.Started)))
			var fixes []health.Fix
			if arg == f.Session.ID {
				b.text("This is the session you're using.", t.subtle)
			} else {
				fixes = []health.Fix{{
					Label: "End session", Full: "End the session of " + ss.User, Op: "session.terminate", Danger: true,
					Args:    map[string]string{"session": arg, "caller_session": f.Session.ID},
					Confirm: "Disconnect " + ss.User + " and stop everything running in that session?",
					Done:    "Session ended",
				}}
			}
			return detail{title: "Session " + arg, headline: headline(t, health.Info, ss.User, orDash(ss.From)), body: b.body, fixes: fixes}, true
		}

	case "fw":
		r := f.Rules
		st, word := health.OK, "on"
		switch {
		case !r.Installed:
			st, word = health.Warn, "not installed"
			b.text("No firewall: every listening port can be reached from the internet.", plain)
		case !r.Active:
			st, word = health.Warn, "off"
			b.text("ufw is off: every listening port can be reached from the internet.", plain)
		default:
			b.kv("Policy", r.Default)
			b.kv("Rules", strconv.Itoa(len(r.Rules)))
		}
		b.text("ufw doesn't filter the ports Docker publishes.", t.subtle)
		return detail{title: "Firewall", headline: headline(t, st, word, ""), body: b.body, fixes: health.FirewallFixes(f)}, true

	case "rule":
		for _, rule := range f.Rules.Rules {
			if rule.Text() != arg {
				continue
			}
			b.kv("Port", rule.To)
			b.kv("Action", strings.ToLower(rule.Action))
			b.kv("From", rule.From)
			b.text("opsie won't delete the rule that lets SSH in, so you can't lock yourself out.", t.subtle)
			return detail{title: "Firewall rule", headline: headline(t, health.Info, strings.ToLower(rule.Action), rule.To), body: b.body, fixes: []health.Fix{{
				Label: "Delete rule", Full: "Delete a firewall rule", Op: "ufw.delete", Danger: true, Args: map[string]string{"rule": rule.Text()},
				Confirm: "Delete the rule \"" + rule.Text() + "\"?", Done: "Rule deleted",
			}}}, true
		}

	case "port":
		for _, l := range f.Listen {
			if fmt.Sprintf("%s:%d:%s", l.Proto, l.Port, l.Process) != arg {
				continue
			}
			word, st := m.exposure(l)
			b.kv("Program", orDash(l.Process))
			b.kv("Port", fmt.Sprintf("%d/%s", l.Port, l.Proto))
			b.kv("Address", strings.Join(l.Addrs, ", "))
			var fixes []health.Fix
			switch {
			case !l.Public:
				b.text("It only listens on this server's own addresses, so nothing outside can reach it.", plain)
			case privateOnly(l):
				b.text("It only listens on a private network, like Tailscale's, so nothing on the internet can reach it.", plain)
			case l.Docker:
				b.text("Docker publishes it past ufw, so it's open to the internet. To keep it private, publish it on 127.0.0.1 (\"127.0.0.1:8080:80\").", plain)
			case word == "blocked":
				b.text("It listens on every address, but the firewall blocks it, so it can't be reached from outside.", plain)
				fixes = []health.Fix{{Label: "Allow", Full: fmt.Sprintf("Allow port %d/%s through the firewall", l.Port, l.Proto), Op: "ufw.allow", Args: map[string]string{"port": strconv.Itoa(l.Port), "proto": l.Proto},
					Done: fmt.Sprintf("Port %d/%s is open", l.Port, l.Proto)}}
			default:
				b.text("It can be reached from the internet.", plain)
			}
			return detail{title: fmt.Sprintf("Port %d", l.Port), headline: headline(t, st, word, ""), body: b.body, fixes: fixes}, true
		}

	case "ip":
		for _, c := range f.Failures.Top {
			if c.IP != arg {
				continue
			}
			b.kv("Attempts", fmt.Sprintf("%d in the last day", c.Count))
			b.kv("Last", human.Duration(m.now.Sub(c.Last))+" ago")
			if c.User != "" {
				b.kv("As", c.User)
			}
			fixes := health.BlockFix(f, c.IP)
			switch {
			case c.IP == f.Session.IP:
				b.text("That's the address you're connected from.", t.warnText)
			case !f.Rules.Active:
				b.text("Turn on the firewall to block addresses.", t.subtle)
			default:
				b.text("Bots switch addresses often; fail2ban blocks them for you.", t.subtle)
			}
			return detail{title: c.IP, headline: headline(t, health.Info, "failed logins", ""), body: b.body, fixes: fixes}, true
		}

	case "f2b":
		f2b := f.Fail2ban
		st, word := health.Info, "not installed"
		switch {
		case f2b.Running:
			st, word = health.OK, "running"
			b.text("Bans addresses that keep failing to log in.", plain)
			for _, j := range f2b.Jails {
				b.kv(j.Name, fmt.Sprintf("%d banned now, %d in total", len(j.Banned), j.Total))
			}
		case f2b.Installed:
			st, word = health.Warn, "stopped"
			b.text("fail2ban is installed but not running.", plain)
		default:
			b.text("Bans addresses that keep failing to log in over SSH. With passwords on, it's what stops guessing.", plain)
		}
		return detail{title: "fail2ban", headline: headline(t, st, word, ""), body: b.body, fixes: health.Fail2banFixes(f)}, true
	}
	return detail{}, false
}
