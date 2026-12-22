// Package config reads opsie's settings file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/aloglu/opsie/internal/agents"
)

// Config is the contents of config.toml. Every field is optional.
type Config struct {
	// RefreshSeconds is how often live stats (CPU, memory, network) update.
	RefreshSeconds float64 `toml:"refresh_seconds"`
	// CheckSeconds is how often the slower health checks run.
	CheckSeconds int `toml:"check_seconds"`
	// Design is how everything is drawn. The dashboard knows which there
	// are, and draws the first of them for "" or one it doesn't have.
	Design string `toml:"design"`
	// Motion has readings glide to the next one. Without it they're there at
	// once, which takes less of the CPU and sends less.
	Motion bool `toml:"motion"`
	// Graphs is what the graphs show: "live" for the latest readings, which
	// move over with each new one, or the last "1h", "12h", "24h" or "7d".
	Graphs string `toml:"graphs"`
	// AppsDir is where your apps' folders are, each with a compose file.
	// "~" is your home.
	AppsDir    string     `toml:"apps_dir"`
	Thresholds Thresholds `toml:"thresholds"`
	Notify     Notify     `toml:"notify"`
	Sites      Sites      `toml:"sites"`
	Images     Images     `toml:"images"`
	Backup     Backup     `toml:"backup"`
	Updates    Updates    `toml:"updates"`
	Docker     Docker     `toml:"docker"`
	Logs       Logs       `toml:"logs"`
	Agents     Agents     `toml:"agents"`
	MCP        MCP        `toml:"mcp"`

	badAt, badUpdatesAt string
}

// Apps is AppsDir with "~" expanded to home.
func (c Config) Apps(home string) string {
	return Expand(c.AppsDir, home)
}

// Agents holds settings about the AI coding agents on the server.
type Agents struct {
	// ClaudeLimits lets opsie ask Anthropic for the Claude plan's limits
	// with the login Claude Code keeps.
	ClaudeLimits bool `toml:"claude_limits"`
	// OpenRouterKey are API keys for it; with one set, the Agents page asks
	// what the key has spent.
	OpenRouterKey Keys `toml:"openrouter_key"`
	// Check has the keys asked about in the background too, so running
	// low shows on the checklist and in alerts.
	Check bool `toml:"check"`
	// LowPercent is how much of a key's limit, or of the account's
	// credits, can be left before it counts as low.
	LowPercent float64 `toml:"low_percent"`
}

// Key is an API key, and a name for it if it was given one. In the file
// it's "key", or "name=key".
type Key struct {
	Name, Secret string
}

// ParseKey reads a key as the file writes it.
func ParseKey(s string) Key {
	// A key has no "=" in it, so the last one ends the name.
	if i := strings.LastIndex(s, "="); i >= 0 {
		return Key{Name: strings.TrimSpace(s[:i]), Secret: strings.TrimSpace(s[i+1:])}
	}
	return Key{Secret: strings.TrimSpace(s)}
}

func (k Key) String() string {
	if k.Name == "" {
		return k.Secret
	}
	return k.Name + "=" + k.Secret
}

// MarshalText writes the key as the file holds it.
func (k Key) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// Keys is one API key or several: the file may say key = "a" or
// key = ["a", "work=b"].
type Keys []Key

// UnmarshalTOML reads a string or a list of them, leaving out empty and
// repeated keys.
func (k *Keys) UnmarshalTOML(v any) error {
	var list []any
	switch v := v.(type) {
	case string:
		list = []any{v}
	case []any:
		list = v
	default:
		return fmt.Errorf("a key is text, or a list of them")
	}
	out := Keys{}
	for _, x := range list {
		s, ok := x.(string)
		if !ok {
			return fmt.Errorf("a key is text, or a list of them")
		}
		key := ParseKey(s)
		if key.Secret != "" && !slices.ContainsFunc(out, func(o Key) bool { return o.Secret == key.Secret }) {
			out = append(out, key)
		}
	}
	*k = out
	return nil
}

// Keys are the services' keys, for asking them.
func (a Agents) Keys() agents.Keys {
	keys := agents.Keys{}
	for _, k := range a.OpenRouterKey {
		keys.OpenRouter = append(keys.OpenRouter, agents.Key{Name: k.Name, Secret: k.Secret})
	}
	return keys
}

