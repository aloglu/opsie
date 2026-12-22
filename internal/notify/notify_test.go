package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/aloglu/opsie/internal/config"
)

func TestSendToEveryTarget(t *testing.T) {
	var head http.Header
	var push string
	var chat, hook map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/topic":
			head, push = r.Header, string(body)
		case strings.HasPrefix(r.URL.Path, "/botSECRET/"):
			_ = json.Unmarshal(body, &chat)
		case r.URL.Path == "/hook":
			_ = json.Unmarshal(body, &hook)
		}
	}))
	defer srv.Close()
	TelegramBase = srv.URL
	n := config.Notify{NtfyURL: srv.URL + "/topic", NtfyToken: "tk", TelegramToken: "SECRET", TelegramChat: "42", WebhookURL: srv.URL + "/hook"}
	m := Message{Title: "web keeps restarting", Lines: []string{"It crashed 14 times."}, More: []string{"Image: <none>.", "", "In opsie: Logs, Restart"},
		Level: LevelCrit, About: AboutApp, Host: "harbor.example", Thread: "ctr:web@1"}
	if err := Send(context.Background(), n, m); err != nil {
		t.Fatal(err)
	}
	// ntfy makes the pictures of the tags.
	for name, want := range map[string]string{"Title": "web keeps restarting", "Tags": "red_circle,package", "Priority": "high", "Authorization": "Bearer tk"} {
		if got := head.Get(name); got != want {
			t.Errorf("ntfy %s: %q, want %q", name, got, want)
		}
	}
	if id := head.Get("X-Sequence-ID"); !regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`).MatchString(id) {
		t.Errorf("ntfy doesn't take the sequence %q", id)
	}
	if want := "It crashed 14 times.\n\nImage: <none>.\n\nIn opsie: Logs, Restart\n\nServer: harbor"; push != want {
		t.Errorf("ntfy %q", push)
	}
	if want := "<b>🔴 📦 web keeps restarting</b>\nIt crashed 14 times.\n<blockquote expandable>Image: &lt;none&gt;.\n\nIn opsie: Logs, Restart</blockquote>\n<i>Server: harbor</i>"; chat["text"] != want || chat["chat_id"] != "42" || chat["parse_mode"] != "HTML" {
		t.Errorf("telegram %+v", chat)
	}
	// Some services show nothing but the text.
	if text, _ := hook["text"].(string); !strings.HasPrefix(text, "🔴 📦 web keeps restarting\nIt crashed 14 times.") {
		t.Errorf("webhook text %q", text)
	}
	if hook["level"] != "crit" || hook["title"] != "web keeps restarting" || hook["about"] != "app" || hook["server"] != "harbor" || hook["thread"] != head.Get("X-Sequence-ID") {
		t.Errorf("webhook %+v", hook)
	}
}

func TestFailuresHideTheTelegramToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()
	TelegramBase = srv.URL
	err := Send(context.Background(), config.Notify{TelegramToken: "SECRET", TelegramChat: "1", NtfyURL: srv.URL}, Message{Title: "x"})
	if err == nil || strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "ntfy") || !strings.Contains(err.Error(), "telegram") {
		t.Fatalf("%v", err)
	}
}

// The address of a topic or a webhook is all it takes to use it, and errors
// go into files others on the server can read.
func TestFailuresHideTheAddresses(t *testing.T) {
	srv := httptest.NewServer(nil)
	srv.Close() // so nothing answers
	TelegramBase = srv.URL
	for _, base := range []string{srv.URL, "http://bad host"} {
		err := Send(context.Background(), config.Notify{NtfyURL: base + "/SECRET", WebhookURL: base + "/SECRET", TelegramToken: "SECRET", TelegramChat: "1"}, Message{Title: "x"})
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%v", err)
		}
	}
}

// What can be done about a message is a button in ntfy, which sends it without
// opening anything. The others have the page.
func TestButtons(t *testing.T) {
	var head http.Header
	var chat, hook map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/topic":
			head = r.Header
		case strings.HasPrefix(r.URL.Path, "/botSECRET/"):
			_ = json.Unmarshal(body, &chat)
		case r.URL.Path == "/hook":
			_ = json.Unmarshal(body, &hook)
		}
	}))
	defer srv.Close()
	TelegramBase = srv.URL
	n := config.Notify{NtfyURL: srv.URL + "/topic", TelegramToken: "SECRET", TelegramChat: "42", WebhookURL: srv.URL + "/hook"}
	m := Message{Title: "Claude wants to restart the server", Lines: []string{"Now."}, Level: LevelCrit, About: AboutAgent, Link: "https://mcp.example.com/approve/x",
		Buttons: []Button{{Label: "Approve", URL: "https://mcp.example.com/approve/x"}, {Label: "Deny", URL: "https://mcp.example.com/approve", Post: "code=x&do=deny"}}}
	if err := Send(context.Background(), n, m); err != nil {
		t.Fatal(err)
	}
	if got := head.Get("Click"); got != m.Link {
		t.Errorf("ntfy opens %q", got)
	}
	want := "view, 'Approve', 'https://mcp.example.com/approve/x', clear=true; " +
		"http, 'Deny', 'https://mcp.example.com/approve', method=POST, headers.Content-Type=application/x-www-form-urlencoded, body='code=x&do=deny', clear=true"
	if got := head.Get("Actions"); got != want {
		t.Errorf("ntfy has %q, want %q", got, want)
	}
	if keys, _ := json.Marshal(chat["reply_markup"]); string(keys) != `{"inline_keyboard":[[{"text":"Open","url":"https://mcp.example.com/approve/x"}]]}` {
		t.Errorf("telegram has %s", keys)
	}
	if hook["link"] != m.Link || hook["about"] != "agent" {
		t.Errorf("webhook %+v", hook)
	}
	if text, _ := json.Marshal(hook); strings.Contains(string(text), "do=deny") {
		t.Errorf("a webhook is told more than the page: %s", text)
	}
	// A message without them has neither.
	if err := Send(context.Background(), n, Message{Title: "Hello"}); err != nil {
		t.Fatal(err)
	}
	if head.Get("Click") != "" || head.Get("Actions") != "" {
		t.Errorf("%v", head)
	}
}
