package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
	tea "github.com/aloglu/opsie/internal/term"
)

// Going back after an update that worked: which images an app ran before is in
// the audit log, whoever updated it, and an update leaves them on the server.

// wayBack is what an app ran before its last update.
type wayBack struct {
	// images are the ones that are others now, as "ref=id" pairs.
	images []string
	// version names them, if they're all one version.
	version string
	// at is when it was updated.
	at time.Time
}

// ids are the images themselves.
func (w wayBack) ids() []string {
	out := make([]string, len(w.images))
	for i, pair := range w.images {
		_, out[i], _ = strings.Cut(pair, "=")
	}
	return out
}

// wayBackOf is what an app can go back to: what it ran before the last update
// that changed something, unless it went back already. One whose Compose file
// names other images now isn't gone back to by this.
func (m *Model) wayBackOf(project string) (wayBack, bool) {
	now := map[string]string{} // ref to image
	for _, c := range m.facts.Containers {
		if c.Project == project && c.ImageID != "" {
			now[c.Image] = c.ImageID
		}
	}
	for _, a := range m.auditList() {
		if a.Args["project"] != project {
			continue
		}
		if a.Action == "compose.rollback" && a.Result == "ok" {
			return wayBack{}, false
		}
		if a.Action != "compose.update" || len(a.Was) == 0 {
			continue
		}
		out := wayBack{at: a.Time}
		var versions []string
		for _, was := range a.Was {
			if is, there := now[was.Ref]; there && is != was.ID {
				out.images = append(out.images, was.Ref+"="+was.ID)
				if !slices.Contains(versions, was.Version) {
					versions = append(versions, was.Version)
				}
			}
		}
		if len(out.images) > 0 {
			if len(versions) == 1 {
				out.version = versions[0]
			}
			return out, true
		}
	}
	return wayBack{}, false
}

// rollBackFix goes back to what an app ran before its last update, or is nil.
func (m *Model) rollBackFix(project string) *health.Fix {
	w, ok := m.wayBackOf(project)
	if !ok {
		return nil
	}
	day := w.at.Local().Format("2 Jan")
	say, to := "to what ran before "+day, "what ran before the update of "+day
	if w.version != "" {
		if long := "to " + w.version + ", from before " + day; design.Width(long) <= health.MostSay {
			say = long
		}
		to = w.version + ", which ran before the update of " + day
	}
	ask := "Go back to " + to + "? Its data stays as it is now. An older version can't always read what a newer one saved."
	if bk, ok := m.backupBefore(project, w.at); ok {
		ask += " If it doesn't start, restore its backup of " + m.backupWhen(bk) + ", from before the update."
	} else {
		ask += " There's no backup from before the update."
	}
	return &health.Fix{Label: "Roll back", Say: say, Op: "compose.rollback", Danger: true, Confirm: ask, Done: "Rolled back " + project,
		Args: map[string]string{"project": project, "images": strings.Join(w.images, " "), "left": m.leaving(project)}}
}

// askRollBack asks about going back, from the screen of the update that was
// just done.
func (m *Model) askRollBack(project string) tea.Cmd {
	back := m.rollBackFix(project)
	if back == nil {
		return nil
	}
	m.modal.job = nil
	return m.chooseFix(*back)
}

// backupBefore is when an app was last backed up before a time, if that was in
// the day before it.
func (m *Model) backupBefore(project string, at time.Time) (time.Time, bool) {
	for _, bk := range m.projectBackups(project) {
		if d := at.Sub(bk.Created); d >= 0 && d < 24*time.Hour {
			return bk.Created, true
		}
	}
	return time.Time{}, false
}

// leaving are the newest images of an app's containers, as the registries say,
// as "ref=digest" pairs. It's kept with going back, so that opsie doesn't
// suggest the update that was left again, only the one after it.
func (m *Model) leaving(project string) string {
	var out []string
	for _, k := range m.facts.ImageChecks {
		c, ok := m.container(k.Container)
		if pair := k.Ref + "=" + k.Remote; ok && c.Project == project && k.Remote != "" && !slices.Contains(out, pair) {
			out = append(out, pair)
		}
	}
	return strings.Join(out, " ")
}

// skipLeft takes the updates that were left off the news.
func (m *Model) skipLeft() {
	left := audit.Left(m.auditList())
	if len(left) == 0 {
		return
	}
	checks := slices.Clone(m.facts.ImageChecks)
	for i, k := range checks {
		if c, ok := m.container(k.Container); ok && k.Newer && slices.Contains(left[c.Project], k.Ref+"="+k.Remote) {
			checks[i].Newer = false
		}
	}
	m.facts.ImageChecks = checks
}

// wentBack is when an app was rolled back, and by whom, if that's the last that
// was done to what it runs.
func (m *Model) wentBack(project string) (audit.Done, bool) {
	i := slices.IndexFunc(m.auditList(), func(a audit.Done) bool {
		return a.Args["project"] == project && a.Decides()
	})
	if i < 0 || m.auditList()[i].Action != "compose.rollback" {
		return audit.Done{}, false
	}
	return m.auditList()[i], true
}

// onlyBackBy are the apps that can be rolled back, but not without these
// images.
func (m *Model) onlyBackBy(images []priv.UnusedImage) []string {
	var out []string
	for _, p := range m.projects() {
		w, _ := m.wayBackOf(p.name)
		if slices.ContainsFunc(w.ids(), func(id string) bool {
			return slices.ContainsFunc(images, func(i priv.UnusedImage) bool {
				short := strings.TrimPrefix(i.ID, "sha256:")
				return short != "" && strings.HasPrefix(strings.TrimPrefix(id, "sha256:"), short)
			})
		}) {
			out = append(out, p.name)
		}
	}
	return out
}
