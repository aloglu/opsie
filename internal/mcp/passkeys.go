package mcp

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/priv"
)

// Passkeys are how the owner says it's them, and the only way to let an app
// in: a key their phone, computer or password manager keeps, and opens with a
// finger, a face or a code. opsie has only the public half, which is no use to
// a thief.

const (
	passkeysFile = "passkeys.json"
	setupFile    = "passkey-setup.json"
	// SetupTTL is how long the link that adds a passkey works.
	SetupTTL = 10 * time.Minute
	// maxPasskeyName is in characters.
	maxPasskeyName = 40
)

// Passkeys are the ones that were added, and the address they're for: a
// browser gives a passkey only to the address it was made at.
type Passkeys struct {
	Origin string    `json:"origin"`
	User   []byte    `json:"user"`
	Keys   []Passkey `json:"keys"`
	// Seal is what apps' tokens are signed with. It's random, and nothing
	// ever shows it.
	Seal []byte `json:"seal"`
}

// sealSize is in bytes.
const sealSize = 32

// Passkey is one of them.
type Passkey struct {
	Name       string              `json:"name"`
	Added      time.Time           `json:"added"`
	Credential webauthn.Credential `json:"credential"`
}

// ID names a passkey, to remove it by.
func (p Passkey) ID() string { return base64.RawURLEncoding.EncodeToString(p.Credential.ID) }

// ReadPasskeys reads the ones kept in dir. No file is none. One that can't be
// read is an error, and not taken for none.
func ReadPasskeys(dir string) (Passkeys, error) {
	var p Passkeys
	data, err := os.ReadFile(filepath.Join(dir, passkeysFile))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("%s can't be read: %w", passkeysFile, err)
	}
	if len(p.Keys) > 0 && len(p.Seal) < sealSize {
		return p, fmt.Errorf("%s isn't complete", passkeysFile)
	}
	return p, nil
}

// RemovePasskey forgets one.
func RemovePasskey(dir, id string) error {
	p, err := ReadPasskeys(dir)
	if err != nil {
		return err
	}
	n := len(p.Keys)
	p.Keys = slices.DeleteFunc(p.Keys, func(k Passkey) bool { return k.ID() == id })
	if len(p.Keys) == n {
		return errors.New("that passkey isn't there anymore")
	}
	if len(p.Keys) == 0 {
		// The next one can be for another address.
		return os.Remove(filepath.Join(dir, passkeysFile))
	}
	return writePrivate(dir, passkeysFile, p)
}

func newSeal() []byte {
	seal := make([]byte, sealSize)
	_, _ = rand.Read(seal)
	return seal
}

// DisconnectApps ends what every app may do. They connect again with a
// passkey.
func DisconnectApps(dir string) error {
	p, err := ReadPasskeys(dir)
	if err != nil {
		return err
	}
	if len(p.Keys) == 0 {
		return nil // then none is connected
	}
	p.Seal = newSeal()
	return writePrivate(dir, passkeysFile, p)
}

// ForgetPasskeys removes them all, also when they can't be read.
func ForgetPasskeys(dir string) error { return os.Remove(filepath.Join(dir, passkeysFile)) }

// passkeySetup lets whoever has the code add a passkey. Only the code's sum is
// written down.
type passkeySetup struct {
	Origin string    `json:"origin"`
	Sum    []byte    `json:"sum"`
	Until  time.Time `json:"until"`
}

// NewPasskeyLink makes the link that adds a passkey, at the address agents
// reach opsie at. It works once, and the one before it no more.
func NewPasskeyLink(dir, origin string) (string, error) {
	if !config.ValidPublicURL(origin) {
		return "", errors.New("opsie doesn't know its web address")
	}
	p, err := ReadPasskeys(dir)
	if err != nil {
		return "", err
	}
	origin = strings.TrimRight(origin, "/")
	if len(p.Keys) > 0 && p.Origin != origin {
		return "", fmt.Errorf("the passkeys here are for %s; remove them first", p.Origin)
	}
	code := randomID(16)
	sum := sha256.Sum256([]byte(code))
	if err := writePrivate(dir, setupFile, passkeySetup{Origin: origin, Sum: sum[:], Until: time.Now().Add(SetupTTL)}); err != nil {
		return "", err
	}
	return origin + "/passkey/" + code, nil
}

// setupFor is what a link's code lets do, if it still does.
func setupFor(dir, code string) (passkeySetup, bool) {
	var s passkeySetup
	data, err := os.ReadFile(filepath.Join(dir, setupFile))
	if err != nil || json.Unmarshal(data, &s) != nil {
		return s, false
	}
	sum := sha256.Sum256([]byte(code))
	return s, subtle.ConstantTimeCompare(sum[:], s.Sum) == 1 && time.Now().Before(s.Until)
}

