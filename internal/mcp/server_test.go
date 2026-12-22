package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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
	fn      func(op string, args map[string]string) (any, error)
}

func (f *fakeCaller) Alive() bool { return f.alive }

func (f *fakeCaller) Call(_ context.Context, op string, args map[string]string, out any) error {
	if !f.alive {
		return priv.ErrHelperGone
	}
	var v any
	if f.fn != nil {
		var err error
		v, err = f.fn(op, args)
		if err != nil {
			return err
		}
	} else {
		var ok bool
		v, ok = f.answers[op]
		if !ok {
			return nil
		}
		if err, isErr := v.(error); isErr {
			return err
		}
	}
	if out == nil || v == nil {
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
	if n := len(initRes.ServerInfo.Icons); n != 0 {
		t.Errorf("opsie has no pictures, and the server sends %d", n)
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

	sec, err := GenerateSecret()
	if err != nil || len(strings.Split(sec, "-")) != 6 || len(sec) < 25 {
		t.Fatalf("bad secret: %q, %v", sec, err)
	}

	ts := httptest.NewServer(srv.HTTPHandler(sec))
	defer ts.Close()

	// /healthz works without auth.
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz: status=%v err=%v", resp, err)
	}
	resp.Body.Close()

	// /mcp rejects missing, wrong, AND raw static secret as Bearer token.
	for _, hdr := range []string{"", "Bearer wrong", "Bearer " + sec, "Basic abc"} {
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
		if !strings.Contains(resp.Header.Get("WWW-Authenticate"), "oauth-protected-resource") {
			t.Errorf("missing RFC 9728 WWW-Authenticate header: %q", resp.Header.Get("WWW-Authenticate"))
		}
	}

	// 1. OAuth discovery metadata.
	resp, err = http.Get(ts.URL + "/.well-known/oauth-protected-resource")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("protected resource metadata: %v", err)
	}
	resp.Body.Close()

	resp, err = http.Get(ts.URL + "/.well-known/oauth-authorization-server")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("auth server metadata: %v", err)
	}
	var meta map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&meta)
	resp.Body.Close()
	if meta["authorization_endpoint"] != ts.URL+"/oauth/authorize" || meta["token_endpoint"] != ts.URL+"/oauth/token" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}

	// 2. Dynamic Client Registration.
	regBody := `{"client_name":"Test Agent","redirect_uris":["http://127.0.0.1:9999/cb"]}`
	resp, err = http.Post(ts.URL+"/oauth/register", "application/json", strings.NewReader(regBody))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: status=%v err=%v", resp, err)
	}
	var reg struct {
		ClientID string `json:"client_id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&reg)
	resp.Body.Close()
	if reg.ClientID == "" {
		t.Fatal("missing client_id from /oauth/register")
	}

	// 3. PKCE S256 challenge & GET /oauth/authorize consent page.
	verifier := "test-pkce-code-verifier-1234567890abcdef12345678"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authURL := ts.URL + "/oauth/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {reg.ClientID},
		"redirect_uri":          {"http://127.0.0.1:9999/cb"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"xyz"},
	}.Encode()
	resp, err = http.Get(authURL)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET authorize: status=%v err=%v", resp, err)
	}
	htmlBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	m := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindSubmatch(htmlBytes)
	if m == nil {
		t.Fatalf("csrf token missing from consent page")
	}
	csrf := string(m[1])

	// 4. POST /oauth/authorize with correct passphrase -> 302 redirect with code.
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err = noFollow.PostForm(ts.URL+"/oauth/authorize", url.Values{
		"client_id":      {reg.ClientID},
		"redirect_uri":   {"http://127.0.0.1:9999/cb"},
		"code_challenge": {challenge},
		"state":          {"xyz"},
		"csrf":           {csrf},
		"secret":         {sec},
	})
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("POST authorize: status=%v err=%v", resp, err)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	resp.Body.Close()
	code := loc.Query().Get("code")
	if code == "" || loc.Query().Get("state") != "xyz" {
		t.Fatalf("bad redirect location: %v", loc)
	}

	// 5. Exchange code + PKCE verifier at /oauth/token.
	resp, err = http.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {reg.ClientID},
		"redirect_uri":  {"http://127.0.0.1:9999/cb"},
		"code_verifier": {verifier},
	})
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("token exchange: status=%v err=%v", resp, err)
	}
	var tokResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&tokResp)
	resp.Body.Close()
	if tokResp.AccessToken == "" || tokResp.RefreshToken == "" {
		t.Fatalf("missing tokens: %+v", tokResp)
	}

	// 6. Connect real Streamable HTTP MCP client using the OAuth access token.
	authedClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			r2 := r.Clone(r.Context())
			r2.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
			return http.DefaultTransport.RoundTrip(r2)
		}),
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "http-test", Version: "1.0"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: authedClient,
	}, nil)
	if err != nil {
		t.Fatalf("Streamable HTTP connect with OAuth token: %v", err)
	}
	defer session.Close()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil || len(tools.Tools) != 14 {
		t.Fatalf("HTTP ListTools: len=%d err=%v", len(tools.Tools), err)
	}

	// 7. Refresh token flow.
	resp, err = http.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokResp.RefreshToken},
		"client_id":     {reg.ClientID},
	})
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh token: status=%v err=%v", resp, err)
	}
	resp.Body.Close()
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOAuthHardeningAndLiveSecretReload(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[mcp]\nsecret = \"initial-secret-value\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := &app.Env{
		Version: "1.1.4-test",
		Paths:   app.Paths{Config: dir, State: dir, Service: dir, Backups: dir},
		Config:  config.Default(),
	}
	s := New(context.Background(), Options{Env: env, Caller: &fakeCaller{}, Policy: ops.ReadOnly})
	defer s.Close()

	ts := httptest.NewServer(s.HTTPHandler("initial-secret-value"))
	defer ts.Close()

	// 1. CORS OPTIONS preflight returns 204 without auth.
	req, _ := http.NewRequest(http.MethodOptions, ts.URL+"/mcp", nil)
	req.Header.Set("Origin", "https://claude.ai")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS /mcp: status=%v err=%v", resp, err)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://claude.ai" {
		t.Fatalf("CORS Allow-Origin=%q, want https://claude.ai", got)
	}
	resp.Body.Close()

	// 2. X-Forwarded-Host must NOT poison /.well-known/openid-configuration.
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/.well-known/openid-configuration", nil)
	req.Header.Set("X-Forwarded-Host", "evil.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("openid-configuration: status=%v err=%v", resp, err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), "evil.example") {
		t.Fatalf("X-Forwarded-Host poisoned discovery metadata: %s", body)
	}

	// 3. Consent page shows redirect host, a form token is for one request, and 5 failed attempts lock out (429).
	verifier := "valid-pkce-code-verifier-for-hardening-test-123456789"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	fetchCSRF := func() string {
		u := ts.URL + "/oauth/authorize?" + url.Values{
			"response_type":         {"code"},
			"client_id":             {"test-client"},
			"redirect_uri":          {"https://claude.ai/api/mcp/auth_callback"},
			"code_challenge":        {challenge},
			"code_challenge_method": {"S256"},
			"state":                 {"s1"},
		}.Encode()
		r, err := http.Get(u)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("GET authorize: status=%v err=%v", r, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if !strings.Contains(string(b), "https://claude.ai") {
			t.Fatalf("consent page should display redirect host")
		}
		if strings.Contains(string(b), "<img") || strings.Contains(string(b), "<svg") {
			t.Error("the sign-in page has a picture")
		}
		for name, want := range map[string]string{"Content-Security-Policy": "default-src 'none'", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "X-Frame-Options": "DENY"} {
			if got := r.Header.Get(name); !strings.Contains(got, want) {
				t.Errorf("%s is %q", name, got)
			}
		}
		m := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindSubmatch(b)
		if m == nil {
			t.Fatal("missing csrf")
		}
		return string(m[1])
	}

	csrf1 := fetchCSRF()
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	postAuth := func(csrf, secret string) *http.Response {
		r, err := noFollow.PostForm(ts.URL+"/oauth/authorize", url.Values{
			"client_id":      {"test-client"},
			"redirect_uri":   {"https://claude.ai/api/mcp/auth_callback"},
			"code_challenge": {challenge},
			"state":          {"s1"},
			"csrf":           {csrf},
			"secret":         {secret},
		})
		if err != nil {
			t.Fatalf("POST authorize: %v", err)
		}
		return r
	}

	// A form token that was made up, or has been changed, is rejected (400)
	// and doesn't count as an attempt.
	r := postAuth(csrf1, "wrong-1")
	r.Body.Close()
	for _, bad := range []string{"", "made-up", csrf1 + "x", "9" + csrf1} {
		r = postAuth(bad, "initial-secret-value")
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("form token %q: status=%d, want 400", bad, r.StatusCode)
		}
		r.Body.Close()
	}

	// 4 more failed attempts (total 5) -> 6th attempt gets 429 Too Many Requests.
	for i := 0; i < 4; i++ {
		r := postAuth(fetchCSRF(), "wrong")
		r.Body.Close()
	}
	r = postAuth(fetchCSRF(), "initial-secret-value")
	if r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 lockout after 5 failures, got %d", r.StatusCode)
	}
	r.Body.Close()

	// 4. Live secret rotation immediately invalidates old tokens without server restart.
	o := newOAuthServer(s.secretProvider("initial-secret-value"), ops.Policy{})
	tok, err := o.signToken(tokenClaims{Kind: "at", CID: "c1", Exp: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.verifyToken(tok, "at"); err != nil {
		t.Fatalf("token should verify before rotation: %v", err)
	}
	if err := os.WriteFile(cfgPath, []byte("[mcp]\nsecret = \"rotated-secret-value\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := o.verifyToken(tok, "at"); err == nil {
		t.Fatal("old token must be rejected immediately after secret rotation")
	}
}

func TestActionToolsPruneAndAutoremovePassRequiredArgs(t *testing.T) {
	var seenOps []string
	var seenArgs []map[string]string
	fc := &fakeCaller{
		alive: true,
		fn: func(op string, args map[string]string) (any, error) {
			seenOps = append(seenOps, op)
			seenArgs = append(seenArgs, args)
			if op == "disk.cleanable" {
				return priv.Cleanable{Autoremove: []string{"libfoo", "libbar"}}, nil
			}
			return map[string]any{"ok": true}, nil
		},
	}
	dir := t.TempDir()
	env := &app.Env{
		Version: "1.1.4-test",
		Paths:   app.Paths{Config: dir, State: dir, Service: dir, Backups: dir},
		Config:  config.Default(),
	}
	s := New(context.Background(), Options{
		Env:    env,
		Caller: fc,
		Policy: ops.Policy{AllowMutate: true, AllowDestructive: true},
	})
	defer s.Close()

	if _, _, err := s.toolDockerAction(context.Background(), nil, dockerActionArgs{Action: "prune"}); err != nil {
		t.Fatalf("docker prune: %v", err)
	}
	if len(seenArgs) == 0 || seenArgs[0]["mode"] != "safe" {
		t.Fatalf("docker prune args=%v, want mode=safe", seenArgs)
	}

	if _, _, err := s.toolMaintenanceAction(context.Background(), nil, maintenanceActionArgs{Action: "apt_autoremove"}); err != nil {
		t.Fatalf("apt_autoremove: %v", err)
	}
	if len(seenOps) < 3 || seenOps[1] != "disk.cleanable" || seenOps[2] != "apt.autoremove" || seenArgs[2]["expect"] != "libfoo libbar" {
		t.Fatalf("apt_autoremove ops=%v args=%v", seenOps, seenArgs)
	}
}

func TestListenAddrValidationAndUnixSocketServe(t *testing.T) {
	valid := []string{
		"127.0.0.1:7337",
		"[::1]:7337",
		"localhost:7337",
		"172.18.0.1:7337",
		"10.0.0.5:7337",
		"100.64.0.1:7337",
		"unix:/run/opsie-mcp/mcp.sock",
	}
	for _, a := range valid {
		if !IsValidListenAddr(a) {
			t.Errorf("IsValidListenAddr(%q) = false, want true", a)
		}
	}
	invalid := []string{
		"0.0.0.0:7337",
		"[::]:7337",
		"8.8.8.8:7337",
		"unix:relative.sock",
		"unix:/",
		"unix:/tmp/bad path.sock",
		"127.0.0.1",
	}
	for _, a := range invalid {
		if IsValidListenAddr(a) {
			t.Errorf("IsValidListenAddr(%q) = true, want false", a)
		}
	}

	dir := t.TempDir()
	env := &app.Env{
		Version: "test",
		Paths:   app.Paths{Config: dir, State: dir, Service: dir, Backups: dir},
		Config:  config.Default(),
	}
	s := New(context.Background(), Options{Env: env, Caller: &fakeCaller{}, Policy: ops.ReadOnly})
	defer s.Close()

	// Must refuse to overwrite a regular (non-socket) file.
	regFile := filepath.Join(dir, "not-a-socket")
	if err := os.WriteFile(regFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.ServeHTTP(context.Background(), "unix:"+regFile, "test-secret"); err == nil {
		t.Fatal("expected ServeHTTP to refuse overwriting regular file")
	}

	// Serve over a real Unix domain socket and hit /healthz.
	sockPath := filepath.Join(dir, "sub", "mcp.sock")
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.ServeHTTP(ctx, "unix:"+sockPath, "test-secret")
	}()

	// Wait briefly for socket creation.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sockPath)
			},
		},
	}
	resp, err := client.Get("http://unix/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("GET /healthz over unix socket: status=%v err=%v", resp, err)
	}
	resp.Body.Close()

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("ServeHTTP shutdown error: %v", err)
	}
	if _, err := os.Stat(sockPath); !os.IsNotExist(err) {
		t.Errorf("expected socket %s to be removed on shutdown", sockPath)
	}
}

func TestGenerateSecretWordlistAndFormat(t *testing.T) {
	if len(passphraseWords) < 1024 {
		t.Fatalf("wordlist too small: %d", len(passphraseWords))
	}
	seen := make(map[string]bool, len(passphraseWords))
	for _, w := range passphraseWords {
		if len(w) < 4 || len(w) > 8 {
			t.Fatalf("unexpected word length: %q", w)
		}
		for _, r := range w {
			if r < 'a' || r > 'z' {
				t.Fatalf("non-lowercase ASCII word: %q", w)
			}
		}
		if seen[w] {
			t.Fatalf("duplicate word in wordlist: %q", w)
		}
		seen[w] = true
	}
	s1, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	s2, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	if parts := strings.Split(s1, "-"); len(parts) != 6 {
		t.Fatalf("expected 6 words, got %q", s1)
	}
	if s1 == s2 {
		t.Fatalf("two generated secrets collided: %q", s1)
	}
}

// Speeds are of now, and not of the time since someone last asked.
func TestReadingsAreOfNow(t *testing.T) {
	reads := 0
	read := func() { reads++ }
	start := time.Now()
	if !live(context.Background(), time.Time{}, read) || reads != 2 || time.Since(start) < liveGap {
		t.Errorf("asked first: %d readings in %v; want two, %v apart", reads, time.Since(start), liveGap)
	}
	reads = 0
	if !live(context.Background(), time.Now().Add(-3*time.Second), read) || reads != 1 {
		t.Errorf("soon after: %d readings", reads)
	}
	reads = 0
	if live(context.Background(), time.Now(), read) || reads != 0 {
		t.Errorf("right after: %d readings; want the last one", reads)
	}
}
