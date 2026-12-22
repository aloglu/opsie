package mcp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/ops"
)

const (
	accessTokenTTL  = 24 * time.Hour
	refreshTokenTTL = 30 * 24 * time.Hour
	authCodeTTL     = 2 * time.Minute
	csrfTTL         = 10 * time.Minute

	authFailLimit   = 5
	authFailWindow  = 15 * time.Minute
	regRateLimit    = 20
	regRateWindow   = time.Hour
	maxClients      = 512
	maxFormBodySize = 64 << 10

	// What a client says about itself is kept, so it can't be just any size.
	maxRedirects   = 16
	maxRedirectURI = 2 << 10
	maxClientName  = 200
)

// oauthServer implements MCP OAuth 2.1 (RFC 9728, RFC 8414, RFC 7591, PKCE S256)
// backed by a single server passphrase ([mcp].secret). Access and refresh tokens
// are HMAC-SHA256 signed with keys derived from that secret, so tokens survive
// service restarts and rotating or clearing the secret immediately revokes all tokens.
type oauthServer struct {
	secretFn func() string
	policy   ops.Policy

	mu          sync.Mutex
	clients     map[string]oauthClient
	clientOrder []string
	codes       map[string]authCode
	attempts    hits
	regHits     hits

	// formKey signs the sign-in form's tokens. It's another one each time
	// opsie starts.
	formKey []byte
}

type oauthClient struct {
	ClientID     string   `json:"client_id"`
	ClientName   string   `json:"client_name,omitempty"`
	RedirectURIs []string `json:"redirect_uris"`
}

type authCode struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	ExpiresAt     time.Time
}

type tokenClaims struct {
	Kind string `json:"k"` // "at" or "rt"
	CID  string `json:"cid"`
	Exp  int64  `json:"exp"`
}

func newOAuthServer(secretFn func() string, policy ops.Policy) *oauthServer {
	return &oauthServer{
		secretFn: secretFn,
		policy:   policy,
		clients:  map[string]oauthClient{},
		codes:    map[string]authCode{},
		attempts: hits{},
		regHits:  hits{},
		formKey:  []byte(randomID(32)),
	}
}

func (o *oauthServer) currentSecret() string {
	if o.secretFn == nil {
		return ""
	}
	return strings.TrimSpace(o.secretFn())
}

// MinSecretLength is the minimum length for a custom MCP OAuth passphrase.
const MinSecretLength = 16

// GenerateSecret creates a cryptographically random 6-word hyphenated
// passphrase (e.g. "amber-creek-fossil-orbit-velvet-cedar") for OAuth login.
func GenerateSecret() (string, error) {
	const numWords = 6
	limit := big.NewInt(int64(len(passphraseWords)))
	words := make([]string, numWords)
	for i := range words {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		words[i] = passphraseWords[n.Int64()]
	}
	return strings.Join(words, "-"), nil
}

