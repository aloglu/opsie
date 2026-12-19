package mcp

import (
	"fmt"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testOAuth() *oauthServer {
	return newOAuthServer(func() string { return "some-long-secret-value" }, "read-only")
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

// Many passphrases sent at once get no more tries than one after another.
func TestAttemptsAtOnce(t *testing.T) {
	o, now := testOAuth(), time.Now()
	var let atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if o.allowAttempt("203.0.113.9", now) {
				let.Add(1)
			}
		})
	}
	wg.Wait()
	if let.Load() != authFailLimit {
		t.Fatalf("%d tries of %d", let.Load(), authFailLimit)
	}
	if !o.allowAttempt("203.0.113.10", now) || !o.allowAttempt("203.0.113.9", now.Add(authFailWindow+time.Second)) {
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
		{"203.0.113.9", "1.1.1.1", "127.0.0.1:99", "203.0.113.9"},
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
