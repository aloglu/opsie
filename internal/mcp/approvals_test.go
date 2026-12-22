package mcp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
)

const testOrigin = "https://mcp.example.com"

// remote is opsie as agents elsewhere have it: over HTTP, with a phone that
// gets its messages.
type remote struct {
	t    *testing.T
	s    *Server
	http *httptest.Server
	mu   sync.Mutex
	did  []string
	sent []notify.Message
	// fail is what sending ends in.
	fail error
	// logs is what every log has.
	logs string
}

func newRemote(t *testing.T, settings string) *remote {
	t.Helper()
	env := testEnv(t)
	r := &remote{t: t}
	r.settings(env.Paths.Config, settings)
	r.s = New(context.Background(), Options{Env: env, User: "sam", Policy: ops.AllowAll, Caller: &fakeCaller{alive: true, fn: func(op string, args map[string]string) (any, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if access, _ := priv.OpAccess(op); access != priv.AccessRead {
			r.did = append(r.did, op)
		}
		if op == "docker.logs" || op == "unit.logs" {
			return r.logs, nil
		}
		if op == "tunnel.status" {
			return []priv.Tunnel{}, nil
		}
		return nil, nil
	}}})
	r.s.approvals.wait = 20 * time.Millisecond
	r.s.approvals.send = func(_ context.Context, _ string, _ config.Notify, m notify.Message) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fail == nil {
			r.sent = append(r.sent, m)
		}
		return r.fail
	}
	r.http = httptest.NewServer(r.s.HTTPHandler())
	t.Cleanup(func() { r.http.Close(); r.s.Close() })
	return r
}

func (r *remote) settings(dir, more string) {
	r.t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		r.t.Fatal(err)
	}
	text := "[notify]\nntfy_url = \"https://ntfy.example.com/x\"\n[mcp]\npublic_url = \"" + testOrigin + "\"\n" + more
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *remote) done() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.did...)
}

func (r *remote) messages() []notify.Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]notify.Message{}, r.sent...)
}

// call asks for an action as an app called Claude, and returns what it's told.
func (r *remote) call(op string, args map[string]string) (map[string]any, error) {
	res, _, err := r.s.callAction(context.WithValue(context.Background(), callerKey{}, "Claude"), op, args)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(res.Content[0].(*sdk.TextContent).Text), &out)
	return out, nil
}

