package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
)

// What an agent that connects from elsewhere can't do by itself: opsie holds
// it, asks the owner on their phone, and does it once they approve.
//
// opsie keeps what was asked for and does exactly that. The message has a code
// that's good for one answer; the agent never sees it, and nothing opsie logs
// has it, as agents can read logs.

const (
	// approveWithin is how long the owner has to answer.
	approveWithin = 10 * time.Minute
	// answerWait is how long one call waits for that. Clients give up on a
	// call after a minute, and Cloudflare after two.
	answerWait = 40 * time.Second
	// deniedFor is how long the same thing isn't asked for again.
	deniedFor = time.Hour
	// resultFor is how long a result waits for the agent to come for it.
	resultFor = 30 * time.Minute
	// waitingMost is how many can wait at once, and askMost how many are
	// asked in an hour: nobody reads the twentieth.
	waitingMost = 3
	askMost     = 12
	// sendWait is how long the messages get to go out.
	sendWait = 15 * time.Second
	// addressFor is how long the address found in the tunnel's routes is
	// taken to be right.
	addressFor = 10 * time.Minute
)

// guards keep others out, or see to it that you hear of it. Stopping one is as
// good as turning off the firewall, which is asked about.
var guards = []string{"ufw", "nftables", "iptables", "ip6tables", "netfilter-persistent", "firewalld", "dbus-org.fedoraproject.FirewallD1", "fail2ban", "crowdsec", "crowdsec-firewall-bouncer", "opsie"}

// needsApproval reports whether the owner is asked first: about everything
// destructive, every change to the firewall, and what comes to the same.
func needsApproval(op string, args map[string]string) bool {
	access, ok := priv.OpAccess(op)
	if !ok || access == priv.AccessDestructive || strings.HasPrefix(op, "ufw.") {
		return true
	}
	verb, isUnit := strings.CutPrefix(op, "unit.")
	if !isUnit {
		return false
	}
	name := strings.TrimSuffix(args["unit"], ".service")
	switch verb {
	case "reload", "reset-failed":
		return false
	case "stop", "disable":
		return name == "opsie-mcp" || slices.Contains(guards, name)
	}
	// It opens a root shell on the server's screen, without a login. And
	// starting one firewall can stop another.
	return name == "debug-shell" || name == "opsie-mcp" || verb != "restart" && slices.Contains(guards, name)
}

// freeBackups is how many backups of an app agents make in a day without
// asking. Each new one can delete the oldest, so enough of them would leave
// none from before.
const freeBackups = 2

func (s *Server) manyBackups(op string, args map[string]string) bool {
	if op != "backup.create" {
		return false
	}
	// The history, as counting here would start over with opsie.
	n := 0
	for _, e := range audit.Read(s.runner.AuditLog, 1000) {
		if e.Action == op && e.Args["project"] == args["project"] && strings.HasPrefix(e.By, byAgent("")) && e.Result != "failed" && time.Since(e.Time) < 24*time.Hour {
			n++
		}
	}
	return n >= freeBackups
}

// asking is one thing the owner is asked about.
type asking struct {
	op, who, desc string
	args          map[string]string
	key, thread   string
	code          [sha256.Size]byte
	// signedWith is the sum of what tokens are signed with then: another ends what every
	// app may do, and so what they asked for.
	signedWith [sha256.Size]byte
	until      time.Time
	expiry     *time.Timer

	state askState
	// over is closed once there's nothing left to wait for.
	over   chan struct{}
	ended  time.Time
	result json.RawMessage
	err    error
	// told is whether the agent has had the result.
	told bool
}

type askState int

const (
	askWaiting askState = iota
	askRunning
	askDone
	askDenied
	askExpired
)

type approvals struct {
	mu    sync.Mutex
	list  map[string]*asking // by what's asked
	asked hits
	wait  time.Duration
	// send is how one channel gets a message; tests replace it.
	send func(ctx context.Context, target string, n config.Notify, m notify.Message) error
}

func newApprovals() *approvals {
	return &approvals{list: map[string]*asking{}, asked: hits{}, wait: answerWait, send: notify.SendTo}
}

func askKey(op string, args map[string]string) string {
	data, _ := json.Marshal(args) // its keys are sorted
	return op + " " + string(data)
}

