package tui

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/design/all"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
)

// setting is one line of config.toml that the Settings tab can change.
type setting struct {
	key, label, help string
	// full is its name where its section can't be seen: in Find, its own
	// details, and what's said of it. Only set if the label needs that.
	full string
	// kind is "choice" (pick from options) or an input kind for checkInput.
	kind    string
	options []string
	// integer settings are written without a decimal point.
	integer bool
	// boolean choices are "on" and "off", written as true and false.
	boolean bool
	secret  bool
	// optional settings can be cleared; the others go back to a default.
	optional    bool
	placeholder string
	// unit is what a number is of, like "second", or "%".
	unit string
	// zero is what 0 means, where that isn't none.
	zero string
	// typed is set on a number that isn't changed in passing, with ← and →:
	// files are deleted by it, or it isn't an amount.
	typed bool
	// asks is the question before it's turned on, where that lets someone
	// else change the server: it's answered knowing what that means, and the
	// arrows leave it alone.
	asks string
	// says is what comes of each of its options, where their names don't.
	says map[string]string
	// hidden settings are changed from another screen.
	hidden bool
}

type settingGroup struct {
	title    string
	settings []setting
}

// settingGroups are the settings by the table they're in. One is with what
// it's about, not with what it does: how often sites are visited is with the
// sites, and a figure to warn at with the figures of the same thing.
var settingGroups = []settingGroup{
	{"Customize", []setting{
		{key: "design", label: "Design", kind: "choice", options: all.Names(), help: "How everything is drawn. What's on a page, and the keys, are the same in all of them."},
		{key: "motion", label: "Animations", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "How figures and charts go to each new reading.",
			says: map[string]string{"on": "they glide", "off": "they jump: less CPU and less data"}},
		{key: "graphs", label: "Graph range", kind: "choice", options: graphRanges, help: "What the graphs show. h changes it on a page.",
			says: map[string]string{"live": "the latest readings", "12h": "the last 12 hours", "24h": "the last 24 hours"}},
		{key: "refresh_seconds", label: "Refresh interval", kind: "number:0.5:60", unit: "second", help: "Seconds, for CPU, memory and network."},
	}},
	{"Updates", []setting{
		{key: "images.check", label: "Image checks", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Asks the registries whether your images have newer versions. Never downloads.",
			says: map[string]string{"on": "every six hours", "off": "they aren't asked"}},
	}},
	{thresholdsTitle, []setting{
		{key: "thresholds.disk_warn", label: "Disk warning", kind: "number:1:100", help: "Percent used."},
		{key: "thresholds.disk_crit", label: "Disk problem", kind: "number:1:100", help: "Percent used."},
		{key: "thresholds.memory_warn", label: "Memory warning", kind: "number:1:100", help: "Percent in use."},
		{key: "thresholds.memory_crit", label: "Memory problem", kind: "number:1:100", help: "Percent in use."},
		{key: "thresholds.swap_warn", label: "Swap warning", kind: "number:1:100", help: "Percent in use."},
		{key: "thresholds.load_warn", label: "Load warning", kind: "number:0.1:100", help: "Load per core. 1 means every core is busy."},
		{key: "thresholds.load_crit", label: "Load problem", kind: "number:0.1:100", help: "Load per core."},
	}},
	{"Rules", []setting{
		{key: "notify.level", label: "Minimum level", full: "Minimum alert level", kind: "choice", options: []string{"warn", "crit"}, help: "What's sent.",
			says: map[string]string{"warn": "warnings and problems", "crit": "problems only"}},
		{key: "notify.logins", label: "SSH logins", kind: "choice", options: []string{"new", "all", "off"}, help: "Which logins are sent. An address is new if it wasn't seen in three months.",
			says: map[string]string{"new": "from a new address", "all": "every login", "off": "none"}},
		{key: "notify.quiet_hours", label: "Quiet hours", kind: "hours", optional: true, placeholder: "23:00-08:00", help: "Only problems are sent in these hours, server time."},
		{key: "notify.repeat_hours", label: "Reminder interval", kind: "number:0:720", zero: "never", unit: "hour", help: "Hours before a problem that's still there is sent again. 0 never."},
		{key: "notify.weekly", label: "Weekly summary", kind: "weekly", optional: true, placeholder: "sun 18:00", help: "When to send the week's summary, like sun 18:00. Clear it to stop."},
	}},
	{"Channels", []setting{
		{key: "notify.ntfy_url", label: "ntfy topic", kind: "url", optional: true, placeholder: "https://ntfy.sh/a-long-secret-name", help: "Anyone with the address can read it: make the name long and random."},
		{key: "notify.ntfy_token", label: "ntfy token", kind: "text", secret: true, optional: true, placeholder: "tk_…", help: "Only for an ntfy server that needs a login."},
		{key: "notify.telegram_token", label: "Telegram bot", kind: "text", secret: true, optional: true, placeholder: "123456:ABC-DEF…", help: "From @BotFather. Message the bot once so it can post to you."},
		{key: "notify.telegram_chat", label: "Telegram chat", kind: "chat", optional: true, placeholder: "123456789", help: "Your chat's number, a group's (-100…), or @channel."},
		{key: "notify.webhook_url", label: "Webhook", kind: "url", optional: true, placeholder: "https://example.com/hook", help: "Gets a JSON POST for every alert."},
	}},
	{"Monitoring", []setting{
		{key: "check_seconds", label: "Check interval", kind: "number:5:3600", unit: "second", integer: true, help: "Seconds. The background checks use it too."},
	}},
	{"Sites", []setting{
		{key: "sites.check", label: "Site checks", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Visits every tunnel hostname and extra site, and warns when one is down or slow.",
			says: map[string]string{"on": "they're visited", "off": "they aren't"}},
		{key: "sites.extra", label: "Extra sites", kind: "urls", optional: true, placeholder: "https://example.com, https://status.example.com", help: "More addresses to check, separated by commas."},
		{key: "sites.visit_minutes", label: "Check interval", full: "Site check interval", kind: "number:1:60", unit: "minute", integer: true, help: "Minutes, while a site is fine. A failing one is visited every minute."},
		{key: "sites.slow_seconds", label: "Slow threshold", full: "Site slow threshold", kind: "number:0.5:60", unit: "second", help: "Seconds to answer before it's a warning."},
		{key: "sites.alert_after_minutes", label: "Alert delay", full: "Site alert delay", kind: "number:0:30", zero: "at once", unit: "minute", integer: true, help: "Minutes a site must stay down or slow before an alert. 0 alerts at once."},
	}},
	{"Backups", []setting{
		{key: "backup.nightly", label: "Apps", full: "Scheduled backups", kind: "list", optional: true, placeholder: "sync, wiki", help: "Apps backed up on schedule, by project name."},
		{key: "backup.every_days", label: "Interval", full: "Backup interval", kind: "number:1:30", unit: "day", integer: true, help: "1 is nightly, 7 weekly."},
		{key: "backup.at", label: "Time", full: "Backup time", kind: "clock", help: "Server time. If the server was off, they run when it's back within two hours."},
		{key: "backup.stop", label: "Stop apps", full: "Stop apps for backups", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Whether an app is stopped while it's copied.",
			says: map[string]string{"on": "databases are saved whole", "off": "only for apps that can't stop"}},
		{key: "backup.dir", label: "Backup folder", kind: "text", optional: true, placeholder: "~/opsie-backups", help: "In your home, or under /mnt, /media, /srv or /var/backups."},
		{key: "backup.keep", label: "Retention", full: "Backup retention", kind: "number:1:100", unit: "backup", typed: true, integer: true, help: "Per app. A new one deletes the oldest."},
		{key: "backup.encrypt_to", label: "Encryption key", kind: "agepub", optional: true, hidden: true},
	}},
	{"Remote", []setting{
		{key: "backup.keep_remote", label: "Remote retention", kind: "number:0:1000", unit: "backup", zero: "every copy", typed: true, integer: true, help: "Per app; older ones are deleted. 0 keeps every copy. Only files opsie put there are deleted."},
		{key: "backup.ssh", label: "SSH destination", kind: "sshdest", optional: true, placeholder: "backup@nas.example:/srv/backups/harbor", help: "Each backup is copied here with scp and your SSH key. Connect once yourself first so the host is known."},
		{key: "backup.ssh_port", label: "SSH port", kind: "number:1:65535", typed: true, integer: true, optional: true, placeholder: "22", help: "Only if it isn't 22."},
	}},
	{"Object storage", []setting{
		{key: "backup.s3.endpoint", label: "S3 or R2 endpoint", kind: "url", optional: true, placeholder: "https://s3.eu-central-003.backblazeb2.com", help: "S3-compatible: B2, R2, AWS, Wasabi or MinIO."},
		{key: "backup.s3.region", label: "S3 region", kind: "text", optional: true, placeholder: "us-east-1", help: "Like eu-central-003 for B2, or auto for R2."},
		{key: "backup.s3.bucket", label: "S3 bucket", kind: "text", optional: true, placeholder: "my-backups"},
		{key: "backup.s3.prefix", label: "S3 folder", kind: "text", optional: true, placeholder: "harbor", help: "One per server, so they don't clear each other's copies."},
		{key: "backup.s3.key_id", label: "S3 key ID", kind: "text", optional: true, help: "Write-only is safest. Remote retention also needs list and delete; restoring on a new server, list and read."},
		{key: "backup.s3.secret", label: "S3 secret", kind: "text", secret: true, optional: true},
	}},
	{"System", []setting{
		{key: "apps_dir", label: "Apps folder", kind: "text", placeholder: "~/apps", help: "One folder per app, each with a compose file."},
		{key: "docker.public_ports", label: "Allowed ports", kind: "list", optional: true, placeholder: "game-server:27015/udp", help: "Ports opsie won't warn about, as container:port/protocol."},
	}},
	{"Agents", []setting{
		{key: "agents.claude_limits", label: "Claude plan limits", kind: "choice", options: []string{"on", "off"}, boolean: true, says: map[string]string{"on": "opsie asks for them", "off": "they aren't shown"},
			help: "Reads Claude Code's login in ~/.claude to ask Anthropic for the plan's limits, at most every five minutes. The login is never changed, stored or sent elsewhere."},
		{key: "agents.openrouter_key", label: "OpenRouter keys", kind: "list", secret: true, optional: true, placeholder: "sk-or-v1-…", help: "Shows each key's spending and limit; a management key also shows credits. Name one as name=key. Sent only to openrouter.ai."},
		{key: "agents.check", label: "Spending alerts", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Alerts when what a key can spend runs low.",
			says: map[string]string{"on": "checks every fifteen minutes", "off": "only while Agents is open"}},
		{key: "agents.low_percent", label: "Low balance", kind: "number:0:100", unit: "%", help: "Percent of a limit or of credits left before a warning."},
	}},
	{"MCP", []setting{
		{key: "mcp.listen", label: "Listen address", kind: "loopback", placeholder: "127.0.0.1:7337", help: "Loopback (127.0.0.1:7337), a Unix socket (unix:/run/opsie-mcp/mcp.sock, best for cloudflared in Docker), or a private IP:port."},
		{key: "mcp.allow_mutate", label: "Routine fixes", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Lets AI agents restart containers and services, run backups, install updates and block addresses.",
			says: map[string]string{"on": "agents can do them", "off": "agents only look"},
			asks: "Any AI agent that's signed in to opsie can then restart and stop apps and services, install updates, run backups and block addresses, without asking you first. What they do is in Logs."},
		{key: "mcp.allow_destructive", label: "Destructive actions", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Lets AI agents reboot, change SSH, sudo and firewall settings, remove containers, and restore or delete backups.",
			says: map[string]string{"on": "agents can do them", "off": "agents can't"},
			asks: "This is for what can't be undone. Any AI agent that's signed in to opsie can then shut the server down, delete containers and backups, and change who can log in, which can lock you out, without asking you first. What they do is in Logs."},
		{key: "mcp.secret", label: "OAuth passphrase", kind: "text", secret: true, optional: true, hidden: true},
	}},
}

