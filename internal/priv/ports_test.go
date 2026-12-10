package priv

import (
	"strings"
	"testing"
)

func TestBindLocal(t *testing.T) {
	text := `services:
  db:
    ports:
      - "5432:5432"   # postgres
      - 8080:80
      - '27015:27015/udp'
      - 0.0.0.0:9000:9000
      - "${PORT}:3000"
`
	for _, c := range []struct{ port, proto, want string }{
		{"5432", "tcp", `      - "127.0.0.1:5432:5432"   # postgres`},
		{"8080", "tcp", `      - 127.0.0.1:8080:80`},
		{"27015", "udp", `      - '127.0.0.1:27015:27015/udp'`},
		{"9000", "tcp", `      - 127.0.0.1:9000:9000`},
	} {
		out, n := BindLocal(text, c.port, c.proto)
		if n != 1 || !strings.Contains(out, c.want) {
			t.Errorf("%s/%s: n=%d\n%s", c.port, c.proto, n, out)
		}
	}
	if _, n := BindLocal(text, "27015", "tcp"); n != 0 {
		t.Error("matched the wrong protocol")
	}
	if _, n := BindLocal(text, "3000", "tcp"); n != 0 {
		t.Error("matched a variable")
	}
	if _, n := BindLocal(text+"      - 5432:5433\n", "5432", "tcp"); n != 2 {
		t.Error("didn't notice the port twice")
	}
}

func TestParseUnixStamp(t *testing.T) {
	if got, ok := parseUnixStamp("@1793792067\n"); !ok || got.Unix() != 1793792067 {
		t.Errorf("got %v %v", got, ok)
	}
	for _, bad := range []string{"", "n/a", "@0"} {
		if _, ok := parseUnixStamp(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestAddMount(t *testing.T) {
	// 1. Existing volumes: block (exact shape of cloudflared/compose.yaml).
	withVols := "services:\n  cloudflared:\n    image: cloudflare/cloudflared:latest\n    volumes:\n      - /home/debian/apps/ntfy/run:/run/ntfy:ro\n"
	out, changed, err := AddMount(withVols, "cloudflared", "/run/opsie-mcp")
	if err != nil || !changed {
		t.Fatalf("AddMount with existing volumes: changed=%v err=%v", changed, err)
	}
	want := "services:\n  cloudflared:\n    image: cloudflare/cloudflared:latest\n    volumes:\n      - /home/debian/apps/ntfy/run:/run/ntfy:ro\n      - /run/opsie-mcp:/run/opsie-mcp:ro\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}

	// 2. Idempotent when already mounted.
	out2, changed2, err := AddMount(out, "cloudflared", "/run/opsie-mcp")
	if err != nil || changed2 || out2 != out {
		t.Fatalf("AddMount should be idempotent: changed=%v err=%v", changed2, err)
	}

	// 3. No volumes: block yet, with a second service after it.
	noVols := "services:\n  cloudflared:\n    image: cloudflare/cloudflared:latest\n    restart: unless-stopped\n\n  other:\n    image: nginx\n"
	out3, changed3, err := AddMount(noVols, "cloudflared", "/run/opsie-mcp")
	if err != nil || !changed3 {
		t.Fatalf("AddMount without volumes: changed=%v err=%v", changed3, err)
	}
	want3 := "services:\n  cloudflared:\n    image: cloudflare/cloudflared:latest\n    restart: unless-stopped\n    volumes:\n      - /run/opsie-mcp:/run/opsie-mcp:ro\n\n  other:\n    image: nginx\n"
	if out3 != want3 {
		t.Fatalf("got:\n%s\nwant:\n%s", out3, want3)
	}

	// 4. Handles inline comments and `volumes: []`.
	inlineVols := "services: # apps\n  cloudflared: # tunnel\n    image: cloudflare/cloudflared:latest\n    volumes: [] # none yet\n"
	out4, changed4, err := AddMount(inlineVols, "cloudflared", "/run/opsie-mcp")
	if err != nil || !changed4 {
		t.Fatalf("AddMount with volumes: []: changed=%v err=%v", changed4, err)
	}
	want4 := "services: # apps\n  cloudflared: # tunnel\n    image: cloudflare/cloudflared:latest\n    volumes:\n      - /run/opsie-mcp:/run/opsie-mcp:ro\n"
	if out4 != want4 {
		t.Fatalf("got:\n%s\nwant:\n%s", out4, want4)
	}

	// 5. Preserves multi-line long-form volume syntax (inserts at end of volumes block).
	longVols := "services:\n  cloudflared:\n    image: cloudflare/cloudflared:latest\n    volumes:\n      - type: bind\n        source: /home/debian/apps/ntfy/run\n        target: /run/ntfy\n        read_only: true\n"
	out5, changed5, err := AddMount(longVols, "cloudflared", "/run/opsie-mcp")
	if err != nil || !changed5 {
		t.Fatalf("AddMount with long-form volumes: changed=%v err=%v", changed5, err)
	}
	want5 := longVols + "      - /run/opsie-mcp:/run/opsie-mcp:ro\n"
	if out5 != want5 {
		t.Fatalf("got:\n%s\nwant:\n%s", out5, want5)
	}

	// 6. Rejects non-/run/ paths in opComposeMount.
	for _, bad := range []string{"", "/", "/etc", "/home/debian", "/run", "/run/../etc"} {
		if _, err := opComposeMount(t.Context(), map[string]string{"project": "cloudflared", "service": "cloudflared", "dir": bad}); err == nil {
			t.Errorf("expected opComposeMount to reject %q", bad)
		}
	}
}