// sweep forgets what's long over. The caller has the lock.
func (a *approvals) sweep(now time.Time) {
	for key, q := range a.list {
		keep := resultFor
		if q.state == askDenied {
			keep = deniedFor
		}
		if q.state >= askDone && (q.told && q.state != askDenied || now.Sub(q.ended) > keep) {
			delete(a.list, key)
		}
	}
}

// byCode finds what a code is the answer to, while it can be answered.
func (a *approvals) byCode(code string) *asking {
	sum := sha256.Sum256([]byte(code))
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, q := range a.list {
		if q.code == sum && q.state == askWaiting && time.Now().Before(q.until) {
			return q
		}
	}
	return nil
}

// These are the ways there's no approval, as the agent is told.
var (
	errDenied  = errors.New("the server's owner said no, so nothing was done. It can't be asked for again for an hour")
	errExpired = fmt.Errorf("nobody approved it within %d minutes, so nothing was done", int(approveWithin.Minutes()))
)

// askFirst asks the owner about an action, or sees how it went if it was asked
// already, and waits a while for the answer.
func (s *Server) askFirst(ctx context.Context, op string, args map[string]string) (raw json.RawMessage, waiting map[string]any, err error) {
	access, ok := priv.OpAccess(op)
	if !ok || !s.policy.Permits(access) {
		return nil, nil, fmt.Errorf("%w: %s requires %s access", ops.ErrDenied, op, access)
	}
	if k, ok := priv.ParseKey(args["key"]); op == "ssh.key-add" && (!ok || k.Options) {
		return nil, nil, errors.New("that isn't an SSH public key opsie can add: it's one line, starting with ssh-ed25519, ssh-rsa or ecdsa-sha2-, without options")
	}
	a, now, key := s.approvals, time.Now(), askKey(op, args)
	a.mu.Lock()
	a.sweep(now)
	q := a.list[key]
	if q == nil {
		n := 0
		for _, other := range a.list {
			if other.state == askWaiting {
				n++
			}
		}
		switch {
		case n >= waitingMost:
			a.mu.Unlock()
			return nil, nil, fmt.Errorf("the server's owner has %d other requests to answer first, so this wasn't asked. Try again once they're answered", n)
		case !a.asked.take("", askMost, time.Hour, now):
			a.mu.Unlock()
			return nil, nil, errors.New("too much was asked of the server's owner in the last hour, so this wasn't. They can do it in opsie's dashboard")
		}
		q = &asking{op: op, args: args, who: caller(ctx), key: key, thread: "approve:" + randomID(9), until: now.Add(approveWithin),
			desc: audit.Describe(audit.Entry{Action: op, Args: audit.RedactArgs(args)}), signedWith: s.signedWith(), over: make(chan struct{})}
		code := randomID(32)
		q.code = sha256.Sum256([]byte(code))
		a.list[key] = q
		a.mu.Unlock()
		if err := s.sendAsk(ctx, q, code); err != nil {
			a.mu.Lock()
			delete(a.list, key)
			q.state, q.err = askDone, err
			close(q.over) // someone else may have asked for the same meanwhile
			a.mu.Unlock()
			s.record(q, err)
			return nil, nil, err
		}
		a.mu.Lock()
		if q.state == askWaiting {
			q.expiry = time.AfterFunc(time.Until(q.until), func() { s.end(q, askExpired, nil, errExpired) })
		}
	}
	a.mu.Unlock()

	timer := time.NewTimer(a.wait)
	defer timer.Stop()
	select {
	case <-q.over:
	case <-timer.C:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if q.state < askDone {
		return nil, q.waiting(), nil
	}
	q.told = true
	return q.result, nil, q.err
}

// sendAsk sends the question to the owner's phone.
func (s *Server) sendAsk(ctx context.Context, q *asking, code string) error {
	const instead = " Nothing was done. The server's owner can do it in opsie's dashboard"
	cfg, err := s.configNow()
	if err != nil {
		return errors.New("this needs the owner's approval, and opsie can't read its settings." + instead)
	}
	if !cfg.Notify.Targets() {
		return errors.New("this needs the owner's approval, and opsie has no way to ask: alerts aren't set up." + instead + ", or set up a channel under Settings → Alerts")
	}
	at := s.publicAddress(ctx, cfg)
	if at == "" {
		return errors.New("this needs the owner's approval, and opsie doesn't know its web address to send them to." + instead + ", or set it under Settings → MCP")
	}
	if cfg.MCP.ConfirmApprovals {
		if p, err := ReadPasskeys(s.env.Paths.State); err != nil || len(p.Keys) == 0 {
			return errors.New("this needs the owner's approval with a passkey, and there is none." + instead + ", or add one under Settings → MCP")
		}
	}
	what, lines := wants(q.op, q.args)
	page, form := at+"/approve/"+code, url.Values{"code": {code}}
	button := func(label, do string) notify.Button {
		form.Set("do", do)
		return notify.Button{Label: label, URL: at + "/approve", Post: form.Encode()}
	}
	approve := button("Approve", "approve")
	if cfg.MCP.ConfirmApprovals {
		approve = notify.Button{Label: "Approve", URL: page}
	}
	m := notify.Message{Title: q.who + " wants to " + what, Lines: lines, Level: notify.LevelCrit, About: notify.AboutAgent, Host: s.host(), Thread: q.thread,
		More: []string{fmt.Sprintf("It isn't done unless you approve it within %d minutes.", int(approveWithin.Minutes()))},
		Link: page, Buttons: []notify.Button{approve, button("Deny", "deny")}}
	send, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendWait)
	defer cancel()
	if err := s.deliver(send, cfg.Notify, m); err != nil {
		return errors.New("this needs the owner's approval, and the message to them couldn't be sent." + instead)
	}
	s.logf("asked for approval: %s", q.desc)
	return nil
}