// name is what it's called away from its section.
func (s setting) name() string {
	if s.full != "" {
		return s.full
	}
	return s.label
}

func settingFor(key string) (setting, bool) {
	for _, g := range settingGroups {
		for _, s := range g.settings {
			if s.key == key {
				return s, true
			}
		}
	}
	return setting{}, false
}

// value parses what was picked or typed into what config.toml holds.
func (s setting) value(text string) (any, error) {
	switch {
	case s.boolean:
		return text == "on", nil
	case s.kind == "urls", s.kind == "list":
		return splitList(text), nil
	case strings.HasPrefix(s.kind, "number"):
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, err
		}
		if s.integer {
			return int64(n), nil
		}
		return n, nil
	}
	return text, nil
}

func formatValue(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case float64:
		return trimFloat(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case string:
		return v
	case bool:
		if v {
			return "on"
		}
		return "off"
	case []any:
		var parts []string
		for _, x := range v {
			parts = append(parts, fmt.Sprint(x))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(v)
}

// say is a value with its unit.
func (s setting) say(v string) string {
	switch {
	case v == "0" && s.zero != "":
		return s.zero
	case s.unit == "" || v == "":
		return v
	case s.unit == "%":
		return v + "%"
	case v == "1":
		return v + " " + s.unit
	}
	return v + " " + s.unit + "s"
}

// maskSecrets masks a secret setting's value: one secret, or a list of
// them.
func maskSecrets(v any) string {
	list, ok := v.([]any)
	if !ok {
		return maskSecret(formatValue(v))
	}
	var parts []string
	for _, x := range list {
		parts = append(parts, maskKey(fmt.Sprint(x)))
	}
	if len(parts) > 2 {
		return strconv.Itoa(len(parts)) + " keys"
	}
	return strings.Join(parts, ", ")
}

// maskKey masks a key that may have a name: the name if it has one, or
// else its last characters.
func maskKey(entry string) string {
	k := config.ParseKey(entry)
	if k.Name != "" {
		return k.Name
	}
	return maskSecret(k.Secret)
}

func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "••••"
	}
	return "••••" + s[len(s)-4:]
}

