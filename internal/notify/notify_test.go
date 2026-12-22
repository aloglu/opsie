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