// deliver sends m to every channel. One that got it is enough.
func (s *Server) deliver(ctx context.Context, n config.Notify, m notify.Message) error {
	var wg sync.WaitGroup
	targets := notify.Targets(n)
	errs := make([]error, len(targets))
	for i, target := range targets {
		wg.Go(func() { errs[i] = s.approvals.send(ctx, target, n, m) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			s.logf("couldn't send a message: %v", err)
		}
	}
	if slices.Contains(errs, nil) {
		return nil
	}
	return errors.Join(append(errs, errors.New("no channel got it"))...)
}

// answer takes the owner's answer to q, once.
func (s *Server) answer(q *asking, approve bool) bool {
	a := s.approvals
	a.mu.Lock()
	if q.state != askWaiting || !time.Now().Before(q.until) || q.signedWith != s.signedWith() {
		a.mu.Unlock()
		return false
	}
	if q.expiry != nil {
		q.expiry.Stop()
	}
	if !approve {
		a.mu.Unlock()
		return s.end(q, askDenied, nil, errDenied)
	}
	q.state = askRunning
	a.mu.Unlock()
	go func() {
		raw, err := s.act(context.Background(), q.who, q.op, q.args)
		s.end(q, askDone, raw, err)
		s.tellResult(q, err)
	}()
	return true
}

// end is how it went, unless that's settled already. What wasn't done is written down here; what was, by the
// runner.
func (s *Server) end(q *asking, state askState, raw json.RawMessage, err error) bool {
	a := s.approvals
	a.mu.Lock()
	if q.state >= askDone || state != askDone && q.state != askWaiting {
		a.mu.Unlock()
		return false
	}
	q.state, q.result, q.err, q.ended = state, raw, err, time.Now()
	close(q.over)
	a.mu.Unlock()
	switch state {
	case askDenied:
		s.record(q, errors.New("you denied it"))
	case askExpired:
		s.record(q, errors.New("nobody approved it"))
	}
	return true
}

// Whoever has one of these addresses can approve or add a passkey, and proxies
// write addresses in their logs, which agents can read.
var codeRe = regexp.MustCompile(`((?:/|%2[Ff])(?:approve|passkey)(?:/|%2[Ff])|\bcode(?:=|%3[Dd]))[\w-]{20,}`)

func hideCodes(log string) string { return codeRe.ReplaceAllString(log, "${1}(hidden)") }

// record puts what was asked for and not done in the history.
func (s *Server) record(q *asking, why error) {
	s.logf("not done: %s: %v", q.desc, why)
	_ = audit.Log(s.runner.AuditLog, audit.Entry{Action: q.op, Args: q.args, Result: "failed", Error: why.Error(), By: byAgent(q.who)})
}

// tellResult takes the place of the question.
func (s *Server) tellResult(q *asking, err error) {
	m := notify.Message{Title: q.desc, Lines: []string{"You approved it, and it's done."}, Level: notify.LevelOK, About: notify.AboutAgent, Host: s.host(), Thread: q.thread}
	if err != nil {
		what, _ := wants(q.op, q.args)
		m.Title, m.Level = "Couldn't "+what, notify.LevelWarn
		m.Lines = []string{"You approved it, but it didn't work: " + plain(err.Error(), 300)}
	}
	s.tell(m)
}

// tellConnected says that an app can use opsie now.
func (s *Server) tellConnected(name, to string) {
	s.tell(notify.Message{Title: cmpName(name) + " can use opsie now", Level: notify.LevelWarn, About: notify.AboutAgent, Host: s.host(),
		Lines: []string{"It was connected with your passkey."},
		More: []string{"It's at " + plain(to, 100) + ". Apps choose their own names.",
			"If it wasn't you: in opsie, Settings, MCP, Passkeys, choose Disconnect apps, and remove passkeys that aren't yours."}})
}

func (s *Server) tellPasskey(name string) {
	s.tell(notify.Message{Title: "A passkey was added to opsie", Level: notify.LevelWarn, About: notify.AboutAgent, Host: s.host(),
		Lines: []string{"It's called " + name + "."},
		More:  []string{"Whoever has it can connect apps to this server.", "If it wasn't you, remove it in opsie, under Settings, MCP, Passkeys."}})
}

// tell sends the owner a message, if there's a way to. It's soon done or left:
// whoever connects an app waits for it.
func (s *Server) tell(m notify.Message) {
	cfg, err := s.configNow()
	if err != nil || !cfg.Notify.Targets() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendWait)
	defer cancel()
	_ = s.deliver(ctx, cfg.Notify, m)
}