// settingsState is what the tab shows: the effective values and which of
// them the file sets.
func (m *Model) settingValues() (effective, inFile map[string]any) {
	return m.env.Config.Values(), config.FileValues(m.env.Paths.ConfigFile())
}

// settingTables are the settings by the title they're under. Where one is
// the default, its row says so.
func (m *Model) settingTables() map[string]design.Table {
	eff, file := m.settingValues()
	out := map[string]design.Table{}
	for _, g := range settingGroups {
		if g.title == thresholdsTitle {
			continue
		}
		t := design.Table{Title: g.title}
		if g.title == "MCP" {
			t.Rows = append(t.Rows, design.Line{ID: "set:mcp-service", Name: "Remote access", Text: m.mcpServiceWord()})
		}
		for _, s := range g.settings {
			if s.hidden || (s.key == "mcp.listen" && !mcpServiceInstalled()) {
				continue
			}
			v := formatValue(eff[s.key])
			_, set := file[s.key]
			row := design.Line{ID: "set:" + s.key, Name: s.label, Text: s.say(v)}
			switch {
			case s.key == "design":
				row.Text = m.design().Name()
			case v == "" && s.key == "backup.dir":
				row.Text, row.Side = tildePath(m.backupDir()), "default"
			case v == "0" && s.optional:
				row.Text, row.Side = s.placeholder, "default"
			case v == "":
				row.Text = "not set"
			case s.secret:
				row.Text = maskSecrets(eff[s.key])
			case s.key == "mcp.listen":
				if v == mcpDefaultListen(m.facts.Tunnels) {
					row.Side = "default"
				}
			case !set:
				row.Side = "default"
			}
			t.Rows = append(t.Rows, s.turnable(row, eff))
			if s.key == "mcp.listen" {
				t.Rows = append(t.Rows, design.Line{ID: "set:mcp-secret", Name: "Passphrase", Text: m.mcpSecretWord()})
			}
		}
		switch g.title {
		case "Rules":
			if m.env.Config.Notify.Targets() {
				t.Rows = append(t.Rows, adding("set:weekly-now", "Send summary"))
			}
		case "Channels":
			if n := len(m.env.Config.Problems()); n > 0 {
				t.Note = strings.Join(m.env.Config.Problems(), "; ")
			}
			if m.env.Config.Notify.Targets() {
				t.Rows = append(t.Rows, adding("set:test", "Send test"))
			}
		case "Backups":
			t.Rows = append(t.Rows, design.Line{ID: "set:encryption", Name: "Encryption", Text: m.encryptionWord()},
				adding("set:packall", "Back up all"), adding("set:restoreall", "Restore"))
		}
		out[g.title] = t
	}
	return out
}

