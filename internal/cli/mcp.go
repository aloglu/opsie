package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/ops"
)

func runMCP(env *app.Env, args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(env.Err)
	httpMode := fs.Bool("http", false, "serve MCP over localhost Streamable HTTP instead of stdio (for Cloudflare Tunnel / Tailscale Serve)")
	listen := fs.String("listen", "", "localhost host:port for --http (default from [mcp].listen or 127.0.0.1:7337)")
	token := fs.String("token", "", "bearer token for --http (default from OPSIE_MCP_TOKEN or [mcp].token)")
	initToken := fs.Bool("init-token", false, "generate a bearer token and save it to [mcp].token in config.toml")
	userName := fs.String("user", os.Getenv("SUDO_USER"), "account to inspect when running as root")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *initToken {
		tok, err := mcp.GenerateToken()
		if err != nil {
			return err
		}
		if err := config.Set(env.Paths.ConfigFile(), "mcp.token", tok); err != nil {
			return err
		}
		addr := env.Config.MCP.Listen
		if addr == "" {
			addr = "127.0.0.1:7337"
		}
		fmt.Fprintf(env.Out, "Saved a new MCP bearer token to %s ([mcp].token).\n\n", env.Paths.ConfigFile())
		fmt.Fprintf(env.Out, "Token:\n  %s\n\n", tok)
		fmt.Fprintf(env.Out, "Start the localhost HTTP server:\n  opsie mcp --http\n\n")
		fmt.Fprintf(env.Out, "Then point Cloudflare Tunnel or Tailscale Serve at http://%s/mcp\nand configure your MCP client with:\n  Authorization: Bearer %s\n", addr, tok)
		return nil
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
		Policy: ops.ReadOnly,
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
