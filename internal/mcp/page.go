package mcp

import (
	_ "embed"
	"html/template"
	"net/http"
	"net/url"
)

// The pages a browser sees when an AI agent asks for access: the question, and
// what's said when there's nothing to ask. They look like the dashboard, in
// the colors of its first design, whichever one is chosen: whoever is about to
// let an app in should know the page. Nothing in them is loaded from
// anywhere else, and the only script is the one that asks for a passkey.
var pages = template.Must(template.New("pages").Parse(`{{define "top"}}<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="dark">
<title>{{.Title}} · opsie</title>
<style>
  * { box-sizing: border-box; margin: 0; min-width: 0; }
  body { background: #191720; color: #cfc7dd; font: 15px/1.55 ui-monospace, "SF Mono", Menlo, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace; min-height: 100vh; display: grid; align-items: center; justify-items: center; padding: 32px 20px; overflow-wrap: anywhere; }
  main { width: 100%; max-width: 660px; }
  .opsie { display: inline-block; background: #f6e7c8; color: #191720; font-weight: 700; padding: 2px 12px; }
  h1 { color: #fff; font-size: 26px; line-height: 1.25; margin: 20px 0 10px; }
  h2 { color: #fff; font-size: 15px; margin-top: 28px; }
  b { color: #fff; }
  ul { list-style: none; padding: 0; margin: 10px 0; display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; }
  li { background: #2a2634; color: #a79fb8; padding: 14px 16px 16px; font-size: 14px; line-height: 1.45; }
  li strong { display: block; font-size: 24px; line-height: 1.3; margin-bottom: 4px; }
  li.read { background: #1c3f94; color: #fff; }
  li.fix { background: #f0b54a; color: #191720; }
  li.destroy { background: #f0563f; color: #191720; }
  .note { color: #a79fb8; font-size: 14px; }
  label { display: block; color: #fff; font-weight: 700; margin-top: 28px; }
  input { width: 100%; height: 48px; margin-top: 10px; padding: 0 14px; border: 0; border-radius: 0; background: #453e54; color: #fff; font: inherit; font-size: 16px; }
  [hidden] { display: none !important; }
  .what { background: #2a2634; padding: 14px 16px; margin-top: 16px; display: grid; gap: 4px; }
  .wrong { background: #5a2119; color: #ffb3a5; padding: 10px 14px; margin-top: 8px; }
  .buttons { display: flex; gap: 8px; margin-top: 20px; }
  .buttons > * { flex: none; min-width: 130px; height: 48px; padding: 0 22px; border: 0; border-radius: 0; background: #453e54; color: #fff; font: inherit; font-weight: 700; line-height: 48px; text-align: center; text-decoration: none; cursor: pointer; }
  .buttons button { background: #57c46a; color: #0b2611; }
  .buttons .no { background: #453e54; color: #fff; }
  .buttons > *:hover { filter: brightness(1.12); }
  :focus-visible { outline: 2px solid #86c5ff; outline-offset: 2px; }
  @media (max-width: 560px) {
    body { align-items: start; padding: 20px 16px; }
    h1 { font-size: 22px; }
    ul { grid-template-columns: 1fr; }
    .buttons > * { flex: 1; min-width: 0; padding: 0 8px; }
  }
</style>
</head>
<body>
<main>
  <div class="opsie">opsie</div>
  <h1>{{.Title}}</h1>{{end}}

{{define "notice"}}{{template "top" .}}
  <p>{{.Text}}</p>
</main>
</body>
</html>{{end}}

{{define "consent"}}{{template "top" .}}
  <p>You'll be sent back to <b>{{.RedirectHost}}</b>. If you don't know that address, cancel.</p>
  <h2>What this app can do on your server</h2>
  <ul>
    <li class="read"><strong>Can</strong>Read how the server is doing, and its logs</li>
    <li{{if .Fixes}} class="fix"{{end}}><strong>{{if .Fixes}}Can{{else}}Can't{{end}}</strong>Restart apps, install updates, run backups, block addresses</li>
    <li{{if .Destructive}} class="destroy"{{end}}><strong>{{if .Destructive}}Asks{{else}}Can't{{end}}</strong>Delete apps and backups, shut down, change who can log in</li>
  </ul>
  <p class="note">{{if .Destructive}}Where it says "Asks", and for the firewall, you approve each one on your phone. {{else if .Fixes}}You approve every change to the firewall on your phone. {{end}}To change what apps can do, open opsie on your server and go to Settings → MCP.</p>
  <form method="POST" action="/oauth/authorize" data-passkey="get" data-ask="{{.Ask}}">
    <input type="hidden" name="client_id" value="{{.ClientID}}">
    <input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
    <input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
    <input type="hidden" name="state" value="{{.State}}">
    <input type="hidden" name="csrf" value="{{.CSRF}}">
    {{template "credential" .}}
    <div class="buttons">
      <a href="{{.Cancel}}">Cancel</a>
      <button type="submit">Approve</button>
    </div>
  </form>{{template "script"}}
</main>
</body>
</html>{{end}}

{{define "credential"}}<input type="hidden" name="credential" value="">
    <p class="wrong" id="wrong" role="alert"{{if not .Err}} hidden{{end}}>{{.Err}}</p>{{end}}

{{define "script"}}
  <noscript><p class="wrong">Passkeys need JavaScript. Turn it on for this page.</p></noscript>
  <script src="/passkey.js"></script>{{end}}

{{define "setup"}}{{template "top" .}}
  <p>{{if .First}}You'll use it to connect AI apps to this server.{{else}}It works as well as the ones you have.{{end}} Your phone, computer or password manager keeps it.</p>
  <form method="POST" action="/passkey" data-passkey="create" data-ask="{{.Ask}}">
    <input type="hidden" name="code" value="{{.Code}}">
    <input type="hidden" name="token" value="{{.Token}}">
    <label for="name">Name</label>
    <p class="note" id="where">So you know which one it is, like the place you keep it.</p>
    <input id="name" name="name" type="text" maxlength="{{.MaxName}}" value="{{.Name}}" placeholder="1Password" autocomplete="off" aria-describedby="where">
    {{template "credential" .}}
    <div class="buttons">
      <button type="submit">Create passkey</button>
    </div>
  </form>{{template "script"}}
</main>
</body>
</html>{{end}}

{{define "approve"}}{{template "top" .}}
  {{if .Lines}}<div class="what">{{range .Lines}}<p>{{.}}</p>{{end}}</div>{{end}}
  <form method="POST" action="/approve"{{if .Ask}} data-passkey="get" data-ask="{{.Ask}}"{{end}}>
    <input type="hidden" name="code" value="{{.Code}}">
    <input type="hidden" name="do" value="approve">
    {{if .Ask}}<input type="hidden" name="token" value="{{.Token}}">{{end}}
    {{template "credential" .}}
    <div class="buttons">
      <button class="no" type="submit" form="deny" value="deny">Deny</button>
      <button type="submit">Approve</button>
    </div>
  </form>
  <form id="deny" method="POST" action="/approve">
    <input type="hidden" name="code" value="{{.Code}}">
    <input type="hidden" name="do" value="deny">
  </form>
  <p class="note" style="margin-top:20px">Nothing is done until you approve it. The time for that ends at {{.Until}}, server time.</p>{{if .Ask}}{{template "script"}}{{end}}
</main>
</body>
</html>{{end}}`))