func (r *remote) post(path string, v url.Values) (int, string) {
	r.t.Helper()
	resp, err := http.PostForm(r.http.URL+path, v)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func (r *remote) get(path string) (int, string) {
	r.t.Helper()
	resp, err := http.Get(r.http.URL + path)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// press presses a button of the last message that has one, as ntfy does. The
// result of what was asked before can come after it.
func (r *remote) press(label string) (int, string) {
	r.t.Helper()
	list := r.messages()
	for _, m := range slices.Backward(list) {
		for _, b := range m.Buttons {
			if b.Label == label {
				v, _ := url.ParseQuery(b.Post)
				return r.post(strings.TrimPrefix(b.URL, testOrigin), v)
			}
		}
	}
	r.t.Fatalf("no %s in %+v", label, list)
	return 0, ""
}

func (r *remote) eventually(what string, ok func() bool) {
	r.t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.t.Fatal("never: " + what)
}

// Every way there is to do what's asked about: what's destructive, the
// firewall, and what comes to the same.
func TestWhatNeedsApproval(t *testing.T) {
	for _, op := range priv.ListOps() {
		want := op.Access == priv.AccessDestructive || strings.HasPrefix(op.Name, "ufw.")
		if got := needsApproval(op.Name, map[string]string{"unit": "nginx.service"}); got != want {
			t.Errorf("%s: %v", op.Name, got)
		}
	}
	for _, c := range []struct {
		op, unit string
		want     bool
	}{
		{"unit.stop", "ufw.service", true}, {"unit.disable", "nftables.service", true}, {"unit.stop", "fail2ban.service", true},
		{"unit.stop", "opsie.service", true}, {"unit.restart", "opsie.service", false}, {"unit.start", "firewalld.service", true},
		{"unit.start", "debug-shell.service", true}, {"unit.restart", "debug-shell.service", true}, {"unit.enable", "debug-shell.service", true},
		{"unit.restart", "opsie-mcp.service", true}, {"unit.stop", "opsie-mcp.service", true}, {"unit.stop", "crowdsec-firewall-bouncer.service", true},
		{"unit.stop", "debug-shell.service", false}, {"unit.restart", "ufw.service", false}, {"unit.stop", "nginx.service", false},
	} {
		if got := needsApproval(c.op, map[string]string{"unit": c.unit}); got != c.want {
			t.Errorf("%s %s: %v", c.op, c.unit, got)
		}
	}
	if !needsApproval("something.new", nil) {
		t.Error("what isn't known is let through")
	}
}

// Whatever a tool can ask for that needs approval is said in words, and none
// of it is done by asking.
func TestEveryApprovalSaysWhatItIs(t *testing.T) {
	for _, op := range priv.ListOps() {
		switch op.Name {
		case "proc.signal", "service.remove", "mcp.service-remove", "ufw.install":
			continue // no tool has them
		}
		args := map[string]string{"unit": "ufw.service", "container": "web", "project": "blog", "file": "/b/blog-20261201-030000.tar.gz", "at": "04:00", "user": "sam", "port": "443", "ip": "1.2.3.4", "rule": "22 ALLOW IN Anywhere", "session": "4", "fingerprint": "SHA256:x", "value": "yes", "enabled": "yes"}
		if !needsApproval(op.Name, args) {
			continue
		}
		what, lines := wants(op.Name, args)
		if strings.Contains(what, ".") || strings.HasPrefix(what, "do ") || len(lines) == 0 {
			t.Errorf("%s: %q %q", op.Name, what, lines)
		}
	}
	_, lines := wants("ssh.key-add", map[string]string{"user": "sam", "key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ0n2l2o3k4j5h6g7f8d9s0a1q2w3e4r5t6y7u8i9o0p \x1b[31mred\u202e"})
	if s := strings.Join(lines, "|"); strings.ContainsAny(s, "\x1b\u202e") {
		t.Errorf("a name can change how it's shown: %q", s)
	}
}

func TestApprovedIsDoneOnce(t *testing.T) {
	r := newRemote(t, "")
	args := map[string]string{"file": "/b/blog-20261201-030000.tar.gz"}
	out, err := r.call("backup.delete", args)
	if err != nil || out["status"] != "waiting_for_approval" || out["ok"] != false || out["asked_to"] != "delete a backup" {
		t.Fatalf("%v %v", out, err)
	}
	// Asking again doesn't ask the owner again.
	if _, err := r.call("backup.delete", args); err != nil || len(r.messages()) != 1 || len(r.done()) != 0 {
		t.Fatalf("%v, %d messages, did %v", err, len(r.messages()), r.done())
	}
	m := r.messages()[0]
	if m.Title != "Claude wants to delete a backup" || m.Lines[0] != "blog-20261201-030000.tar.gz" || m.Level != notify.LevelCrit || !strings.HasPrefix(m.Link, testOrigin+"/approve/") {
		t.Errorf("%+v", m)
	}
	// The agent isn't told the code.
	code := strings.TrimPrefix(m.Link, testOrigin+"/approve/")
	if text, _ := json.Marshal(out); strings.Contains(string(text), code) {
		t.Error("the agent has the code")
	}
	// Looking at the page does nothing.
	if status, body := r.get("/approve/" + code); status != 200 || !strings.Contains(body, "Claude wants to delete a backup") || !strings.Contains(body, "blog-20261201") || strings.Contains(body, "<script") || len(r.done()) != 0 {
		t.Fatalf("%d, did %v: %s", status, r.done(), body)
	}
	if status, _ := r.post("/approve", url.Values{"code": {code + "x"}, "do": {"approve"}}); status != http.StatusGone {
		t.Errorf("another code: %d", status)
	}
	if status, _ := r.post("/approve", url.Values{"code": {code}, "do": {"maybe"}}); status != http.StatusBadRequest {
		t.Errorf("another answer: %d", status)
	}
	if status, body := r.press("Approve"); status != 200 || !strings.Contains(body, "Approved") {
		t.Fatalf("%d %s", status, body)
	}
	if got := r.done(); len(got) != 1 || got[0] != "backup.delete" {
		t.Fatalf("did %v", got)
	}
	for _, do := range []string{"approve", "deny"} {
		if status, _ := r.post("/approve", url.Values{"code": {code}, "do": {do}}); status != http.StatusGone {
			t.Errorf("%s again: %d", do, status)
		}
	}
	r.eventually("the result is sent", func() bool { return len(r.messages()) == 2 })
	if m2 := r.messages()[1]; m2.Thread != m.Thread || m2.Level != notify.LevelOK || len(m2.Buttons) != 0 {
		t.Errorf("%+v", m2)
	}
	if out, err = r.call("backup.delete", args); err != nil || out["ok"] != true || len(r.done()) != 1 {
		t.Fatalf("%v %v", out, err)
	}
	if e := audit.Read(r.s.env.Paths.AuditLog(), 5); len(e) != 1 || e[0].Result != "ok" || e[0].By != "agent:Claude" {
		t.Errorf("%+v", e)
	}
	// It has its result: the same again is a new question.
	if out, _ = r.call("backup.delete", args); out["status"] != "waiting_for_approval" || len(r.messages()) != 3 || len(r.done()) != 1 {
		t.Errorf("%v", out)
	}
}

func TestDeniedStaysDenied(t *testing.T) {
	r := newRemote(t, "")
	_, _ = r.call("system.reboot", nil)
	if status, body := r.press("Deny"); status != 200 || !strings.Contains(body, "Denied") {
		t.Fatalf("%d %s", status, body)
	}
	for range 3 {
		if _, err := r.call("system.reboot", nil); !errors.Is(err, errDenied) {
			t.Fatal(err)
		}
	}
	if len(r.done()) != 0 || len(r.messages()) != 1 {
		t.Errorf("did %v, asked %d times", r.done(), len(r.messages()))
	}
	if e := audit.Read(r.s.env.Paths.AuditLog(), 5); len(e) != 1 || e[0].Result != "failed" || e[0].Error != "you denied it" {
		t.Errorf("%+v", e)
	}
}

func TestTheTimeToAnswerEnds(t *testing.T) {
	r := newRemote(t, "")
	_, _ = r.call("system.reboot", nil)
	a := r.s.approvals
	a.mu.Lock()
	for _, q := range a.list {
		q.until = time.Now().Add(-time.Second)
	}
	a.mu.Unlock()
	if status, _ := r.press("Approve"); status != http.StatusGone || len(r.done()) != 0 {
		t.Errorf("%d, did %v", status, r.done())
	}
}

// Disconnecting every app ends what they asked for too.
func TestDisconnectingEndsWhatWaits(t *testing.T) {
	r := newRemote(t, "")
	r.add("phone")
	_, _ = r.call("system.reboot", nil)
	if err := DisconnectApps(r.s.env.Paths.State); err != nil {
		t.Fatal(err)
	}
	if status, _ := r.press("Approve"); status != http.StatusGone || len(r.done()) != 0 {
		t.Errorf("%d, did %v", status, r.done())
	}
}

// Without a way to ask, nothing is done.
func TestNoWayToAskIsNo(t *testing.T) {
	for name, spoil := range map[string]func(r *remote){
		"no channel": func(r *remote) { _ = config.Set(r.s.env.Paths.ConfigFile(), "notify.ntfy_url", nil) },
		"no address": func(r *remote) { _ = config.Set(r.s.env.Paths.ConfigFile(), "mcp.public_url", nil) },
		"ntfy down":  func(r *remote) { r.fail = errors.New("refused") },
		"settings":   func(r *remote) { _ = os.WriteFile(r.s.env.Paths.ConfigFile(), []byte("[mcp"), 0o600) },
		"no passkey": func(r *remote) { _ = config.Set(r.s.env.Paths.ConfigFile(), "mcp.confirm_approvals", true) },
	} {
		r := newRemote(t, "")
		spoil(r)
		if _, err := r.call("system.reboot", nil); err == nil || !strings.Contains(err.Error(), "Nothing was done") || len(r.done()) != 0 {
			t.Errorf("%s: %v, did %v", name, err, r.done())
		}
	}
}

func TestNotTooManyAreAsked(t *testing.T) {
	r := newRemote(t, "")
	for _, at := range []string{"01:00", "02:00", "03:00"} {
		if _, err := r.call("system.reboot-at", map[string]string{"at": at}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.call("system.reboot-at", map[string]string{"at": "04:00"}); err == nil || len(r.messages()) != waitingMost {
		t.Errorf("%v, %d messages", err, len(r.messages()))
	}
	a := r.s.approvals
	a.mu.Lock()
	a.list = map[string]*asking{}
	for a.asked.take("", askMost, time.Hour, time.Now()) {
	}
	a.mu.Unlock()
	if _, err := r.call("system.reboot", nil); err == nil || len(r.messages()) != waitingMost {
		t.Errorf("%v, %d messages", err, len(r.messages()))
	}
}

// Routine things go on without asking, and so does everything where the agent
// is on the server itself.
func TestTheRestDoesntAsk(t *testing.T) {
	r := newRemote(t, "")
	if out, err := r.call("docker.restart", map[string]string{"container": "web"}); err != nil || out["ok"] != true {
		t.Errorf("%v %v", out, err)
	}
	local := New(context.Background(), Options{Env: testEnv(t), Policy: ops.AllowAll, Caller: &fakeCaller{alive: true}})
	defer local.Close()
	if _, _, err := local.callAction(context.Background(), "system.reboot", nil); err != nil {
		t.Error(err)
	}
	// What the settings don't allow isn't asked about either.
	r.s.policy = ops.Policy{AllowMutate: true}
	if _, err := r.call("system.reboot", nil); !errors.Is(err, ops.ErrDenied) || len(r.messages()) != 0 {
		t.Error(err)
	}
}

func TestPublicAddress(t *testing.T) {
	routes := []priv.Tunnel{{Running: true, Routes: []priv.Route{{Host: "blog.example.com", Service: "http://blog:80"},
		{Host: "mcp.example.com", Service: "unix:/run/opsie-mcp/mcp.sock"}, {Host: "tcp.example.com", Service: "http://localhost:7337"}}}}
	for _, c := range []struct{ set, listen, want string }{
		{"", "unix:/run/opsie-mcp/mcp.sock", testOrigin}, {"", "127.0.0.1:7337", "https://tcp.example.com"}, {"", "127.0.0.1:9", ""},
		{"https://own.example.com/", "127.0.0.1:7337", "https://own.example.com"}, {"http://own.example.com", "127.0.0.1:7337", ""},
	} {
		if got := PublicAddress(config.MCP{PublicURL: c.set, Listen: c.listen}, routes); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if got := PublicAddress(config.MCP{Listen: "unix:/run/opsie-mcp/mcp.sock"}, []priv.Tunnel{{Routes: routes[0].Routes}}); got != "" {
		t.Errorf("a tunnel that's off: %q", got)
	}
}

// --- passkeys ---

// device is what keeps a passkey: a phone, or a password manager.
type device struct {
	key    *ecdsa.PrivateKey
	id     []byte
	user   []byte
	origin string
	// unverified is a device that didn't check who's using it.
	unverified bool
}

func newDevice(t *testing.T) *device {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	d := &device{key: key, id: make([]byte, 16), origin: testOrigin}
	_, _ = rand.Read(d.id)
	return d
}

func raw64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (d *device) data(kind, challenge string, made []byte) (client, auth []byte) {
	client, _ = json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": d.origin, "crossOrigin": false})
	rp := sha256.Sum256([]byte("mcp.example.com"))
	flags := byte(0x1d) // here, verified, and kept in more than one place
	if d.unverified {
		flags &^= 0x04
	}
	if made != nil {
		flags |= 0x40
	}
	auth = append(rp[:], flags)
	auth = binary.BigEndian.AppendUint32(auth, 0)
	return client, append(auth, made...)
}

// ask is what a page asks the browser for.
func ask(t *testing.T, page string) map[string]any {
	t.Helper()
	m := regexp.MustCompile(`data-ask="([^"]+)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("the page asks for no passkey: %s", page)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &out); err != nil {
		t.Fatal(err)
	}
	// Browsers take a missing one, and refuse a null.
	for name, v := range out {
		if v == nil {
			t.Fatalf("the browser is given null for %s", name)
		}
	}
	return out
}

func (d *device) create(t *testing.T, page string) string {
	a := ask(t, page)
	d.user, _ = base64.RawURLEncoding.DecodeString(a["user"].(map[string]any)["id"].(string))
	pub, err := d.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	cose, err := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: pub[1:33], -3: pub[33:]})
	if err != nil {
		t.Fatal(err)
	}
	made := append(make([]byte, 16), 0, byte(len(d.id)))
	client, auth := d.data("webauthn.create", a["challenge"].(string), append(append(made, d.id...), cose...))
	att, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": auth})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]any{"id": raw64(d.id), "rawId": raw64(d.id), "type": "public-key", "clientExtensionResults": map[string]any{},
		"response": map[string]any{"clientDataJSON": raw64(client), "attestationObject": raw64(att), "transports": []string{"internal"}}})
	return string(out)
}

func (d *device) sign(t *testing.T, page string) string {
	client, auth := d.data("webauthn.get", ask(t, page)["challenge"].(string), nil)
	sum := sha256.Sum256(client)
	all := sha256.Sum256(append(bytes.Clone(auth), sum[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, d.key, all[:])
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]any{"id": raw64(d.id), "rawId": raw64(d.id), "type": "public-key", "clientExtensionResults": map[string]any{},
		"response": map[string]any{"clientDataJSON": raw64(client), "authenticatorData": raw64(auth), "signature": raw64(sig), "userHandle": raw64(d.user)}})
	return string(out)
}

func field(t *testing.T, page, name string) string {
	t.Helper()
	m := regexp.MustCompile(`name="` + name + `" value="([^"]*)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("no %s in %s", name, page)
	}
	return html.UnescapeString(m[1])
}

// add adds a passkey as the dashboard's link does.
func (r *remote) add(name string) *device {
	r.t.Helper()
	link, err := NewPasskeyLink(r.s.env.Paths.State, testOrigin)
	if err != nil {
		r.t.Fatal(err)
	}
	path := strings.TrimPrefix(link, testOrigin)
	status, page := r.get(path)
	if status != 200 {
		r.t.Fatalf("%d %s", status, page)
	}
	d := newDevice(r.t)
	form := url.Values{"code": {field(r.t, page, "code")}, "token": {field(r.t, page, "token")}, "name": {name}, "credential": {d.create(r.t, page)}}
	if status, body := r.post("/passkey", form); status != 200 || !strings.Contains(body, "The passkey works") {
		r.t.Fatalf("%d %s", status, body)
	}
	if status, _ := r.get(path); status != http.StatusGone {
		r.t.Errorf("the link works twice: %d", status)
	}
	if status, _ := r.post("/passkey", form); status != http.StatusGone {
		r.t.Errorf("the form works twice: %d", status)
	}
	return d
}

// connect goes through connecting an app, up to the code it gets.
func (r *remote) connect(with func(page string) url.Values) (status int, code string) {
	r.t.Helper()
	q := url.Values{"response_type": {"code"}, "client_id": {"app"}, "redirect_uri": {"https://app.example.com/cb"}, "code_challenge": {raw64(sum256("v" + strings.Repeat("x", 50)))}, "code_challenge_method": {"S256"}}
	_, page := r.get("/oauth/authorize?" + q.Encode())
	form := with(page)
	for k, v := range q {
		form[k] = v
	}
	form.Set("csrf", field(r.t, page, "csrf"))
	no := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := no.PostForm(r.http.URL+"/oauth/authorize", form)
	if err != nil {
		r.t.Fatal(err)
	}
	resp.Body.Close()
	if to, err := resp.Location(); err == nil {
		code = to.Query().Get("code")
	}
	return resp.StatusCode, code
}

func sum256(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// Only the owner's passkey lets an app in, and without one nothing does.
func TestConnectingWithAPasskey(t *testing.T) {
	r := newRemote(t, "")
	if status, page := r.get("/oauth/authorize?response_type=code&client_id=app&redirect_uri=https://app.example.com/cb&code_challenge=x&code_challenge_method=S256"); status != http.StatusServiceUnavailable || !strings.Contains(page, "Add a passkey first") || strings.Contains(page, "<form") {
		t.Errorf("without passkeys: %d %s", status, page)
	}
	d := r.add("1Password")
	if m := r.messages(); len(m) != 1 || m[0].Lines[0] != "It's called 1Password." {
		t.Errorf("%+v", m)
	}
	if status, code := r.connect(func(string) url.Values { return url.Values{} }); status != http.StatusOK || code != "" {
		t.Errorf("no passkey connects: %d", status)
	}
	other := newDevice(t)
	other.user = d.user
	asOther := *other
	asOther.id = d.id
	elsewhere := *d
	elsewhere.origin = "https://mcp.example.org"
	unverified := *d
	unverified.unverified = true
	for name, bad := range map[string]*device{"another's": other, "another's by its name": &asOther, "made for another site": &elsewhere, "not verified": &unverified} {
		if status, code := r.connect(func(page string) url.Values { return url.Values{"credential": {bad.sign(t, page)}} }); status != http.StatusOK || code != "" {
			t.Errorf("a passkey that's %s: %d", name, status)
		}
	}
}

// The right one does, the owner hears of it, and what an app asks for has its
// name.
func TestAPasskeyConnects(t *testing.T) {
	r := newRemote(t, "")
	d := r.add("phone")
	_, page := r.get("/oauth/authorize?response_type=code&client_id=app&redirect_uri=https://app.example.com/cb&code_challenge=other&code_challenge_method=S256")
	old := d.sign(t, page)
	if status, code := r.connect(func(string) url.Values { return url.Values{"credential": {old}} }); status == http.StatusFound || code != "" {
		t.Error("the answer to one question is taken for another")
	}
	status, code := r.connect(func(page string) url.Values {
		return url.Values{"credential": {d.sign(t, page)}}
	})
	if status != http.StatusFound || code == "" {
		t.Fatalf("%d", status)
	}
	status, body := r.post("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {"app"}, "redirect_uri": {"https://app.example.com/cb"}, "code_verifier": {"v" + strings.Repeat("x", 50)}})
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	m := r.messages()
	if last := m[len(m)-1]; last.Title != "An AI app can use opsie now" || !strings.Contains(last.Lines[0], "passkey") || !strings.Contains(last.More[0], "https://app.example.com") {
		t.Errorf("%+v", last)
	}
}

// A file that can't be read isn't one without passkeys.
func TestUnreadablePasskeysLetNobodyIn(t *testing.T) {
	r := newRemote(t, "confirm_approvals = true\n")
	r.add("phone")
	_, _ = r.call("system.reboot", nil)
	if err := os.WriteFile(filepath.Join(r.s.env.Paths.State, passkeysFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, page := r.get("/oauth/authorize?response_type=code&client_id=app&redirect_uri=https://app.example.com/cb&code_challenge=x&code_challenge_method=S256"); status != http.StatusServiceUnavailable || strings.Contains(page, "<form") {
		t.Errorf("%d %s", status, page)
	}
	m := r.messages()
	code := strings.TrimPrefix(m[len(m)-1].Link, testOrigin+"/approve/")
	if status, _ := r.post("/approve", url.Values{"code": {code}, "do": {"approve"}}); status != http.StatusServiceUnavailable || len(r.done()) != 0 {
		t.Errorf("%d, did %v", status, r.done())
	}
}

// With the extra step on, what ntfy has isn't enough.
func TestConfirmingTakesThePasskey(t *testing.T) {
	r := newRemote(t, "confirm_approvals = true\n")
	d := r.add("phone")
	_, _ = r.call("system.reboot", nil)
	m := r.messages()[len(r.messages())-1]
	if b := m.Buttons; len(b) != 2 || b[0].Label != "Approve" || b[0].Post != "" || b[0].URL != m.Link || b[1].Post == "" {
		t.Fatalf("%+v", b)
	}
	code := strings.TrimPrefix(m.Link, testOrigin+"/approve/")
	_, page := r.get("/approve/" + code)
	token := field(t, page, "token")
	for name, form := range map[string]url.Values{
		"none":           {},
		"another's":      {"token": {token}, "credential": {newDevice(t).sign(t, page)}},
		"made-up token":  {"token": {"9" + token}, "credential": {d.sign(t, page)}},
		"not a passkey":  {"token": {token}, "credential": {"{}"}},
		"no form at all": {"credential": {d.sign(t, page)}},
	} {
		form.Set("code", code)
		form.Set("do", "approve")
		if _, body := r.post("/approve", form); strings.Contains(body, "Approved") || len(r.done()) != 0 {
			t.Fatalf("%s: did %v", name, r.done())
		}
	}
	if status, body := r.post("/approve", url.Values{"code": {code}, "do": {"approve"}, "token": {token}, "credential": {d.sign(t, page)}}); status != 200 || !strings.Contains(body, "Approved") {
		t.Fatalf("%d %s", status, body)
	}
	if got := r.done(); len(got) != 1 || got[0] != "system.reboot" {
		t.Errorf("did %v", got)
	}
	// Denying takes nothing more.
	_, _ = r.call("system.poweroff", nil)
	if status, body := r.press("Deny"); status != 200 || !strings.Contains(body, "Denied") {
		t.Errorf("%d %s", status, body)
	}
}

func TestPasskeysAreKept(t *testing.T) {
	r := newRemote(t, "")
	dir := r.s.env.Paths.State
	r.add("phone")
	r.add("")
	p, err := ReadPasskeys(dir)
	if err != nil || len(p.Keys) != 2 || p.Origin != testOrigin || p.Keys[1].Name != "Passkey 2" {
		t.Fatalf("%+v %v", p, err)
	}
	for _, f := range []string{passkeysFile} {
		if info, err := os.Stat(filepath.Join(dir, f)); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", f, info, err)
		}
	}
	if _, err := NewPasskeyLink(dir, "https://elsewhere.example.com"); err == nil {
		t.Error("a link for another address than theirs")
	}
	for i, k := range p.Keys {
		if err := RemovePasskey(dir, k.ID()); err != nil {
			t.Fatal(err)
		}
		if left, err := ReadPasskeys(dir); err != nil || len(left.Keys) != 1-i {
			t.Errorf("%+v %v", left, err)
		}
	}
	if err := RemovePasskey(dir, "x"); err == nil {
		t.Error("removed what isn't there")
	}
	link, _ := NewPasskeyLink(dir, testOrigin)
	var s passkeySetup
	data, _ := os.ReadFile(filepath.Join(dir, setupFile))
	_ = json.Unmarshal(data, &s)
	if strings.Contains(string(data), strings.TrimPrefix(link, testOrigin+"/passkey/")) {
		t.Error("the link's code is written down")
	}
	s.Until = time.Now().Add(-time.Second)
	_ = writePrivate(dir, setupFile, s)
	if status, _ := r.get(strings.TrimPrefix(link, testOrigin)); status != http.StatusGone {
		t.Errorf("an old link: %d", status)
	}
}

// The name an app connected with is in what it asks for, over the real way in.
func TestTheAppIsNamed(t *testing.T) {
	r := newRemote(t, "")
	r.add("phone")
	o := newOAuthServer(func() (Passkeys, error) { return ReadPasskeys(r.s.env.Paths.State) }, ops.AllowAll)
	tok, err := o.signToken(tokenClaims{Kind: "at", CID: "c", Exp: time.Now().Add(time.Hour).Unix(), Name: "Codex"})
	if err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "x", Version: "1"}, nil)
	sess, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: r.http.URL + "/mcp", HTTPClient: &http.Client{
		Transport: roundTripFunc(func(q *http.Request) (*http.Response, error) {
			q = q.Clone(q.Context())
			q.Header.Set("Authorization", "Bearer "+tok)
			return http.DefaultTransport.RoundTrip(q)
		})}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	res, err := sess.CallTool(context.Background(), &sdk.CallToolParams{Name: "maintenance_action", Arguments: map[string]any{"action": "reboot"}})
	if err != nil || res.IsError || !strings.Contains(res.Content[0].(*sdk.TextContent).Text, "waiting_for_approval") {
		t.Fatalf("%+v %v", res, err)
	}
	if m := r.messages(); len(m) != 2 || m[1].Title != "Codex wants to restart the server" {
		t.Errorf("%+v", m)
	}
}

// A token is only good for the key opsie has now. Without passkeys, or if they
// can't be read, none is, whatever it's signed with.
func TestTokensNeedTheKey(t *testing.T) {
	r := newRemote(t, "")
	r.add("phone")
	dir := r.s.env.Paths.State
	keys, err := ReadPasskeys(dir)
	if err != nil {
		t.Fatal(err)
	}
	with := func(seal []byte, kind string) string {
		p := keys
		p.Seal = seal
		tok, err := newOAuthServer(func() (Passkeys, error) { return p, nil }, ops.AllowAll).signToken(tokenClaims{Kind: kind, CID: "x", Exp: time.Now().Add(time.Hour).Unix()})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	use := func(token string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", r.http.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	right := with(keys.Seal, "at")
	if got := use(right); got == http.StatusUnauthorized {
		t.Fatalf("its own token: %d", got)
	}
	if got := use(with(newSeal(), "at")); got != http.StatusUnauthorized {
		t.Errorf("one with another key: %d", got)
	}
	file := filepath.Join(dir, passkeysFile)
	was, _ := os.ReadFile(file)
	for name, now := range map[string]string{"no passkeys": `{}`, "no key": `{"keys":[{"name":"x"}]}`, "unreadable": `{`} {
		if err := os.WriteFile(file, []byte(now), 0o600); err != nil {
			t.Fatal(err)
		}
		// Signed with nothing, as opsie would have it then.
		empty := "opsie_at." + strings.Split(right, ".")[1] + "."
		mac := hmac.New(sha256.New, (&oauthServer{}).deriveKey("oauth-token-at", ""))
		mac.Write([]byte(strings.Split(right, ".")[1]))
		for _, tok := range []string{right, empty + raw64(mac.Sum(nil))} {
			if got := use(tok); got != http.StatusUnauthorized {
				t.Errorf("%s: %d", name, got)
			}
		}
	}
	if err := os.WriteFile(file, was, 0o600); err != nil {
		t.Fatal(err)
	}
}

// An app that was let in just before every app was disconnected isn't let in
// after.
func TestDisconnectingEndsCodes(t *testing.T) {
	r := newRemote(t, "")
	d := r.add("phone")
	_, code := r.connect(func(page string) url.Values { return url.Values{"credential": {d.sign(t, page)}} })
	if err := DisconnectApps(r.s.env.Paths.State); err != nil || code == "" {
		t.Fatalf("%q %v", code, err)
	}
	if status, body := r.post("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {"app"}, "redirect_uri": {"https://app.example.com/cb"}, "code_verifier": {"v" + strings.Repeat("x", 50)}}); status == 200 {
		t.Errorf("%s", body)
	}
	// The passkey still works.
	if status, _ := r.connect(func(page string) url.Values { return url.Values{"credential": {d.sign(t, page)}} }); status != http.StatusFound {
		t.Errorf("%d", status)
	}
}

// Proxies log the addresses they're asked for, and agents can read logs.
func TestLogsHideCodes(t *testing.T) {
	code := randomID(32)
	for _, line := range []string{"ERR dest=https://mcp.example.com/approve/" + code + " type=http", "GET /passkey/" + randomID(16) + " 200", "body code=" + code + "&do=approve", "to=https%3A%2F%2Fmcp.example.com%2Fapprove%2F" + code} {
		if got := hideCodes(line); strings.Contains(got, code) || !strings.Contains(got, "(hidden)") {
			t.Errorf("%q", got)
		}
	}
	if s := "GET /approve/ 404 code=500 /passkey.js dest=https://mcp.example.com/mcp"; hideCodes(s) != s {
		t.Errorf("%q", hideCodes(s))
	}
	r := newRemote(t, "")
	r.logs = "dest=https://mcp.example.com/approve/" + code
	for name, read := range map[string]func() (*sdk.CallToolResult, any, error){
		"docker_logs": func() (*sdk.CallToolResult, any, error) {
			return r.s.toolDockerLogs(context.Background(), nil, dockerLogsArgs{Container: "cloudflared"})
		},
		"service_logs": func() (*sdk.CallToolResult, any, error) {
			return r.s.toolServiceLogs(context.Background(), nil, serviceLogsArgs{Unit: "cloudflared.service"})
		},
	} {
		res, _, err := read()
		if err != nil {
			t.Fatal(err)
		}
		if text := res.Content[0].(*sdk.TextContent).Text; strings.Contains(text, code) || !strings.Contains(text, "(hidden)") {
			t.Errorf("%s: %s", name, text)
		}
	}
}

// Each new backup can delete the oldest, so agents don't make many by
// themselves.
func TestManyBackupsAsk(t *testing.T) {
	r := newRemote(t, "")
	blog := map[string]string{"project": "blog", "dir": "/b"}
	for range freeBackups {
		if out, err := r.call("backup.create", blog); err != nil || out["ok"] != true {
			t.Fatalf("%v %v", out, err)
		}
	}
	if out, err := r.call("backup.create", blog); err != nil || out["status"] != "waiting_for_approval" || len(r.done()) != freeBackups {
		t.Errorf("%v %v, did %v", out, err, r.done())
	}
	if out, err := r.call("backup.create", map[string]string{"project": "shop", "dir": "/b"}); err != nil || out["ok"] != true {
		t.Errorf("another app's: %v %v", out, err)
	}
}

// Of two answers at once only one counts, and the other isn't told it did.
func TestOneAnswerCounts(t *testing.T) {
	r := newRemote(t, "")
	for range 10 {
		r.s.approvals.asked = hits{}
		_, _ = r.call("system.reboot", nil)
		r.s.approvals.mu.Lock()
		q := r.s.approvals.list[askKey("system.reboot", nil)]
		r.s.approvals.mu.Unlock()
		before := len(r.done())
		var yes, no bool
		var wg sync.WaitGroup
		wg.Go(func() { yes = r.s.answer(q, true) })
		wg.Go(func() { no = r.s.answer(q, false) })
		wg.Wait()
		<-q.over
		if did := len(r.done()) > before; yes == no || did != yes {
			t.Fatalf("approved %v, denied %v, done %v", yes, no, did)
		}
		r.s.approvals.mu.Lock()
		clear(r.s.approvals.list)
		r.s.approvals.mu.Unlock()
	}
}