// Docker holds settings about containers.
type Docker struct {
	// PublicPorts are published ports that are meant to be reachable from
	// the internet, like "game-server:27015/udp", so they aren't warned
	// about.
	PublicPorts []string `toml:"public_ports"`
}

// Logs holds settings about the Logs page.
type Logs struct {
	// Hide are those whose lines are left out where all logs are together,
	// by the name that's before a line there, like "minecraft" or "sudo".
	Hide []string `toml:"hide"`
}

// Backup is where app backups go and how they're kept.
type Backup struct {
	// Dir is the folder for backups; "" is ~/opsie-backups. "~" is your
	// home.
	Dir string `toml:"dir"`
	// Keep is how many backups of each app are kept; older ones go.
	Keep int `toml:"keep"`
	// EncryptTo is an age public key (age1…). When it's set, backups are
	// encrypted to it and only its secret key can open them.
	EncryptTo string `toml:"encrypt_to"`
	// Nightly are the apps (compose projects) the background service backs
	// up every night at At, a time like "03:30". Stop stops each app while
	// it's copied, so databases are saved whole.
	Nightly []string `toml:"nightly"`
	// Skip are the apps that need no backup, so opsie doesn't warn that they
	// have none.
	Skip []string `toml:"skip"`
	At   string   `toml:"at"`
	Stop bool     `toml:"stop"`
	// EveryDays is how many days apart those backups are: 1 is every
	// night, 7 once a week.
	EveryDays int `toml:"every_days"`
	// KeepRemote is how many copies of each app's backups stay off the
	// server; older ones are deleted there after a new one arrives. 0
	// keeps them all.
	KeepRemote int `toml:"keep_remote"`
	// SSH copies each backup to another machine, like
	// "backup@nas.example:/srv/backups/harbor", with your SSH key.
	SSH     string `toml:"ssh"`
	SSHPort int    `toml:"ssh_port"`
	// S3 copies each backup to S3-compatible storage.
	S3 S3 `toml:"s3"`
}

// Updates are the apps that are updated on schedule.
type Updates struct {
	// Apps (compose projects) are updated by the background service every
	// night at At, a time like "04:30", if there are newer images of them.
	// Each is backed up first, and goes back to what it ran if the new one
	// doesn't work.
	Apps []string `toml:"apps"`
	At   string   `toml:"at"`
}

// S3 is a bucket on S3-compatible storage: AWS, Backblaze B2, Cloudflare
// R2, Wasabi, MinIO and others.
type S3 struct {
	Endpoint string `toml:"endpoint"` // like https://s3.eu-central-003.backblazeb2.com
	Region   string `toml:"region"`   // "auto" for R2
	Bucket   string `toml:"bucket"`
	Prefix   string `toml:"prefix"` // a folder in the bucket
	KeyID    string `toml:"key_id"`
	Secret   string `toml:"secret"`
}

// Expand turns "~" in a path into home.
func Expand(d, home string) string {
	d = strings.TrimSpace(d)
	if d == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(d, "~/"); ok {
		return filepath.Join(home, rest)
	}
	if !filepath.IsAbs(d) {
		return filepath.Join(home, d)
	}
	return filepath.Clean(d)
}

// Images says whether opsie asks registries about newer images.
type Images struct {
	// Check asks Docker Hub, GitHub and other registries every few hours
	// whether the tags the containers run point at a newer image.
	Check bool `toml:"check"`
}

// Sites are the public websites opsie visits to check they answer.
type Sites struct {
	// Check turns the checks on; they cover every tunnel hostname.
	Check bool `toml:"check"`
	// Extra are more addresses to check, like a site hosted elsewhere.
	Extra []string `toml:"extra"`
	// SlowSeconds is how long an answer takes before it's a warning.
	SlowSeconds float64 `toml:"slow_seconds"`
	// VisitMinutes is how often each site is visited while it's fine.
	VisitMinutes int `toml:"visit_minutes"`
	// AlertAfterMinutes is how long a site must stay down or slow before
	// it counts as a problem and sends an alert; 0 counts the first bad
	// visit.
	AlertAfterMinutes int `toml:"alert_after_minutes"`
}