func (s *Server) signedWith() [sha256.Size]byte {
	if s.tokenKey == nil {
		return [sha256.Size]byte{}
	}
	return sha256.Sum256([]byte(s.tokenKey()))
}

// publicAddress is where the owner's browser gets to opsie.
func (s *Server) publicAddress(ctx context.Context, cfg config.Config) string {
	if at := PublicAddress(cfg.MCP, nil); at != "" || strings.TrimSpace(cfg.MCP.PublicURL) != "" {
		return at
	}
	s.addressMu.Lock()
	defer s.addressMu.Unlock()
	if s.address == "" || time.Since(s.addressAt) > addressFor {
		f := s.gatherer.GatherDomains(ctx, s.admin, s.adminErr, s.user, facts.DomainTunnel)
		if at := PublicAddress(cfg.MCP, f.Tunnels); at != "" {
			s.address, s.addressAt = at, time.Now()
		}
	}
	if s.address != "" {
		return s.address
	}
	p, _ := ReadPasskeys(s.env.Paths.State)
	return p.Origin
}

// handleApprovePage is the page a message leads to. Opening it does nothing.
func (s *Server) handleApprovePage(o *oauthServer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		q := s.approvals.byCode(code)
		if q == nil {
			o.renderNotAsked(w)
			return
		}
		s.renderApprove(w, o, q, code, "")
	}
}

func (o *oauthServer) renderNotAsked(w http.ResponseWriter) {
	o.renderNotice(w, http.StatusGone, "There's nothing to answer here", "It was answered already, or the time for it ran out. If it still has to be done, tell the app to ask again.")
}

func (s *Server) renderApprove(w http.ResponseWriter, o *oauthServer, q *asking, code, wrong string) {
	what, lines := wants(q.op, q.args)
	data := map[string]any{"Title": q.who + " wants to " + what, "Lines": lines, "Code": code, "Err": wrong, "Until": q.until.Format("15:04")}
	p, confirm, err := s.confirming()
	if err != nil {
		o.renderNotice(w, http.StatusServiceUnavailable, "opsie can't check your passkey", "Nothing was done. "+err.Error())
		return
	}
	if confirm {
		token := o.formToken(q.until.Unix(), "approve", code)
		data["Token"], data["Ask"] = token, askPasskey(p, token)
	}
	renderPage(w, http.StatusOK, "approve", data)
}

