package config

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil || !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("%+v %v", cfg, err)
	}
}

func TestPartialFileKeepsOtherDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("refresh_seconds = 5\n[thresholds]\ndisk_warn = 70\nload_crit = -1\n"), 0o600)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	d := Default()
	if cfg.RefreshSeconds != 5 || cfg.Thresholds.DiskWarn != 70 || cfg.Thresholds.DiskCrit != d.Thresholds.DiskCrit || cfg.Thresholds.LoadCrit != d.Thresholds.LoadCrit {
		t.Fatalf("%+v", cfg)
	}
}

func TestBrokenFileStillStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("refresh_seconds = = 5"), 0o600)
	cfg, err := Load(path)
	if err == nil || !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("want defaults and an error, got %+v %v", cfg, err)
	}
}

func TestQuietHours(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 10, h, m, 0, 0, time.UTC) }
	n := Notify{QuietHours: "23:00-08:00"}
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{at(23, 30), true}, {at(3, 0), true}, {at(8, 0), false}, {at(12, 0), false}, {at(22, 59), false}} {
		if got := n.Quiet(c.t); got != c.want {
			t.Errorf("%v: %v", c.t, got)
		}
	}
	if (Notify{QuietHours: "12:00-14:00"}).Quiet(at(15, 0)) || !(Notify{QuietHours: "12:00-14:00"}).Quiet(at(13, 0)) {
		t.Error("same-day range")
	}
	if (Notify{QuietHours: "nonsense"}).Quiet(at(3, 0)) {
		t.Error("bad value should mean no quiet hours")
	}
	c := Default()
	c.Notify.QuietHours = "late"
	c.Notify.TelegramToken = "x"
	if len(c.Problems()) != 2 {
		t.Errorf("problems %v", c.Problems())
	}
}

func TestOldSettingsAndApps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	// Settings opsie had before its designs, and any it doesn't know, are
	// left alone: they were right when they were written.
	os.WriteFile(path, []byte("theme = \"dusk\"\nbackground = \"light\"\nappearance = \"sepia\"\napps_dir = \"~/srv\"\n[charts]\nstyle = \"braille\"\n"), 0o600)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if p := cfg.Problems(); len(p) != 0 {
		t.Errorf("problems %v", p)
	}
	if got := cfg.Apps("/home/me"); got != "/home/me/srv" {
		t.Error(got)
	}
	for in, want := range map[string]string{"~": "/home/me", "apps": "/home/me/apps", "/srv/apps/": "/srv/apps"} {
		if got := (Config{AppsDir: in}).Apps("/home/me"); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	if Default().Apps("/home/me") != "/home/me/apps" {
		t.Error("default apps dir")
	}
}

func TestOpenRouterKeyIsOneOrSeveral(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for text, want := range map[string]Keys{
		`openrouter_key = "sk-a"`:                                    {{Secret: "sk-a"}},
		`openrouter_key = ""`:                                        {},
		`openrouter_key = ["sk-a", " sk-b ", "", "sk-a"]`:            {{Secret: "sk-a"}, {Secret: "sk-b"}},
		`openrouter_key = ["Side project = sk-a", "x=sk-a", "sk-b"]`: {{Name: "Side project", Secret: "sk-a"}, {Secret: "sk-b"}},
	} {
		os.WriteFile(path, []byte("[agents]\n"+text+"\n"), 0o600)
		cfg, err := Load(path)
		if err != nil || !reflect.DeepEqual(cfg.Agents.OpenRouterKey, want) {
			t.Errorf("%s: %q %v", text, cfg.Agents.OpenRouterKey, err)
		}
	}
	// A list written by Settings reads back, and replaces a single key.
	os.WriteFile(path, []byte("[agents]\nopenrouter_key = \"sk-a\"\n"), 0o600)
	if err := Set(path, "agents.openrouter_key", []string{"work=sk-a", "sk-b"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || !reflect.DeepEqual(cfg.Agents.OpenRouterKey, Keys{{Name: "work", Secret: "sk-a"}, {Secret: "sk-b"}}) {
		t.Fatalf("%q %v", cfg.Agents.OpenRouterKey, err)
	}
	if v, ok := cfg.Values()["agents.openrouter_key"].([]any); !ok || len(v) != 2 || v[0] != "work=sk-a" {
		t.Errorf("values: %#v", cfg.Values()["agents.openrouter_key"])
	}
}

func TestSiteAlertAfter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for text, want := range map[string]int{
		"":                                    2, // the default
		"[sites]\nalert_after_minutes = 0\n":  0, // first bad visit
		"[sites]\nalert_after_minutes = 10\n": 10,
		"[sites]\nalert_after_minutes = 99\n": 2, // out of range
		"[sites]\nalert_after_minutes = -1\n": 2,
	} {
		os.WriteFile(path, []byte(text), 0o600)
		cfg, err := Load(path)
		if err != nil || cfg.Sites.AlertAfterMinutes != want || cfg.Sites.AlertAfter() != time.Duration(want)*time.Minute {
			t.Errorf("%q: got %d %v, want %d", text, cfg.Sites.AlertAfterMinutes, err, want)
		}
	}
}

func TestSiteVisitMinutes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for text, want := range map[string]int{
		"":                              2, // the default
		"[sites]\nvisit_minutes = 1\n":  1,
		"[sites]\nvisit_minutes = 15\n": 15,
		"[sites]\nvisit_minutes = 0\n":  2, // out of range
		"[sites]\nvisit_minutes = 61\n": 2,
	} {
		os.WriteFile(path, []byte(text), 0o600)
		cfg, err := Load(path)
		if err != nil || cfg.Sites.VisitMinutes != want || cfg.Sites.Visit() != time.Duration(want)*time.Minute {
			t.Errorf("%q: got %d %v, want %d", text, cfg.Sites.VisitMinutes, err, want)
		}
	}
}

