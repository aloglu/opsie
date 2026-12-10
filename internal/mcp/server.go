// Package mcp exposes opsie's server monitoring and diagnostics over the
// Model Context Protocol (MCP), supporting both stdio (local / SSH) and
// localhost-only Streamable HTTP with OAuth 2.1 authentication (for
// Cloudflare Tunnel or Tailscale Serve).
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/user"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
)

// Options configures an MCP Server.
type Options struct {
	Env    *app.Env
	User   string
	Caller priv.Caller
	Policy ops.Policy
	Log    io.Writer
}

// Server holds opsie's MCP server and its instance-scoped collectors.
type Server struct {
	env    *app.Env
	user   string
	policy ops.Policy
	log    io.Writer

	admin    priv.Caller
	adminErr error
	ownAdmin bool
	runner   ops.Runner

	collectorMu sync.Mutex
	collector   *metrics.Collector
	procs       *metrics.ProcSampler
	gatherer    *facts.Gatherer

	mcp *sdk.Server
}

// New creates an MCP Server, initializing collectors and (unless Caller is
// provided) attempting to connect to the privileged helper.
func New(ctx context.Context, opt Options) *Server {
	env := opt.Env
	if env == nil {
		env = &app.Env{
			Version: "dev",
			Paths:   app.NewPaths(true),
			Config:  config.Default(),
		}
	}
	acct := opt.User
	if acct == "" {
		if u := os.Getenv("SUDO_USER"); u != "" {
			acct = u
		} else if cur, err := user.Current(); err == nil {
			acct = cur.Username
		}
	}

	caller := opt.Caller
	var adminErr error
	ownAdmin := false
	if caller == nil {
		if os.Geteuid() == 0 {
			caller = priv.Local{}
		} else {
			startCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			c, err := priv.Start(startCtx)
			cancel()
			if err == nil {
				caller = c
				ownAdmin = true
			} else {
				adminErr = err
			}
		}
	}

	s := &Server{
		env:       env,
		user:      acct,
		policy:    opt.Policy,
		log:       opt.Log,
		admin:     caller,
		adminErr:  adminErr,
		ownAdmin:  ownAdmin,
		runner:    ops.Runner{Caller: caller, AuditLog: env.Paths.AuditLog(), Policy: opt.Policy},
		collector: metrics.NewCollector(),
		procs:     metrics.NewProcSampler(),
		gatherer:  facts.NewGatherer(),
	}

	// Prime rate-based collectors once so the first tool call has a baseline.
	primeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	s.collector.Collect(primeCtx)
	s.procs.Sample()
	cancel()

	s.mcp = sdk.NewServer(&sdk.Implementation{
		Name:        "opsie",
		Title:       "opsie",
		Description: "Monitor and manage your Linux server — health checklist, metrics, Docker, services, logs, storage, network, tunnels, security, updates, and backups.",
		Version:     env.Version,
		WebsiteURL:  "https://github.com/aloglu/opsie",
		Icons:       serverIcons(),
	}, &sdk.ServerOptions{
		Instructions: fmt.Sprintf("opsie monitors and manages this Linux server (permission mode: %s). Every mutating action is recorded in opsie's audit log. If admin_available is false on a response, privileged checks and actions require running opsie mcp with sudo or passwordless sudo for opsie helper.", s.policyModeLabel()),
	})
	s.registerReadTools()
	s.registerActionTools()
	return s
}

// Close releases resources owned by Server (such as a sudo helper it started).
func (s *Server) Close() {
	if s.ownAdmin {
		if c, ok := s.admin.(*priv.Client); ok {
			c.Close()
		}
	}
}

// MCPServer returns the underlying SDK server (useful for in-memory testing).
func (s *Server) MCPServer() *sdk.Server { return s.mcp }

// RunStdio serves MCP over stdin/stdout until ctx is cancelled or EOF.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.mcp.Run(ctx, &sdk.StdioTransport{})
}

