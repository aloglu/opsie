package health

import (
	"fmt"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/human"
)

// BackupRun is how a nightly backup of one app went.
type BackupRun struct {
	Project string    `json:"project"`
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Err     string    `json:"err,omitempty"`
	Path    string    `json:"path,omitempty"`
	Size    uint64    `json:"size,omitempty"`
	// Opened is whether the check after it read it all the way through;
	// without the key, it only compares the checksum.
	Opened bool `json:"opened,omitempty"`
	Files  int  `json:"files,omitempty"`
	// Copied is whether it went off the server too, when that's set up.
	Copied  bool   `json:"copied,omitempty"`
	CopyErr string `json:"copy_err,omitempty"`
}

// Nightly is the nightly backup setup and what it last did.
type Nightly struct {
	Apps []string
	At   string
	// Every is how many days apart they are; 0 and 1 are every night.
	Every int
	Runs  []BackupRun
	// Running is whether the background service is there to do it.
	Running bool
}

func (n Nightly) last(project string) (BackupRun, bool) {
	for _, r := range n.Runs {
		if r.Project == project {
			return r, true
		}
	}
	return BackupRun{}, false
}

func nightlyBackups(n Nightly, now time.Time) []Result {
	if len(n.Apps) == 0 {
		return nil
	}
	r := Result{ID: "backups", Title: "Scheduled backups", Status: OK, Over: "Scheduled backups work again"}
	fix := Fix{Label: "Background checks", Say: "what makes the backups", Special: "open:settings:result:watcher"}
	if !n.Running {
		r.Status, r.Summary, r.Says = Warn, "not running", "Scheduled backups aren't being made"
		r.Detail = []string{"Scheduled backups of " + strings.Join(n.Apps, ", ") + " are run by the background checks, which aren't running, so none are being made."}
		r.Fixes = []Fix{fix}
		return []Result{r}
	}
	var failed, stale, never, good, uncopied []string
	for _, app := range n.Apps {
		run, ok := n.last(app)
		switch {
		case !ok:
			never = append(never, app)
		case !run.OK:
			failed = append(failed, app+" ("+run.Err+")")
		case now.Sub(run.At) > time.Duration(max(n.Every, 1)*24+6)*time.Hour:
			stale = append(stale, app+" ("+human.Duration(now.Sub(run.At))+" ago)")
		default:
			good = append(good, app)
			if run.CopyErr != "" {
				uncopied = append(uncopied, app+" ("+run.CopyErr+")")
			}
		}
	}
	switch {
	case len(failed) > 0:
		r.Status, r.Summary = Crit, human.Plural(len(failed), "failed", "failed")
		r.Says = theBackups(failed, "failed", "failed")
		r.Detail = append(r.Detail, "The last scheduled backup failed for "+strings.Join(failed, ", ")+". Open the app's backups to try again.")
	case len(stale) > 0:
		r.Status, r.Summary, r.Says = Warn, "missed", theBackups(stale, "was missed", "were missed")
		over := "over a day"
		if n.Every > 1 {
			over = "over " + human.Plural(n.Every, "day", "days")
		}
		r.Detail = append(r.Detail, "No backup in "+over+" for "+strings.Join(stale, ", ")+". The server may have been off or busy at "+n.At+"; a backup is only started within two hours of that time.")
	case len(uncopied) > 0:
		r.Status, r.Summary, r.Says = Warn, "not copied off", theBackups(uncopied, "wasn't copied off the server", "weren't copied off the server")
		r.Detail = append(r.Detail, "The backups were made, but copying them off the server failed for "+strings.Join(uncopied, ", ")+". If this server is lost, so are they.")
	case len(good) == 0:
		r.Status, r.Summary = Info, "first at "+n.At
		r.Detail = append(r.Detail, "The first scheduled backup of "+strings.Join(never, ", ")+" runs at "+n.At+".")
	default:
		r.Summary = human.Plural(len(good), "app", "apps") + " backed up"
		if len(never) > 0 {
			r.Detail = append(r.Detail, strings.Join(never, ", ")+" will be backed up for the first time at "+n.At+".")
		}
	}
	var lines []string
	for _, app := range n.Apps {
		if run, ok := n.last(app); ok && run.OK {
			check := "checksum checked"
			if run.Opened {
				check = "read back in full"
			}
			if run.Copied {
				check += ", copied off"
			}
			lines = append(lines, app+": "+human.Duration(now.Sub(run.At))+" ago, "+human.Bytes(run.Size)+", "+check)
		}
	}
	if len(lines) > 0 {
		r.Detail = append(r.Detail, strings.Join(lines, "; ")+".")
	}
	often := "every night"
	switch {
	case n.Every == 7:
		often = "once a week"
	case n.Every > 1:
		often = "every " + human.Plural(n.Every, "day", "days")
	}
	r.Detail = append(r.Detail, "They run "+often+" at "+n.At+".")
	for _, app := range n.Apps {
		r.Fixes = append(r.Fixes, Fix{Label: "Backups of " + app, Special: "backup:" + app})
	}
	return []Result{r}
}

// theBackups is a sentence about the backups of some apps, each with more
// about it in brackets.
func theBackups(apps []string, one, more string) string {
	if len(apps) == 1 {
		app, _, _ := strings.Cut(apps[0], " (")
		return "The backup of " + app + " " + one
	}
	return fmt.Sprintf("%d backups %s", len(apps), more)
}