// confirming is whether approving takes a passkey, and which there are. What
// can't be read is no reason to do without.
func (s *Server) confirming() (Passkeys, bool, error) {
	cfg, err := s.configNow()
	if err != nil {
		return Passkeys{}, true, errors.New("It can't read its settings.")
	}
	if !cfg.MCP.ConfirmApprovals {
		return Passkeys{}, false, nil
	}
	p, err := ReadPasskeys(s.env.Paths.State)
	if err != nil || len(p.Keys) == 0 {
		return p, true, errors.New("Add one in opsie, under Settings, MCP, Passkeys.")
	}
	return p, true, nil
}

// handleAnswer takes the answer, from the page or from a button in ntfy.
func (s *Server) handleAnswer(o *oauthServer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxFormBodySize)
		if err := r.ParseForm(); err != nil {
			o.renderNotice(w, http.StatusBadRequest, "This link doesn't work", "Nothing was done.")
			return
		}
		code, do := r.PostFormValue("code"), r.PostFormValue("do")
		q := s.approvals.byCode(code)
		if q == nil {
			o.renderNotAsked(w)
			return
		}
		switch do {
		case "deny":
			if !s.answer(q, false) {
				o.renderNotAsked(w)
				return
			}
			o.renderNotice(w, http.StatusOK, "Denied", "Nothing was done, and "+q.who+" was told no.")
			return
		case "approve":
		default:
			o.renderNotice(w, http.StatusBadRequest, "This link doesn't work", "Nothing was done.")
			return
		}
		p, confirm, err := s.confirming()
		if err != nil {
			o.renderNotice(w, http.StatusServiceUnavailable, "opsie can't check your passkey", "Nothing was done. "+err.Error())
			return
		}
		if confirm {
			token, given := r.PostFormValue("token"), r.PostFormValue("credential")
			if given == "" {
				// A button from before this was turned on.
				o.renderNotice(w, http.StatusForbidden, "This takes your passkey", "Nothing was done. Open the message to approve it.")
				return
			}
			if !o.validForm(token, "approve", code) || p.check(token, given) != nil {
				s.renderApprove(w, o, q, code, "That passkey isn't one of opsie's. Nothing was done.")
				return
			}
		}
		if !s.answer(q, true) {
			o.renderNotAsked(w)
			return
		}
		text := "opsie is doing it now."
		select {
		case <-q.over:
			if text = "It's done."; q.err != nil {
				text = "But it didn't work: " + plain(q.err.Error(), 300)
			}
		case <-time.After(3 * time.Second):
		}
		o.renderNotice(w, http.StatusOK, "Approved", text)
	}
}

// wants says what an action would do, after "wants to", and what to know of it.
// The agent chose the names in it, so they're cut to what fits a phone.
func wants(op string, args map[string]string) (string, []string) {
	what, lines := wantsTo(op, args)
	return what, slices.DeleteFunc(lines, func(l string) bool { return l == "" })
}