//go:embed passkey.js
var passkeyScript []byte

func handleScript(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(passkeyScript)
}

func (o *oauthServer) renderConsent(w http.ResponseWriter, c oauthClient, redirectURI, challenge, state, errMsg string) {
	name := c.ClientName
	if name == "" {
		name = "an app"
	}
	back, err := url.Parse(redirectURI)
	if err != nil {
		o.renderBadLink(w, "bad redirect_uri")
		return
	}
	// Cancel tells the app, as OAuth has it, so that it doesn't wait.
	no := *back
	q := no.Query()
	q.Set("error", "access_denied")
	if state != "" {
		q.Set("state", state)
	}
	no.RawQuery = q.Encode()
	keys, ok := o.havePasskeys(w)
	if !ok {
		return
	}
	csrf := o.issueCSRF(c.ClientID, redirectURI, challenge, state)
	renderPage(w, http.StatusOK, "consent", map[string]any{
		"Title":         "Connect " + name + " to this server?",
		"Fixes":         o.policy.AllowMutate,
		"Destructive":   o.policy.AllowDestructive,
		"ClientID":      c.ClientID,
		"RedirectURI":   redirectURI,
		"RedirectHost":  back.Scheme + "://" + back.Host,
		"Cancel":        no.String(),
		"CodeChallenge": challenge,
		"State":         state,
		"CSRF":          csrf,
		"Ask":           askPasskey(keys, csrf),
		"Err":           errMsg,
	})
}

// havePasskeys are the owner's, or a page that says why nobody gets in.
func (o *oauthServer) havePasskeys(w http.ResponseWriter) (Passkeys, bool) {
	keys, err := o.passkeys()
	switch {
	case err != nil:
		o.renderNotice(w, http.StatusServiceUnavailable, "opsie can't read its passkeys", "Nothing was approved. Remove them in opsie on your server, under Settings, MCP, Passkeys, and add a new one.")
	case len(keys.Keys) == 0:
		o.renderNotice(w, http.StatusServiceUnavailable, "Add a passkey first", "Open opsie on your server and go to Settings, MCP, Passkeys. Then go back to the app and connect again.")
	default:
		return keys, true
	}
	return keys, false
}

// renderNotice says why there's nothing to approve.
func (o *oauthServer) renderNotice(w http.ResponseWriter, status int, title, text string) {
	renderPage(w, status, "notice", map[string]any{"Title": title, "Text": text})
}

func (o *oauthServer) renderBadLink(w http.ResponseWriter, why string) {
	o.renderNotice(w, http.StatusBadRequest, "This link doesn't work", "Nothing was approved. Go back to the app and connect again. If it keeps happening, this is what's wrong: "+why+".")
}

func renderPage(w http.ResponseWriter, status int, page string, data map[string]any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	// No form-action: browsers hold the redirect back to the client to it.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = pages.ExecuteTemplate(w, page, data)
}
