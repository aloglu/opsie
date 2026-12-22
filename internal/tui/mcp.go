package tui

import (
	"path/filepath"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/priv"
)

const (
	mcpDefaultTCP  = "127.0.0.1:7337"
	mcpDefaultUnix = "unix:/run/opsie-mcp/mcp.sock"
)

func (m *Model) mcpListenAddr() string {
	if a := strings.TrimSpace(m.env.Config.MCP.Listen); a != "" {
		return a
	}
	return mcpDefaultTCP
}

// mcpDefaultListen picks the right listen address for this server when
// mcp.listen isn't already set: a Unix socket when cloudflared runs in a
// Docker container (and not as a host service), otherwise 127.0.0.1:7337.
func mcpDefaultListen(tunnels []priv.Tunnel) string {
	hasContainer, hasService := false, false
	for _, t := range tunnels {
		switch t.Kind {
		case "container":
			hasContainer = true
		case "service":
			hasService = true
		}
	}
	if hasContainer && !hasService {
		return mcpDefaultUnix
	}
	return mcpDefaultTCP
}

// mcpServiceInstalled is a package var so tests don't depend on the host's
// /etc/systemd/system/opsie-mcp.service.
var mcpServiceInstalled = priv.MCPServiceInstalled

func (m *Model) mcpServiceWord() string {
	if !mcpServiceInstalled() {
		return "off"
	}
	if _, _, missing := m.mcpMissingMount(); missing {
		return "on · mount needed"
	}
	if p, err := m.passkeys(); err != nil || len(p.Keys) == 0 {
		return "on · passkey needed"
	}
	return "on"
}

// mcpMissingMount reports a running Docker cloudflared container that does not
// have the Unix socket directory mounted when opsie-mcp.service is listening
// on a unix: socket.
func (m *Model) mcpMissingMount() (priv.Tunnel, string, bool) {
	if !mcpServiceInstalled() {
		return priv.Tunnel{}, "", false
	}
	sockPath, isUnix := mcp.UnixSocketPath(m.mcpListenAddr())
	if !isUnix {
		return priv.Tunnel{}, "", false
	}
	sockDir := filepath.Dir(sockPath)
	for _, t := range m.facts.Tunnels {
		if t.Kind != "container" || !t.Running {
			continue
		}
		if !tunnelHasMount(t, sockDir, sockPath) {
			return t, sockDir, true
		}
	}
	return priv.Tunnel{}, "", false
}

func tunnelHasMount(t priv.Tunnel, sockDir, sockPath string) bool {
	for _, m := range t.Mounts {
		src := filepath.Clean(m.Source)
		dst := filepath.Clean(m.Destination)
		if (dst == sockPath && src == sockPath) || (dst == sockDir && src == sockDir) {
			return true
		}
		if dst != "/" && strings.HasPrefix(sockDir+"/", dst+"/") && src == dst {
			return true
		}
	}
	return false
}

const (
	publicURLKey = "mcp.public_url"
	confirmKey   = "mcp.confirm_approvals"
)

// remoteOnly are the settings that say nothing while agents can't connect from
// elsewhere.
var remoteOnly = map[string]bool{"mcp.listen": true, publicURLKey: true, confirmKey: true}

// mcpAddress is where agents and browsers reach opsie, or "".
func (m *Model) mcpAddress() string {
	cfg := m.env.Config.MCP
	cfg.Listen = m.mcpListenAddr()
	return mcp.PublicAddress(cfg, m.facts.Tunnels)
}

func (m *Model) passkeys() (mcp.Passkeys, error) { return mcp.ReadPasskeys(m.env.Paths.State) }

func (m *Model) passkeysWord() string {
	p, err := m.passkeys()
	switch {
	case err != nil:
		return "can't be read"
	case len(p.Keys) == 0:
		return "not set up"
	case len(p.Keys) == 1:
		return p.Keys[0].Name
	}
	return human.Plural(len(p.Keys), "passkey", "passkeys")
}

