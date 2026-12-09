package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
)

type fakeCaller struct {
	alive   bool
	answers map[string]any
}

func (f *fakeCaller) Alive() bool { return f.alive }

func (f *fakeCaller) Call(_ context.Context, op string, _ map[string]string, out any) error {
	if !f.alive {
		return priv.ErrHelperGone
	}
	v, ok := f.answers[op]
	if !ok {
		return nil
	}
	if err, isErr := v.(error); isErr {
		return err
	}
	if out == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func testEnv(t *testing.T) *app.Env {
	t.Helper()
	dir := t.TempDir()
	return &app.Env{
		Version: "test",
		Dev:     true,
		Paths: app.Paths{
			Config:  filepath.Join(dir, "config"),
			State:   filepath.Join(dir, "state"),
			Service: filepath.Join(dir, "service"),
			Backups: filepath.Join(dir, "backups"),
		},
		Config: config.Default(),
	}
}

func connectInMemory(t *testing.T, srv *Server) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := sdk.NewInMemoryTransports()
	if _, err := srv.MCPServer().Connect(ctx, st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestListToolsAreAllReadOnly(t *testing.T) {
	srv := New(context.Background(), Options{
		Env:    testEnv(t),
		Caller: &fakeCaller{alive: true},
		Policy: ops.ReadOnly,
	})
	defer srv.Close()

	session := connectInMemory(t, srv)
	initRes := session.InitializeResult()
	if initRes == nil || initRes.ServerInfo == nil {
		t.Fatal("missing InitializeResult.ServerInfo")
	}
	if initRes.ServerInfo.WebsiteURL != "https://github.com/aloglu/opsie" || initRes.ServerInfo.Description == "" {
		t.Errorf("unexpected server metadata: %+v", initRes.ServerInfo)
	}
	if len(initRes.ServerInfo.Icons) != 2 {
		t.Fatalf("expected 2 server icons (dark + light), got %d", len(initRes.ServerInfo.Icons))
	}
	for _, ic := range initRes.ServerInfo.Icons {
		if !strings.HasPrefix(ic.Source, "data:image/svg+xml;base64,") || ic.MIMEType != "image/svg+xml" {
			t.Errorf("bad icon: %+v", ic)
		}
	}
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(res.Tools) != 14 {
		t.Fatalf("expected 14 tools, got %d", len(res.Tools))
	}
	for _, tool := range res.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("tool %q missing ReadOnlyHint=true", tool.Name)
		}
	}
}

func TestToolsWithFakeAdminAndAuditLog(t *testing.T) {
	env := testEnv(t)
	_ = audit.Log(env.Paths.AuditLog(), audit.Entry{
		Action: "docker.restart",
		Args:   map[string]string{"container": "web"},
		Result: "ok",
	})

	fc := &fakeCaller{
		alive: true,
		answers: map[string]any{
			"docker.list": []priv.Container{{Name: "web", Image: "nginx:latest", State: "running"}},
			"docker.logs": "2026-12-09T12:00:00Z started web\n",
			"sshd.config": map[string]string{"passwordauthentication": "no"},
			"apt.status":  priv.AptState{Packages: []priv.Package{{Name: "openssl", Security: true}}},
		},
	}
	srv := New(context.Background(), Options{Env: env, Caller: fc, Policy: ops.ReadOnly})
	defer srv.Close()
	session := connectInMemory(t, srv)

	// audit_log
	res, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "audit_log"})
	if err != nil || res.IsError {
		t.Fatalf("audit_log failed: err=%v res=%+v", err, res)
	}
	txt := res.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(txt, "Restarted web") {
		t.Errorf("expected audit description in output, got: %s", txt)
	}

	// docker_status
	res, err = session.CallTool(context.Background(), &sdk.CallToolParams{Name: "docker_status"})
	if err != nil || res.IsError {
		t.Fatalf("docker_status failed: err=%v res=%+v", err, res)
	}
	txt = res.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(txt, `"web"`) {
		t.Errorf("expected container web in docker_status, got: %s", txt)
	}

	// docker_logs
	res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "docker_logs",
		Arguments: map[string]any{"container": "web", "tail": 50},
	})
	if err != nil || res.IsError {
		t.Fatalf("docker_logs failed: err=%v res=%+v", err, res)
	}
	txt = res.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(txt, "started web") {
		t.Errorf("expected log content, got: %s", txt)
	}

	// security_status
	res, err = session.CallTool(context.Background(), &sdk.CallToolParams{Name: "security_status"})
	if err != nil || res.IsError {
		t.Fatalf("security_status failed: err=%v res=%+v", err, res)
	}
	txt = res.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(txt, `"passwordauthentication": "no"`) {
		t.Errorf("expected sshd config, got: %s", txt)
	}
}

