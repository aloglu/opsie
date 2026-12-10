package tui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/ops"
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

func (m *Model) mcpSecretWord() string {
	sec := strings.TrimSpace(m.env.Config.MCP.Secret)
	if sec == "" {
		return "not set"
	}
	return maskSecret(sec)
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

func (m *Model) mcpSecretDetail(b *detailBuilder) detail {
	t := m.th
	sec := strings.TrimSpace(m.env.Config.MCP.Secret)
	customInput := &health.Input{Prompt: "Passphrase", Arg: "value", Kind: "passphrase", Secret: true, Placeholder: "at least 16 characters"}

	if sec == "" {
		b.row(t.dim.Render("not set"))
		return detail{
			title: "Passphrase",
			body:  b.body,
			fixes: []health.Fix{
				{Label: "Generate", Special: "mcp:newsecret"},
				{Label: "Set custom", Special: "config:set", Args: map[string]string{"key": "mcp.secret", "reopen": "set:mcp-secret"}, Input: customInput},
			},
		}
	}

	b.row(t.bold.Render(sec))
	return detail{
		title: "Passphrase",
		body:  b.body,
		fixes: []health.Fix{
			{Label: "Copy", Special: "mcp:copysecret"},
			{Label: "Rotate", Special: "mcp:newsecret", Danger: true,
				Confirm: "Replaces the passphrase and immediately revokes all connected clients."},
			{Label: "Set custom", Special: "config:set", Args: map[string]string{"key": "mcp.secret", "reopen": "set:mcp-secret"}, Danger: true, Input: customInput,
				Confirm: "Replaces the passphrase and immediately revokes all connected clients."},
		},
	}
}

func (m *Model) copyMCPSecret() tea.Cmd {
	sec := strings.TrimSpace(m.env.Config.MCP.Secret)
	if sec == "" {
		return m.setFlash("No passphrase set", flashError, 4*time.Second)
	}
	return tea.Batch(tea.SetClipboard(sec), m.setFlash("Copied passphrase to clipboard", flashOK, 4*time.Second))
}

func (m *Model) newMCPSecret() tea.Cmd {
	sec, err := mcp.GenerateSecret()
	if err == nil {
		err = config.Set(m.env.Paths.ConfigFile(), "mcp.secret", sec)
	}
	if err != nil {
		return m.setFlash("Couldn't generate a passphrase: "+err.Error(), flashError, 6*time.Second)
	}
	cfg, cerr := config.Load(m.env.Paths.ConfigFile())
	m.env.Config, m.env.ConfigErr = cfg, cerr
	m.modal = &modal{key: "set:mcp-secret"}
	return m.setFlash("Generated a new passphrase", flashOK, 5*time.Second)
}

func (m *Model) mcpServiceDetail(b *detailBuilder) detail {
	t := m.th
	if m.env.Dev {
		b.text("Development builds don't install systemd services.", t.subtle)
		return detail{title: "Remote access", headline: headline(t, health.Info, "dev build", ""), body: b.body}
	}

	if mcpServiceInstalled() {
		var fixes []health.Fix
		if tun, dir, missing := m.mcpMissingMount(); missing {
			b.text(tun.Name+" doesn't have "+dir+" mounted.", t.warnText)
			if tun.Project != "" && tun.Service != "" && strings.HasPrefix(dir, "/run/") && dir != "/run" {
				fixes = append(fixes, health.Fix{
					Label:   "Mount in cloudflared",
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
			health.Fix{Label: "Turn off", Op: "mcp.service-remove", Danger: true,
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

	b.text("Turn on remote MCP access?", lipgloss.NewStyle())
	return detail{
		title: "Remote access",
		body:  b.body,
		fixes: []health.Fix{{Label: "Turn on", Special: "mcp:turnon"}},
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
	if strings.TrimSpace(m.env.Config.MCP.Secret) == "" {
		sec, err := mcp.GenerateSecret()
		if err == nil {
			err = config.Set(cfgPath, "mcp.secret", sec)
		}
		if err != nil {
			return m.setFlash("Couldn't generate a passphrase: "+err.Error(), flashError, 6*time.Second)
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
	runner := ops.Runner{Caller: m.admin, AuditLog: m.env.Paths.AuditLog(), Policy: ops.AllowAll}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := runner.Run(ctx, "unit.restart", map[string]string{"unit": priv.MCPServiceUnit}, nil)
		return mcpRestartedMsg{err: err}
	}
}