// serverTable is the server itself, with what there is to set about it.
func (m *Model) serverTable(t design.Table) design.Table {
	if tm := m.facts.Time; tm.Known {
		t.Rows = append(t.Rows, design.Line{ID: "clock", Name: "Clock", Text: tm.Timezone})
	}
	t.Rows = append(t.Rows, m.powerRow())
	return t
}

// backgroundRow is the checks that run while opsie is closed, if they can.
func (m *Model) backgroundRow() design.Line {
	if !m.haveWatcher {
		return design.Line{}
	}
	word := "off"
	for _, r := range m.results {
		if r.ID == "watcher" {
			word = r.Summary
		}
	}
	return design.Line{ID: "result:watcher", Name: "Background checks", Text: word}
}

// customTable is how opsie itself is.
func (m *Model) customTable(t design.Table) design.Table {
	if m.haveWatcher && !m.env.Dev {
		t.Rows = append(t.Rows, design.Line{ID: "set:motd", Name: "Login summary", Text: map[bool]string{true: "on", false: "off"}[m.watcher.Motd],
			Turns: true, Less: true, More: true})
	}
	return t
}

// lastBackups is each app's last backup.
func (m *Model) lastBackups() design.Table {
	t := design.Table{Title: "History"}
	away := offsite.Configured(m.env.Config.Backup)
	for _, p := range m.projects() {
		if p.name == "" {
			continue
		}
		row := design.Line{ID: "backup:" + p.name, Name: p.name, Text: "no backup yet"}
		list := m.projectBackups(p.name)
		switch {
		case m.bk.at.IsZero():
			row.Text = "looking…"
		case m.bk.err != "":
			row.Text = "not known"
		case len(list) > 0:
			newest := slices.MaxFunc(list, func(a, b priv.BackupInfo) int { return a.Created.Compare(b.Created) })
			row.Text = human.Duration(m.now.Sub(newest.Created)) + " ago, " + human.Plural(len(list), "kept", "kept")
			row.Side = human.Bytes(newest.Size)
		}
		t.Rows = append(t.Rows, row)
	}
	if m.bk.err == "" && len(t.Rows) > 0 {
		t.Note = "only on this server"
		if away {
			t.Note = "each is copied off the server"
		}
	}
	return t
}

