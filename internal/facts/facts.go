// Package facts gathers the slower-changing state of the server that the
// health checks look at: pending reboots, failed services, SSH and firewall
// settings, containers, and so on.
package facts

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/dbus"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/systemd"
)

// Facts is one gathering pass. Each *Err field explains why its value is
// missing; an empty error with an empty value means there's nothing there.
type Facts struct {
	At time.Time

	RebootRequired bool
	RebootPackages []string
	// Scheduled is a restart that's been set for later.
	Scheduled priv.Scheduled
	// LogDefault is the log limit Docker gives new containers.
	LogDefault     priv.DockerLogDefault
	HaveLogDefault bool

	FailedUnits    []string
	FailedUnitsErr string

	Time TimeSync

	// PasswordlessSudo is whether sudo runs without asking for a password.
	PasswordlessSudo bool

	Admin Admin

	SSHD    map[string]string
	SSHDErr string

	Firewall    priv.Firewall
	FirewallErr string

	Containers []priv.Container
	DockerErr  string
	NoDocker   bool
	// DockerDown is whether Docker should be running and doesn't answer.
	DockerDown bool
	// Paused are the apps that are stopped for a backup, or were lately.
	Paused []priv.Paused

	Keys    []priv.KeySet
	KeysErr string
	// SessionKey is the fingerprint of the key this SSH session logged in
	// with, when it used one.
	SessionKey string

	Rules    priv.RuleSet
	RulesErr string

	Listen    []priv.Listener
	ListenErr string

	// Kills are the processes that were killed for running out of memory,
	// in the last week.
	Kills    []priv.Kill
	KillsErr string

	Failures    priv.Failures
	FailuresErr string

	Fail2ban    priv.Fail2ban
	Fail2banErr string

	Sudo    priv.SudoState
	SudoErr string

	Apt    priv.AptState
	AptErr string

	Stale    []priv.Stale
	StaleErr string

	// Sites are the public websites that were visited, when site checks
	// are on. They're checked by CheckSites, after gathering.
	Sites []sites.Result

	// Images are the images the containers run; ImageChecks what their
	// registries say about them, when image checks are on.
	Images      []priv.ImageInfo
	ImageChecks []registry.Check

	// Tunnels are the Cloudflare Tunnel connectors running here.
	Tunnels    []priv.Tunnel
	TunnelsErr string

	// User is who's running opsie, and Session where they're connected
	// from, for refusing actions that would cut them off.
	User    string
	Session Session
}

// RouteContainer finds the container a tunnel's route leads to, by the name
// cloudflared uses to reach it.
func (f Facts) RouteContainer(r priv.Route) (priv.Container, bool) {
	target := r.Target()
	if target == "" {
		return priv.Container{}, false
	}
	for _, c := range f.Containers {
		if c.Name == target {
			return c, true
		}
	}
	for _, c := range f.Containers {
		if c.Service == target {
			return c, true
		}
	}
	// Several can share an alias, so that one takes over from another: then
	// it's the one that's running.
	var found priv.Container
	for _, c := range f.Containers {
		if slices.Contains(c.Aliases, target) && (found.Name == "" || found.State != "running") {
			found = c
		}
	}
	return found, found.Name != ""
}

// RoutesTo are the tunnel routes that lead to an app or a container.
func (f Facts) RoutesTo(project, container string) []priv.Route {
	var out []priv.Route
	for _, t := range f.Tunnels {
		for _, r := range t.Routes {
			c, ok := f.RouteContainer(r)
			if ok && ((project != "" && c.Project == project) || (container != "" && c.Name == container)) {
				out = append(out, r)
			}
		}
	}
	return out
}

// TunnelIn is the tunnel connector among a container or app, if one is.
func (f Facts) TunnelIn(project, container string) string {
	for _, t := range f.Tunnels {
		if t.Kind == "container" && (t.Name == container || (project != "" && t.Project == project)) {
			return t.Name
		}
	}
	return ""
}