func randomID(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func (o *oauthServer) deriveKey(purpose, secret string) []byte {
	h := sha256.Sum256([]byte(purpose + ":" + secret))
	return h[:]
}

func (o *oauthServer) signToken(c tokenClaims) (string, error) {
	sec := o.currentSecret()
	if sec == "" {
		return "", errors.New("OAuth passphrase is not configured")
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, o.deriveKey("oauth-token-"+c.Kind, sec))
	mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return "opsie_" + c.Kind + "." + enc + "." + sig, nil
}

func (o *oauthServer) verifyToken(raw, wantKind string) (tokenClaims, error) {
	var c tokenClaims
	sec := o.currentSecret()
	if sec == "" {
		return c, errors.New("OAuth passphrase is not configured")
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[0] != "opsie_"+wantKind {
		return c, errors.New("invalid token format")
	}
	mac := hmac.New(sha256.New, o.deriveKey("oauth-token-"+wantKind, sec))
	mac.Write([]byte(parts[1]))
	wantSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(parts[2]), []byte(wantSig)) != 1 {
		return c, errors.New("invalid token signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, errors.New("invalid token payload")
	}
	if err := json.Unmarshal(payload, &c); err != nil || c.Kind != wantKind {
		return c, errors.New("invalid token claims")
	}
	if time.Now().Unix() > c.Exp {
		return c, errors.New("token expired")
	}
	return c, nil
}

// issueCSRF makes the token in the sign-in form: when it runs out, and a
// signature over that and the request the form is for. Nothing is kept, so
// however many forms are asked for, they take no memory.
func (o *oauthServer) issueCSRF(clientID, redirectURI, challenge, state string) string {
	return o.formToken(time.Now().Add(csrfTTL).Unix(), clientID, redirectURI, challenge, state)
}

func (o *oauthServer) formToken(exp int64, parts ...string) string {
	mac := hmac.New(sha256.New, o.formKey)
	fmt.Fprintf(mac, "%d", exp)
	for _, p := range parts {
		fmt.Fprintf(mac, "|%d:%s", len(p), p)
	}
	return strconv.FormatInt(exp, 10) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (o *oauthServer) validCSRF(tok, clientID, redirectURI, challenge, state string) bool {
	at, _, _ := strings.Cut(tok, ".")
	exp, err := strconv.ParseInt(at, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(tok), []byte(o.formToken(exp, clientID, redirectURI, challenge, state)))
}

// clientIP is who the attempts are counted for: the address the last proxy was
// reached from, which it adds at the end of X-Forwarded-For, or without a
// proxy whoever this is. What's before that is the visitor's own word, and so
// is Cloudflare's header, unless what's reached from is on this side, as
// cloudflared is: a visitor from elsewhere could have written it. Whoever has
// an IPv6 address has a /64 of them, so that counts as one.
func clientIP(r *http.Request) string {
	list := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	read := func(s string) (netip.Addr, bool) {
		ip, err := netip.ParseAddr(strings.TrimSpace(s))
		return ip.Unmap().WithZone(""), err == nil
	}
	ip, ok := read(list[len(list)-1])
	if !ok {
		ip, ok = read(remote)
	}
	if !ok || ip.IsLoopback() || ip.IsPrivate() {
		if cf, said := read(r.Header.Get("CF-Connecting-IP")); said {
			ip, ok = cf, true
		}
	}
	switch {
	case !ok:
		return "unknown"
	case ip.Is6():
		net, _ := ip.Prefix(64)
		return net.String()
	}
	return ip.String()
}

// hits are the times of something, by address.
type hits map[string][]time.Time

// maxAddresses is how many addresses are remembered before the ones that no
// longer count go, and, should they all count, any of them.
const maxAddresses = 4096

// take counts one more for ip, and says whether that's within limit in the
// last window. One that's over isn't counted.
func (h hits) take(ip string, limit int, window time.Duration, now time.Time) bool {
	recent := pruneHits(h[ip], now.Add(-window))
	if len(recent) >= limit {
		h[ip] = recent
		return false
	}
	if _, ok := h[ip]; !ok && len(h) >= maxAddresses {
		for k, v := range h {
			if len(pruneHits(v, now.Add(-window))) == 0 {
				delete(h, k)
			}
		}
		for k := range h {
			if len(h) < maxAddresses {
				break
			}
			delete(h, k)
		}
	}
	h[ip] = append(recent, now)
	return true
}

func pruneHits(hits []time.Time, cutoff time.Time) []time.Time {
	return slices.DeleteFunc(hits, func(t time.Time) bool { return !t.After(cutoff) })
}

// allowAttempt counts a passphrase before it's looked at, so that many sent
// at once don't all get in before the first is counted as wrong.
func (o *oauthServer) allowAttempt(ip string, now time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.attempts.take(ip, authFailLimit, authFailWindow, now)
}

func (o *oauthServer) clearAttempts(ip string) {
	o.mu.Lock()
	delete(o.attempts, ip)
	o.mu.Unlock()
}

func (o *oauthServer) allowRegister(ip string, now time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.regHits.take(ip, regRateLimit, regRateWindow, now)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, MCP-Protocol-Version")
		w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); p == "https" || p == "http" {
		scheme = p
	}
	// Trust r.Host (set by the reverse proxy / tunnel), never client-spoofable X-Forwarded-Host.
	host := strings.TrimSpace(r.Host)
	// Behind Cloudflare Tunnel or Tailscale Serve, public hostnames are HTTPS.
	if scheme == "http" && host != "" {
		h := host
		if splitHost, _, err := net.SplitHostPort(host); err == nil {
			h = splitHost
		}
		if h != "localhost" && !strings.HasPrefix(h, "127.") && h != "::1" {
			scheme = "https"
		}
	}
	return scheme + "://" + host
}

func validRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		h := u.Hostname()
		if h == "localhost" || h == "127.0.0.1" || h == "::1" {
			return true
		}
	}
	return false
}