const thresholdsTitle = "Thresholds"

// thresholds are the readings opsie warns about, with what each is now.
func (m *Model) thresholdsTable() design.Table {
	t := design.Table{Title: thresholdsTitle, Cols: []string{"Over", "", "Now"}}
	eff, _ := m.settingValues()
	for _, g := range settingGroups {
		if g.title != thresholdsTitle {
			continue
		}
		for _, s := range g.settings {
			v, _ := eff[s.key].(float64)
			name, _, _ := strings.Cut(strings.TrimPrefix(s.key, "thresholds."), "_")
			a := &design.Amount{Kind: design.Memory, Value: trimFloat(v) + "%", Part: design.Clamp(v / 100)}
			now := m.snap.Mem.Percent
			switch name {
			case "disk":
				a.Kind, now = design.Disk, mainDisk(m.snap.Disks).Percent
			case "swap":
				now = m.snap.Swap.Percent
			case "load":
				now = m.snap.Load[0] / float64(max(m.snap.Cores, 1))
				a.Kind, a.Value, a.Part = design.CPU, trimFloat(v)+" a core", design.Clamp(v/loadFull)
			}
			row := design.Line{ID: "set:" + s.key, Name: s.label, Main: a, Wide: true}
			if m.haveSnap {
				row.Side = percent(now)
				if name == "load" {
					row.Side = fmt.Sprintf("%.1f", now)
				}
			}
			t.Rows = append(t.Rows, s.turnable(row, eff))
		}
	}
	return t
}

// loadFull is the load a core that fills a threshold's bar.
const loadFull = 4

// beside is the value before a setting's, or the one after: of its options
// in the order its details have them, round and round, or a step down or up
// for a number, which ends where its range does. ok is false where there's
// none, for what has to be typed, and for what asks first. values are those of all settings.
func (s setting) beside(values map[string]any, step int) (value string, ok bool) {
	if s.asks != "" {
		return "", false
	}
	if s.kind == "choice" {
		n := len(s.options)
		at := slices.Index(s.options, formatValue(values[s.key]))
		if at < 0 || n < 2 {
			return "", false
		}
		return s.options[(at+step+n)%n], true
	}
	lo, hi, ok := numberRange(s.kind)
	if !ok || s.typed {
		return "", false
	}
	// A step is the least it can be: half a second, five, a tenth of a load.
	by := lo
	if by == 0 {
		by = 1
	}
	// A warning stays under its problem.
	if crit, ok := number(values[strings.Replace(s.key, "_warn", "_crit", 1)]); ok && strings.HasSuffix(s.key, "_warn") {
		hi = min(hi, crit)
	}
	if warn, ok := number(values[strings.Replace(s.key, "_crit", "_warn", 1)]); ok && strings.HasSuffix(s.key, "_crit") {
		lo = max(lo, warn)
	}
	was, ok := number(values[s.key])
	v := min(max(math.Round((was+float64(step)*by)*10)/10, lo), hi)
	// Not the other way, where the file has it out of range.
	return trimFloat(v), ok && (v-was)*float64(step) > 0
}

func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case int64:
		return float64(v), true
	}
	return 0, false
}

// turnable marks a setting's row with the ways ← and → can change it.
func (s setting) turnable(row design.Line, values map[string]any) design.Line {
	_, row.Less = s.beside(values, -1)
	_, row.More = s.beside(values, 1)
	row.Turns = row.Less || row.More
	return row
}