// SitesBehind are the addresses that stop answering when a container or
// app goes out: all of a tunnel's, when it's the tunnel.
func (f Facts) SitesBehind(project, container string) []string {
	var urls []string
	add := func(r priv.Route) {
		if strings.Contains(r.Host, "*") {
			return
		}
		u := "https://" + r.Host + r.Path
		if !slices.Contains(urls, u) {
			urls = append(urls, u)
		}
	}
	for _, t := range f.Tunnels {
		if t.Kind == "container" && (t.Name == container || (project != "" && t.Project == project)) {
			for _, r := range t.Routes {
				add(r)
			}
		}
	}
	for _, r := range f.RoutesTo(project, container) {
		add(r)
	}
	slices.Sort(urls)
	return urls
}

// RouteOff reports whether the app a route leads to was stopped by someone. One
// that's stopped for its backup or an update, or that didn't start again after
// it, isn't: that's told by itself.
func (f Facts) RouteOff(r priv.Route) bool {
	c, ok := f.RouteContainer(r)
	if !ok || !c.Off() {
		return false
	}
	return c.Project == "" || !slices.ContainsFunc(f.Paused, func(p priv.Paused) bool {
		return p.Project == c.Project && (p.Err != "" || p.Now(f.At))
	})
}

// SitesOff are the addresses of the sites whose app was stopped by someone.
// They aren't visited: that they don't answer is no news.
func (f Facts) SitesOff() []string {
	var urls []string
	for _, t := range f.Tunnels {
		for _, r := range t.Routes {
			if u := "https://" + r.Host + r.Path; t.Running && f.RouteOff(r) && !slices.Contains(urls, u) {
				urls = append(urls, u)
			}
		}
	}
	slices.Sort(urls)
	return urls
}

// Session is how this opsie got here.
type Session struct {
	ID       string // logind session
	IP, Port string // SSH client address
}

// Here reads the current session from the environment.
func Here() Session {
	s := Session{ID: os.Getenv("XDG_SESSION_ID")}
	if f := strings.Fields(os.Getenv("SSH_CONNECTION")); len(f) == 4 {
		s.IP, s.Port = f[0], f[1]
	}
	return s
}

const (
	slowEvery    = 5 * time.Minute
	slowErrEvery = 15 * time.Second
)

// Gatherer collects server facts with its own instance-scoped cache so
// independent callers (dashboard, daemon, MCP) don't share mutable globals.
type Gatherer struct {
	mu   sync.Mutex
	at   map[string]time.Time
	data map[string][]byte
	errs map[string]string
	// gen counts the times they were dropped, so that a reading from before
	// isn't kept after.
	gen int

	skMu   sync.Mutex
	skDone bool
	skFP   string

	sudo priv.SameFiles
}

// NewGatherer creates a Gatherer with fresh caches.
func NewGatherer() *Gatherer {
	return &Gatherer{
		at:   map[string]time.Time{},
		data: map[string][]byte{},
		errs: map[string]string{},
	}
}

// DefaultGatherer is used by the package-level Gather/GatherFor/Invalidate
// helpers.
var DefaultGatherer = NewGatherer()

// Invalidate drops the reused readings, after an action that may have
// changed them.
func (g *Gatherer) Invalidate() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.at = map[string]time.Time{}
	g.gen++
}

// Invalidate drops the DefaultGatherer's reused readings.
func Invalidate() { DefaultGatherer.Invalidate() }

func (g *Gatherer) cachedCall(ctx context.Context, admin priv.Caller, op string, out any) string {
	g.mu.Lock()
	if at, ok := g.at[op]; ok {
		ttl := slowEvery
		if g.errs[op] != "" {
			ttl = slowErrEvery
		}
		if time.Since(at) < ttl {
			data, errText := g.data[op], g.errs[op]
			g.mu.Unlock()
			if errText == "" {
				_ = json.Unmarshal(data, out)
			}
			return errText
		}
	}
	gen := g.gen
	g.mu.Unlock()
	errText := ""
	if err := admin.Call(ctx, op, nil, out); err != nil {
		errText = err.Error()
	}
	g.mu.Lock()
	raw, _ := json.Marshal(out)
	if gen == g.gen {
		g.at[op], g.data[op], g.errs[op] = time.Now(), raw, errText
	}
	g.mu.Unlock()
	return errText
}

