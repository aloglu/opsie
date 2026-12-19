package tui

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// setting is one line of config.toml that the Settings tab can change.
type setting struct {
	key, label, help string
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
	// hidden settings are changed from another screen.
	hidden bool
}

type settingGroup struct {
	title    string
	settings []setting
}

var settingGroups = []settingGroup{
	// Customize is how opsie looks: its design, its theme and its charts.
	{"Customize", []setting{
		{key: "design", label: "Design", kind: "choice", options: designNames(), help: "How everything is drawn. The new designs draw the first page so far; the rest is still classic."},
		{key: "theme", label: "Theme", kind: "choice", options: config.Themes, help: "dusk is opsie's own. For your own, copy a theme into the themes folder beside config.toml and change it. `opsie themes` lists them."},
		{key: "background", label: "Background", kind: "choice", options: config.Backgrounds, help: "auto asks the terminal. If the colors look washed out, choose dark or light."},
		{key: "charts.style", label: "Chart style", kind: "choice", options: config.ChartStyles, help: "bars, braille (a dotted line), line, or dense (bars at twice the detail)."},
		{key: "charts.cpu", label: "CPU chart", kind: "choice", options: config.ChartChoices},
		{key: "charts.memory", label: "Memory chart", kind: "choice", options: config.ChartChoices, help: "Swap too."},
		{key: "charts.network", label: "Network chart", kind: "choice", options: config.ChartChoices},
		{key: "charts.disk", label: "Disk chart", kind: "choice", options: config.ChartChoices, help: "Disk activity and how full the disks are."},
		{key: "charts.levels", label: "Warning colors", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "On, a column past its warning line takes the warning's color, and past the problem line the problem's."},
	}},
	{"Alerts", []setting{
		{key: "notify.ntfy_url", label: "ntfy topic", kind: "url", optional: true, placeholder: "https://ntfy.sh/a-long-secret-name", help: "Anyone with the address can read it: make the name long and random."},
		{key: "notify.ntfy_token", label: "ntfy token", kind: "text", secret: true, optional: true, placeholder: "tk_…", help: "Only for an ntfy server that needs a login."},
		{key: "notify.telegram_token", label: "Telegram bot", kind: "text", secret: true, optional: true, placeholder: "123456:ABC-DEF…", help: "From @BotFather. Message the bot once so it can post to you."},
		{key: "notify.telegram_chat", label: "Telegram chat", kind: "chat", optional: true, placeholder: "123456789", help: "Your chat's number, a group's (-100…), or @channel."},
		{key: "notify.webhook_url", label: "Webhook", kind: "url", optional: true, placeholder: "https://example.com/hook", help: "Gets a JSON POST for every alert."},
		{key: "notify.level", label: "Send", kind: "choice", options: []string{"warn", "crit"}, help: "warn: warnings and problems. crit: problems only."},
		{key: "notify.logins", label: "SSH logins", kind: "choice", options: []string{"new", "all", "off"}, help: "new: from an address not seen in three months. all: every login. off: none."},
		{key: "notify.weekly", label: "Weekly summary", kind: "weekly", optional: true, placeholder: "sun 18:00", help: "When to send the week's summary, like sun 18:00. Clear it to stop."},
		{key: "notify.quiet_hours", label: "Quiet hours", kind: "hours", optional: true, placeholder: "23:00-08:00", help: "Only problems are sent in these hours, server time."},
		{key: "notify.repeat_hours", label: "Remind after", kind: "number:0:720", help: "Hours before a problem that's still there is sent again. 0 never."},
	}},
	{"Checks", []setting{
		{key: "check_seconds", label: "Check every", kind: "number:5:3600", integer: true, help: "Seconds. The background checks use it too."},
		{key: "refresh_seconds", label: "Live stats every", kind: "number:0.5:60", help: "Seconds, for CPU, memory and network."},
		{key: "thresholds.disk_warn", label: "Disk warning", kind: "number:1:100", help: "Percent used."},
		{key: "thresholds.disk_crit", label: "Disk problem", kind: "number:1:100", help: "Percent used."},
		{key: "thresholds.memory_warn", label: "Memory warning", kind: "number:1:100", help: "Percent in use."},
		{key: "thresholds.memory_crit", label: "Memory problem", kind: "number:1:100", help: "Percent in use."},
		{key: "thresholds.swap_warn", label: "Swap warning", kind: "number:1:100", help: "Percent in use."},
		{key: "thresholds.load_warn", label: "Load warning", kind: "number:0.1:100", help: "Load per core. 1 means every core is busy."},
		{key: "thresholds.load_crit", label: "Load problem", kind: "number:0.1:100", help: "Load per core."},
	}},
	{"Sites", []setting{
		{key: "sites.check", label: "Check sites", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Visits every tunnel hostname and extra site, and warns when one is down or slow."},
		{key: "sites.extra", label: "Extra sites", kind: "urls", optional: true, placeholder: "https://example.com, https://status.example.com", help: "More addresses to check, separated by commas."},
		{key: "sites.visit_minutes", label: "Visit every", kind: "number:1:60", integer: true, help: "Minutes, while a site is fine. A failing one is visited every minute."},
		{key: "sites.slow_seconds", label: "Slow after", kind: "number:0.5:60", help: "Seconds to answer before it's a warning."},
		{key: "sites.alert_after_minutes", label: "Alert after", kind: "number:0:30", integer: true, help: "Minutes a site must stay down or slow before an alert. 0 alerts at once."},
	}},
	{"Images", []setting{
		{key: "images.check", label: "Look for new images", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Every six hours, asks the registries whether your images have newer versions. Never downloads."},
	}},
	{"MCP server", []setting{
		{key: "mcp.listen", label: "Listen address", kind: "loopback", placeholder: "127.0.0.1:7337", help: "Loopback (127.0.0.1:7337), a Unix socket (unix:/run/opsie-mcp/mcp.sock, best for cloudflared in Docker), or a private IP:port."},
		{key: "mcp.allow_mutate", label: "Routine fixes", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Lets AI agents restart containers and services, run backups, install updates and block addresses."},
		{key: "mcp.allow_destructive", label: "Destructive actions", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Lets AI agents reboot, change SSH, sudo and firewall settings, remove containers, and restore or delete backups."},
		{key: "mcp.secret", label: "OAuth passphrase", kind: "text", secret: true, optional: true, hidden: true},
	}},
	{"Agents", []setting{
		{key: "agents.claude_limits", label: "Claude plan limits", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Reads Claude Code's login in ~/.claude to ask Anthropic for the plan's limits, at most every five minutes. The login is never changed, stored or sent elsewhere."},
		{key: "agents.openrouter_key", label: "OpenRouter keys", kind: "list", secret: true, optional: true, placeholder: "sk-or-v1-…", help: "Shows each key's spending and limit; a management key also shows credits. Name one as name=key. Sent only to openrouter.ai."},
		{key: "agents.deepseek_key", label: "DeepSeek key", kind: "text", secret: true, optional: true, placeholder: "sk-…", help: "Shows the balance. Sent only to api.deepseek.com."},
		{key: "agents.check", label: "Watch spending", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "Checks every fifteen minutes in the background and alerts when spending runs low. Off, only while Agents is open."},
		{key: "agents.low_percent", label: "Spending low at", kind: "number:0:100", help: "Percent of a limit or of credits left before a warning."},
		{key: "agents.low_balance", label: "Balance low at", kind: "number:0:100000", help: "For accounts with only a balance, like DeepSeek. 0 warns only once requests are refused."},
	}},
	{"Apps", []setting{
		{key: "apps_dir", label: "Apps folder", kind: "text", placeholder: "~/apps", help: "One folder per app, each with a compose file."},
	}},
	{"Docker", []setting{
		{key: "docker.public_ports", label: "Public on purpose", kind: "list", optional: true, placeholder: "game-server:27015/udp", help: "Ports opsie won't warn about, as container:port/protocol."},
	}},
	{"Backups", []setting{
		{key: "backup.dir", label: "Backup folder", kind: "text", optional: true, placeholder: "~/opsie-backups", help: "In your home, or under /mnt, /media, /srv or /var/backups."},
		{key: "backup.keep", label: "Keep", kind: "number:1:100", integer: true, help: "Per app. A new one deletes the oldest."},
		{key: "backup.nightly", label: "Scheduled apps", kind: "list", optional: true, placeholder: "sync, wiki", help: "Apps backed up on schedule, by project name."},
		{key: "backup.every_days", label: "Days between", kind: "number:1:30", integer: true, help: "1 is nightly, 7 weekly."},
		{key: "backup.at", label: "Scheduled at", kind: "clock", help: "Server time. If the server was off, they run when it's back within two hours."},
		{key: "backup.stop", label: "Stop apps while copying", kind: "choice", options: []string{"on", "off"}, boolean: true, help: "So databases are saved whole. Off only for apps that can't stop."},
		{key: "backup.encrypt_to", label: "Encryption key", kind: "agepub", optional: true, hidden: true},
	}},
	{"Off-server copies", []setting{
		{key: "backup.keep_remote", label: "Keep off the server", kind: "number:0:1000", integer: true, help: "Per app; older ones are deleted. 0 keeps every copy. Only files opsie put there are deleted."},
		{key: "backup.ssh", label: "Copy over SSH to", kind: "sshdest", optional: true, placeholder: "backup@nas.example:/srv/backups/harbor", help: "Each backup is copied here with scp and your SSH key. Connect once yourself first so the host is known."},
		{key: "backup.ssh_port", label: "SSH port", kind: "number:1:65535", integer: true, optional: true, placeholder: "22", help: "Only if it isn't 22."},
		{key: "backup.s3.endpoint", label: "S3 or R2 endpoint", kind: "url", optional: true, placeholder: "https://s3.eu-central-003.backblazeb2.com", help: "S3-compatible: B2, R2, AWS, Wasabi or MinIO."},
		{key: "backup.s3.region", label: "S3 region", kind: "text", optional: true, placeholder: "us-east-1", help: "Like eu-central-003 for B2, or auto for R2."},
		{key: "backup.s3.bucket", label: "S3 bucket", kind: "text", optional: true, placeholder: "my-backups"},
		{key: "backup.s3.prefix", label: "S3 folder", kind: "text", optional: true, placeholder: "harbor", help: "One per server, so they don't clear each other's copies."},
		{key: "backup.s3.key_id", label: "S3 key ID", kind: "text", optional: true, help: "Write-only is safest. Keep off the server also needs list and delete; restoring on a new server, list and read."},
		{key: "backup.s3.secret", label: "S3 secret", kind: "text", secret: true, optional: true},
	}},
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

func (m *Model) settingsSections(inner int) []section {
	t := m.th
	eff, file := m.settingValues()
	var out []section
	// Changed from default is every setting that isn't its default, each also in its
	// own section: what you're likely back for.
	changed := section{title: "Changed from default"}
	for _, g := range settingGroups {
		sec := section{title: g.title}
		if g.title == "MCP server" {
			sec.entries = append(sec.entries, entry{id: "set:mcp-service", lines: m.itemRow("Remote access", t.subtle.Render(m.mcpServiceWord()), inner)})
		}
		for _, s := range g.settings {
			if s.hidden {
				continue
			}
			if s.key == "mcp.listen" && !mcpServiceInstalled() {
				continue
			}
			v := formatValue(eff[s.key])
			_, set := file[s.key]
			right := t.subtle.Render(v)
			switch {
			case v == "" && s.key == "backup.dir":
				right = t.dim.Render(tildePath(m.backupDir()) + " · default")
			case v == "":
				right = t.dim.Render("not set")
			case s.secret:
				right = t.subtle.Render(maskSecrets(eff[s.key]))
			case s.key == "mcp.listen":
				if v == mcpDefaultListen(m.facts.Tunnels) {
					right = t.dim.Render(v + " · default")
				}
			case !set:
				right = t.dim.Render(v + " · default")
			}
			sec.entries = append(sec.entries, entry{id: "set:" + s.key, lines: m.itemRow(s.label, right, inner)})
			if set {
				label := s.label
				if inner >= 40 {
					label += t.dim.Render(" · " + g.title)
				}
				changed.entries = append(changed.entries, entry{id: "my:" + s.key, lines: m.itemRow(label, right, inner)})
			}
			if s.key == "mcp.listen" && mcpServiceInstalled() {
				secRight := t.subtle.Render(m.mcpSecretWord())
				if strings.TrimSpace(m.env.Config.MCP.Secret) == "" {
					secRight = t.dim.Render("not set")
				}
				sec.entries = append(sec.entries, entry{id: "set:mcp-secret", lines: m.itemRow("Passphrase", secRight, inner)})
			}
		}
		if g.title == "Alerts" && m.env.Config.Notify.Targets() {
			sec.entries = append(sec.entries, entry{id: "set:test", lines: m.action("Send a test alert", inner)})
			sec.entries = append(sec.entries, entry{id: "set:weekly-now", lines: m.action("Send this week's summary", inner)})
		}
		if g.title == "Backups" {
			sec.entries = append(sec.entries, entry{id: "set:encryption", lines: m.itemRow("Encryption", t.subtle.Render(m.encryptionWord()), inner)})
			sec.entries = append(sec.entries, entry{id: "set:packall", lines: m.action("Back up everything", inner)})
			sec.entries = append(sec.entries, entry{id: "set:restoreall", lines: m.action("Restore from backups", inner)})
		}
		if g.title == "Alerts" && len(m.env.Config.Problems()) > 0 {
			sec.outro = wrap(t.warnText.Render(strings.Join(m.env.Config.Problems(), "; ")+"."), inner)
		}
		out = append(out, sec)
	}
	out = append(out, section{title: "opsie", entries: []entry{
		{id: "set:version", lines: m.itemRow("Version", m.versionWord(), inner)},
		{id: "set:keys", lines: m.itemRow("Keys", t.subtle.Render("? anywhere"), inner)},
		{id: "set:quit", lines: m.action("Quit opsie", inner)},
	}})
	bg := section{title: "Background"}
	if m.haveWatcher {
		word := "off"
		for _, r := range m.results {
			if r.ID == "watcher" {
				word = r.Summary
			}
		}
		bg.entries = append(bg.entries, entry{id: "result:watcher", lines: m.itemRow("Background checks", t.subtle.Render(word), inner)})
		if !m.env.Dev {
			word := "off"
			if m.watcher.Motd {
				word = "on"
			}
			bg.entries = append(bg.entries, entry{id: "set:motd", lines: m.itemRow("Summary at login", t.subtle.Render(word), inner)})
		}
	}
	bg.entries = append(bg.entries, entry{id: "audit", lines: m.itemRow("Actions taken", t.subtle.Render(m.lastAction()), inner)})
	out = append(out, bg)
	if len(changed.entries) > 0 {
		out = append(out, changed)
	}
	// The sections are in the order of their names, so one is found
	// without knowing what's in it.
	slices.SortStableFunc(out, func(a, b section) int {
		return strings.Compare(strings.ToLower(a.title), strings.ToLower(b.title))
	})
	return out
}

func (m *Model) settingDetail(key string, b *detailBuilder) detail {
	t := m.th
	plain := lipgloss.NewStyle()
	switch key {
	case "test":
		b.text("Sends a test message to "+strings.Join(health.Targets(m.env.Config.Notify), " and ")+".", plain)
		return detail{title: "Test alert", body: b.body, fixes: []health.Fix{{Label: "Send a test alert", Special: "notify:test"}}}
	case "encryption":
		return m.encryptionDetail(b)
	case "packall":
		return m.packAllDetail(b)
	case "restoreall":
		return m.restoreAllDetail(b)
	case "weekly-now":
		b.text("Sends this week's summary to "+strings.Join(health.Targets(m.env.Config.Notify), " and ")+" now.", plain)
		return detail{title: "Weekly summary", body: b.body, fixes: []health.Fix{{Label: "Send it now", Special: "notify:weekly"}}}
	case "version":
		return m.versionDetail(b)
	case "keys":
		return m.keysDetail(b)
	case "quit":
		b.text("The background checks, when they're on, keep running.", plain)
		return detail{title: "Quit opsie", body: b.body, fixes: []health.Fix{{Label: "Quit", Special: "quit"}}}
	case "mcp-secret":
		return m.mcpSecretDetail(b)
	case "mcp-service":
		return m.mcpServiceDetail(b)
	case "motd":
		if m.watcher.Motd {
			b.text("A short summary of the server shows each time you log in over SSH.", plain)
			return detail{title: "Summary at login", headline: headline(t, health.OK, "on", ""), body: b.body,
				fixes: []health.Fix{{Label: "Hide summary at login", Special: "motd:off"}}}
		}
		b.text("A short summary of the server each time you log in over SSH.", plain)
		return detail{title: "Summary at login", headline: headline(t, health.Info, "off", ""), body: b.body,
			fixes: []health.Fix{{Label: "Show summary at login", Special: "motd:on"}}}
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
		options := s.options
		if s.key == "theme" {
			options = config.ThemeNames(themeDir) // with the user's own
		}
		for _, o := range options {
			label := o
			if o == cur {
				label = "✓ " + o
			}
			fixes = append(fixes, health.Fix{Label: label, Special: "config:set", Args: args("value", o)})
		}
		return detail{title: s.label, body: b.body, fixes: fixes}
	}
	if s.secret && s.kind == "list" {
		// Secrets can't be shown to be edited, so they're added and
		// removed one at a time.
		label := "Add a key"
		if cur != "" {
			label = "Add another key"
		}
		fixes = append(fixes, health.Fix{Label: label, Special: "config:add", Args: args(), Done: "Added the key",
			Input: &health.Input{Prompt: s.label, Arg: "value", Placeholder: s.placeholder, Kind: s.kind, Secret: true}})
		if list, ok := eff[s.key].([]any); ok {
			for _, x := range list {
				k := fmt.Sprint(x)
				fixes = append(fixes, health.Fix{Label: "Remove " + maskKey(k), Special: "config:remove", Args: args("value", k), Done: "Removed the key",
					Danger: true, Confirm: "Stop showing the key " + maskKey(k) + "? opsie forgets it; the key itself keeps working."})
			}
		}
		return detail{title: s.label, body: b.body, fixes: fixes}
	}
	label := "Change"
	if cur == "" {
		label = "Set"
	}
	in := &health.Input{Prompt: s.label, Arg: "value", Placeholder: s.placeholder, Kind: s.kind, Secret: s.secret}
	if !s.secret {
		in.Value = cur
	}
	fixes = append(fixes, health.Fix{Label: label, Special: "config:set", Args: args(), Input: in})
	if s.key == "mcp.listen" {
		if def := mcpDefaultListen(m.facts.Tunnels); cur != def {
			fixes = append(fixes, health.Fix{Label: "Use the default", Special: "config:set", Args: args("value", def)})
		}
	} else if set && (s.optional || cur != "") {
		clear := "Use the default"
		if s.optional {
			clear = "Clear"
		}
		fixes = append(fixes, health.Fix{Label: clear, Special: "config:unset", Args: args()})
	}
	return detail{title: s.label, body: b.body, fixes: fixes}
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
	m.applyTheme()
	if reopen := f.Args["reopen"]; reopen != "" {
		m.modal = &modal{key: reopen}
	} else {
		m.modal = nil
	}
	m.evaluate()
	var again tea.Cmd
	if strings.HasPrefix(s.key, "agents.") {
		// A new key or permission: ask with it now.
		m.agents.loading = false
		again = m.agentsPoll(true)
	}
	done := "Saved " + strings.ToLower(s.label)
	if f.Done != "" {
		done = f.Done
	}
	if v == nil {
		done = "Cleared " + strings.ToLower(s.label)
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
	m.find, m.logs = nil, nil
	m.modal = &modal{key: "set:keys", prev: m.modal}
	return nil
}

// keysDetail is every key opsie knows, a section for each place they work,
// the way any details are: it's opened with ? and from Settings.
func (m *Model) keysDetail(b *detailBuilder) detail {
	t := m.th
	keyW := min(12, b.inner/3)
	group := func(title string, rows [][2]string) {
		b.row(t.bold.Render(title))
		for _, r := range rows {
			for i, line := range wrap(r[1], b.inner-keyW) {
				k := ""
				if i == 0 {
					k = r[0]
				}
				b.body = append(b.body, t.key.Render(fit(k, keyW))+line)
			}
		}
		b.para = true
	}
	intro := "The line at the bottom shows the keys that work where you are."
	if m.narrow() {
		intro = "Everything can be tapped; with a keyboard, these keys work too."
	}
	b.text(intro, t.subtle)
	group("Everywhere", [][2]string{
		{"1–7  0", "go to a page; 0 is Settings"},
		{"/", "find anything, and do it from there"},
		{"tab", "next page; shift+tab, the one before"},
		{"F5", "check everything again, then say what changed (r too, where it isn't restart)"},
		{"?", "these keys"},
		{"q", "quit"},
	})
	group("On a page", [][2]string{
		{"↑ ↓  j k", "move through the items; on a wide screen, down a column and on to the next, but in Settings only within the section"},
		{"← →  h l", "to the column beside, on a wide screen; on Settings, to the next or previous section"},
		{"g  G", "first or last item (home, end)"},
		{"⏎", "open the selected item"},
		{"PgUp PgDn", "scroll (b, f, space, or swipe)"},
		{"s", "System: sort by CPU or by memory"},
		{"c", "Storage: free up space"},
		{"t", "Network: speed test; Settings: send a test alert"},
		{"a", "Security: add an SSH key"},
	})
	if _, ok := m.designed(); ok {
		group("On the first page", [][2]string{
			{"← →  h l", "move through the last 24 hours"},
			{"[  ]", "the event before, or the next one"},
			{"esc", "back to now"},
			{"m", "on a phone, the menu"},
		})
	}
	group("In details", [][2]string{
		{"a letter", "choose the action with that letter; one that changes the server asks first"},
		{"← →  ↑ ↓", "choose along a row, or the row above or below; with one row, ↑ ↓ scroll"},
		{"⏎  space", "press the chosen action"},
		{"PgUp PgDn", "scroll"},
		{"esc  q  ✕", "back to where you opened them"},
	})
	group("Typing a value", [][2]string{
		{"⏎", "go ahead; opsie checks what you type as you go"},
		{"tab  ↑ ↓", "between the field and Cancel"},
		{"esc", "cancel"},
	})
	group("In logs", [][2]string{
		{"↑ ↓  j k", "scroll a line; scrolling up stops following"},
		{"PgUp PgDn", "scroll a page (b, f, space)"},
		{"g  G", "the oldest lines, or the newest and follow them"},
		{"w", "wrap long lines or not"},
		{"r", "read the log again"},
		{"esc  q", "back"},
	})
	return detail{title: "Keys", body: b.body}
}