// writePrivate writes v where only its owner reads it. The service runs as
// root, and what it writes stays the account's whose folder it is.
func writePrivate(dir, name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if os.Geteuid() == 0 {
		if info, err := os.Stat(dir); err == nil {
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				_ = tmp.Chown(int(st.Uid), int(st.Gid))
			}
		}
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// PublicAddress is the address agents and browsers reach opsie at: the one
// that's set, or the tunnel's route that leads to where opsie listens.
func PublicAddress(cfg config.MCP, tunnels []priv.Tunnel) string {
	if set := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/"); set != "" {
		if !config.ValidPublicURL(set) {
			return ""
		}
		return set
	}
	for _, t := range tunnels {
		if !t.Running {
			continue
		}
		for _, r := range t.Routes {
			if r.Path == "" && !strings.Contains(r.Host, "*") && leadsTo(r.Service, cfg.Listen) && config.ValidPublicURL("https://"+r.Host) {
				return "https://" + r.Host
			}
		}
	}
	return ""
}

// leadsTo reports whether a route's service is what opsie listens on.
func leadsTo(service, listen string) bool {
	if sock, ok := UnixSocketPath(listen); ok {
		to, isUnix := UnixSocketPath(service)
		return isUnix && to == sock
	}
	u, err := url.Parse(service)
	if err != nil || u.Scheme != "http" {
		return false
	}
	return u.Host == listen || IsLoopbackAddr(listen) && IsLoopbackAddr(u.Host) && u.Port() == listen[strings.LastIndex(listen, ":")+1:]
}

// owner is the one there is, as the library wants a user.
type owner struct {
	id   []byte
	name string
	keys []Passkey
}

func (o owner) WebAuthnID() []byte          { return o.id }
func (o owner) WebAuthnName() string        { return o.name }
func (o owner) WebAuthnDisplayName() string { return o.name }
func (o owner) WebAuthnCredentials() []webauthn.Credential {
	var out []webauthn.Credential
	for _, k := range o.keys {
		out = append(out, k.Credential)
	}
	return out
}

func rpID(origin string) string {
	u, _ := url.Parse(origin)
	return u.Hostname()
}

func relyingParty(origin string) (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPID: rpID(origin), RPDisplayName: "opsie", RPOrigins: []string{origin},
		// Password managers answer things that weren't asked.
		ExtensionsUnsolicitedOutputPolicy: protocol.UnsolicitedOutputPolicyIgnore,
	})
}

// session is what the answer to a page's question is held to. Its challenge is
// the form's own token, which is signed over what the form is for: a passkey's
// answer to one question is no answer to another.
func session(token string, user []byte) webauthn.SessionData {
	return webauthn.SessionData{Challenge: base64.RawURLEncoding.EncodeToString([]byte(token)), UserID: user,
		UserVerification: protocol.VerificationRequired}
}

// askPasskey is what the page's script asks the browser for.
func askPasskey(p Passkeys, token string) string {
	return toJSON(map[string]any{
		"challenge": base64.RawURLEncoding.EncodeToString([]byte(token)), "rpId": rpID(p.Origin),
		"userVerification": "required", "timeout": csrfTTL.Milliseconds(),
	})
}

// check is an error unless answer is by one of the passkeys, to the question
// with this token, by someone who showed who they are.
func (p Passkeys) check(token, answer string) error {
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(answer))
	if err != nil {
		return err
	}
	rp, err := relyingParty(p.Origin)
	if err != nil {
		return err
	}
	_, err = rp.ValidateLogin(owner{id: p.User, keys: p.Keys}, session(token, p.User), parsed)
	return err
}

// newPasskey is what the page's script asks the browser to make.
func newPasskey(origin, name, token string, p Passkeys) string {
	have := []map[string]any{} // a browser refuses null
	for _, k := range p.Keys {
		have = append(have, map[string]any{"type": "public-key", "id": k.ID()})
	}
	var params []map[string]any
	for _, c := range webauthn.CredentialParametersDefault() {
		params = append(params, map[string]any{"type": c.Type, "alg": c.Algorithm})
	}
	return toJSON(map[string]any{
		"challenge": base64.RawURLEncoding.EncodeToString([]byte(token)),
		"rp":        map[string]string{"id": rpID(origin), "name": "opsie"},
		"user":      map[string]string{"id": base64.RawURLEncoding.EncodeToString(p.User), "name": name, "displayName": name},
		// Its own list of what's there keeps it from holding two.
		"excludeCredentials": have, "pubKeyCredParams": params, "attestation": "none", "timeout": csrfTTL.Milliseconds(),
		"authenticatorSelection": map[string]any{"residentKey": "required", "requireResidentKey": true, "userVerification": "required"},
	})
}

