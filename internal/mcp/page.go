package mcp

import (
	"html/template"
	"net/http"
	"net/url"
)

// The pages a browser sees when an AI agent asks for access: the question, and
// what's said when there's nothing to ask. They look like the dashboard, in
// the colors of its first design, whichever one is chosen: whoever is about to
// type the passphrase should know the page. Nothing in them is loaded from
// anywhere, and there's no script.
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
  .wrong { background: #5a2119; color: #ffb3a5; padding: 10px 14px; margin-top: 8px; }
  .buttons { display: flex; gap: 8px; margin-top: 20px; }
  .buttons > * { flex: none; min-width: 130px; height: 48px; padding: 0 22px; border: 0; border-radius: 0; background: #453e54; color: #fff; font: inherit; font-weight: 700; line-height: 48px; text-align: center; text-decoration: none; cursor: pointer; }
  .buttons button { background: #57c46a; color: #0b2611; }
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
    <li{{if .Destructive}} class="destroy"{{end}}><strong>{{if .Destructive}}Can{{else}}Can't{{end}}</strong>Delete apps and backups, shut down, change who can log in</li>
  </ul>
  <p class="note">To change what apps can do, open opsie on your server and go to Settings → MCP.</p>
  <form method="POST" action="/oauth/authorize">
    <input type="hidden" name="client_id" value="{{.ClientID}}">
    <input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
    <input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
    <input type="hidden" name="state" value="{{.State}}">
    <input type="hidden" name="csrf" value="{{.CSRF}}">
    <label for="secret">Passphrase</label>
    <p class="note" id="where">To find it, open opsie on your server and go to Settings → MCP.</p>
    <input id="secret" name="secret" type="password" autocomplete="current-password" aria-describedby="where{{if .Err}} wrong{{end}}" required{{if .Err}} autofocus{{end}}>
    {{if .Err}}<p class="wrong" id="wrong" role="alert">{{.Err}}</p>{{end}}
    <div class="buttons">
      <a href="{{.Cancel}}">Cancel</a>
      <button type="submit">Approve</button>
    </div>
  </form>
</main>
</body>
</html>{{end}}`))

func (o *oauthServer) renderConsent(w http.ResponseWriter, c oauthClient, redirectURI, challenge, state, errMsg string) {
	o.renderConsentStatus(w, http.StatusOK, c, redirectURI, challenge, state, errMsg)
}

func (o *oauthServer) renderConsentStatus(w http.ResponseWriter, status int, c oauthClient, redirectURI, challenge, state, errMsg string) {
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
	renderPage(w, status, "consent", map[string]any{
		"Title":         "Connect " + name + " to this server?",
		"Fixes":         o.policy.AllowMutate,
		"Destructive":   o.policy.AllowDestructive,
		"ClientID":      c.ClientID,
		"RedirectURI":   redirectURI,
		"RedirectHost":  back.Scheme + "://" + back.Host,
		"Cancel":        no.String(),
		"CodeChallenge": challenge,
		"State":         state,
		"CSRF":          o.issueCSRF(c.ClientID, redirectURI, challenge, state),
		"Err":           errMsg,
	})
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
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = pages.ExecuteTemplate(w, page, data)
}
