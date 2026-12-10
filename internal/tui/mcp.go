package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/mcp"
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
			health.Fix{Label: "Set custom", Special: "config:set", Args: map[string]string{"key": "mcp.secret"}, Input: customInput},
		)
		return detail{title: "MCP OAuth passphrase", headline: headline(t, health.Info, "not set", ""), body: b.body, fixes: fixes}
	}

	b.kv("Tunnel URL", mcp.ListenDisplay(addr))
	b.kv("Passphrase", sec)
	b.text("Point Cloudflare Tunnel or Tailscale Serve at "+mcp.ListenDisplay(addr)+". Then add https://<your-domain>/mcp in your AI client and sign in with the passphrase above.", t.subtle)

	fixes = append(fixes,
		health.Fix{Label: "Copy", Special: "mcp:copysecret"},
		health.Fix{Label: "Rotate", Special: "mcp:newsecret", Danger: true,
			Confirm: "Replaces the OAuth passphrase and immediately revokes all connected clients."},
		health.Fix{Label: "Set custom", Special: "config:set", Args: map[string]string{"key": "mcp.secret"}, Danger: true, Input: customInput,
			Confirm: "Replaces the OAuth passphrase and immediately revokes all connected clients."},
		health.Fix{Label: "Clear", Special: "config:unset", Args: map[string]string{"key": "mcp.secret"}, Danger: true,
			Confirm: "Clears [mcp].secret from config.toml and immediately revokes all connected clients. The HTTP MCP server won't accept logins without a passphrase."},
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
	hasSecret := strings.TrimSpace(m.env.Config.MCP.Secret) != ""

	b.text("Runs `opsie mcp --http` in the background as "+priv.MCPServiceUnit+", listening on "+mcp.ListenDisplay(addr)+" with OAuth 2.1 so Cloudflare Tunnel or Tailscale Serve can reach it across reboots.", plain)
	b.kv("Tunnel URL", mcp.ListenDisplay(addr))
	b.kv("Permissions", m.mcpPermSummary())

	if m.env.Dev {
		b.text("Development builds don't install systemd services; install a release build of opsie for that.", t.subtle)
		return detail{title: "MCP HTTP server", headline: headline(t, health.Info, "dev build", ""), body: b.body}
	}

	var fixes []health.Fix
	if installed {
		fixes = append(fixes,
			health.Fix{Label: "Restart HTTP server", Op: "unit.restart", Args: map[string]string{"unit": priv.MCPServiceUnit},
				Done: "Restarted " + priv.MCPServiceUnit + " with the current settings"},
			health.Fix{Label: "Turn off HTTP server", Op: "mcp.service-remove", Danger: true,
				Confirm: "Stops and removes " + priv.MCPServiceUnit + ". Agents connected over HTTP will lose access.",
				Done:    "Stopped and removed " + priv.MCPServiceUnit},
		)
		return detail{title: "MCP HTTP server", headline: headline(t, health.OK, "on", priv.MCPServiceUnit), body: b.body, fixes: fixes}
	}

	if !hasSecret {
		b.text("Generate an OAuth passphrase first so the HTTP server is protected before turning it on.", t.warnText)
		fixes = append(fixes, health.Fix{Label: "Generate", Special: "mcp:newsecret"})
		return detail{title: "MCP HTTP server", headline: headline(t, health.Info, "off", "needs a passphrase"), body: b.body, fixes: fixes}
	}

	fixes = append(fixes, health.Fix{
		Label: "Turn on HTTP server",
		Op:    "mcp.service-install",
		Args:  map[string]string{"config": m.env.Paths.ConfigFile(), "caller": m.facts.User},
		Done:  "Installed and started " + priv.MCPServiceUnit + " on " + mcp.ListenDisplay(addr),
	})
	return detail{title: "MCP HTTP server", headline: headline(t, health.Info, "off", ""), body: b.body, fixes: fixes}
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