// selectedSetting is the selected row of Settings.
func (m *Model) selectedSetting() design.Line {
	if m.tab == tabSettings {
		id := m.selectedID()
		for _, t := range m.tables(tabSettings) {
			for _, r := range t.Rows {
				if r.ID == id {
					return r
				}
			}
		}
	}
	return design.Line{}
}

// turn changes a setting to the value before or after, as choosing that in
// its details does.
func (m *Model) turn(id string, step int) tea.Cmd {
	key := strings.TrimPrefix(id, "set:")
	if key == "motd" {
		return m.loginSummary(!m.watcher.Motd)
	}
	s, _ := settingFor(key)
	value, ok := s.beside(m.env.Config.Values(), step)
	if !ok {
		return nil
	}
	return m.saveSetting(health.Fix{Special: "config:set", Args: map[string]string{"key": s.key, "value": value}, Done: s.name() + ": " + s.say(value)})
}

// backTo says what a setting goes back to, unless that's too long to say.
func backTo(value string) string {
	if design.Width(value) > health.MostSay-len("back to ") {
		value = "how it comes"
	}
	return "back to " + value
}

func (m *Model) settingDetail(key string, b *detailBuilder) detail {
	t := m.th
	plain := tea.NewStyle()
	switch key {
	case "test":
		b.text("Sends a test message to "+strings.Join(health.Targets(m.env.Config.Notify), " and ")+".", plain)
		return detail{title: "Test alert", body: b.body, fixes: []health.Fix{{Label: "Send test", Full: "Send a test alert", Say: "one message, now", Special: "notify:test"}}}
	case "encryption":
		return m.encryptionDetail(b)
	case "packall":
		return m.packAllDetail(b)
	case "restoreall":
		return m.restoreAllDetail(b)
	case "weekly-now":
		b.text("Sends this week's summary to "+strings.Join(health.Targets(m.env.Config.Notify), " and ")+" now.", plain)
		return detail{title: "Weekly summary", body: b.body, fixes: []health.Fix{{Label: "Send", Full: "Send the weekly summary", Say: "this week's, now", Special: "notify:weekly"}}}
	case "version":
		return m.versionDetail(b)
	case "keys":
		return m.keysDetail(b)
	case "mcp-secret":
		return m.mcpSecretDetail(b)
	case "mcp-service":
		return m.mcpServiceDetail(b)
	case "motd":
		if m.watcher.Motd {
			b.text("A short summary of the server shows each time you log in over SSH.", plain)
			return detail{title: "Login summary", headline: headline(t, health.OK, "on", ""), body: b.body,
				fixes: []health.Fix{{Label: "Hide at login", Say: "nothing shows any more", Special: "motd:off"}}}
		}
		b.text("A short summary of the server each time you log in over SSH.", plain)
		return detail{title: "Login summary", headline: headline(t, health.Info, "off", ""), body: b.body,
			fixes: []health.Fix{{Label: "Show at login", Say: "each time you log in", Special: "motd:on"}}}
	}
	s, ok := settingFor(key)
	if !ok {
		b.text("opsie doesn't have this setting.", t.subtle)
		return detail{title: "Setting", body: b.body}
	}
	eff, file := m.settingValues()
	cur := formatValue(eff[s.key])
	_, set := file[s.key]
	if s.help != "" {
		b.text(s.help, plain)
	}
	shown := cur
	switch {
	case cur == "":
		shown = t.dim.Render("not set")
	case s.secret && s.kind == "list":
		list, _ := eff[s.key].([]any)
		shown = strconv.Itoa(len(list)) + " set"
	case s.secret:
		shown = maskSecret(cur)
	case s.key == "mcp.listen":
		if cur == mcpDefaultListen(m.facts.Tunnels) {
			shown += t.dim.Render(" · default")
		}
	case !set:
		shown += t.dim.Render(" · default")
	}
	if s.key == "design" {
		shown = m.design().Name()
	}
	b.kv("Now", shown)
	b.kv("In file", s.key)
	args := func(extra ...string) map[string]string {
		a := map[string]string{"key": s.key}
		for i := 0; i+1 < len(extra); i += 2 {
			a[extra[i]] = extra[i+1]
		}
		return a
	}
	var fixes []health.Fix
	if s.kind == "choice" {
		if s.key == "design" {
			cur = m.design().Name()
		}
		for _, o := range s.options {
			f := health.Fix{Label: o, Say: s.says[o], Current: o == cur, Special: "config:set", Args: args("value", o)}
			if s.asks != "" && o == "on" && cur != "on" {
				f.Full, f.Confirm, f.Danger = "Turn on "+strings.ToLower(s.name()), s.asks, true
			}
			fixes = append(fixes, f)
		}
		return detail{title: s.name(), body: b.body, fixes: fixes}
	}
	if s.secret && s.kind == "list" {
		// Secrets can't be shown to be edited, so they're added and
		// removed one at a time.
		const label = "Add key"
		fixes = append(fixes, health.Fix{Label: label, Say: "paste one, or several", Special: "config:add", Args: args(), Done: "Added the key",
			Input: &health.Input{Prompt: s.name(), Arg: "value", Placeholder: s.placeholder, Kind: s.kind, Secret: true}})
		if list, ok := eff[s.key].([]any); ok {
			for _, x := range list {
				k := fmt.Sprint(x)
				fixes = append(fixes, health.Fix{Label: "Remove " + maskKey(k), Say: "the key itself keeps working", Special: "config:remove", Args: args("value", k), Done: "Removed the key",
					Danger: true, Confirm: "Stop showing the key " + maskKey(k) + "? opsie forgets it; the key itself keeps working."})
			}
		}
		return detail{title: s.name(), body: b.body, fixes: fixes}
	}
	label := "Change"
	if cur == "" {
		label = "Set"
	}
	was := "not set yet"
	switch {
	case cur != "" && s.secret:
		was = "now " + maskSecret(cur)
	case cur != "":
		was = "now " + s.say(cur)
	}
	in := &health.Input{Prompt: s.name(), Arg: "value", Placeholder: s.placeholder, Kind: s.kind, Secret: s.secret}
	if !s.secret {
		in.Value = cur
	}
	fixes = append(fixes, health.Fix{Label: label, Say: was, Special: "config:set", Args: args(), Input: in})
	if s.key == "mcp.listen" {
		if def := mcpDefaultListen(m.facts.Tunnels); cur != def {
			fixes = append(fixes, health.Fix{Label: "Reset", Say: backTo(def), Special: "config:set", Args: args("value", def)})
		}
	} else if set && (s.optional || cur != "") {
		clear, to := "Reset", backTo(s.say(formatValue(config.Default().Values()[s.key])))
		if s.optional {
			clear, to = "Clear", "as if it was never set"
		}
		fixes = append(fixes, health.Fix{Label: clear, Say: to, Special: "config:unset", Args: args()})
	}
	return detail{title: s.name(), body: b.body, fixes: fixes}
}