// TimeSync is the clock's state from timedatectl.
type TimeSync struct {
	Known, NTP, Synced bool
	Timezone           string
}

// Admin is whether the privileged helper is running.
type Admin struct {
	Available     bool
	NeedsPassword bool
	Err           string
}

// errNoAdmin stands in for readings that need the helper when it isn't
// running.
const errNoAdmin = "needs admin access"

// Gather collects everything using DefaultGatherer. admin may be nil, in which
// case the readings that need root are reported as unavailable.
func Gather(ctx context.Context, admin priv.Caller, adminErr error) Facts {
	return DefaultGatherer.GatherFor(ctx, admin, adminErr, "")
}

// GatherFor gathers on behalf of an account using DefaultGatherer.
func GatherFor(ctx context.Context, admin priv.Caller, adminErr error, account string) Facts {
	return DefaultGatherer.GatherFor(ctx, admin, adminErr, account)
}

// Domain selects which subsets of server facts to gather.
type Domain uint32

const (
	DomainSystem Domain = 1 << iota
	DomainDocker
	DomainSecurity
	DomainUpdates
	DomainTunnel
	// DomainImages is which image each container runs, for looking up
	// newer ones. It's the slowest part, and nothing else needs it, so
	// the dashboard gathers it after the rest.
	DomainImages
	DomainAll = DomainSystem | DomainDocker | DomainSecurity | DomainUpdates | DomainTunnel | DomainImages
)

// GatherFor gathers on behalf of an account, for the background service,
// which runs as root but reports on the person who set it up. An empty
// name means whoever runs this.
func (g *Gatherer) GatherFor(ctx context.Context, admin priv.Caller, adminErr error, account string) Facts {
	return g.GatherDomains(ctx, admin, adminErr, account, DomainAll)
}

