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
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/daemon"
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
	// last and lastProcs are the last readings, and lastAt and procsAt when.
	last            metrics.Snapshot
	lastProcs       []metrics.Proc
	lastAt, procsAt time.Time
	gatherer        *facts.Gatherer
	spend           daemon.SpendWatch

	mcp *sdk.Server

	// remote is set once agents connect over HTTP: they aren't on the
	// server, so what would hand it over waits for its owner.
	remote    atomic.Bool
	approvals *approvals
	tokenKey  func() string
	passkeyMu sync.Mutex
	addressMu sync.Mutex
	address   string
	addressAt time.Time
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
		approvals: newApprovals(),
	}

	s.mcp = sdk.NewServer(&sdk.Implementation{
		Name:        "opsie",
		Title:       "opsie",
		Description: "Monitor and manage your Linux server — health checklist, metrics, Docker, services, logs, storage, network, tunnels, security, updates, and backups.",
		Version:     env.Version,
		WebsiteURL:  "https://github.com/aloglu/opsie",
	}, &sdk.ServerOptions{
		Instructions: fmt.Sprintf("opsie monitors and manages this Linux server (permission mode: %s). Every mutating action is recorded in opsie's audit log. Over a remote connection, destructive actions and firewall changes wait until the server's owner approves them on their phone: if a result says waiting_for_approval, tell the user, and call the same tool again with the same arguments to get the outcome. If admin_available is false on a response, privileged checks and actions require running opsie mcp with sudo or passwordless sudo for opsie helper.", s.policyModeLabel()),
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
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// UnixSocketPath extracts the filesystem path from a "unix:/path/to.sock" listen
// address. It returns ("", false) if addr is not a valid absolute unix socket spec.
func UnixSocketPath(addr string) (string, bool) {
	raw, ok := strings.CutPrefix(strings.TrimSpace(addr), "unix:")
	if !ok {
		return "", false
	}
	raw = strings.TrimPrefix(raw, "//")
	if raw == "" || !filepath.IsAbs(raw) || strings.ContainsAny(raw, " \t\r\n") {
		return "", false
	}
	cleaned := filepath.Clean(raw)
	if cleaned == "/" || cleaned == "." {
		return "", false
	}
	return cleaned, true
}

// IsValidListenAddr reports whether addr is allowed for opsie mcp --http:
// a Unix domain socket ("unix:/run/opsie-mcp/mcp.sock"), a loopback TCP
// address ("127.0.0.1:7337", "[::1]:7337", "localhost:7337"), or a private /
// CGNAT interface IP:port (e.g. a Docker bridge like "172.18.0.1:7337" or a
// Tailscale IP). Wildcards (0.0.0.0, ::) and public internet IPs are refused.
func IsValidListenAddr(addr string) bool {
	if _, ok := UnixSocketPath(addr); ok {
		return true
	}
	if IsLoopbackAddr(addr) {
		return true
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return false
	}
	return config.PrivateAddr(ip)
}

// ListenDisplay formats a listen address for human display (URL or unix socket).
func ListenDisplay(addr string) string {
	if p, ok := UnixSocketPath(addr); ok {
		return "unix:" + p
	}
	return "http://" + addr
}

// HTTPHandler returns an http.Handler serving MCP Streamable HTTP on /mcp
// protected by OAuth 2.1 (RFC 9728, RFC 8414, RFC 7591, PKCE S256), plus
// a minimal liveness probe on /healthz.
func (s *Server) HTTPHandler() http.Handler {
	mcpHandler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return s.mcp
	}, &sdk.StreamableHTTPOptions{
		Stateless: true,
	})

	oauth := newOAuthServer(func() (Passkeys, error) { return ReadPasskeys(s.env.Paths.State) }, s.policy)
	s.tokenKey = oauth.tokenKey
	oauth.connected = s.tellConnected
	authed := oauth.protect(mcpHandler)
	// The name an app has in its token goes along with what it asks for.
	s.mcp.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if x := req.GetExtra(); x != nil {
				_, tok, _ := strings.Cut(x.Header.Get("Authorization"), " ")
				if c, err := oauth.verifyToken(strings.TrimSpace(tok), "at"); err == nil {
					ctx = context.WithValue(ctx, callerKey{}, c.Name)
				}
			}
			return next(ctx, method, req)
		}
	})
	s.remote.Store(true)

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
	mux.HandleFunc("GET /passkey/{code}", s.handleSetupLink(oauth))
	mux.HandleFunc("POST /passkey", s.handleAddPasskey(oauth))
	mux.HandleFunc("GET /approve/{code}", s.handleApprovePage(oauth))
	mux.HandleFunc("POST /approve", s.handleAnswer(oauth))
	mux.HandleFunc("GET /passkey.js", handleScript)
	mux.Handle("/mcp", authed)
	mux.Handle("/", authed)
	return withCORS(mux)
}

