package priv

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/aloglu/opsie/internal/metrics"
)

// Rule is one ufw rule.
type Rule struct {
	Num    int    `json:"num"`
	To     string `json:"to"`
	Action string `json:"action"`
	From   string `json:"from"`
	V6     bool   `json:"v6,omitempty"`
}

// Text is the rule the way ufw prints it, which is how rules are named
// when deleting them.
func (r Rule) Text() string {
	return strings.Join(strings.Fields(r.To+" "+r.Action+" "+r.From), " ")
}

// RuleSet is ufw's state with its rules.
type RuleSet struct {
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Default   string `json:"default,omitempty"`
	Rules     []Rule `json:"rules"`
}

var (
	ruleRe = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.+?)\s{2,}(ALLOW|DENY|REJECT|LIMIT)( IN| OUT| FWD)?\s+(.+?)\s*$`)
	portRe = regexp.MustCompile(`^(\d{1,5})(?::(\d{1,5}))?$`)
)

// ParseRules reads `ufw status numbered` output.
func ParseRules(out string) []Rule {
	var rules []Rule
	for _, line := range strings.Split(out, "\n") {
		m := ruleRe.FindStringSubmatch(strings.TrimRight(line, " "))
		if m == nil {
			continue
		}
		num, _ := strconv.Atoi(m[1])
		r := Rule{Num: num, To: strings.TrimSpace(m[2]), Action: strings.TrimSpace(m[3] + m[4]), From: strings.TrimSpace(m[5])}
		r.V6 = strings.Contains(r.To, "(v6)") || strings.Contains(r.From, "(v6)")
		rules = append(rules, r)
	}
	return rules
}

// Firewall is what firewall.status says when it's ufw that's installed, which
// takes ufw most of a tenth of a second to say again.
func (r RuleSet) Firewall() Firewall {
	return Firewall{Tool: "ufw", Active: r.Active, Default: r.Default, Rules: len(r.Rules)}
}

func isAnywhere(from string) bool {
	f := strings.TrimSpace(strings.TrimSuffix(from, "(v6)"))
	return f == "" || f == "Anywhere"
}

// AllowsPort reports whether rules let inbound traffic in on port/proto.
func AllowsPort(rules []Rule, port int, proto string) bool {
	for _, r := range rules {
		if !strings.HasPrefix(r.Action, "ALLOW") && !strings.HasPrefix(r.Action, "LIMIT") {
			continue
		}
		if strings.Contains(r.Action, "OUT") || strings.Contains(r.Action, "FWD") {
			continue
		}
		to := strings.TrimSpace(strings.TrimSuffix(r.To, "(v6)"))
		if to == "Anywhere" {
			return true
		}
		if port == 22 && (proto == "" || proto == "tcp") &&
			(strings.EqualFold(to, "OpenSSH") || strings.EqualFold(to, "SSH")) {
			return true
		}
		p, pr, _ := strings.Cut(to, "/")
		if pr != "" && pr != proto {
			continue
		}
		if lo, hi, isRange := strings.Cut(p, ":"); isRange {
			l, _ := strconv.Atoi(lo)
			h, _ := strconv.Atoi(hi)
			if port >= l && port <= h {
				return true
			}
		} else if n, err := strconv.Atoi(p); err == nil && n == port {
			return true
		}
	}
	return false
}

func validPort(spec, proto string) (string, error) {
	m := portRe.FindStringSubmatch(spec)
	if m == nil {
		return "", fmt.Errorf("%q isn't a port; use a number like 443, or a range like 6000:6010", spec)
	}
	for _, p := range m[1:] {
		if p == "" {
			continue
		}
		if n, _ := strconv.Atoi(p); n < 1 || n > 65535 {
			return "", fmt.Errorf("ports go from 1 to 65535")
		}
	}
	switch proto {
	case "tcp", "udp":
		return spec + "/" + proto, nil
	case "", "any":
		if m[2] != "" {
			return "", errors.New("a port range needs tcp or udp")
		}
		return spec, nil
	}
	return "", fmt.Errorf("%q isn't tcp or udp", proto)
}

// parsePortInput reads what someone typed: "443", "443/tcp", "6000:6010/udp".
func parsePortInput(s string) (string, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	port, proto, _ := strings.Cut(s, "/")
	if f := strings.Fields(port); len(f) == 2 {
		port, proto = f[0], f[1]
	}
	return strings.TrimSpace(port), strings.TrimSpace(proto)
}

// sshPorts are the ports sshd listens on.
func sshPorts(ctx context.Context) []string {
	out, err := output(ctx, "sshd", "-T")
	if err != nil {
		return []string{"22"}
	}
	ports := strings.Fields(ParseSSHD(out)["port"])
	if len(ports) == 0 {
		return []string{"22"}
	}
	return ports
}

// ufwFiles are what ufw goes by.
func ufwFiles() []string {
	return append(globs("/etc/ufw/*", "/etc/ufw/applications.d/*"), "/etc/default/ufw")
}

// ufwStatus is whether ufw is on, and what it does with what no rule is about.
func ufwStatus(ctx context.Context) (Firewall, error) {
	out, err := verbose.Get(ufwFiles(), func() (string, error) { return output(ctx, "ufw", "status", "verbose") })
	if err != nil {
		return Firewall{}, err
	}
	return ParseUFW(out), nil
}

func opRules(ctx context.Context, _ map[string]string) (any, error) {
	rs := RuleSet{Rules: []Rule{}}
	if _, err := lookPath("ufw"); err != nil {
		return rs, nil
	}
	rs.Installed = true
	fw, err := ufwStatus(ctx)
	if err != nil {
		return nil, err
	}
	rs.Active, rs.Default = fw.Active, fw.Default
	if rs.Active {
		out, err := numbered.Get(ufwFiles(), func() (string, error) { return output(ctx, "ufw", "status", "numbered") })
		if err != nil {
			return nil, err
		}
		if r := ParseRules(out); r != nil {
			rs.Rules = r
		}
	}
	return rs, nil
}

func opUFWAllow(ctx context.Context, args map[string]string) (any, error) {
	port, proto := parsePortInput(args["port"])
	if p := args["proto"]; p != "" {
		proto = p
	}
	spec, err := validPort(port, proto)
	if err != nil {
		return nil, err
	}
	return nil, run(ctx, "ufw", "allow", spec)
}

func opUFWDelete(ctx context.Context, args map[string]string) (any, error) {
	want := args["rule"]
	out, err := output(ctx, "ufw", "status", "numbered")
	if err != nil {
		return nil, err
	}
	rules := ParseRules(out)
	var target *Rule
	for i := range rules {
		if rules[i].Text() == want {
			target = &rules[i]
			break
		}
	}
	if target == nil {
		return nil, errors.New("that rule isn't there anymore")
	}
	if strings.Contains(out, "Status: active") {
		for _, p := range sshPorts(ctx) {
			n, _ := strconv.Atoi(p)
			if !AllowsPort([]Rule{*target}, n, "tcp") {
				continue
			}
			var others []Rule
			targetAny := isAnywhere(target.From)
			for _, r := range rules {
				if r.Num != target.Num && r.V6 == target.V6 {
					if targetAny && !isAnywhere(r.From) {
						continue
					}
					others = append(others, r)
				}
			}
			if !AllowsPort(others, n, "tcp") {
				return nil, fmt.Errorf("this rule is what lets SSH (port %s) in; deleting it would lock you out", p)
			}
		}
	}
	return nil, run(ctx, "ufw", "--force", "delete", strconv.Itoa(target.Num))
}

// loggedInFrom are the addresses of everyone logged in.
var loggedInFrom = func(ctx context.Context) []string {
	var out []string
	for _, s := range metrics.Sessions(ctx) {
		out = append(out, s.From)
	}
	return out
}

func opUFWDeny(ctx context.Context, args map[string]string) (any, error) {
	ip := strings.TrimSpace(args["ip"])
	one := net.ParseIP(ip)
	var many *net.IPNet
	if one == nil {
		var err error
		if _, many, err = net.ParseCIDR(ip); err != nil {
			return nil, fmt.Errorf("%q isn't an address", ip)
		}
		// No network anyone has is wider than this.
		if ones, bits := many.Mask.Size(); bits == 32 && ones < 8 || bits == 128 && ones < 16 {
			return nil, fmt.Errorf("%s is too many addresses to block at once", ip)
		}
	}
	covers := func(addr net.IP) bool {
		return addr != nil && (one != nil && one.Equal(addr) || many != nil && many.Contains(addr))
	}
	if mine := net.ParseIP(args["caller_ip"]); covers(mine) {
		return nil, errors.New("that would block the address you're connected from")
	} else if mine == nil {
		// Whoever asks isn't there themselves, like an AI agent, so those who
		// are don't know of it.
		for _, from := range loggedInFrom(ctx) {
			if covers(net.ParseIP(from)) {
				return nil, fmt.Errorf("that would block %s, which someone is logged in from", from)
			}
		}
	}
	// prepend puts the block ahead of any allow rule; it fails when there
	// are no rules yet, and then order doesn't matter.
	if err := run(ctx, "ufw", "prepend", "deny", "from", ip); err != nil {
		return nil, run(ctx, "ufw", "deny", "from", ip)
	}
	return nil, nil
}

func opUFWEnable(ctx context.Context, _ map[string]string) (any, error) {
	if _, err := lookPath("ufw"); err != nil {
		return nil, err
	}
	// Let SSH in before anything else, so turning the firewall on can't
	// cut off this session.
	for _, p := range sshPorts(ctx) {
		if err := run(ctx, "ufw", "allow", p+"/tcp"); err != nil {
			return nil, err
		}
	}
	return nil, run(ctx, "ufw", "--force", "enable")
}

func opUFWDisable(ctx context.Context, _ map[string]string) (any, error) {
	return nil, run(ctx, "ufw", "disable")
}

func opUFWInstall(ctx context.Context, _ map[string]string) (any, error) {
	_, err := aptGet(ctx, "install", "ufw")
	return nil, err
}