// GatherDomains gathers only the requested domains of server facts.
func (g *Gatherer) GatherDomains(ctx context.Context, admin priv.Caller, adminErr error, account string, domains Domain) Facts {
	f := Facts{At: time.Now(), Session: Here()}
	if u, err := user.Current(); err == nil {
		f.User = u.Username
	}
	if account != "" {
		f.User, f.Session = account, Session{}
	}
	switch {
	case admin != nil && admin.Alive():
		f.Admin.Available = true
	case errors.Is(adminErr, priv.ErrNeedsPassword):
		f.Admin.NeedsPassword = true
		f.Admin.Err = adminErr.Error()
	case adminErr != nil:
		f.Admin.Err = adminErr.Error()
	default:
		f.Admin.Err = "the admin helper isn't running"
	}

	want := func(d Domain) bool { return domains&d != 0 }
	var wg sync.WaitGroup
	do := func(fn func()) {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}

	if want(DomainSystem) || want(DomainUpdates) {
		do(func() { f.RebootRequired, f.RebootPackages = rebootRequired() })
	}
	if want(DomainSystem) {
		do(func() { f.FailedUnits, f.FailedUnitsErr = failedUnits(ctx) })
		do(func() { f.Time = timeSync(ctx) })
	}
	if want(DomainSecurity) && account == "" {
		do(func() { f.PasswordlessSudo = g.passwordlessSudo(ctx) })
	}

	if f.Admin.Available {
		call := func(op string, out any) string {
			if err := admin.Call(ctx, op, map[string]string{"user": f.User}, out); err != nil {
				return err.Error()
			}
			return ""
		}
		if want(DomainSystem) {
			do(func() { f.KillsErr = g.cachedCall(ctx, admin, "memory.kills", &f.Kills) })
		}
		if want(DomainSecurity) {
			do(func() { f.SSHDErr = call("sshd.config", &f.SSHD) })
			do(func() { f.KeysErr = call("ssh.keys", &f.Keys) })
			do(func() {
				if f.RulesErr = call("firewall.rules", &f.Rules); f.RulesErr == "" && f.Rules.Installed {
					f.Firewall = f.Rules.Firewall()
					return
				}
				f.FirewallErr = call("firewall.status", &f.Firewall)
			})
			do(func() { f.ListenErr = call("net.listen", &f.Listen) })
			do(func() { f.SudoErr = call("sudo.status", &f.Sudo) })
			do(func() { f.Fail2banErr = call("fail2ban.status", &f.Fail2ban) })
			do(func() { f.FailuresErr = call("auth.failures", &f.Failures) })
			do(func() { f.SessionKey = g.findSessionKey(ctx, admin, f.User, f.Session) })
		}
		if want(DomainDocker) {
			do(func() {
				f.DockerErr = call("docker.list", &f.Containers)
				if f.DockerErr == priv.ErrNoDocker.Error() {
					f.DockerErr, f.NoDocker = "", true
				}
				f.DockerDown = f.DockerErr != "" && dockerWanted(ctx)
			})
			do(func() { f.Paused = priv.ReadPaused() })
			do(func() { f.HaveLogDefault = call("docker.logdefault", &f.LogDefault) == "" })
		}
		if want(DomainImages) {
			do(func() { g.cachedCall(ctx, admin, "docker.images", &f.Images) })
		}
		if want(DomainUpdates) {
			do(func() { f.AptErr = call("apt.status", &f.Apt) })
			do(func() { f.StaleErr = g.cachedCall(ctx, admin, "restart.needed", &f.Stale) })
			do(func() { call("reboot.scheduled", &f.Scheduled) })
		}
		if want(DomainTunnel) {
			do(func() { f.TunnelsErr = call("tunnel.status", &f.Tunnels) })
		}
	} else {
		if want(DomainSecurity) {
			for _, e := range []*string{&f.SSHDErr, &f.FirewallErr, &f.KeysErr, &f.RulesErr, &f.ListenErr, &f.SudoErr, &f.Fail2banErr, &f.FailuresErr} {
				*e = errNoAdmin
			}
		}
		if want(DomainSystem) {
			f.KillsErr = errNoAdmin
		}
		if want(DomainDocker) {
			f.DockerErr = errNoAdmin
		}
		if want(DomainUpdates) {
			f.AptErr, f.StaleErr = errNoAdmin, errNoAdmin
		}
	}
	wg.Wait()
	if want(DomainSecurity) && account != "" && f.SudoErr == "" {
		// Root can't ask sudo on someone's behalf; read the rules instead.
		f.PasswordlessSudo = len(f.Sudo.Sources) > 0 && !f.Sudo.Override
	}
	return f
}

// findSessionKey asks sshd's log which key this session used. It never
// changes, so it's looked up once.
func (g *Gatherer) findSessionKey(ctx context.Context, admin priv.Caller, user string, s Session) string {
	g.skMu.Lock()
	defer g.skMu.Unlock()
	if g.skDone || s.IP == "" {
		return g.skFP
	}
	var fp string
	if err := admin.Call(ctx, "ssh.sessionkey", map[string]string{"user": user, "ip": s.IP, "port": s.Port}, &fp); err == nil {
		g.skFP, g.skDone = fp, true
	}
	return g.skFP
}

func rebootRequired() (bool, []string) {
	if _, err := os.Stat("/var/run/reboot-required"); err != nil {
		return false, nil
	}
	var pkgs []string
	if data, err := os.ReadFile("/var/run/reboot-required.pkgs"); err == nil {
		seen := map[string]bool{}
		for _, line := range strings.Split(string(data), "\n") {
			if line = strings.TrimSpace(line); line != "" && !seen[line] {
				seen[line] = true
				pkgs = append(pkgs, line)
			}
		}
	}
	return true, pkgs
}

func failedUnits(ctx context.Context) ([]string, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if units, err := systemd.FailedUnits(ctx); err == nil {
		return units, ""
	}
	out, err := exec.CommandContext(ctx, "systemctl", "list-units", "--failed", "--plain", "--no-legend", "--all").Output()
	if err != nil {
		return nil, "couldn't ask systemd: " + err.Error()
	}
	var units []string
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			units = append(units, strings.TrimPrefix(fields[0], "●"))
		}
	}
	return units, ""
}