// protect wraps an MCP HTTP handler with OAuth 2.1 access token verification.
func (o *oauthServer) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		scheme, tok, ok := strings.Cut(auth, " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			o.writeUnauthorized(w, r, "missing access token")
			return
		}
		if _, err := o.verifyToken(strings.TrimSpace(tok), "at"); err != nil {
			o.writeUnauthorized(w, r, err.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (o *oauthServer) writeUnauthorized(w http.ResponseWriter, r *http.Request, desc string) {
	metaURL := requestOrigin(r) + "/.well-known/oauth-protected-resource"
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata=%q`, metaURL))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":             "invalid_token",
		"error_description": desc,
		"resource_metadata": metaURL,
	})
}

func (o *oauthServer) handleProtectedResource(w http.ResponseWriter, r *http.Request) {
	origin := requestOrigin(r)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"resource":                 origin + "/mcp",
		"authorization_servers":    []string{origin},
		"bearer_methods_supported": []string{"header"},
	})
}

func (o *oauthServer) handleAuthServerMetadata(w http.ResponseWriter, r *http.Request) {
	origin := requestOrigin(r)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                origin,
		"authorization_endpoint":                origin + "/oauth/authorize",
		"token_endpoint":                        origin + "/oauth/token",
		"registration_endpoint":                 origin + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (o *oauthServer) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !o.allowRegister(clientIP(r), time.Now()) {
		w.Header().Set("Retry-After", "3600")
		oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many client registrations; try again later")
		return
	}
	var req struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFormBodySize)).Decode(&req); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	if len(req.RedirectURIs) == 0 {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris is required")
		return
	}
	if len(req.RedirectURIs) > maxRedirects || len(req.ClientName) > maxClientName {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "too many redirect URIs, or too long a name")
		return
	}
	for _, u := range req.RedirectURIs {
		if len(u) > maxRedirectURI || !validRedirectURI(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect URI must use https or localhost")
			return
		}
	}
	cid := "opsie_cid_" + randomID(16)
	c := oauthClient{
		ClientID:     cid,
		ClientName:   strings.TrimSpace(req.ClientName),
		RedirectURIs: req.RedirectURIs,
	}
	o.mu.Lock()
	// FIFO eviction so new registrations never wipe active clients.
	for len(o.clientOrder) >= maxClients {
		oldest := o.clientOrder[0]
		o.clientOrder = o.clientOrder[1:]
		delete(o.clients, oldest)
	}
	o.clients[cid] = c
	o.clientOrder = append(o.clientOrder, cid)
	o.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"client_id":                  c.ClientID,
		"client_name":                c.ClientName,
		"redirect_uris":              c.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

func (o *oauthServer) lookupClient(clientID, redirectURI string) (oauthClient, bool) {
	o.mu.Lock()
	c, ok := o.clients[clientID]
	o.mu.Unlock()
	if ok {
		for _, u := range c.RedirectURIs {
			if u == redirectURI {
				return c, true
			}
		}
		return oauthClient{}, false
	}
	// Allow pre-registered/static client IDs if redirect_uri is a valid https/localhost URL
	// (e.g. after a service restart before client re-registers).
	if clientID != "" && validRedirectURI(redirectURI) {
		return oauthClient{ClientID: clientID, RedirectURIs: []string{redirectURI}}, true
	}
	return oauthClient{}, false
}

func (o *oauthServer) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		clientID := q.Get("client_id")
		redirectURI := q.Get("redirect_uri")
		responseType := q.Get("response_type")
		challenge := q.Get("code_challenge")
		method := q.Get("code_challenge_method")
		state := q.Get("state")

		if responseType != "code" {
			o.renderBadLink(w, "only response_type=code is supported")
			return
		}
		if challenge == "" || method != "S256" {
			o.renderBadLink(w, "PKCE S256 code_challenge is required")
			return
		}
		client, ok := o.lookupClient(clientID, redirectURI)
		if !ok {
			o.renderBadLink(w, "invalid client_id or redirect_uri")
			return
		}
		o.renderConsent(w, client, redirectURI, challenge, state, "")

	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxFormBodySize)
		if err := r.ParseForm(); err != nil {
			o.renderBadLink(w, "invalid form")
			return
		}
		clientID := r.FormValue("client_id")
		redirectURI := r.FormValue("redirect_uri")
		challenge := r.FormValue("code_challenge")
		state := r.FormValue("state")
		csrf := r.FormValue("csrf")
		passphrase := strings.TrimSpace(r.FormValue("secret"))

		client, ok := o.lookupClient(clientID, redirectURI)
		if !ok || challenge == "" {
			o.renderBadLink(w, "invalid authorization request")
			return
		}
		if !o.validCSRF(csrf, clientID, redirectURI, challenge, state) {
			o.renderNotice(w, http.StatusBadRequest, "This page has expired", "Nothing was approved. Go back to the app and connect again.")
			return
		}
		sec := o.currentSecret()
		if sec == "" {
			o.renderNotice(w, http.StatusServiceUnavailable, "There's no passphrase yet", "Set one in opsie, under Settings, MCP. Then go back to the app and connect again.")
			return
		}
		ip := clientIP(r)
		now := time.Now()
		if !o.allowAttempt(ip, now) {
			w.Header().Set("Retry-After", "900")
			o.renderConsentStatus(w, http.StatusTooManyRequests, client, redirectURI, challenge, state, "Too many wrong tries. Try again in 15 minutes.")
			return
		}
		if subtle.ConstantTimeCompare([]byte(passphrase), []byte(sec)) != 1 {
			o.renderConsent(w, client, redirectURI, challenge, state, "That's not the passphrase.")
			return
		}
		o.clearAttempts(ip)

		code := randomID(32)
		o.mu.Lock()
		for k, v := range o.codes {
			if now.After(v.ExpiresAt) {
				delete(o.codes, k)
			}
		}
		o.codes[code] = authCode{
			ClientID:      clientID,
			RedirectURI:   redirectURI,
			CodeChallenge: challenge,
			ExpiresAt:     now.Add(authCodeTTL),
		}
		o.mu.Unlock()

		redir, err := url.Parse(redirectURI)
		if err != nil {
			o.renderBadLink(w, "bad redirect_uri")
			return
		}
		rq := redir.Query()
		rq.Set("code", code)
		if state != "" {
			rq.Set("state", state)
		}
		redir.RawQuery = rq.Encode()
		http.Redirect(w, r, redir.String(), http.StatusFound)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (o *oauthServer) handleToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodySize)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "invalid form")
		return
	}
	grantType := r.FormValue("grant_type")
	clientID := r.FormValue("client_id")
	if clientID == "" {
		if u, _, ok := r.BasicAuth(); ok {
			clientID = u
		}
	}

	switch grantType {
	case "authorization_code":
		code := r.FormValue("code")
		redirectURI := r.FormValue("redirect_uri")
		verifier := r.FormValue("code_verifier")

		o.mu.Lock()
		ac, ok := o.codes[code]
		if ok {
			delete(o.codes, code)
		}
		o.mu.Unlock()

		if !ok || time.Now().After(ac.ExpiresAt) {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
			return
		}
		if ac.ClientID != clientID || ac.RedirectURI != redirectURI {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "client_id or redirect_uri mismatch")
			return
		}
		if len(verifier) < 43 || len(verifier) > 128 {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "invalid PKCE code_verifier length")
			return
		}
		sum := sha256.Sum256([]byte(verifier))
		gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
		if subtle.ConstantTimeCompare([]byte(gotChallenge), []byte(ac.CodeChallenge)) != 1 {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")
			return
		}
		o.issueTokenPair(w, clientID)

	case "refresh_token":
		rt := r.FormValue("refresh_token")
		claims, err := o.verifyToken(rt, "rt")
		if err != nil {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "refresh token is invalid or expired")
			return
		}
		if clientID != "" && claims.CID != clientID {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "client_id mismatch")
			return
		}
		o.issueTokenPair(w, claims.CID)

	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "only authorization_code and refresh_token are supported")
	}
}

func (o *oauthServer) issueTokenPair(w http.ResponseWriter, clientID string) {
	now := time.Now()
	at, err := o.signToken(tokenClaims{Kind: "at", CID: clientID, Exp: now.Add(accessTokenTTL).Unix()})
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "failed to sign token")
		return
	}
	rt, err := o.signToken(tokenClaims{Kind: "rt", CID: clientID, Exp: now.Add(refreshTokenTTL).Unix()})
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "failed to sign refresh token")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  at,
		"token_type":    "Bearer",
		"expires_in":    int(accessTokenTTL.Seconds()),
		"refresh_token": rt,
	})
}

func oauthError(w http.ResponseWriter, status int, code, desc string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":             code,
		"error_description": desc,
	})
}