func TestConfigProblemsChecksMCPListen(t *testing.T) {
	for _, bad := range []string{"0.0.0.0:7337", "8.8.8.8:7337", "unix:relative.sock"} {
		cfg := Default()
		cfg.MCP.Listen = bad
		if len(cfg.Problems()) == 0 {
			t.Fatalf("expected problem for invalid mcp.listen %q", bad)
		}
	}
	for _, good := range []string{"127.0.0.1:7337", "172.18.0.1:7337", "unix:/run/opsie-mcp/mcp.sock"} {
		cfg := Default()
		cfg.MCP.Listen = good
		if probs := cfg.Problems(); len(probs) != 0 {
			t.Fatalf("unexpected problems for valid mcp.listen %q: %v", good, probs)
		}
	}
}

// What a file says that can't be right goes back to how it comes.
func TestImpossibleSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	d := Default()
	for _, v := range []string{"nan", "-5.0", "inf", "1e300"} {
		text := "refresh_seconds = " + v + "\n[sites]\nslow_seconds = " + v + "\n[agents]\nlow_percent = " + v + "\n[notify]\nrepeat_hours = " + v + "\n"
		if v == "nan" || v == "-5.0" {
			text += "[thresholds]\ndisk_warn = " + v + "\nload_crit = " + v + "\n"
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if c.RefreshSeconds != d.RefreshSeconds || c.Sites.SlowSeconds != d.Sites.SlowSeconds || c.Agents.LowPercent != d.Agents.LowPercent || c.Notify.RepeatHours != 12 || c.Thresholds != d.Thresholds {
			t.Errorf("with %s it's %v, %v, %v, %v, %+v", v, c.RefreshSeconds, c.Sites.SlowSeconds, c.Agents.LowPercent, c.Notify.RepeatHours, c.Thresholds)
		}
	}
}

// The guides have every setting, and as it comes.
func TestTheGuidesHaveEverySetting(t *testing.T) {
	var text string
	for _, name := range []string{"configuration.md", "background-checks.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "docs", name))
		if err != nil {
			t.Fatal(err)
		}
		_, block, _ := strings.Cut(string(data), "```toml\n")
		block, _, _ = strings.Cut(block, "```")
		text += block + "\n"
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	said, comes := c.Values(), Default().Values()
	examples := map[string]bool{"backup.ssh_port": true, "backup.dir": true, "design": true, "notify.ntfy_url": true} // what it is without one, or an example
	for key, v := range comes {
		name := key[strings.LastIndex(key, ".")+1:]
		if !regexp.MustCompile(`(?m)^` + name + ` = `).MatchString(text) {
			t.Errorf("%s isn't in the guides", key)
		} else if !examples[key] && !reflect.DeepEqual(said[key], v) {
			t.Errorf("%s is %#v, and the guides say %#v", key, v, said[key])
		}
	}
}
