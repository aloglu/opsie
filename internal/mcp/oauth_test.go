package mcp

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/ops"
)

func testOAuth() *oauthServer {
	keys := Passkeys{Origin: testOrigin, User: []byte("u"), Seal: newSeal(), Keys: []Passkey{{Name: "phone"}}}
	return newOAuthServer(func() (Passkeys, error) { return keys, nil }, ops.Policy{})
}

// The token in the form holds for the request it was made for, and not
// forever.
func TestFormToken(t *testing.T) {
	o := testOAuth()
	tok := o.issueCSRF("c", "https://a.example/cb", "ch", "st")
	if !o.validCSRF(tok, "c", "https://a.example/cb", "ch", "st") {
		t.Fatal("its own request is refused")
	}
	for _, other := range [][4]string{{"d", "https://a.example/cb", "ch", "st"}, {"c", "https://b.example/cb", "ch", "st"}, {"c", "https://a.example/cb", "chs", "t"}} {
		if o.validCSRF(tok, other[0], other[1], other[2], other[3]) {
			t.Errorf("it holds for %v too", other)
		}
	}
	if old := o.formToken(time.Now().Add(-time.Second).Unix(), "c", "u", "ch", "st"); o.validCSRF(old, "c", "u", "ch", "st") {
		t.Error("it holds after its time")
	}
	if testOAuth().validCSRF(tok, "c", "https://a.example/cb", "ch", "st") {
		t.Error("another server's token is taken")
	}
}

// Many registrations sent at once get no more tries than one after another.
func TestRegistrationsAtOnce(t *testing.T) {
	o, now := testOAuth(), time.Now()
	var let atomic.Int32
	var wg sync.WaitGroup
	for range 5 * regRateLimit {
		wg.Go(func() {
			if o.allowRegister("203.0.113.9", now) {
				let.Add(1)
			}
		})
	}
	wg.Wait()
	if let.Load() != regRateLimit {
		t.Fatalf("%d tries of %d", let.Load(), regRateLimit)
	}
	if !o.allowRegister("203.0.113.10", now) || !o.allowRegister("203.0.113.9", now.Add(regRateWindow+time.Second)) {
		t.Error("someone else is held back, or it never ends")
	}
}

// However many addresses come by, only so many are remembered.
func TestAddressesAreForgotten(t *testing.T) {
	h, now := hits{}, time.Now()
	for i := range maxAddresses + 500 {
		h.take(fmt.Sprint("old", i), 5, time.Minute, now)
	}
	if len(h) > maxAddresses {
		t.Errorf("%d addresses are kept", len(h))
	}
	h.take("new", 5, time.Minute, now.Add(time.Hour))
	if len(h) != 1 {
		t.Errorf("%d addresses are kept after their time", len(h))
	}
}