// Visit is how often each site is visited while it's fine.
func (s Sites) Visit() time.Duration {
	return time.Duration(max(s.VisitMinutes, 1)) * time.Minute
}

// AlertAfter is how long a site must stay down or slow before it counts.
func (s Sites) AlertAfter() time.Duration {
	return time.Duration(s.AlertAfterMinutes) * time.Minute
}

// Slow is how long an answer takes before it counts as slow.
func (s Sites) Slow() time.Duration {
	if s.SlowSeconds <= 0 {
		return 5 * time.Second
	}
	return time.Duration(s.SlowSeconds * float64(time.Second))
}

// Notify says where the background checks send alerts, and when.
type Notify struct {
	// NtfyURL is an ntfy topic URL, like https://ntfy.sh/some-secret-name.
	NtfyURL   string `toml:"ntfy_url"`
	NtfyToken string `toml:"ntfy_token"`
	// TelegramToken is a bot token from @BotFather; TelegramChat the chat
	// to post to.
	TelegramToken string `toml:"telegram_token"`
	TelegramChat  string `toml:"telegram_chat"`
	// WebhookURL gets a JSON POST for every alert.
	WebhookURL string `toml:"webhook_url"`
	// HeartbeatURL is asked for every minute. The service behind it, which
	// isn't on this server, alerts when that stops.
	HeartbeatURL string `toml:"heartbeat_url"`
	// Level is the least serious status that's sent: "warn" or "crit".
	Level string `toml:"level"`
	// QuietHours, like "23:00-08:00", holds back everything but problems.
	QuietHours string `toml:"quiet_hours"`
	// RepeatHours re-sends a problem that's still there after this long;
	// 0 never does.
	RepeatHours float64 `toml:"repeat_hours"`
	// Logins is which SSH logins send an alert: "new" (from an address
	// not seen before), "all", or "off".
	Logins string `toml:"logins"`
	// Weekly sends a summary of the past week at a time like "sun 18:00";
	// "" doesn't.
	Weekly string `toml:"weekly"`
}

// Targets reports whether any destination is set.
func (n Notify) Targets() bool {
	return n.NtfyURL != "" || (n.TelegramToken != "" && n.TelegramChat != "") || n.WebhookURL != ""
}

// Quiet reports whether t falls in the quiet hours.
func (n Notify) Quiet(t time.Time) bool {
	from, to, ok := parseHours(n.QuietHours)
	if !ok {
		return false
	}
	m := t.Hour()*60 + t.Minute()
	if from <= to {
		return m >= from && m < to
	}
	return m >= from || m < to // across midnight
}

func parseHours(s string) (from, to int, ok bool) {
	a, b, found := strings.Cut(strings.TrimSpace(s), "-")
	if !found {
		return 0, 0, false
	}
	clock := func(s string) (int, bool) {
		t, err := time.Parse("15:04", strings.TrimSpace(s))
		if err != nil {
			return 0, false
		}
		return t.Hour()*60 + t.Minute(), true
	}
	from, ok1 := clock(a)
	to, ok2 := clock(b)
	return from, to, ok1 && ok2 && from != to
}

// Thresholds decide when a reading counts as a warning or a problem.
// Percentages are 0–100; load is per CPU core.
type Thresholds struct {
	DiskWarn   float64 `toml:"disk_warn"`
	DiskCrit   float64 `toml:"disk_crit"`
	MemoryWarn float64 `toml:"memory_warn"`
	MemoryCrit float64 `toml:"memory_crit"`
	SwapWarn   float64 `toml:"swap_warn"`
	LoadWarn   float64 `toml:"load_warn"`
	LoadCrit   float64 `toml:"load_crit"`
}

// MCP holds settings for `opsie mcp`, the Model Context Protocol server.
type MCP struct {
	// Listen is the host:port for HTTP mode (`opsie mcp --http`).
	// Defaults to "127.0.0.1:7337" (localhost only, for Cloudflare Tunnel or Tailscale Serve).
	Listen string `toml:"listen"`
	// PublicURL is the https address agents reach opsie at, where its pages
	// for passkeys and approvals are too. Empty finds it in the tunnel's
	// routes.
	PublicURL string `toml:"public_url"`
	// AllowMutate enables routine fix tools (off by default).
	AllowMutate bool `toml:"allow_mutate"`
	// AllowDestructive enables destructive/lockout-risk tools (off by default).
	AllowDestructive bool `toml:"allow_destructive"`
	// ConfirmApprovals asks for a passkey before an approved action is done.
	ConfirmApprovals bool `toml:"confirm_approvals"`
}