// configNow is the settings as they are, or why they can't be read.
func (s *Server) configNow() (config.Config, error) {
	if s.env == nil || s.env.Paths.Config == "" {
		return config.Default(), nil
	}
	return config.Load(s.env.Paths.ConfigFile())
}

func (s *Server) host() string {
	host, _ := os.Hostname()
	return host
}

func (s *Server) logf(format string, args ...any) {
	if s.log != nil {
		fmt.Fprintf(s.log, format+"\n", args...)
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

// ServeHTTP starts a Streamable HTTP MCP server protected by OAuth 2.1 on a
// loopback TCP address, private interface IP:port, or Unix domain socket
// ("unix:/run/opsie-mcp/mcp.sock"), shutting down cleanly when ctx is cancelled.
func (s *Server) ServeHTTP(ctx context.Context, addr string) error {
	if !IsValidListenAddr(addr) {
		return fmt.Errorf("refusing to listen on %q; use 127.0.0.1:7337, unix:/run/opsie-mcp/mcp.sock, or a private interface IP:port and expose via Cloudflare Tunnel or Tailscale Serve", addr)
	}

	var (
		ln       net.Listener
		err      error
		sockPath string
	)
	if p, isUnix := UnixSocketPath(addr); isUnix {
		sockPath = p
		if err := os.MkdirAll(filepath.Dir(sockPath), 0o755); err != nil {
			return fmt.Errorf("create socket directory: %w", err)
		}
		if info, statErr := os.Lstat(sockPath); statErr == nil {
			if info.Mode()&os.ModeSocket == 0 {
				return fmt.Errorf("%s already exists and is not a socket; refusing to overwrite", sockPath)
			}
			if err := os.Remove(sockPath); err != nil {
				return fmt.Errorf("remove stale socket %s: %w", sockPath, err)
			}
		}
		ln, err = net.Listen("unix", sockPath)
		if err != nil {
			return err
		}
		// Allow non-root tunnel/proxy processes (such as Dockerized cloudflared
		// running as UID 65532) to connect; OAuth 2.1 authenticates every request.
		if err := os.Chmod(sockPath, 0o666); err != nil {
			ln.Close()
			_ = os.Remove(sockPath)
			return err
		}
		defer os.Remove(sockPath)
	} else {
		ln, err = net.Listen("tcp", addr)
		if err != nil {
			return err
		}
	}

	srv := &http.Server{
		Handler:           s.HTTPHandler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if s.log != nil {
		if sockPath != "" {
			fmt.Fprintf(s.log, "opsie mcp listening on unix:%s (%s, OAuth 2.1 enabled)\n", sockPath, s.policyModeLabel())
		} else {
			fmt.Fprintf(s.log, "opsie mcp listening on http://%s/mcp (%s, OAuth 2.1 enabled)\n", ln.Addr().String(), s.policyModeLabel())
		}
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

// Speeds and CPU use are what changed between two readings. liveGap is how far
// those are apart at least, and liveFor how far at most: over longer it would
// be what the server did since someone last asked, and not what it does now.
const (
	liveGap = time.Second
	liveFor = 10 * time.Second
)

// live takes a reading that says how things are now: read is asked again
// after a moment when the last reading is too long ago to go by. It reports
// whether there's a new one.
func live(ctx context.Context, last time.Time, read func()) bool {
	since := time.Since(last)
	if since < liveGap {
		return false
	}
	if since > liveFor {
		read()
		select {
		case <-ctx.Done():
		case <-time.After(liveGap):
		}
	}
	read()
	return true
}

func (s *Server) collectMetrics(ctx context.Context) metrics.Snapshot {
	s.collectorMu.Lock()
	defer s.collectorMu.Unlock()
	if live(ctx, s.lastAt, func() { s.last = s.collector.Collect(ctx) }) {
		s.lastAt = time.Now()
	}
	return s.last
}

func (s *Server) collectProcs(ctx context.Context) []metrics.Proc {
	s.collectorMu.Lock()
	defer s.collectorMu.Unlock()
	if live(ctx, s.procsAt, func() { s.lastProcs = s.procs.Sample() }) {
		s.procsAt = time.Now()
	}
	return slices.Clone(s.lastProcs)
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
