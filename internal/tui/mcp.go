package tui

import (
	"context"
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

func (m *Model) mcpListenAddr() string {
	if a := strings.TrimSpace(m.env.Config.MCP.Listen); a != "" {
		return a
	}
	return "127.0.0.1:7337"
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
	if mcpServiceInstalled() {
		return "on"
	}
	return "off"
}

func (m *Model) mcpSecretDetail(b *detailBuilder) detail {
	t := m.th
	plain := lipgloss.NewStyle()
	sec := strings.TrimSpace(m.env.Config.MCP.Secret)
	addr := m.mcpListenAddr()

	b.text("The passphrase you enter once in your browser when connecting an AI client over OAuth 2.1. Rotating it immediately revokes all previously connected clients.", plain)

	customInput := &health.Input{Prompt: "Passphrase", Arg: "value", Kind: "passphrase", Secret: true, Placeholder: "at least 16 characters"}

	var fixes []health.Fix
	if sec == "" {
		b.kv("Passphrase", t.dim.Render("not set"))
		fixes = append(fixes,
			health.Fix{Label: "Generate", Special: "mcp:newsecret"},
			health.Fix{Label: "Set custom", Special: "config:set", Args: map[string]string{"key": "mcp.secret", "reopen": "set:mcp-secret"}, Input: customInput},
		)
		return detail{title: "MCP OAuth passphrase", headline: headline(t, health.Info, "not set", ""), body: b.body, fixes: fixes}
	}

	b.kv("Listen address", mcp.ListenDisplay(addr))
	b.kv("Passphrase", sec)
	b.text("Point Cloudflare Tunnel or Tailscale Serve at "+mcp.ListenDisplay(addr)+". Then add https://<your-domain>/mcp in your AI client and sign in with the passphrase above.", t.subtle)

	fixes = append(fixes,
		health.Fix{Label: "Copy", Special: "mcp:copysecret"},
		health.Fix{Label: "Rotate", Special: "mcp:newsecret", Danger: true,
			Confirm: "Replaces the OAuth passphrase and immediately revokes all connected clients."},
		health.Fix{Label: "Set custom", Special: "config:set", Args: map[string]string{"key": "mcp.secret", "reopen": "set:mcp-secret"}, Danger: true, Input: customInput,
			Confirm: "Replaces the OAuth passphrase and immediately revokes all connected clients."},
	)
	return detail{title: "MCP OAuth passphrase", headline: headline(t, health.OK, "set", maskSecret(sec)), body: b.body, fixes: fixes}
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
	return m.setFlash("Generated a new MCP OAuth passphrase", flashOK, 6*time.Second)
}

func (m *Model) mcpServiceDetail(b *detailBuilder) detail {
	t := m.th
	plain := lipgloss.NewStyle()
	installed := mcpServiceInstalled()
	addr := m.mcpListenAddr()
	sec := strings.TrimSpace(m.env.Config.MCP.Secret)

	b.text("Lets remote AI clients (such as Claude Web or Mobile) connect over Cloudflare Tunnel or Tailscale Serve with OAuth 2.1. Local and SSH clients (`opsie mcp`) work without this.", plain)
	b.kv("Listen address", mcp.ListenDisplay(addr))
	if installed && sec != "" {
		b.kv("Passphrase", sec)
	}
	b.kv("Permissions", m.mcpPermSummary())

	if m.env.Dev {
		b.text("Development builds don't install systemd services; install a release build of opsie for that.", t.subtle)
		return detail{title: "Remote MCP access", headline: headline(t, health.Info, "dev build", ""), body: b.body}
	}

	var fixes []health.Fix
	if installed {
		b.text("Point Cloudflare Tunnel or Tailscale Serve at "+mcp.ListenDisplay(addr)+", then add https://<your-domain>/mcp in your AI client and sign in with the passphrase above.", t.subtle)
		if sec != "" {
			fixes = append(fixes, health.Fix{Label: "Copy passphrase", Special: "mcp:copysecret"})
		}
		fixes = append(fixes,
			health.Fix{Label: "Restart", Op: "unit.restart", Args: map[string]string{"unit": priv.MCPServiceUnit},
				Done: "Restarted " + priv.MCPServiceUnit + " with the current settings"},
			health.Fix{Label: "Turn off", Op: "mcp.service-remove", Danger: true,
				Confirm: "Stops and removes " + priv.MCPServiceUnit + ". Remote AI clients will lose access.",
				Done:    "Turned off remote MCP access"},
		)
		return detail{title: "Remote MCP access", headline: headline(t, health.OK, "on", priv.MCPServiceUnit), body: b.body, fixes: fixes}
	}

	addrInput := &health.Input{
		Prompt:      "Listen address",
		Arg:         "value",
		Kind:        "loopback",
		Placeholder: "127.0.0.1:7337 or unix:/run/opsie-mcp/mcp.sock",
	}
	fixes = append(fixes,
		health.Fix{Label: "Turn on", Special: "mcp:turnon"},
		health.Fix{Label: "Change address", Special: "config:set", Args: map[string]string{"key": "mcp.listen", "reopen": "set:mcp-service"}, Input: addrInput},
	)
	return detail{title: "Remote MCP access", headline: headline(t, health.Info, "off", ""), body: b.body, fixes: fixes}
}

func (m *Model) turnOnMCP() tea.Cmd {
	if m.env.Dev {
		return m.setFlash("Development builds don't install systemd services", flashError, 5*time.Second)
	}
	if m.admin == nil || !m.admin.Alive() {
		return m.setFlash("Admin access is locked; unlock it first", flashError, 5*time.Second)
	}
	if strings.TrimSpace(m.env.Config.MCP.Secret) == "" {
		sec, err := mcp.GenerateSecret()
		if err == nil {
			err = config.Set(m.env.Paths.ConfigFile(), "mcp.secret", sec)
		}
		if err != nil {
			return m.setFlash("Couldn't generate a passphrase: "+err.Error(), flashError, 6*time.Second)
		}
		cfg, cerr := config.Load(m.env.Paths.ConfigFile())
		m.env.Config, m.env.ConfigErr = cfg, cerr
	}
	return m.runFix(health.Fix{
		Label: "Turn on",
		Op:    "mcp.service-install",
		Args:  map[string]string{"config": m.env.Paths.ConfigFile(), "caller": m.facts.User},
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

func (m *Model) mcpPermSummary() string {
	switch {
	case m.env.Config.MCP.AllowMutate && m.env.Config.MCP.AllowDestructive:
		return "read + routine fixes + destructive"
	case m.env.Config.MCP.AllowDestructive:
		return "read + destructive"
	case m.env.Config.MCP.AllowMutate:
		return "read + routine fixes"
	default:
		return "read-only"
	}
}
