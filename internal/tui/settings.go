package tui

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	// note is said of it in its section, in a few words, where says has none.
	note string
	// each is what a list is of, like "app".
	each string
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
		{key: "design", note: "how everything is drawn", label: "Design", kind: "choice", options: all.Names(), help: "How everything is drawn. What's on a page, and the keys, are the same in all of them."},
		{key: "motion", label: "Animations", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "How figures and charts go to each new reading.",
			says: map[string]string{"on": "they glide", "off": "they jump: less CPU and data"}},
		{key: "graphs", label: "Graph range", kind: "choice", options: graphRanges, help: "What the graphs show. h changes it on a page.",
			says: map[string]string{"live": "the latest readings", "1h": "the last hour", "12h": "the last 12 hours", "24h": "the last 24 hours", "7d": "the last 7 days"}},
		{key: "refresh_seconds", note: "CPU, memory and network", label: "Refresh interval", kind: "number:0.5:60", unit: "second", help: "Seconds, for CPU, memory and network."},
	}},
	{"Updates", []setting{
		{key: "images.check", label: "Image checks", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Asks the registries whether your images have newer versions. Never downloads.",
			says: map[string]string{"on": "every six hours", "off": "they aren't asked"}},
		{key: "updates.apps", each: "app", note: "at night, after a backup", label: "Scheduled apps", full: "Scheduled updates", kind: "list", optional: true, placeholder: "sync, wiki", help: "Apps updated every night if something new is out. Each is backed up first, and goes back if the new version doesn't work."},
		{key: "updates.at", note: "server time", label: "Update time", kind: "clock", help: "Server time. If the server was off, they run when it's back within two hours."},
	}},
	{thresholdsTitle, []setting{
		{key: "thresholds.disk_warn", label: "Disk warning", kind: "number:1:100", unit: "%", help: "A warning when a disk is this full."},
		{key: "thresholds.disk_crit", label: "Disk problem", kind: "number:1:100", unit: "%", help: "A problem when a disk is this full."},
		{key: "thresholds.memory_warn", label: "Memory warning", kind: "number:1:100", unit: "%", help: "A warning when this much memory is in use."},
		{key: "thresholds.memory_crit", label: "Memory problem", kind: "number:1:100", unit: "%", help: "A problem when this much memory is in use."},
		{key: "thresholds.swap_warn", label: "Swap warning", kind: "number:1:100", unit: "%", help: "A warning when this much swap is in use."},
		{key: "thresholds.load_warn", label: "Load warning", kind: "number:0.1:100", help: "A warning at this load per core. 1 means every core is busy."},
		{key: "thresholds.load_crit", label: "Load problem", kind: "number:0.1:100", help: "A problem at this load per core. 1 means every core is busy."},
	}},
	{"Rules", []setting{
		{key: "notify.level", label: "Minimum level", full: "Minimum alert level", kind: "choice", options: []string{"warn", "crit"}, help: "What's sent.",
			says: map[string]string{"warn": "warnings and problems", "crit": "problems only"}},
		{key: "notify.logins", label: "SSH logins", kind: "choice", options: []string{"new", "all", "off"}, help: "Which logins are sent. An address is new if it wasn't seen in three months.",
			says: map[string]string{"new": "from a new address", "all": "every login", "off": "none"}},
		{key: "notify.quiet_hours", note: "only problems get through", label: "Quiet hours", kind: "hours", optional: true, placeholder: "23:00-08:00", help: "Only problems are sent in these hours, server time."},
		{key: "notify.repeat_hours", note: "while it's still wrong", label: "Reminder interval", kind: "number:0:720", zero: "never", unit: "hour", help: "Hours before a problem that's still there is sent again. 0 never."},
		{key: "notify.weekly", note: "how the week was", label: "Weekly summary", kind: "weekly", optional: true, placeholder: "sun 18:00", help: "When to send the week's summary, like sun 18:00. Clear it to stop."},
		{key: heartbeatKey, note: "from a service outside", label: "Server-down alert", kind: "url", optional: true, placeholder: "https://hc-ping.com/your-check", help: "The ping address of a service outside this server, such as healthchecks.io. opsie asks for it every minute. When that stops, the service alerts you."},
	}},
	{"Channels", []setting{
		{key: "notify.ntfy_url", note: "push to your phone", label: "ntfy topic", kind: "url", optional: true, placeholder: "https://ntfy.sh/a-long-secret-name", help: "Anyone with the address can read it: make the name long and random."},
		{key: "notify.ntfy_token", note: "if the topic needs one", label: "ntfy token", kind: "text", secret: true, optional: true, placeholder: "tk_…", help: "Only for an ntfy server that needs a login."},
		{key: "notify.telegram_token", note: "a bot of your own", label: "Telegram bot", kind: "text", secret: true, optional: true, placeholder: "123456:ABC-DEF…", help: "From @BotFather. Message the bot once so it can post to you."},
		{key: "notify.telegram_chat", note: "where it writes to", label: "Telegram chat", kind: "chat", optional: true, placeholder: "123456789", help: "Your chat's number, a group's (-100…), or @channel."},
		{key: "notify.webhook_url", note: "a JSON POST for each alert", label: "Webhook", kind: "url", optional: true, placeholder: "https://example.com/hook", help: "Gets a JSON POST for every alert."},
	}},
	{"Monitoring", []setting{
		{key: "check_seconds", note: "also while opsie is closed", label: "Check interval", kind: "whole:5:3600", unit: "second", help: "Seconds. The background checks use it too."},
	}},
	{"Sites", []setting{
		{key: "sites.check", label: "Site checks", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Visits every tunnel hostname and extra site, and warns when one is down or slow.",
			says: map[string]string{"on": "they're visited", "off": "they aren't"}},
		{key: "sites.extra", each: "site", note: "more addresses to visit", label: "Extra sites", kind: "urls", optional: true, placeholder: "https://example.com, https://status.example.com", help: "More addresses to check, separated by commas."},
		{key: "sites.visit_minutes", note: "while a site is fine", label: "Check interval", full: "Site check interval", kind: "whole:1:60", unit: "minute", help: "Minutes, while a site is fine. A failing one is visited every minute."},
		{key: "sites.slow_seconds", note: "then it's a warning", label: "Slow threshold", full: "Site slow threshold", kind: "number:0.5:60", unit: "second", help: "Seconds to answer before it's a warning."},
		{key: "sites.alert_after_minutes", note: "so long it must stay down", label: "Alert delay", full: "Site alert delay", kind: "whole:0:30", zero: "at once", unit: "minute", help: "Minutes a site must stay down or slow before an alert. 0 alerts at once."},
	}},
	{"Backups", []setting{
		{key: "backup.nightly", each: "app", note: "backed up on schedule", label: "Scheduled apps", full: "Scheduled backups", kind: "list", optional: true, placeholder: "sync, wiki", help: "Apps backed up on schedule."},
		{key: "backup.skip", each: "app", note: "it's fine if they have none", label: "Exempt apps", kind: "list", optional: true, placeholder: "proxy, demo", help: "Apps that need no backup, so opsie doesn't warn that they have none."},
		{key: "backup.every_days", note: "1 is nightly, 7 weekly", label: "Interval", full: "Backup interval", kind: "whole:1:30", unit: "day", help: "1 is nightly, 7 weekly."},
		{key: "backup.at", note: "server time", label: "Time", full: "Backup time", kind: "clock", help: "Server time. If the server was off, they run when it's back within two hours."},
		{key: "backup.stop", label: "Stop apps", full: "Stop apps for backups", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Whether an app is stopped while it's copied.",
			says: map[string]string{"on": "databases are saved whole", "off": "only for apps that can't stop"}},
		{key: "backup.dir", note: "on this server", label: "Backup folder", kind: "text", optional: true, placeholder: "~/opsie-backups", help: "In your home, or under /mnt, /media, /srv or /var/backups."},
		{key: "backup.keep", note: "per app, the oldest goes", label: "Retention", full: "Backup retention", kind: "whole:1:100", unit: "backup", typed: true, help: "Per app. A new one deletes the oldest."},
		{key: "backup.encrypt_to", label: "Encryption key", kind: "agepub", optional: true, hidden: true},
	}},
	{"Remote", []setting{
		{key: "backup.keep_remote", note: "per app", label: "Remote retention", kind: "whole:0:1000", unit: "backup", zero: "every copy", typed: true, help: "Per app; older ones are deleted. 0 keeps every copy. Only files opsie put there are deleted."},
		{key: "backup.ssh", note: "a copy of each, over scp", label: "SSH destination", kind: "sshdest", optional: true, placeholder: "backup@nas.example:/srv/backups/harbor", help: "Each backup is copied here with scp and your SSH key. Connect once yourself first so the host is known."},
		{key: "backup.ssh_port", note: "of the SSH destination", label: "SSH port", kind: "whole:1:65535", typed: true, optional: true, placeholder: "22", help: "Only if it isn't 22."},
	}},
	{"Object storage", []setting{
		{key: "backup.s3.endpoint", note: "B2, R2, AWS, Wasabi, MinIO", label: "S3 or R2 endpoint", kind: "url", optional: true, placeholder: "https://s3.eu-central-003.backblazeb2.com", help: "S3-compatible: B2, R2, AWS, Wasabi or MinIO."},
		{key: "backup.s3.region", note: "auto for R2", label: "S3 region", kind: "text", optional: true, placeholder: "us-east-1", help: "Like eu-central-003 for B2, or auto for R2."},
		{key: "backup.s3.bucket", note: "where the copies go", label: "S3 bucket", kind: "text", optional: true, placeholder: "my-backups"},
		{key: "backup.s3.prefix", note: "one per server", label: "S3 folder", kind: "text", optional: true, placeholder: "harbor", help: "One per server, so they don't clear each other's copies."},
		{key: "backup.s3.key_id", note: "write-only is safest", label: "S3 key ID", kind: "text", optional: true, help: "Write-only is safest. Remote retention also needs list and delete; restoring on a new server, list and read."},
		{key: "backup.s3.secret", note: "goes with the key ID", label: "S3 secret", kind: "text", secret: true, optional: true},
	}},
	{"System", []setting{
		{key: "apps_dir", note: "a folder for each app", label: "Apps folder", kind: "text", placeholder: "~/apps", help: "One folder per app, each with a compose file."},
		{key: "logs.hide", each: "log", note: "left out of Everything", label: "Hidden logs", kind: "list", optional: true, placeholder: "minecraft, sudo", help: "Left out of Everything on Logs, by the name before their lines. " + hideKey + " hides one there."},
		{key: "docker.public_ports", each: "port", note: "opsie doesn't warn of them", label: "Allowed ports", kind: "list", optional: true, placeholder: "game-server:27015/udp", help: "Ports that may be open to the internet: opsie doesn't warn about them."},
	}},
	{"Agents", []setting{
		{key: "agents.claude_limits", label: "Claude plan limits", kind: "choice", options: []string{"on", "off"}, boolean: true, says: map[string]string{"on": "opsie asks for them", "off": "they aren't shown"},
			help: "Reads Claude Code's login in ~/.claude to ask Anthropic for the plan's limits, at most every five minutes. The login is never changed, stored or sent elsewhere."},
		{key: "agents.openrouter_key", each: "key", note: "spending and limits", label: "OpenRouter keys", kind: "list", secret: true, optional: true, placeholder: "sk-or-v1-…", help: "Shows each key's spending and limit; a management key also shows credits. Name one as name=key. Sent only to openrouter.ai."},
		{key: "agents.check", label: "Spending alerts", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Alerts when what a key can spend runs low.",
			says: map[string]string{"on": "checks every fifteen minutes", "off": "only while Agents is open"}},
		{key: "agents.low_percent", note: "left before a warning", label: "Low balance", kind: "number:0:100", unit: "%", help: "Percent of a limit or of credits left before a warning."},
	}},
	{"MCP", []setting{
		{key: "mcp.listen", note: "where agents connect", label: "Listen address", kind: "loopback", placeholder: "127.0.0.1:7337", help: "Loopback (127.0.0.1:7337), a Unix socket (unix:/run/opsie-mcp/mcp.sock, best for cloudflared in Docker), or a private IP:port."},
		{key: publicURLKey, note: "where you and agents reach it", label: "Web address", kind: "webaddress", optional: true, placeholder: "https://mcp.example.com", help: "The https address that leads to opsie. Passkeys and approvals open there. opsie finds it in your Cloudflare Tunnel's routes; set it if it's something else."},
		{key: "mcp.allow_mutate", label: "Routine fixes", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Lets AI agents restart containers and services, run backups, install updates and block addresses.",
			says: map[string]string{"on": "agents can do them", "off": "agents only look"},
			asks: "Any AI agent that's signed in to opsie can then restart and stop apps and services, install updates and run backups, without asking you first. For the firewall it asks you on your phone. What they do is in Logs."},
		{key: "mcp.allow_destructive", label: "Destructive actions", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Lets AI agents reboot, change SSH, sudo and firewall settings, remove containers, and restore or delete backups.",
			says: map[string]string{"on": "once you approve each", "off": "agents can't"},
			asks: "This is for what can't be undone: shutting the server down, deleting containers and backups, and changing who can log in, which can lock you out. An AI agent that connects from elsewhere waits until you approve each one on your phone. One that runs on this server does them without asking you first. What they do is in Logs."},
		{key: confirmKey, label: "Confirm approvals", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Whether approving an action also takes your passkey, so that a tap in ntfy isn't enough.",
			says: map[string]string{"on": "with your passkey", "off": "a tap is enough"}},
	}},
}

