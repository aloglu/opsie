package tui

import (
	"slices"
	"testing"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// The apps that aren't backed up are a list, each opening its backups, where
// it can be said that it needs none.
func TestAppsWithoutBackups(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 40
	for _, app := range []string{"wiki", "chat"} {
		m.facts.Containers = append(m.facts.Containers, priv.Container{Name: app, Project: app, WorkingDir: "/home/debian/apps/" + app, State: "running", Image: "x"})
	}
	key := "result:" + health.UnsavedID
	there := func() bool {
		return slices.ContainsFunc(m.results, func(r health.Result) bool { return r.ID == health.UnsavedID })
	}
	m.bk = backupsState{}
	if m.evaluate(); there() {
		t.Error("it warns before it has looked")
	}
	m.Update(backupsMsg{})
	if !there() {
		t.Fatal("no warning")
	}
	d := m.detailFor(key)
	if d.title != "3 apps aren't backed up" || len(d.links) != 3 || d.links[0].key != "backup:chat" || d.links[0].say != "never" {
		t.Fatalf("%q %+v", d.title, d.links)
	}
	if !slices.ContainsFunc(m.alerts(), func(r health.Result) bool { return r.ID == health.UnsavedID }) || resultTab(health.UnsavedID) != tabSettings {
		t.Error("it isn't on Overview, or on Settings")
	}

	// This one needs none, and it can be taken back.
	warn := fixCalled(t, m, "backup:chat", health.NoWarning)
	m.openItem(tabNow, key)
	m.openLink("backup:chat")
	m.chooseFix(warn)
	if d := m.detailFor(key); d.title != "2 apps aren't backed up" {
		t.Errorf("then it's %q", d.title)
	}
	if again := fixCalled(t, m, "backup:chat", health.WarnAgain); again.Special != "config:remove" {
		t.Errorf("%+v", again)
	}
	// Neither do the rest.
	m.chooseFix(fixCalled(t, m, key, health.NoWarning))
	cfg, err := config.Load(m.env.Paths.ConfigFile())
	if err != nil || !slices.Equal(cfg.Backup.Skip, []string{"chat", "site", "wiki"}) || there() {
		t.Errorf("%q %v", cfg.Backup.Skip, err)
	}
}