func timeSync(ctx context.Context) TimeSync {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if t, ok := timeSyncDBus(ctx); ok {
		return t
	}
	out, err := exec.CommandContext(ctx, "timedatectl", "show").Output()
	if err != nil {
		return TimeSync{Timezone: localZone()}
	}
	t := TimeSync{Known: true}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		key, value, _ := strings.Cut(scanner.Text(), "=")
		switch key {
		case "Timezone":
			t.Timezone = value
		case "NTP":
			t.NTP = value == "yes"
		case "NTPSynchronized":
			t.Synced = value == "yes"
		}
	}
	if t.Timezone == "" {
		t.Timezone = localZone()
	}
	return t
}

func timeSyncDBus(ctx context.Context) (TimeSync, bool) {
	var arg dbus.Encoder
	arg.String("org.freedesktop.timedate1")
	reply, err := dbus.System().Call(ctx, dbus.CallSpec{
		Dest:      "org.freedesktop.timedate1",
		Path:      "/org/freedesktop/timedate1",
		Interface: "org.freedesktop.DBus.Properties",
		Member:    "GetAll",
		Signature: "s",
		Body:      arg.Bytes(),
	})
	if err != nil {
		return TimeSync{}, false
	}
	props, err := dbus.NewDecoder(reply.Body, reply.Order).PropMap(map[string]bool{
		"Timezone":        true,
		"NTP":             true,
		"NTPSynchronized": true,
	})
	if err != nil {
		return TimeSync{}, false
	}
	t := TimeSync{Known: true}
	t.Timezone, _ = props["Timezone"].(string)
	t.NTP, _ = props["NTP"].(bool)
	t.Synced, _ = props["NTPSynchronized"].(bool)
	if t.Timezone == "" {
		t.Timezone = localZone()
	}
	return t, true
}

func localZone() string {
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if _, zone, ok := strings.Cut(target, "zoneinfo/"); ok {
			return zone
		}
	}
	return time.Now().Format("MST")
}

// passwordlessSudo asks sudo to run `true` without a password, ignoring any
// cached credentials (-k), so a recent `sudo` doesn't count. sudo writes each
// time down in the system's log, so it's asked again only when its rules, or
// who's in which group, have changed.
func (g *Gatherer) passwordlessSudo(ctx context.Context) bool {
	if _, err := exec.LookPath("sudo"); err != nil {
		return false
	}
	said, _ := g.sudo.Get([]string{"/etc/sudoers", "/etc/sudoers.d", "/etc/group"}, func() (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sudo", "-k", "-n", "true")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
		switch err := cmd.Run(); {
		case err == nil:
			return "yes", nil
		case ctx.Err() != nil:
			return "", ctx.Err()
		}
		return "no", nil
	})
	return said == "yes"
}

// dockerWanted reports whether Docker is set to run on this server, for
// telling one that's broken from one that's off on purpose.
func dockerWanted(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "systemctl", "is-enabled", "docker.service", "docker.socket").Output()
	for _, said := range strings.Fields(string(out)) {
		if said == "enabled" {
			return true
		}
	}
	return false
}

// CheckOnline does the checks that reach outside the server, when the
// settings say to: visiting the public sites and asking registries about
// newer images. They run after gathering because they need its results.
func (f *Facts) CheckOnline(ctx context.Context, cfg config.Config) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		f.Sites = nil
		if cfg.Sites.Check {
			off := f.SitesOff()
			sites.Drop(off) // once it's started again, it starts afresh
			f.Sites = sites.Check(ctx, sites.Targets(f.Tunnels, off, cfg.Sites.Extra), sites.Options{Every: cfg.Sites.Visit(), Slow: cfg.Sites.Slow()})
		}
	}()
	go func() {
		defer wg.Done()
		f.ImageChecks = nil
		if cfg.Images.Check {
			f.ImageChecks = registry.Checks(ctx, f.Images)
		}
	}()
	wg.Wait()
}
