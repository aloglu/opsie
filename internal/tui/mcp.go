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

func (m *Model) mcpTokenWord() string {
	tok := strings.TrimSpace(m.env.Config.MCP.Token)
	if tok == "" {
		return "not set"
	}
	return maskSecret(tok)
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

func (m *Model) mcpTokenDetail(b *detailBuilder) detail {
	t := m.th
	plain := lipgloss.NewStyle()
	tok := strings.TrimSpace(m.env.Config.MCP.Token)
	addr := m.mcpListenAddr()

	b.text("The secret token required in the Authorization header when connecting an AI agent over HTTP (through Cloudflare Tunnel or Tailscale Serve). Generating a new one replaces the old token.", plain)

	var fixes []health.Fix
	if tok == "" {
		b.kv("Token", t.dim.Render("not set"))
		fixes = append(fixes, health.Fix{Label: "Generate a token", Special: "mcp:newtoken"})
		return detail{title: "MCP bearer token", headline: headline(t, health.Info, "not set", ""), body: b.body, fixes: fixes}
	}

	b.kv("Tunnel URL", "http://"+addr)
	b.kv("Header", "Authorization: Bearer "+tok)
	b.text("Point Cloudflare Tunnel or Tailscale Serve at http://"+addr+", then connect your MCP client to https://<your-domain>/mcp with the header above.", t.subtle)

	fixes = append(fixes,
		health.Fix{Label: "Generate a new token", Special: "mcp:newtoken", Danger: true,
			Confirm: "This replaces the current MCP token. Any connected agent will need the new token."},
		health.Fix{Label: "Clear token", Special: "config:unset", Args: map[string]string{"key": "mcp.token"}, Danger: true,
			Confirm: "Clears [mcp].token from config.toml. The HTTP MCP server won't start without a token."},
	)
	return detail{title: "MCP bearer token", headline: headline(t, health.OK, "set", maskSecret(tok)), body: b.body, fixes: fixes}
}

func (m *Model) newMCPToken() tea.Cmd {
	tok, err := mcp.GenerateToken()
	if err == nil {
		err = config.Set(m.env.Paths.ConfigFile(), "mcp.token", tok)
	}
	if err != nil {
		return m.setFlash("Couldn't generate a token: "+err.Error(), flashError, 6*time.Second)
	}
	cfg, cerr := config.Load(m.env.Paths.ConfigFile())
	m.env.Config, m.env.ConfigErr = cfg, cerr
	m.modal = &modal{key: "set:mcp-token"}
	return m.setFlash("Generated a new MCP bearer token", flashOK, 6*time.Second)
}

func (m *Model) mcpServiceDetail(b *detailBuilder) detail {
	t := m.th
	plain := lipgloss.NewStyle()
	installed := mcpServiceInstalled()
	addr := m.mcpListenAddr()
	hasToken := strings.TrimSpace(m.env.Config.MCP.Token) != ""

	b.text("Runs `opsie mcp --http` in the background as "+priv.MCPServiceUnit+", listening strictly on "+addr+" so Cloudflare Tunnel or Tailscale Serve can reach it across reboots.", plain)
	b.kv("Endpoint", "http://"+addr+"/mcp")
	b.kv("Permissions", m.mcpPermSummary())

	if m.env.Dev {
		b.text("Development builds don't install systemd services; install a release build of opsie for that.", t.subtle)
		return detail{title: "MCP background service", headline: headline(t, health.Info, "dev build", ""), body: b.body}
	}

	var fixes []health.Fix
	if installed {
		fixes = append(fixes,
			health.Fix{Label: "Restart MCP service", Op: "unit.restart", Args: map[string]string{"unit": priv.MCPServiceUnit},
				Done: "Restarted " + priv.MCPServiceUnit + " with the current settings"},
			health.Fix{Label: "Turn off MCP service", Op: "mcp.service-remove", Danger: true,
				Confirm: "Stops and removes " + priv.MCPServiceUnit + ". Agents connected over HTTP will lose access.",
				Done:    "Stopped and removed " + priv.MCPServiceUnit},
		)
		return detail{title: "MCP background service", headline: headline(t, health.OK, "on", priv.MCPServiceUnit), body: b.body, fixes: fixes}
	}

	if !hasToken {
		b.text("Generate a bearer token first so the HTTP server is protected before turning it on.", t.warnText)
		fixes = append(fixes, health.Fix{Label: "Generate a token", Special: "mcp:newtoken"})
		return detail{title: "MCP background service", headline: headline(t, health.Info, "off", "needs a token"), body: b.body, fixes: fixes}
	}

	fixes = append(fixes, health.Fix{
		Label: "Turn on MCP service",
		Op:    "mcp.service-install",
		Args:  map[string]string{"config": m.env.Paths.ConfigFile(), "caller": m.facts.User},
		Done:  "Installed and started " + priv.MCPServiceUnit + " on http://" + addr + "/mcp",
	})
	return detail{title: "MCP background service", headline: headline(t, health.Info, "off", ""), body: b.body, fixes: fixes}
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
