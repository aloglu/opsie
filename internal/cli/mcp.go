package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
)

func runMCP(env *app.Env, args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(env.Err)
	httpMode := fs.Bool("http", false, "serve MCP over localhost Streamable HTTP instead of stdio (for Cloudflare Tunnel / Tailscale Serve)")
	listen := fs.String("listen", "", "localhost host:port for --http (default from [mcp].listen or 127.0.0.1:7337)")
	token := fs.String("token", "", "bearer token for --http (default from OPSIE_MCP_TOKEN or [mcp].token)")
	initToken := fs.Bool("init-token", false, "generate a bearer token and save it to [mcp].token in config.toml")
	configPath := fs.String("config", env.Paths.ConfigFile(), "config.toml to read")
	userName := fs.String("user", os.Getenv("SUDO_USER"), "account to inspect when running as root")
	allowMutate := fs.Bool("allow-mutate", false, "enable routine fix tools (restart containers/services, run backups, apt updates)")
	allowDestructive := fs.Bool("allow-destructive", false, "enable destructive / lockout-risk tools (reboot, SSH/sudo/firewall changes, restore/delete backups)")
	installSvc := fs.Bool("install-service", false, "install and start opsie-mcp.service (runs `opsie mcp --http` in the background)")
	removeSvc := fs.Bool("remove-service", false, "stop and remove opsie-mcp.service")
	if err := fs.Parse(args); err != nil {
		return err
	}

	// If --config points elsewhere (e.g. from opsie-mcp.service running as root),
	// reload settings and align Paths.Config so backup keys & config match.
	cfgPath := *configPath
	if cfgPath != "" && cfgPath != env.Paths.ConfigFile() {
		envCopy := *env
		envCopy.Paths.Config = filepath.Dir(cfgPath)
		envCopy.Config, envCopy.ConfigErr = config.Load(cfgPath)
		env = &envCopy
	}

	if *initToken {
		tok, err := mcp.GenerateToken()
		if err != nil {
			return err
		}
		if err := config.Set(cfgPath, "mcp.token", tok); err != nil {
			return err
		}
		addr := env.Config.MCP.Listen
		if addr == "" {
			addr = "127.0.0.1:7337"
		}
		fmt.Fprintf(env.Out, "Saved a new MCP bearer token to %s ([mcp].token).\n\n", cfgPath)
		fmt.Fprintf(env.Out, "Token:\n  %s\n\n", tok)
		fmt.Fprintf(env.Out, "Start the localhost HTTP server:\n  sudo opsie mcp --http\n\n")
		fmt.Fprintf(env.Out, "Or install it as a background service:\n  sudo opsie mcp --install-service\n\n")
		fmt.Fprintf(env.Out, "Then point Cloudflare Tunnel or Tailscale Serve at http://%s\nand connect your MCP client to https://<your-domain>/mcp with:\n  Authorization: Bearer %s\n", addr, tok)
		return nil
	}

	if *installSvc || *removeSvc {
		return manageMCPService(env, cfgPath, *userName, *installSvc)
	}

	policy := ops.Policy{
		AllowMutate:      *allowMutate || env.Config.MCP.AllowMutate,
		AllowDestructive: *allowDestructive || env.Config.MCP.AllowDestructive,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logOut := env.Err
	if *httpMode {
		logOut = env.Out
	}
	srv := mcp.New(ctx, mcp.Options{
		Env:    env,
		User:   *userName,
		Policy: policy,
		Log:    logOut,
	})
	defer srv.Close()

	if !*httpMode {
		return srv.RunStdio(ctx)
	}

	addr := strings.TrimSpace(*listen)
	if addr == "" {
		addr = strings.TrimSpace(env.Config.MCP.Listen)
	}
	if addr == "" {
		addr = "127.0.0.1:7337"
	}
	tok := strings.TrimSpace(*token)
	if tok == "" {
		tok = strings.TrimSpace(os.Getenv("OPSIE_MCP_TOKEN"))
	}
	if tok == "" {
		tok = strings.TrimSpace(env.Config.MCP.Token)
	}
	return srv.ServeHTTP(ctx, addr, tok)
}

func manageMCPService(env *app.Env, cfgPath, userName string, install bool) error {
	if install && env.Dev {
		return errors.New("development builds don't install systemd services; install a release build of opsie for that")
	}
	if install && strings.TrimSpace(env.Config.MCP.Token) == "" {
		return errors.New("no [mcp].token found in config.toml; run `opsie mcp --init-token` first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var caller priv.Caller
	if os.Geteuid() == 0 {
		caller = priv.Local{}
	} else {
		c, err := priv.Start(ctx)
		if err != nil {
			return fmt.Errorf("admin access needed (run with sudo): %w", err)
		}
		defer c.Close()
		caller = c
	}

	runner := ops.Runner{Caller: caller, AuditLog: env.Paths.AuditLog(), Policy: ops.AllowAll}
	if install {
		if err := runner.Run(ctx, "mcp.service-install", map[string]string{
			"config": cfgPath,
			"caller": userName,
		}, nil); err != nil {
			return err
		}
		addr := env.Config.MCP.Listen
		if addr == "" {
			addr = "127.0.0.1:7337"
		}
		fmt.Fprintf(env.Out, "Installed and started %s.\nListening on http://%s (MCP endpoint: /mcp, configured via %s).\n", priv.MCPServiceUnit, addr, cfgPath)
		return nil
	}
	if err := runner.Run(ctx, "mcp.service-remove", nil, nil); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "Stopped and removed %s.\n", priv.MCPServiceUnit)
	return nil
}