// saveSetting writes a setting and starts using it right away.
func (m *Model) saveSetting(f health.Fix) tea.Cmd {
	s, ok := settingFor(f.Args["key"])
	if !ok {
		return nil
	}
	var v any
	if f.Special == "config:add" || f.Special == "config:remove" || f.Special == "config:name" {
		// Add one item to a list setting.
		var list []string
		if cur, ok := m.env.Config.Values()[s.key].([]any); ok {
			for _, x := range cur {
				list = append(list, fmt.Sprint(x))
			}
		}
		if f.Special == "config:remove" {
			list = slices.DeleteFunc(list, func(x string) bool { return x == f.Args["value"] })
		} else if f.Special == "config:name" {
			// Give one key of the list a name of its own.
			for i, x := range list {
				if x == f.Args["entry"] {
					list[i] = config.Key{Name: strings.TrimSpace(strings.ReplaceAll(f.Args["value"], "=", " ")), Secret: config.ParseKey(x).Secret}.String()
				}
			}
		} else {
			// Several can be typed or pasted at once.
			for _, x := range splitList(f.Args["value"]) {
				if !slices.Contains(list, x) {
					list = append(list, x)
				}
			}
		}
		v = list
	} else if f.Special == "config:set" {
		var err error
		if v, err = s.value(strings.TrimSpace(f.Args["value"])); err != nil {
			return m.setFlash("That isn't a valid value", flashError, 5*time.Second)
		}
	}
	path := m.env.Paths.ConfigFile()
	if err := config.Set(path, s.key, v); err != nil {
		if m.modal != nil {
			m.modal.stage, m.modal.err = stageView, err.Error()
		}
		return m.setFlash("Couldn't save: "+err.Error(), flashError, 6*time.Second)
	}
	cfg, err := config.Load(path)
	m.env.Config, m.env.ConfigErr = cfg, err
	if reopen := f.Args["reopen"]; reopen != "" {
		m.modal.key, m.modal.stage, m.modal.arrived = reopen, stageView, false
	} else if m.modal != nil {
		m.modal.stage = stageView
		if m.modal.direct {
			m.closeModal()
		}
	}
	m.evaluate()
	var again tea.Cmd
	if _, _, figure := numberRange(s.kind); strings.HasPrefix(s.key, "agents.") && !figure {
		// A new key or permission: ask with it now.
		m.agents.loading = false
		again = m.agentsPoll(true)
	}
	done := "Saved " + strings.ToLower(s.name())
	if f.Done != "" {
		done = f.Done
	}
	if v == nil {
		done = "Cleared " + strings.ToLower(s.name())
	}
	if (s.key == "mcp.listen" || s.key == "mcp.allow_mutate" || s.key == "mcp.allow_destructive") && mcpServiceInstalled() {
		if cmd := m.restartMCPService(); cmd != nil {
			again = tea.Batch(again, cmd)
			done += " · restarting MCP service…"
		}
	}
	return tea.Batch(m.setFlash(done, flashOK, 4*time.Second), m.readWatcher(), again)
}