// passkeysDetail is the passkeys there are, or the link that adds one.
func (m *Model) passkeysDetail(b *detailBuilder) detail {
	t, plain := m.th, tea.NewStyle()
	out := detail{title: "Passkeys"}
	p, err := m.passkeys()
	if err != nil {
		b.text("The file they're in can't be read, so no app can connect.", t.dangerText)
		out.body, out.fixes = b.body, []health.Fix{{Label: "Remove all", Say: "start over with a new one", Special: "mcp:droppasskey", Danger: true, Wanted: true,
			Confirm: "Removes every passkey and disconnects every app. Add a new passkey to connect them again."}}
		return out
	}
	if link := m.passkeyLink; link.url != "" && m.now.Before(link.until) && len(p.Keys) == link.had {
		b.text("Open this where you want the passkey, like your phone or a browser with your password manager:", plain)
		b.text(link.url, t.bold)
		b.text("It works once, until "+link.until.Local().Format("15:04")+". Don't share it: whoever opens it can add their own.", t.subtle)
		out.body, out.fixes = b.body, []health.Fix{{Label: "Copy link", Special: "mcp:copylink"}}
		return out
	}
	for _, k := range p.Keys {
		b.kv(k.Name, "added "+human.Duration(m.now.Sub(k.Added))+" ago")
	}
	at := m.mcpAddress()
	switch {
	case at == "":
		b.text("opsie doesn't know its web address yet. Set Web address first.", t.warnText)
	case len(p.Keys) == 0:
		b.text("You connect AI apps with a passkey: your fingerprint, your face, or a password manager. Without one, no app can connect.", plain)
	case p.Origin != at:
		b.text("They only work at "+p.Origin+", and opsie is at "+at+" now. Remove them and add new ones.", t.warnText)
	}
	if at != "" && (len(p.Keys) == 0 || p.Origin == at) {
		out.fixes = append(out.fixes, health.Fix{Label: "Add passkey", Special: "mcp:addpasskey"})
	}
	for _, k := range p.Keys {
		why := "Removes " + k.Name + " from opsie. Apps that are connected stay connected."
		if len(p.Keys) == 1 {
			why = "Removes " + k.Name + " from opsie. It's the only one, so every app is disconnected, and none can connect until you add another."
			if m.env.Config.MCP.ConfirmApprovals {
				why += " Actions can't be approved without one while Confirm approvals is on."
			}
		}
		out.fixes = append(out.fixes, health.Fix{Label: "Remove " + k.Name, Special: "mcp:droppasskey", Args: map[string]string{"id": k.ID()}, Danger: true, Confirm: why})
	}
	if len(p.Keys) > 0 {
		out.fixes = append(out.fixes, health.Fix{Label: "Disconnect apps", Special: "mcp:disconnect", Danger: true,
			Confirm: "Disconnects every AI app. Each one has to be connected again with your passkey."})
	}
	out.body = b.body
	return out
}

// passkeyLink is the link that was made last, and how many passkeys there were
// then: with one more, it has been used.
type passkeyLink struct {
	url   string
	until time.Time
	had   int
}

func (m *Model) addPasskey() tea.Cmd {
	p, err := m.passkeys()
	var link string
	if err == nil {
		link, err = mcp.NewPasskeyLink(m.env.Paths.State, m.mcpAddress())
	}
	if err != nil {
		return m.setFlash("Couldn't make a link: "+err.Error(), flashError, 6*time.Second)
	}
	m.passkeyLink = passkeyLink{url: link, until: time.Now().Add(mcp.SetupTTL), had: len(p.Keys)}
	m.modal = &modal{key: "set:mcp-passkeys"}
	return m.setFlash("Made a link", flashOK, 4*time.Second)
}

func (m *Model) copyPasskeyLink() tea.Cmd {
	if m.passkeyLink.url == "" {
		return m.setFlash("There's no link to copy", flashError, 4*time.Second)
	}
	return tea.Batch(tea.SetClipboard(m.passkeyLink.url), m.setFlash("Copied the link to the clipboard", flashOK, 4*time.Second))
}

// dropPasskey removes one, or all of them if they can't be read.
func (m *Model) dropPasskey(id string) tea.Cmd {
	var err error
	if id == "" {
		err = mcp.ForgetPasskeys(m.env.Paths.State)
	} else {
		err = mcp.RemovePasskey(m.env.Paths.State, id)
	}
	if err != nil {
		return m.setFlash("Couldn't remove it: "+err.Error(), flashError, 6*time.Second)
	}
	m.passkeyLink = passkeyLink{}
	m.modal = &modal{key: "set:mcp-passkeys"}
	return m.setFlash("Removed the passkey", flashOK, 4*time.Second)
}