func wantsTo(op string, args map[string]string) (what string, lines []string) {
	arg := func(name string) string { return plain(args[name], 120) }
	file := func() string { return plain(filepath.Base(args["file"]), 120) }
	unit := strings.TrimSuffix(arg("unit"), ".service")
	switch op {
	case "docker.remove":
		return "remove a container", []string{arg("container")}
	case "docker.prune":
		switch args["mode"] {
		case "unused":
			return "clean up Docker", []string{"Removes every image no container uses, and the build cache."}
		case "all":
			return "clean up Docker", []string{"Removes stopped containers, unused networks and images, and the build cache."}
		}
		return "clean up Docker", []string{"Removes leftover image layers and the build cache."}
	case "backup.restore":
		return "restore a backup", []string{arg("project") + ", from " + file(), "It takes the place of what the app has now."}
	case "backup.create":
		return "make another backup", []string{arg("project"), "Agents made " + fmt.Sprint(freeBackups) + " today. A new one can delete the oldest."}
	case "backup.delete":
		return "delete a backup", []string{file()}
	case "backup.discard":
		return "delete what a restore set aside", []string{arg("project") + ": how it was before it was restored"}
	case "system.reboot":
		return "restart the server", []string{"Everything on it stops for a few minutes."}
	case "system.reboot-at":
		return "restart the server later", []string{"At " + arg("at") + ", server time."}
	case "system.poweroff":
		return "shut the server down", []string{"You have to start it again at your provider."}
	case "system.poweroff-at":
		return "shut the server down later", []string{"At " + arg("at") + ", server time.", "You have to start it again at your provider."}
	case "ssh.passwords":
		if args["enabled"] == "no" {
			return "turn off SSH passwords", []string{"Only SSH keys can log in then."}
		}
		return "turn on SSH passwords", []string{"Anyone with an account's password can log in then."}
	case "ssh.rootlogin":
		if args["value"] == "no" {
			return "turn off root login over SSH", []string{"Other accounts can still log in."}
		}
		return "allow root login over SSH", []string{"PermitRootLogin " + arg("value")}
	case "ssh.key-add":
		lines := []string{"Whoever has it can log in as " + arg("user") + "."}
		if k, ok := priv.ParseKey(args["key"]); ok {
			lines = append(lines, k.Type+" "+k.Fingerprint)
			if k.Comment != "" {
				lines = append(lines, "It's called "+plain(k.Comment, 60)+", by whoever sent it.")
			}
		}
		return "add an SSH key", lines
	case "ssh.key-remove":
		return "remove an SSH key", []string{"It can't log in as " + arg("user") + " anymore.", arg("fingerprint")}
	case "session.terminate":
		return "end a login session", []string{"Session " + arg("session")}
	case "sudo.passwordless":
		if args["enabled"] == "no" {
			return "require a password for sudo", []string{"For " + arg("user") + "."}
		}
		return "allow sudo without a password", []string{"For " + arg("user") + "."}
	case "ufw.allow":
		port := arg("port")
		if p := arg("proto"); p != "" {
			port += "/" + p
		}
		return "open a port", []string{"Port " + port + ", to everyone."}
	case "ufw.deny":
		return "block an address", []string{arg("ip")}
	case "ufw.delete":
		return "delete a firewall rule", []string{arg("rule")}
	case "ufw.enable":
		return "turn on the firewall", []string{"SSH stays open."}
	case "ufw.disable":
		return "turn off the firewall", []string{"Every port can be reached then."}
	}
	if verb, ok := strings.CutPrefix(op, "unit."); ok {
		switch unit {
		case "debug-shell":
			return verb + " a root shell", []string{"debug-shell opens one on the server's own screen, without a login."}
		case "opsie-mcp":
			return verb + " opsie's remote access", []string{"Every AI app connects through it."}
		case "opsie":
			return verb + " opsie's background checks", []string{"They send your alerts."}
		}
		return verb + " " + unit, []string{"It keeps others out of the server."}
	}
	return "do " + op, nil
}

// plain is text from elsewhere as one short line.
func plain(s string, most int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if r := []rune(s); len(r) > most {
		s = string(r[:most-1]) + "…"
	}
	return s
}

// --- who asks ---

type callerKey struct{}

// caller is the app an action is for, by the name it gave itself.
func caller(ctx context.Context) string {
	name, _ := ctx.Value(callerKey{}).(string)
	return cmpName(name)
}

func cmpName(name string) string {
	if name = plain(name, 40); name == "" {
		return "An AI app"
	}
	return name
}

// byAgent is who did it, in the history.
func byAgent(name string) string { return "agent:" + name }

// waiting is what the agent is told while the owner hasn't answered, or opsie
// is at it.
func (q *asking) waiting() map[string]any {
	what, _ := wants(q.op, q.args)
	out := map[string]any{"ok": false, "op": q.op, "asked_to": what}
	if q.state == askRunning {
		out["status"] = "running"
		out["next"] = "The server's owner approved it, and it's being done. Call this tool again with the same arguments to see how it went."
		return out
	}
	out["status"], out["expires_at"] = "waiting_for_approval", q.until
	out["next"] = "Nothing has been done yet. The server's owner was asked on their phone. Call this tool again with exactly the same arguments to wait for their answer; that doesn't ask them twice."
	return out
}