func TestClientIP(t *testing.T) {
	for _, c := range []struct{ cf, xff, remote, want string }{
		{"", "", "203.0.113.7:99", "203.0.113.7"},
		{"", "1.1.1.1, 203.0.113.8", "127.0.0.1:99", "203.0.113.8"},
		{"", "1.1.1.1, nonsense", "127.0.0.1:99", "127.0.0.1"},
		{"203.0.113.9", "1.1.1.1, 203.0.113.9", "127.0.0.1:99", "203.0.113.9"}, // Cloudflare
		{"203.0.113.9", "", "@", "203.0.113.9"},
		{"203.0.113.9", "203.0.113.9, 127.0.0.1", "127.0.0.1:99", "203.0.113.9"}, // and another proxy behind it
		// What a visitor says of itself isn't believed.
		{"1.1.1.1", "", "203.0.113.7:99", "203.0.113.7"},
		{"1.1.1.1", "1.1.1.1, 203.0.113.8", "127.0.0.1:99", "203.0.113.8"},
		{"nonsense", "", "127.0.0.1:99", "127.0.0.1"},
		{"2001:db8:1:2:3:4:5:6", "", "127.0.0.1:99", "2001:db8:1:2::/64"},
		{"", "", "@", "unknown"}, // a Unix socket
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.cf != "" {
			r.Header.Set("CF-Connecting-IP", c.cf)
		}
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

// The page that asks says who's asking, where approving leads and what an
// agent can do, and Cancel tells the app. What can't be asked is said in a
// page too. PAGES=<folder> writes them there, to look at.
func TestApprovalPage(t *testing.T) {
	ask := func(p ops.Policy, name string, with func(url.Values)) *httptest.ResponseRecorder {
		o := testOAuth()
		o.policy = p
		o.clients["app"] = oauthClient{ClientID: "app", ClientName: name, RedirectURIs: []string{"https://app.example.com/back?a=1"}}
		q := url.Values{"response_type": {"code"}, "client_id": {"app"}, "redirect_uri": {"https://app.example.com/back?a=1"},
			"code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "state": {"x&y"}}
		post := false
		if with != nil {
			with(q)
			post = q.Has("credential")
		}
		r := httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil)
		if post {
			if q.Get("csrf") == "" {
				q.Set("csrf", o.issueCSRF("app", q.Get("redirect_uri"), "abc", "x&y"))
			}
			r = httptest.NewRequest("POST", "/oauth/authorize", strings.NewReader(q.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		w := httptest.NewRecorder()
		o.handleAuthorize(w, r)
		return w
	}
	for _, c := range []struct {
		file   string
		policy ops.Policy
		name   string
		with   func(url.Values)
		status int
		has    []string
		hasnt  []string
	}{
		{"reading", ops.Policy{}, "Claude", nil, 200, []string{"Connect Claude to", "https://app.example.com<", ">Can</strong>Read", ">Can't</strong>Restart", ">Can't</strong>Delete"}, []string{`class="fix"`, `class="destroy"`, "autofocus"}},
		{"fixes", ops.Policy{AllowMutate: true}, "", nil, 200, []string{"Connect an app to", ">Can</strong>Restart", `class="fix"`, ">Can't</strong>Delete"}, []string{`class="destroy"`}},
		{"everything", ops.Policy{AllowMutate: true, AllowDestructive: true}, "Claude", nil, 200, []string{">Can</strong>Restart", ">Asks</strong>Delete", `class="fix"`, `class="destroy"`}, []string{"Can't"}},
		{"markup", ops.Policy{}, "<b>x</b>" + strings.Repeat("long", 40), nil, 200, []string{"&lt;b&gt;x"}, []string{"<b>x"}},
		{"wrong", ops.Policy{}, "Claude", func(q url.Values) { q.Set("credential", "nope") }, 200, []string{"isn&#39;t one of opsie&#39;s"}, []string{"nope"}},
		{"expired", ops.Policy{}, "Claude", func(q url.Values) { q.Set("credential", "nope"); q.Set("csrf", "old") }, 400, []string{"This page has expired"}, []string{"<form"}},
		{"badlink", ops.Policy{}, "Claude", func(q url.Values) { q.Set("redirect_uri", "https://other.example.com") }, 400, []string{"This link doesn&#39;t work"}, []string{"<form", "other.example.com"}},
	} {
		w := ask(c.policy, c.name, c.with)
		body := w.Body.String()
		if w.Code != c.status || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("%s: %d %v", c.file, w.Code, w.Header())
		}
		if !strings.HasSuffix(body, "</html>") {
			t.Errorf("%s is cut short: %s", c.file, body)
		}
		for _, s := range c.has {
			if !strings.Contains(body, s) {
				t.Errorf("%s doesn't say %q", c.file, s)
			}
		}
		for _, s := range append(c.hasnt, "<script>", "http-equiv", "<img", "type=\"password\"", "ZgotmplZ") {
			if strings.Contains(body, s) {
				t.Errorf("%s says %q", c.file, s)
			}
		}
		if dir := os.Getenv("PAGES"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, c.file+".html"), w.Body.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if c.status != http.StatusOK {
			continue
		}
		m := regexp.MustCompile(`<a href="([^"]+)">Cancel</a>`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s has no Cancel", c.file)
		}
		to, err := url.Parse(html.UnescapeString(m[1]))
		if err != nil || to.Host != "app.example.com" || to.Query().Get("error") != "access_denied" || to.Query().Get("state") != "x&y" || to.Query().Get("a") != "1" || to.Query().Has("code") {
			t.Errorf("%s: Cancel goes to %s", c.file, m[1])
		}
	}
}