// splitList reads a list typed as "a, b c".
func splitList(text string) []string {
	return append([]string{}, strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' })...)
}

// lastAction says when opsie last changed something.
func (m *Model) lastAction() string {
	info, err := os.Stat(m.env.Paths.AuditLog())
	if err != nil {
		return "none yet"
	}
	return "last " + human.Duration(m.now.Sub(info.ModTime())) + " ago"
}

// openKeys opens the keys, over whatever is open: going back goes there.
func (m *Model) openKeys() tea.Cmd {
	m.find = nil
	m.modal = &modal{key: "set:keys", prev: m.modal}
	return nil
}

// keysDetail is every key opsie knows, a section for each place they work,
// the way any details are: it's opened with ?.
func (m *Model) keysDetail(b *detailBuilder) detail {
	t := m.th
	const keyW = 12
	group := func(title string, rows [][2]string) {
		b.heading(title)
		for _, r := range rows {
			b.row(t.key.Render(fit(r[0], keyW)) + r[1])
		}
	}
	intro := "The line at the bottom has the keys that work where you are."
	if m.phone() {
		intro = "Everything can be tapped; with a keyboard, these keys work too."
	}
	b.text(intro, t.subtle)
	group("Everywhere", [][2]string{
		{"1–9  0", "go to a page; 0 is Settings"},
		{"tab", "the next page; shift+tab, the one before"},
		{"/", "find anything, and do it from there"},
		{"r  F5", "check everything again, then say what changed"},
		{"p", "the action in the bar: what's being done, or how it went"},
		{"?", "these keys"},
		{"q", "quit"},
	})
	group("On a page", [][2]string{
		{"↑ ↓  j k", "select"},
		{"PgUp PgDn", "fifteen rows (space goes down too)"},
		{"g  G", "the first, the last (home, end)"},
		{"⏎", "open what's selected"},
		{"← →", "move through time; on Settings, change what's selected"},
		{"[  ]", "the event before, or the next"},
		{"h", "what the graphs show: live, 12 or 24 hours"},
		{"esc", "back to now"},
		{"l", "the log of what's selected"},
		{"m", "on a phone, the menu"},
	})
	group("In what you opened", [][2]string{
		{"↑ ↓  tab", "choose what to do, or something that opens"},
		{"⏎  space", "do it, or open it"},
		{"a letter", "do what has that letter; what changes the server asks first"},
		{"d", "its details"},
		{"h", "in details, what the charts show"},
		{"[  ]", "the item before, or the one after"},
		{"PgUp PgDn", "scroll"},
		{"esc  q", "back: from details to its card, and then to where you opened it"},
	})
	group("In an action", [][2]string{
		{"↑ ↓  tab", "choose what to do"},
		{"⏎", "do it"},
		{"a letter", "do what has that letter, after half a second without a key"},
		{"PgUp PgDn", "scroll what it prints"},
		{"esc", "cancel, or close it: what runs goes on"},
	})
	group("On Logs", [][2]string{
		{"f", "only lines with what you type"},
		{"v", "only errors"},
		{"e  E", "the next error down, or up; [ ] the one before, or after"},
		{"← →", "along the chart"},
		{"o", "what was done from opsie"},
		{"s", "all the logs, to open another"},
		{"⏎", "open what wrote the line"},
		{"g", "follow the newest"},
		{"esc", "show all lines again, and then everything"},
	})
	return detail{title: "Keys", body: b.body}
}