func (m *Model) disconnectApps() tea.Cmd {
	if err := mcp.DisconnectApps(m.env.Paths.State); err != nil {
		return m.setFlash("Couldn't disconnect them: "+err.Error(), flashError, 6*time.Second)
	}
	m.modal = &modal{key: "set:mcp-passkeys"}
	return m.setFlash("Disconnected every app", flashOK, 4*time.Second)
}

func (m *Model) mcpServiceDetail(b *detailBuilder) detail {
	t := m.th
	if m.env.Dev {
		b.text("Development builds don't install systemd services.", t.subtle)
		return detail{title: "Remote access", headline: headline(t, health.Info, "dev build", ""), body: b.body}
	}

	if mcpServiceInstalled() {
		var fixes []health.Fix
		if p, err := m.passkeys(); err != nil || len(p.Keys) == 0 {
			b.text("No app can connect until you add a passkey, under Passkeys.", t.warnText)
		}
		if tun, dir, missing := m.mcpMissingMount(); missing {
			b.text(tun.Name+" doesn't have "+dir+" mounted.", t.warnText)
			if tun.Project != "" && tun.Service != "" && strings.HasPrefix(dir, "/run/") && dir != "/run" {
				fixes = append(fixes, health.Fix{
					Label:   "Connect tunnel",
					Wanted:  true,
					Full:    "Connect the tunnel to opsie",
					Op:      "compose.mount",
					Args:    map[string]string{"project": tun.Project, "service": tun.Service, "dir": dir},
					Danger:  true,
					Confirm: "Adds " + dir + ":" + dir + ":ro to " + tun.Project + "'s compose file and restarts cloudflared (briefly drops sites behind the tunnel). Keeps a backup of the compose file.",
					Done:    "Mounted " + dir + " in " + tun.Name,
				})
			}
		}
		fixes = append(fixes,
			health.Fix{Label: "Restart", Op: "unit.restart", Args: map[string]string{"unit": priv.MCPServiceUnit},
				Done: "Restarted " + priv.MCPServiceUnit},
			health.Fix{Label: "Turn off", Full: "Turn off remote MCP access", Op: "mcp.service-remove", Danger: true,
				Confirm: "Stops and removes " + priv.MCPServiceUnit + ". Remote AI clients will lose access.",
				Done:    "Turned off remote MCP access"},
		)
		return detail{
			title:    "Remote access",
			headline: headline(t, health.OK, "on", priv.MCPServiceUnit),
			body:     b.body,
			fixes:    fixes,
		}
	}

	b.text("Turn on remote MCP access?", tea.NewStyle())
	return detail{
		title: "Remote access",
		body:  b.body,
		fixes: []health.Fix{{Label: "Turn on", Aside: true, Special: "mcp:turnon"}},
	}
}

func (m *Model) turnOnMCP() tea.Cmd {
	if m.env.Dev {
		return m.setFlash("Development builds don't install systemd services", flashError, 5*time.Second)
	}
	if m.admin == nil || !m.admin.Alive() {
		return m.setFlash("Admin access is locked; unlock it first", flashError, 5*time.Second)
	}
	cfgPath := m.env.Paths.ConfigFile()
	_, file := m.settingValues()
	changed := false
	if _, set := file["mcp.listen"]; !set {
		addr := mcpDefaultListen(m.facts.Tunnels)
		if err := config.Set(cfgPath, "mcp.listen", addr); err != nil {
			return m.setFlash("Couldn't save listen address: "+err.Error(), flashError, 6*time.Second)
		}
		changed = true
	}
	if changed {
		cfg, cerr := config.Load(cfgPath)
		m.env.Config, m.env.ConfigErr = cfg, cerr
	}
	return m.runFix(health.Fix{
		Label: "Turn on",
		Op:    "mcp.service-install",
		Args:  map[string]string{"config": cfgPath, "caller": m.facts.User},
		Done:  "Remote MCP access is on (" + mcp.ListenDisplay(m.mcpListenAddr()) + ")",
	})
}

func (m *Model) restartMCPService() tea.Cmd {
	if m.admin == nil || !m.admin.Alive() {
		return nil
	}
	return m.queueFix(health.Fix{Label: "Restart", Op: "unit.restart", Args: map[string]string{"unit": priv.MCPServiceUnit},
		Done: "Restarted " + priv.MCPServiceUnit})
}