// name is what it's called away from its section.
func (s setting) name() string {
	if s.full != "" {
		return s.full
	}
	return s.label
}

// untouched are the settings when nothing is set.
var untouched = sync.OnceValue(func() map[string]any { return config.Default().Values() })

// tone is how a setting is, by its value and whether the file sets it: on or
// off, not set, or something of your own.
func (s setting) tone(value string, set bool) design.Tone {
	switch {
	case value == "" || value == "0" && s.optional:
		return design.Unset
	case s.boolean && value == "on":
		return design.On
	case s.kind == "choice" && value == "off":
		return design.Off
	case set && value != formatValue(untouched()[s.key]):
		return design.Own
	}
	return design.Usual
}

// word is the tone of something that's on or off, and says so first.
func wordTone(say string) design.Tone {
	switch word, _, _ := strings.Cut(say, " "); word {
	case "on":
		return design.On
	case "off":
		return design.Off
	case "not":
		return design.Unset
	}
	return design.Own
}

// optionTone is the tone of one of a setting's options: how it would be.
func optionTone(f health.Fix) design.Tone {
	if f.Input != nil || f.Special != "config:set" && !strings.HasPrefix(f.Special, "motd:") {
		return design.Usual
	}
	return map[string]design.Tone{"on": design.On, "off": design.Off, "warn": design.Careful, "crit": design.Drastic}[f.Label]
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
	case strings.HasPrefix(s.kind, "whole:"):
		return strconv.ParseInt(text, 10, 64) // written without a decimal point
	case strings.HasPrefix(s.kind, "number:"):
		return strconv.ParseFloat(text, 64)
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
	case s.perCore():
		return v + " a core"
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

// valuesRead is every setting's value, and of what: working them out takes
// longer than all the rest of the page, and they rarely change.
type valuesRead struct {
	of          config.Config
	text        []byte
	all, inFile map[string]any
}

// settingValues are the effective values, and those the file sets. They're
// only for reading.
func (m *Model) settingValues() (effective, inFile map[string]any) {
	v := &m.valued
	if v.all == nil || !reflect.DeepEqual(v.of, m.env.Config) {
		v.of, v.all = m.env.Config, m.env.Config.Values()
	}
	text, _ := os.ReadFile(m.env.Paths.ConfigFile()) // none sets nothing
	if v.inFile == nil || !bytes.Equal(text, v.text) {
		v.text, v.inFile = text, config.FileValues(text)
	}
	return v.all, v.inFile
}

// about is what's said of it in its section: what comes of the value it has,
// or what it's for.
func (s setting) about(value string) string {
	if s.note != "" {
		return s.note
	}
	return s.says[value]
}

// settingTables are the settings by the title they're under.
func (m *Model) settingTables() map[string]design.Table {
	eff, file := m.settingValues()
	out := map[string]design.Table{}
	for _, g := range settingGroups {
		if g.title == thresholdsTitle {
			continue
		}
		t := design.Table{Title: g.title, Noted: true}
		if g.title == "MCP" {
			say := m.mcpServiceWord()
			t.Rows = append(t.Rows, design.Line{ID: "set:mcp-service", Name: "Remote access", Text: say, Sub: "agents that run elsewhere", Tone: wordTone(say)})
		}
		for _, s := range g.settings {
			if s.hidden || remoteOnly[s.key] && !mcpServiceInstalled() {
				continue
			}
			v := formatValue(eff[s.key])
			_, set := file[s.key]
			row := design.Line{ID: "set:" + s.key, Name: s.label, Text: s.say(v), Sub: s.about(v), Tone: s.tone(v, set)}
			switch {
			case s.key == "design":
				row.Text = m.design().Name()
			case v == "" && s.key == publicURLKey && m.mcpAddress() != "":
				row.Text, row.Tone = m.mcpAddress(), design.Usual
			case v == "" && s.key == "backup.dir":
				row.Text, row.Tone = tildePath(m.backupDir()), design.Usual
			case v == "0" && s.optional:
				row.Text, row.Tone = s.placeholder, design.Usual
			case v == "":
				row.Text = "not set"
			case s.secret:
				row.Text = maskSecrets(eff[s.key])
			case s.key == "mcp.listen":
				if v == mcpDefaultListen(m.facts.Tunnels) {
					row.Tone = design.Usual
				}
			}
			t.Rows = append(t.Rows, s.turnable(row, eff))
			if s.key == publicURLKey {
				say := m.passkeysWord()
				t.Rows = append(t.Rows, design.Line{ID: "set:mcp-passkeys", Name: "Passkeys", Text: say, Sub: "to connect AI apps", Tone: wordTone(say)})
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
			say := m.encryptionWord()
			t.Rows = append(t.Rows, design.Line{ID: "set:encryption", Name: "Encryption", Text: say, Sub: "with a key only you have", Tone: wordTone(say)},
				adding("set:packall", "Back up all"), adding("set:restoreall", "Restore"))
		}
		out[g.title] = t
	}
	return out
}

// serverTable is the server itself, with what there is to set about it.
func (m *Model) serverTable(t design.Table) design.Table {
	if tm := m.facts.Time; tm.Known {
		t.Rows = append(t.Rows, design.Line{ID: "clock", Name: "Clock", Text: tm.Timezone, Sub: "the time zone here"})
	}
	t.Rows = append(t.Rows, m.restartRow(), m.shutdownRow())
	return t
}

// backgroundRow is the checks that run while opsie is closed, if they can.
func (m *Model) backgroundRow() design.Line {
	if !m.haveWatcher {
		return design.Line{}
	}
	row := design.Line{ID: "result:watcher", Name: "Background checks", Text: "off", Sub: "while opsie is closed", Tone: design.Off}
	for _, r := range m.results {
		if r.ID != "watcher" {
			continue
		}
		row.Text, row.Level, row.Tone = r.Summary, levelOf(r.Status), design.Usual
		if r.Status == health.OK {
			row.Tone = design.On
		}
	}
	return row
}

// customTable is how opsie itself is.
func (m *Model) customTable(t design.Table) design.Table {
	if m.haveWatcher && !m.env.Dev {
		say := formatValue(m.watcher.Motd)
		t.Rows = append(t.Rows, design.Line{ID: "set:motd", Name: "Login summary", Text: say, Sub: "when you log in over SSH", Tone: wordTone(say), Turns: true, Less: true, More: true})
	}
	return t
}

// lastBackups is each app's last backup.
func (m *Model) lastBackups() design.Table {
	t := design.Table{Title: "History", Noted: true}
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
	eff, file := m.settingValues()
	for _, g := range settingGroups {
		if g.title != thresholdsTitle {
			continue
		}
		for _, s := range g.settings {
			v, _ := eff[s.key].(float64)
			_, set := file[s.key]
			a := &design.Amount{Kind: design.Memory, Value: s.say(trimFloat(v)), Part: design.Clamp(v / 100)}
			switch {
			case strings.HasPrefix(s.key, "thresholds.disk"):
				a.Kind = design.Disk
			case s.perCore():
				a.Kind, a.Part = design.CPU, design.Clamp(v/loadFull)
			}
			row := design.Line{ID: "set:" + s.key, Name: s.label, Main: a, Wide: true, Tone: s.tone(trimFloat(v), set)}
			if m.haveSnap {
				if row.Side, row.Level = m.overNow(s, v); row.Level != design.Calm {
					row.Tag = design.Note{Text: row.Side, Level: row.Level}
				}
			}
			t.Rows = append(t.Rows, s.turnable(row, eff))
		}
	}
	return t
}

// perCore reports whether a threshold is of the load.
func (s setting) perCore() bool { return strings.HasPrefix(s.key, "thresholds.load") }

// overNow is what a threshold is about as it is now, and how bad that is if
// it's over it.
func (m *Model) overNow(s setting, limit float64) (say string, l design.Level) {
	now := m.snap.Mem.Percent
	switch {
	case strings.HasPrefix(s.key, "thresholds.disk"):
		now = mainDisk(m.snap.Disks).Percent
	case strings.HasPrefix(s.key, "thresholds.swap"):
		now = m.snap.Swap.Percent
	case s.perCore():
		now = m.snap.Load[0] / float64(max(m.snap.Cores, 1))
	}
	if say = percent(now); s.perCore() {
		say = fmt.Sprintf("%.1f", now)
	}
	switch {
	case now < limit:
	case strings.HasSuffix(s.key, "_crit"):
		l = design.Bad
	default:
		l = design.Warn
	}
	return say, l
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

// turn changes a setting to the value before or after, as choosing that in
// its details does.
func (m *Model) turn(id string, step int) tea.Cmd {
	key := strings.TrimPrefix(id, "set:")
	if key == "motd" {
		return m.loginSummary(!m.watcher.Motd)
	}
	s, _ := settingFor(key)
	eff, _ := m.settingValues()
	value, ok := s.beside(eff, step)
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
	case "mcp-passkeys":
		return m.passkeysDetail(b)
	case "mcp-service":
		return m.mcpServiceDetail(b)
	case "motd":
		b.text("A short summary of the server when you log in over SSH. Terminals that are already open don't show it.", plain)
		return detail{title: "Login summary", headline: m.settingHead(wordTone(formatValue(m.watcher.Motd)), formatValue(m.watcher.Motd), false), body: b.body,
			fixes: []health.Fix{{Label: "on", Full: "Show at login", Say: "each time you log in", Current: m.watcher.Motd, Special: "motd:on"},
				{Label: "off", Full: "Hide at login", Say: "nothing shows", Current: !m.watcher.Motd, Special: "motd:off"}}}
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
	tone, isDefault, shown := s.tone(cur, set), !set, s.say(cur)
	switch {
	case s.key == "design":
		shown = m.design().Name()
	case s.key == "mcp.listen":
		if isDefault = cur == mcpDefaultListen(m.facts.Tunnels); isDefault {
			tone = design.Usual
		}
	case cur == "" && s.key == publicURLKey && m.mcpAddress() != "":
		tone, shown = design.Usual, m.mcpAddress()
	case cur == "" && s.key == "backup.dir":
		tone, shown = design.Usual, tildePath(m.backupDir())
	case cur == "0" && s.optional:
		tone, shown = design.Usual, s.placeholder
	case s.secret && s.kind == "list" && cur != "":
		list, _ := eff[s.key].([]any)
		shown = human.Plural(len(list), "key", "keys")
	case s.secret:
		shown = maskSecret(cur)
	}
	if s.picks() {
		return m.pickDetail(s, b)
	}
	head := m.settingHead(tone, shown, isDefault)
	if s.kind == "text" || s.kind == "url" || s.kind == "urls" || s.kind == "sshdest" || s.kind == "loopback" || s.kind == "webaddress" {
		// Too long to be in the head.
		if head.text = "set"; tone == design.Usual {
			head.text = "default"
		} else if tone == design.Unset {
			head.text = "not set"
		}
		switch tone {
		case design.Own:
			b.kv("Now", t.yours.Render(shown))
		case design.Usual:
			b.kv("Now", shown)
		}
	}
	if v, ok := eff[s.key].(float64); ok && strings.HasPrefix(s.key, "thresholds.") && m.haveSnap {
		say, l := m.overNow(s, v)
		b.kv("Now", [...]tea.Style{plain, t.warnText, t.dangerText}[l].Render(say))
	}
	b.kv("In file", s.key)
	if s.key == heartbeatKey && cur != "" {
		m.heartbeatSays(b)
	}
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
		return detail{title: s.name(), headline: head, body: b.body, fixes: fixes}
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
		return detail{title: s.name(), headline: head, body: b.body, fixes: fixes}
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
		clear, to := "Reset", backTo(s.say(formatValue(untouched()[s.key])))
		if s.optional {
			clear, to = "Clear", "as if it was never set"
		}
		fixes = append(fixes, health.Fix{Label: clear, Say: to, Special: "config:unset", Args: args()})
	}
	if s.key == heartbeatKey && cur != "" {
		fixes = append(fixes, health.Fix{Label: "Send test", Full: "Send a test ping", Say: "one ping, now", Special: "notify:ping"})
	}
	return detail{title: s.name(), headline: head, body: b.body, fixes: fixes}
}

// settingHead is how a setting is, for the head of its details.
func (m *Model) settingHead(tone design.Tone, value string, isDefault bool) state {
	switch {
	case tone == design.Unset:
		value = "not set"
	case isDefault:
		value += " · default"
	}
	return state{status: health.Info, text: value, tone: tone}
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
			add := strings.Split(f.Args["value"], "\n")
			if f.Input != nil {
				add = splitList(f.Args["value"])
			}
			for _, x := range add {
				if !slices.Contains(list, x) {
					list = append(list, x)
				}
			}
		}
		v = list
	} else if f.Special == "config:pick" {
		v = strings.Split(f.Args["value"], "\n")
	} else if f.Special == "config:set" {
		var err error
		if v, err = s.value(strings.TrimSpace(f.Args["value"])); err != nil {
			return m.setFlash("That isn't a valid value", flashError, 5*time.Second)
		}
		if keys, err := m.passkeys(); s.key == confirmKey && v == true && (err != nil || len(keys.Keys) == 0) {
			return m.setFlash("Add a passkey first: nothing could be approved without one", flashError, 6*time.Second)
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
		{"← →", "move through time, or to the tile beside it"},
		{"[  ]", "the event before, or the next"},
		{"h", "what the graphs show: live, 1, 12 or 24 hours, or 7 days"},
		{"esc", "back to now"},
		{"l", "the log of what's selected"},
		{"m", "on a phone, the menu"},
	})
	group("In what you opened", [][2]string{
		{"↑ ↓  tab", "choose what to do, or something that opens"},
		{"⏎  space", "do it, or open it"},
		{"a letter", "do what has that letter; what changes the server asks first"},
		{"← →", "in a section of Settings, change what's selected"},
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
		{"s", "all the logs, to open another, or to show one that's hidden"},
		{hideKey, "hide who wrote the line"},
		{"⏎", "open what wrote the line"},
		{"g", "follow the newest"},
		{"esc", "show all lines again, and then everything"},
	})
	return detail{title: "Keys", body: b.body}
}