// IsLoopbackAddr reports whether addr ("host:port") binds strictly to loopback.
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// HTTPHandler returns an http.Handler serving MCP Streamable HTTP on /mcp
// protected by OAuth 2.1 (RFC 9728, RFC 8414, RFC 7591, PKCE S256), plus
// a minimal liveness probe on /healthz.
func (s *Server) HTTPHandler(secret string) http.Handler {
	mcpHandler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return s.mcp
	}, &sdk.StreamableHTTPOptions{
		Stateless: true,
	})

	oauth := newOAuthServer(s.secretProvider(secret), s.policyModeLabel())
	authed := oauth.protect(mcpHandler)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}` + "\n"))
	})
	mux.HandleFunc("/.well-known/oauth-protected-resource", oauth.handleProtectedResource)
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", oauth.handleProtectedResource)
	mux.HandleFunc("/.well-known/oauth-authorization-server", oauth.handleAuthServerMetadata)
	mux.HandleFunc("/.well-known/openid-configuration", oauth.handleAuthServerMetadata)
	mux.HandleFunc("/oauth/register", oauth.handleRegister)
	mux.HandleFunc("/oauth/authorize", oauth.handleAuthorize)
	mux.HandleFunc("/oauth/token", oauth.handleToken)
	mux.Handle("/mcp", authed)
	mux.Handle("/", authed)
	return withCORS(mux)
}

func (s *Server) secretProvider(fallback string) func() string {
	return func() string {
		if s.env != nil && s.env.Paths.Config != "" {
			cfgPath := s.env.Paths.ConfigFile()
			if _, err := os.Stat(cfgPath); err == nil {
				if cfg, err := config.Load(cfgPath); err == nil {
					return strings.TrimSpace(cfg.MCP.Secret)
				}
			}
		}
		return strings.TrimSpace(fallback)
	}
}

func (s *Server) userHome() string {
	if s.user != "" {
		if u, err := user.Lookup(s.user); err == nil && u.HomeDir != "" {
			return u.HomeDir
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

// ServeHTTP starts a localhost-only Streamable HTTP MCP server protected by
// OAuth 2.1, shutting down cleanly when ctx is cancelled.
func (s *Server) ServeHTTP(ctx context.Context, addr, secret string) error {
	if !IsLoopbackAddr(addr) {
		return fmt.Errorf("refusing to listen on non-loopback address %q; bind to 127.0.0.1 or [::1] and expose via Cloudflare Tunnel or Tailscale Serve", addr)
	}
	if strings.TrimSpace(secret) == "" {
		return errors.New("HTTP mode requires an OAuth passphrase; run `opsie mcp --init` or generate one in Settings -> MCP server")
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           s.HTTPHandler(secret),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if s.log != nil {
		fmt.Fprintf(s.log, "opsie mcp listening on http://%s/mcp (%s, OAuth 2.1 enabled)\n", ln.Addr().String(), s.policyModeLabel())
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func (s *Server) currentConfig() config.Config {
	if s.env == nil || s.env.Paths.Config == "" {
		return config.Default()
	}
	cfg, _ := config.Load(s.env.Paths.ConfigFile())
	return cfg
}

func (s *Server) collectMetrics(ctx context.Context) metrics.Snapshot {
	s.collectorMu.Lock()
	defer s.collectorMu.Unlock()
	return s.collector.Collect(ctx)
}

func (s *Server) collectProcs() []metrics.Proc {
	s.collectorMu.Lock()
	defer s.collectorMu.Unlock()
	return s.procs.Sample()
}

func (s *Server) adminAvailable() bool {
	return s.admin != nil && s.admin.Alive()
}

func (s *Server) callRead(ctx context.Context, op string, args map[string]string, out any) error {
	if !s.adminAvailable() {
		if s.adminErr != nil {
			return fmt.Errorf("admin access unavailable: %w", s.adminErr)
		}
		return errors.New("admin access unavailable")
	}
	return s.runner.Run(ctx, op, args, out)
}

func jsonResult(v any) (*sdk.CallToolResult, any, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return &sdk.CallToolResult{
		Content: []sdk.Content{
			&sdk.TextContent{Text: string(data)},
		},
	}, nil, nil
}