func toJSON(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return strings.TrimSpace(b.String())
}

// userFor is the same for every passkey here, and says nothing of who it is.
func (p Passkeys) userFor(code string) Passkeys {
	if len(p.User) == 0 {
		sum := sha256.Sum256([]byte("passkey-user:" + code))
		p.User = sum[:16]
	}
	return p
}

// handleSetupLink is the page a link from the dashboard opens.
func (s *Server) handleSetupLink(o *oauthServer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.renderSetup(w, o, r.PathValue("code"), "", "")
	}
}

func (s *Server) renderSetup(w http.ResponseWriter, o *oauthServer, code, name, wrong string) {
	dir := s.env.Paths.State
	setup, ok := setupFor(dir, code)
	if !ok {
		o.renderNotice(w, http.StatusGone, "This link has expired", "Make another one in opsie, under Settings, MCP, Passkeys.")
		return
	}
	have, err := ReadPasskeys(dir)
	if err != nil {
		o.renderNotice(w, http.StatusInternalServerError, "opsie can't read its passkeys", "Nothing was changed. Remove them in opsie, under Settings, MCP, Passkeys, and start over.")
		return
	}
	token := o.formToken(time.Now().Add(csrfTTL).Unix(), "passkey", code)
	renderPage(w, http.StatusOK, "setup", map[string]any{
		"Title": "Add a passkey", "Code": code, "Token": token, "Name": name, "Err": wrong, "MaxName": maxPasskeyName,
		"First": len(have.Keys) == 0,
		"Ask":   newPasskey(setup.Origin, s.accountName(), token, have.userFor(code)),
	})
}

// accountName is what a password manager lists the passkey as.
func (s *Server) accountName() string {
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	if s.user == "" {
		return host
	}
	return s.user + "@" + host
}

func (s *Server) handleAddPasskey(o *oauthServer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxFormBodySize)
		if err := r.ParseForm(); err != nil {
			o.renderNotice(w, http.StatusBadRequest, "This link doesn't work", "Nothing was changed.")
			return
		}
		s.passkeyMu.Lock()
		defer s.passkeyMu.Unlock()
		dir, code, token := s.env.Paths.State, r.PostFormValue("code"), r.PostFormValue("token")
		name := plain(r.PostFormValue("name"), maxPasskeyName)
		setup, ok := setupFor(dir, code)
		if !ok || !o.validForm(token, "passkey", code) {
			o.renderNotice(w, http.StatusGone, "This link has expired", "Make another one in opsie, under Settings, MCP, Passkeys.")
			return
		}
		have, err := ReadPasskeys(dir)
		if err != nil || len(have.Keys) > 0 && have.Origin != setup.Origin {
			o.renderNotice(w, http.StatusConflict, "The passkeys here don't fit", "Nothing was changed. Remove them in opsie, under Settings, MCP, Passkeys, and start over.")
			return
		}
		have = have.userFor(code)
		cred, err := createdPasskey(setup.Origin, token, r.PostFormValue("credential"), have)
		if err != nil {
			s.logf("a passkey wasn't added: %v", err)
			s.renderSetup(w, o, code, name, "That passkey can't be used. Try again.")
			return
		}
		if name == "" {
			name = fmt.Sprintf("Passkey %d", len(have.Keys)+1)
		}
		if len(have.Keys) == 0 {
			have.Seal = newSeal()
		}
		have.Origin = setup.Origin
		have.Keys = append(have.Keys, Passkey{Name: name, Added: time.Now(), Credential: *cred})
		if err := writePrivate(dir, passkeysFile, have); err != nil {
			s.logf("a passkey wasn't saved: %v", err)
			o.renderNotice(w, http.StatusInternalServerError, "The passkey wasn't saved", "Look at the log of opsie-mcp.service for why. The one your device just made for opsie can be deleted.")
			return
		}
		_ = os.Remove(filepath.Join(dir, setupFile))
		s.tellPasskey(name)
		o.renderNotice(w, http.StatusOK, "The passkey works", "Connecting an AI app asks for it. You can close this page.")
	}
}

func createdPasskey(origin, token, answer string, p Passkeys) (*webauthn.Credential, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(answer))
	if err != nil {
		return nil, err
	}
	rp, err := relyingParty(origin)
	if err != nil {
		return nil, err
	}
	who := session(token, p.User)
	who.CredParams = webauthn.CredentialParametersDefault()
	cred, err := rp.CreateCredential(owner{id: p.User}, who, parsed)
	if err != nil {
		return nil, err
	}
	for _, k := range p.Keys {
		if bytes.Equal(k.Credential.ID, cred.ID) {
			return nil, errors.New("it's here already")
		}
	}
	return cred, nil
}
