package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A ping asks for the address once. What goes wrong is told without the
// address: whoever has it can say that the server is up.
func TestPing(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.String())
		if r.URL.Path == "/gone" {
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	if err := Ping(context.Background(), srv.URL+"/a-secret?status=up"); err != nil || len(asked) != 1 || asked[0] != "GET /a-secret?status=up" {
		t.Errorf("%v, asked %q", err, asked)
	}
	if err := Ping(context.Background(), srv.URL+"/gone"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("one that isn't there: %v", err)
	}
	srv.Close()
	if err := Ping(context.Background(), srv.URL+"/a-secret"); err == nil || strings.Contains(err.Error(), "a-secret") {
		t.Errorf("one that can't be reached: %v", err)
	}
}