// Default returns the settings used when config.toml doesn't say otherwise.
func Default() Config {
	return Config{
		RefreshSeconds: 1, Motion: true, Graphs: "1h",
		CheckSeconds: 30,
		Thresholds: Thresholds{
			DiskWarn: 85, DiskCrit: 95,
			MemoryWarn: 90, MemoryCrit: 97,
			SwapWarn: 60,
			LoadWarn: 1.5, LoadCrit: 3,
		},
		Notify:  Notify{Level: "warn", RepeatHours: 12, Logins: "new"},
		Sites:   Sites{Check: true, SlowSeconds: 5, VisitMinutes: 2, AlertAfterMinutes: 2},
		Images:  Images{Check: true},
		Agents:  Agents{Check: true, LowPercent: 10},
		AppsDir: "~/apps",
		Backup:  Backup{Keep: 5, At: "03:30", Stop: true, EveryDays: 1},
		Updates: Updates{At: "04:30"},
		MCP:     MCP{Listen: "127.0.0.1:7337"},
	}
}

// Load reads path. A missing file isn't an error; a broken one returns the
// defaults along with the error so opsie can still start.
func Load(path string) (Config, error) {
	cfg := Default()
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	cfg.clamp()
	return cfg, nil
}

// clamp puts what can't be right back to its default. A file can say nan,
// which is neither under nor over anything.
func (c *Config) clamp() {
	d := Default()
	if !(c.RefreshSeconds >= 0.5 && c.RefreshSeconds <= 60) {
		c.RefreshSeconds = d.RefreshSeconds
	}
	if c.CheckSeconds < 5 || c.CheckSeconds > 3600 {
		c.CheckSeconds = d.CheckSeconds
	}
	fix := func(v *float64, def float64) {
		if !(*v > 0) {
			*v = def
		}
	}
	t, dt := &c.Thresholds, d.Thresholds
	fix(&t.DiskWarn, dt.DiskWarn)
	fix(&t.DiskCrit, dt.DiskCrit)
	fix(&t.MemoryWarn, dt.MemoryWarn)
	fix(&t.MemoryCrit, dt.MemoryCrit)
	fix(&t.SwapWarn, dt.SwapWarn)
	fix(&t.LoadWarn, dt.LoadWarn)
	fix(&t.LoadCrit, dt.LoadCrit)
	if strings.TrimSpace(c.AppsDir) == "" {
		c.AppsDir = d.AppsDir
	}
	if c.Backup.Keep < 1 || c.Backup.Keep > 100 {
		c.Backup.Keep = d.Backup.Keep
	}
	if c.Backup.EveryDays < 1 || c.Backup.EveryDays > 30 {
		c.Backup.EveryDays = d.Backup.EveryDays
	}
	if c.Backup.KeepRemote < 0 || c.Backup.KeepRemote > 1000 {
		c.Backup.KeepRemote = 0
	}
	if _, err := time.Parse("15:04", c.Backup.At); err != nil {
		c.badAt, c.Backup.At = c.Backup.At, d.Backup.At
	}
	if _, err := time.Parse("15:04", c.Updates.At); err != nil {
		c.badUpdatesAt, c.Updates.At = c.Updates.At, d.Updates.At
	}
	if !(c.Sites.SlowSeconds >= 0.5 && c.Sites.SlowSeconds <= 60) {
		c.Sites.SlowSeconds = d.Sites.SlowSeconds
	}
	if c.Sites.VisitMinutes < 1 || c.Sites.VisitMinutes > 60 {
		c.Sites.VisitMinutes = d.Sites.VisitMinutes
	}
	if c.Sites.AlertAfterMinutes < 0 || c.Sites.AlertAfterMinutes > 30 {
		c.Sites.AlertAfterMinutes = d.Sites.AlertAfterMinutes
	}
	if !(c.Agents.LowPercent >= 0 && c.Agents.LowPercent <= 100) {
		c.Agents.LowPercent = d.Agents.LowPercent
	}
	n := &c.Notify
	if !slices.Contains([]string{"live", "1h", "12h", "24h", "7d"}, c.Graphs) {
		c.Graphs = d.Graphs
	}
	if n.Level != "warn" && n.Level != "crit" {
		n.Level = "warn"
	}
	if n.Logins != "all" && n.Logins != "off" {
		n.Logins = "new"
	}
	if !(n.RepeatHours >= 0 && n.RepeatHours <= 24*30) {
		n.RepeatHours = 12
	}
}

