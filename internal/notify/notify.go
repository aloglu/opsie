// Package notify sends alerts to ntfy, Telegram or a webhook.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
)

// Level is how serious a message is.
type Level int

const (
	LevelInfo Level = iota
	LevelOK
	LevelWarn
	LevelCrit
)

// TelegramBase is the Bot API's address; tests point it elsewhere.
var TelegramBase = "https://api.telegram.org"

var client = &http.Client{Timeout: 15 * time.Second}

// Targets are the names of the places the settings send alerts to.
func Targets(n config.Notify) []string {
	var out []string
	if n.NtfyURL != "" {
		out = append(out, "ntfy")
	}
	if n.TelegramToken != "" && n.TelegramChat != "" {
		out = append(out, "telegram")
	}
	if n.WebhookURL != "" {
		out = append(out, "webhook")
	}
	return out
}

// SendTo delivers m to one target.
func SendTo(ctx context.Context, target string, n config.Notify, m Message) error {
	var err error
	switch target {
	case "ntfy":
		err = ntfy(ctx, n, m)
	case "telegram":
		err = telegram(ctx, n, m)
	case "webhook":
		err = webhook(ctx, n, m)
	default:
		err = errors.New("there's no such target")
	}
	if err != nil {
		return fmt.Errorf("%s: %w", target, err)
	}
	return nil
}

// Send delivers m to every target that's set, and reports the ones that
// failed.
func Send(ctx context.Context, n config.Notify, m Message) error {
	var errs []error
	for _, target := range Targets(n) {
		errs = append(errs, SendTo(ctx, target, n, m))
	}
	return errors.Join(errs...)
}

// Ping asks for an address, to tell the service behind it that the server is
// up.
func Ping(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return bare(err)
	}
	return do(req)
}

func ntfy(ctx context.Context, n config.Notify, m Message) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.NtfyURL, strings.NewReader(m.Body()))
	if err != nil {
		return bare(err)
	}
	priority := "default"
	switch m.Level {
	case LevelCrit:
		priority = "high"
	case LevelOK:
		priority = "low"
	}
	req.Header.Set("Title", m.title())
	req.Header.Set("Priority", priority)
	// ntfy puts the pictures of the tags it knows in front of the title.
	req.Header.Set("Tags", strings.Join(m.tags(), ","))
	if id := m.sequence(); id != "" {
		req.Header.Set("X-Sequence-ID", id)
	}
	if m.Link != "" {
		req.Header.Set("Click", m.Link)
	}
	if len(m.Buttons) > 0 {
		req.Header.Set("Actions", actions(m.Buttons))
	}
	if n.NtfyToken != "" {
		req.Header.Set("Authorization", "Bearer "+n.NtfyToken)
	}
	return do(req)
}

// actions are the buttons as ntfy takes them in a header: see
// https://docs.ntfy.sh/publish/#action-buttons. The message goes away once
// one has worked.
func actions(list []Button) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "%27") + "'" }
	var out []string
	for _, b := range list {
		if b.Post == "" {
			out = append(out, "view, "+quote(b.Label)+", "+quote(b.URL)+", clear=true")
			continue
		}
		out = append(out, "http, "+quote(b.Label)+", "+quote(b.URL)+", method=POST, headers.Content-Type=application/x-www-form-urlencoded, body="+quote(b.Post)+", clear=true")
	}
	return strings.Join(out, "; ")
}

func telegram(ctx context.Context, n config.Notify, m Message) error {
	msg := map[string]any{
		"chat_id":              n.TelegramChat,
		"text":                 m.html(),
		"parse_mode":           "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
		"disable_notification": m.Level < LevelWarn,
	}
	if m.Link != "" {
		msg["reply_markup"] = map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "Open", "url": m.Link}}}}
	}
	body, _ := json.Marshal(msg)
	u := TelegramBase + "/bot" + url.PathEscape(n.TelegramToken) + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	// The token is in the address; keep it out of what Telegram says, too.
	if err := do(req); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), n.TelegramToken, "…"))
	}
	return nil
}

// webhook sends all of it: text is the whole message, for services that show
// only that, and the rest is its parts.
func webhook(ctx context.Context, n config.Notify, m Message) error {
	level := map[Level]string{LevelInfo: "info", LevelOK: "ok", LevelWarn: "warn", LevelCrit: "crit"}[m.Level]
	body, _ := json.Marshal(map[string]any{"title": m.title(), "text": m.Text(), "lines": m.Lines, "details": m.More,
		"level": level, "about": m.About, "server": m.server(), "thread": m.sequence(), "link": m.Link})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return bare(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return do(req)
}

// bare is an error without the address Go puts in front of what went wrong.
// Whoever has an ntfy topic, a webhook or a bot's token can use it, and errors
// end up in files and logs everyone on the server can read.
func bare(err error) error {
	var in *url.Error
	if errors.As(err, &in) {
		return in.Err
	}
	return err
}

func do(req *http.Request) error {
	req.Header.Set("User-Agent", "opsie")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach %s: %w", req.URL.Hostname(), bare(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}
