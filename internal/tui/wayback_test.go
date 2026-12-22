package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/backup"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
)

func imageID(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// logged puts an action in the audit log.
func logged(t *testing.T, m *Model, e audit.Entry) {
	t.Helper()
	if e.Result == "" {
		e.Result = "ok"
	}
	if err := audit.Log(m.env.Paths.AuditLog(), e); err != nil {
		t.Fatal(err)
	}
}

func rollBackOf(m *Model, key string) *health.Fix {
	d := m.detailFor(key)
	if i := slices.IndexFunc(d.fixes, func(f health.Fix) bool { return f.Label == "Roll back" }); i >= 0 {
		return &d.fixes[i]
	}
	return nil
}

// An app that was updated can be rolled back to what it ran before, from its
// card, as long as those images are there.
func TestRollBackAfterAnUpdate(t *testing.T) {
	m := testModel(t)
	for i, c := range m.facts.Containers {
		if c.Project == "site" {
			m.facts.Containers[i].ImageID = imageID("b")
		}
	}
	if rollBackOf(m, "proj:site") != nil {
		t.Fatal("it can be rolled back without an update")
	}

	at := time.Now().Add(-3 * time.Hour)
	update := map[string]string{"project": "site", "mode": "pull"}
	logged(t, m, audit.Entry{Time: at.Add(-240 * time.Hour), Action: "compose.update", Args: update, Was: []audit.Image{{Ref: "nginx:1.27", ID: imageID("0"), Version: "1.27.0"}}})
	logged(t, m, audit.Entry{Time: at, Action: "compose.update", Args: update,
		Was: []audit.Image{{Ref: "nginx:1.27", ID: imageID("a"), Version: "1.27.1"}, {Ref: "postgres:17", ID: imageID("b")}, {Ref: "gone:1", ID: imageID("c")}}})
	// One that found nothing new isn't what to go back over.
	logged(t, m, audit.Entry{Time: at.Add(time.Hour), Action: "compose.update", Args: update,
		Was: []audit.Image{{Ref: "nginx:1.27", ID: imageID("b"), Version: "1.27.2"}}})

	m.facts.ImageChecks = []registry.Check{{Container: "web", Ref: "nginx:1.27", Remote: "sha256:new"}}
	f := rollBackOf(m, "proj:site")
	if f == nil {
		t.Fatal("it can't be rolled back")
	}
	if f.Args["images"] != "nginx:1.27="+imageID("a") {
		t.Errorf("it goes back to %q", f.Args["images"])
	}
	if f.Args["left"] != "nginx:1.27=sha256:new" {
		t.Errorf("it leaves %q", f.Args["left"])
	}
	day := at.Local().Format("2 Jan")
	if f.Say != "to 1.27.1, from before "+day || !f.Danger || !strings.Contains(f.Confirm, "There's no backup from before the update.") {
		t.Errorf("it says %q and asks %q", f.Say, f.Confirm)
	}

	// The backup that's made with an update is the one to restore.
	m.bk.b.List = []priv.BackupInfo{{Manifest: backup.Manifest{Project: "site", Created: at.Add(-time.Minute)}}}
	if f = rollBackOf(m, "proj:site"); !strings.Contains(f.Confirm, "restore its backup of "+m.backupWhen(at.Add(-time.Minute))) {
		t.Errorf("it doesn't name the backup: %q", f.Confirm)
	}

	// Cleaning up says what goes with it.
	if text := bodyOf(m, "prune"); strings.Contains(text, "roll back") {
		t.Errorf("cleaning up removes nothing it could go back to:\n%s", text)
	}
	m.dock.unused = []priv.UnusedImage{{ID: imageID("a"), Size: 1 << 30}}
	if text := bodyOf(m, "prune"); !strings.Contains(text, "you can't roll back anymore: site.") {
		t.Errorf("cleaning up doesn't say what can't be rolled back:\n%s", text)
	}

	// After it, there's nothing to go back to.
	st := m.dock.preflight["site"]
	st.p.Missing = []string{imageID("a")}
	m.dock.preflight["site"] = st
	if rollBackOf(m, "proj:site") != nil {
		t.Error("it can be rolled back to an image that's gone")
	}
}

// What an app was rolled back from isn't suggested as an update again, but
// what comes after it is.
func TestTheUpdateThatWasLeft(t *testing.T) {
	m := testModel(t)
	args := map[string]string{"project": "site", "images": "nginx:1.27=" + imageID("a"), "left": "nginx:1.27=sha256:bad"}
	logged(t, m, audit.Entry{Time: time.Now().Add(-2 * time.Hour), Action: "compose.update", Args: map[string]string{"project": "site", "mode": "pull"},
		Was: []audit.Image{{Ref: "nginx:1.27", ID: imageID("a")}}})
	logged(t, m, audit.Entry{Time: time.Now().Add(-time.Hour), Action: "compose.rollback", Args: args})
	m.facts.Containers[0].ImageID = imageID("a")

	found := func(remote string) bool {
		m.facts.ImageChecks = []registry.Check{{Container: "web", Ref: "nginx:1.27", Newer: true, Remote: remote}}
		m.skipLeft()
		_, ok := m.newImage("web")
		return ok
	}
	if found("sha256:bad") {
		t.Error("it suggests the update that was left")
	}
	if !found("sha256:next") {
		t.Error("it doesn't suggest the one after it")
	}
	if rollBackOf(m, "proj:site") != nil {
		t.Error("it can be rolled back twice")
	}
	if text := bodyOf(m, "proj:site"); !strings.Contains(text, "You rolled it back on") {
		t.Errorf("its card doesn't say it was rolled back:\n%s", text)
	}

	// Making it anew with the images it has isn't an update.
	logged(t, m, audit.Entry{Time: time.Now().Add(-time.Minute), Action: "compose.update", Args: map[string]string{"project": "site", "mode": "recreate"}})
	if found("sha256:bad") {
		t.Error("made anew, it suggests the update that was left")
	}

	// Updating it is a new decision.
	logged(t, m, audit.Entry{Action: "compose.update", Args: map[string]string{"project": "site", "mode": "pull"}})
	if !found("sha256:bad") {
		t.Error("it's still left after an update")
	}
}

// An update that worked can be rolled back from its own screen too. It asks
// first, and backing out leaves everything as it is.
func TestRollBackFromAFinishedUpdate(t *testing.T) {
	m, f := jobModel(t)
	last := &m.facts.Containers[len(m.facts.Containers)-1]
	last.ImageID, last.Version = imageID("a"), "1.36"
	f.list[0].ImageID, f.list[0].Version = imageID("a"), "1.36"
	m.modal = &modal{key: "proj:chores"}
	m.runFix(health.Fix{Label: "Update", Op: "compose.update", Args: map[string]string{"project": "chores", "mode": "pull"}, Danger: true})
	finishJob(t, m)
	if strings.Contains(actText(m), "Roll back") {
		t.Fatalf("nothing changed, but it can be rolled back:\n%s", actText(m))
	}
	last.ImageID, last.Version = imageID("b"), "1.37"
	if text := actText(m); !strings.Contains(text, "Roll back · to 1.36, from before") {
		t.Fatalf("it can't be rolled back:\n%s", text)
	}
	choose(t, m, "Roll back")
	if m.modal.stage != stageConfirm || m.running() != nil {
		t.Fatal("it doesn't ask first")
	}
	arrow(m, "esc")
	if m.modal == nil || m.modal.stage != stageView || m.running() != nil {
		t.Fatal("backing out doesn't lead to the app")
	}
	m.chooseFix(*m.rollBackFix("chores"))
	choose(t, m, "Roll back")
	if j := m.running(); j == nil || j.fix.Op != "compose.rollback" {
		t.Fatal("it isn't rolled back")
	}
	finishJob(t, m)
	if a := m.auditList()[0]; a.Action != "compose.rollback" || audit.Describe(a.Entry) != "Rolled back chores" {
		t.Errorf("the audit log says %q", audit.Describe(a.Entry))
	}
}

// A failed update has Roll back once on the app's card: the one that knows
// how far it got.
func TestOneRollBack(t *testing.T) {
	m, f := jobModel(t)
	last := &m.facts.Containers[len(m.facts.Containers)-1]
	last.ImageID, last.ConfigFiles, last.WorkingDir = imageID("a"), "/srv/chores/compose.yaml", "/srv/chores"
	f.list[0].ImageID = imageID("a")
	m.dock.preflight["chores"] = preflightState{p: priv.Preflight{Free: 20 << 30, Images: 1 << 30, MemAvailable: 2 << 30}}
	m.modal = &modal{key: "proj:chores"}
	m.runFix(health.Fix{Label: "Update", Op: "compose.update", Args: map[string]string{"project": "chores", "mode": "pull"}, Danger: true})
	m.running().steps[2].do = func(context.Context, *job) error { return errors.New("worker isn't running") }
	finishJob(t, m)
	last.ImageID = imageID("b")
	n := 0
	for _, label := range fixLabels(m.detailFor("proj:chores")) {
		if label == "Roll back" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("it has Roll back %d times", n)
	}
}