// Problems lists settings that look wrong, for showing to the user.
func (c Config) Problems() []string {
	var out []string
	if c.badAt != "" {
		out = append(out, fmt.Sprintf("backup at %q should be a time like \"03:30\"", c.badAt))
	}
	if c.badUpdatesAt != "" {
		out = append(out, fmt.Sprintf("updates at %q should be a time like \"04:30\"", c.badUpdatesAt))
	}
	if w := strings.TrimSpace(c.Notify.Weekly); w != "" && !validWeekly(w) {
		out = append(out, fmt.Sprintf("weekly %q should be a day and time, like \"sun 18:00\"", c.Notify.Weekly))
	}
	if c.Notify.QuietHours != "" {
		if _, _, ok := parseHours(c.Notify.QuietHours); !ok {
			out = append(out, fmt.Sprintf("quiet_hours %q should look like \"23:00-08:00\"", c.Notify.QuietHours))
		}
	}
	t := c.Thresholds
	for _, p := range []struct {
		name       string
		warn, crit float64
	}{{"disk", t.DiskWarn, t.DiskCrit}, {"memory", t.MemoryWarn, t.MemoryCrit}, {"load", t.LoadWarn, t.LoadCrit}} {
		if p.warn >= p.crit {
			out = append(out, fmt.Sprintf("the %s warning (%s) should be lower than the %s problem (%s)", p.name, trim(p.warn), p.name, trim(p.crit)))
		}
	}
	if (c.Notify.TelegramToken == "") != (c.Notify.TelegramChat == "") {
		out = append(out, "Telegram needs both telegram_token and telegram_chat")
	}
	if addr := strings.TrimSpace(c.MCP.Listen); addr != "" && !isValidMCPListen(addr) {
		out = append(out, fmt.Sprintf("mcp.listen %q must be a loopback/private host:port (like \"127.0.0.1:7337\") or unix socket (\"unix:/run/opsie-mcp/mcp.sock\")", addr))
	}
	if u := strings.TrimSpace(c.MCP.PublicURL); u != "" && !ValidPublicURL(u) {
		out = append(out, fmt.Sprintf("mcp.public_url %q must be an https address without a path, like \"https://mcp.example.com\"", u))
	}
	return out
}

// ValidPublicURL reports whether agents and browsers can be sent to raw: an
// https address and nothing after it. This computer's own may be http, as
// browsers have passkeys there too.
func ValidPublicURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "localhost"
}

var cgnatCIDR = func() *net.IPNet {
	_, n, _ := net.ParseCIDR("100.64.0.0/10")
	return n
}()

// PrivateAddr reports whether an address is only reached from a private
// network: the ranges set aside for those, and the one Tailscale gives out,
// which Go doesn't count among them.
func PrivateAddr(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || cgnatCIDR.Contains(ip)
}

func isValidMCPListen(addr string) bool {
	if raw, ok := strings.CutPrefix(addr, "unix:"); ok {
		raw = strings.TrimPrefix(raw, "//")
		return raw != "" && filepath.IsAbs(raw) && !strings.ContainsAny(raw, " \t\r\n") && filepath.Clean(raw) != "/"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return false
	}
	return ip.IsLoopback() || PrivateAddr(ip)
}

func trim(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

func validWeekly(s string) bool {
	d, clock, ok := strings.Cut(strings.ToLower(s), " ")
	_, err := time.Parse("15:04", strings.TrimSpace(clock))
	return ok && err == nil && slices.Contains(weekdays, d)
}