func TestDegradesGracefullyWithoutAdmin(t *testing.T) {
	srv := New(context.Background(), Options{
		Env:    testEnv(t),
		Caller: &fakeCaller{alive: false},
		Policy: ops.ReadOnly,
	})
	defer srv.Close()
	session := connectInMemory(t, srv)

	res, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "server_overview"})
	if err != nil || res.IsError {
		t.Fatalf("server_overview failed without admin: err=%v res=%+v", err, res)
	}
	txt := res.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(txt, `"admin_available": false`) {
		t.Errorf("expected admin_available=false, got: %s", txt)
	}

	// Privileged-only tool returns clean tool error.
	res, err = session.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "docker_logs",
		Arguments: map[string]any{"container": "web"},
	})
	if err != nil {
		t.Fatalf("unexpected transport error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError=true when admin is unavailable")
	}
}

func TestLoopbackAndHTTPAuth(t *testing.T) {
	for _, good := range []string{"127.0.0.1:7337", "[::1]:7337", "localhost:7337"} {
		if !IsLoopbackAddr(good) {
			t.Errorf("expected %q to be loopback", good)
		}
	}
	for _, bad := range []string{"0.0.0.0:7337", ":7337", "192.168.1.5:7337", "example.com:7337", "not-an-addr"} {
		if IsLoopbackAddr(bad) {
			t.Errorf("expected %q to be rejected as non-loopback", bad)
		}
	}

	srv := New(context.Background(), Options{
		Env:    testEnv(t),
		Caller: &fakeCaller{alive: true},
		Policy: ops.ReadOnly,
	})
	defer srv.Close()

	if err := srv.ServeHTTP(context.Background(), "0.0.0.0:7337", "tok"); err == nil {
		t.Fatal("expected non-loopback ServeHTTP to fail")
	}
	if err := srv.ServeHTTP(context.Background(), "127.0.0.1:7337", ""); err == nil {
		t.Fatal("expected empty token ServeHTTP to fail")
	}

	tok, err := GenerateToken()
	if err != nil || !strings.HasPrefix(tok, "opsie_") || len(tok) < 40 {
		t.Fatalf("bad token: %q, %v", tok, err)
	}

	ts := httptest.NewServer(srv.HTTPHandler(tok))
	defer ts.Close()

	// /healthz works without auth.
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz: status=%v err=%v", resp, err)
	}
	resp.Body.Close()

	// /mcp rejects missing or wrong bearer token.
	for _, hdr := range []string{"", "Bearer wrong", "Basic abc"} {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{}`))
		if hdr != "" {
			req.Header.Set("Authorization", hdr)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("auth %q: expected 401, got %d", hdr, resp.StatusCode)
		}
	}

	// End-to-end Streamable HTTP MCP client with valid Bearer token.
	authedClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			r2 := r.Clone(r.Context())
			r2.Header.Set("Authorization", "Bearer "+tok)
			return http.DefaultTransport.RoundTrip(r2)
		}),
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "http-test", Version: "1.0"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: authedClient,
	}, nil)
	if err != nil {
		t.Fatalf("Streamable HTTP connect: %v", err)
	}
	defer session.Close()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil || len(tools.Tools) != 14 {
		t.Fatalf("HTTP ListTools: len=%d err=%v", len(tools.Tools), err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
