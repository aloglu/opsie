package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	osuser "os/user"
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
	httpMode := fs.Bool("http", false, "serve MCP over localhost Streamable HTTP with OAuth 2.1 (for Cloudflare Tunnel / Tailscale Serve)")
	listen := fs.String("listen", "", "listen address for --http: loopback/private host:port or unix:/run/opsie-mcp/mcp.sock (default 127.0.0.1:7337)")
	initSecret := fs.Bool("init", false, "generate an OAuth passphrase and save it to [mcp].secret in config.toml")
	configPath := fs.String("config", env.Paths.ConfigFile(), "config.toml to read")
	userName := fs.String("user", os.Getenv("SUDO_USER"), "account to inspect when running as root")
	allowMutate := fs.Bool("allow-mutate", false, "enable routine fix tools (restart containers/services, run backups, apt updates)")
	allowDestructive := fs.Bool("allow-destructive", false, "enable destructive / lockout-risk tools (reboot, SSH/sudo/firewall changes, restore/delete backups)")
	installSvc := fs.Bool("install-service", false, "install and start opsie-mcp.service (runs `opsie mcp --http` in the background)")
	removeSvc := fs.Bool("remove-service", false, "stop and remove opsie-mcp.service")
	if err := fs.Parse(args); err != nil {
		return err
	}

	explicitConfig := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			explicitConfig = true
		}
	})

	// When running as root on behalf of a non-root user (either via `sudo opsie mcp ...`
	// or via opsie-mcp.service `--user <user>`), align Config, State, and Backups with
	// that user's home directory instead of /root.
	acct := strings.TrimSpace(*userName)
	cfgPath := *configPath
	envCopy := *env
	pathsChanged := false
	if os.Geteuid() == 0 && acct != "" && acct != "root" {
		if u, err := osuser.Lookup(acct); err == nil && u.HomeDir != "" {
			envCopy.Paths = app.NewPathsForHome(u.HomeDir, env.Dev)
			pathsChanged = true
			if !explicitConfig {
				cfgPath = envCopy.Paths.ConfigFile()
			}
		}
	}
	if cfgPath != "" && cfgPath != envCopy.Paths.ConfigFile() {
		envCopy.Paths.Config = filepath.Dir(cfgPath)
		pathsChanged = true
	}
	if pathsChanged {
		envCopy.Config, envCopy.ConfigErr = config.Load(cfgPath)
		env = &envCopy
	}

	if *initSecret {
		sec, err := mcp.GenerateSecret()
		if err != nil {
			return err
		}
		if err := config.Set(cfgPath, "mcp.secret", sec); err != nil {
			return err
		}
		addr := env.Config.MCP.Listen
		if addr == "" {
			addr = "127.0.0.1:7337"
		}
		fmt.Fprintf(env.Out, "Saved a new MCP OAuth passphrase to %s ([mcp].secret).\n\n", cfgPath)
		fmt.Fprintf(env.Out, "Passphrase:\n  %s\n\n", sec)
		fmt.Fprintf(env.Out, "Install and start the background service:\n  opsie mcp --install-service\n\n")
		fmt.Fprintf(env.Out, "Point Cloudflare Tunnel or Tailscale Serve at %s,\nthen connect any MCP client to https://<your-domain>/mcp and sign in with the passphrase above.\n", mcp.ListenDisplay(addr))
		return nil
	}

	if *installSvc || *removeSvc {
		return manageMCPService(env, cfgPath, acct, *installSvc)
	}

	if env.ConfigErr != nil {
		return fmt.Errorf("couldn't read %s: %w", cfgPath, env.ConfigErr)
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
		User:   acct,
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
	sec := strings.TrimSpace(env.Config.MCP.Secret)
	return srv.ServeHTTP(ctx, addr, sec)
}

func manageMCPService(env *app.Env, cfgPath, userName string, install bool) error {
	if install && env.Dev {
		return errors.New("development builds don't install systemd services; install a release build of opsie for that")
	}
	if install && env.ConfigErr != nil {
		return fmt.Errorf("couldn't read %s: %w", cfgPath, env.ConfigErr)
	}
	if install && strings.TrimSpace(env.Config.MCP.Secret) == "" {
		return errors.New("no [mcp].secret found in config.toml; run `opsie mcp --init` first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var caller priv.Caller
	if os.Geteuid() == 0 {
		caller = priv.Local{}
	} else {
		c, err := priv.Start(ctx)
		if errors.Is(err, priv.ErrNeedsPassword) && stdinIsTTY() {
			unlock := exec.CommandContext(ctx, "sudo", "-v", "-p", "opsie needs your sudo password to manage "+priv.MCPServiceUnit+": ")
			unlock.Stdin, unlock.Stdout, unlock.Stderr = os.Stdin, env.Out, env.Err
			if uerr := unlock.Run(); uerr == nil {
				c, err = priv.Start(ctx)
			}
		}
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
		fmt.Fprintf(env.Out, "Installed and started %s.\nListening on %s (OAuth 2.1 MCP endpoint: /mcp, configured via %s).\n", priv.MCPServiceUnit, mcp.ListenDisplay(addr), cfgPath)
		return nil
	}
	if err := runner.Run(ctx, "mcp.service-remove", nil, nil); err != nil {
		return err
	}
	fmt.Fprintf(env.Out, "Stopped and removed %s.\n", priv.MCPServiceUnit)
	return nil
}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
