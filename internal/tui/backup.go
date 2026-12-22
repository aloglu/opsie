package tui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/backup"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
)

type backupsState struct {
	loading bool
	at      time.Time
	b       priv.Backups
	err     string
}

// appSize is how much an app has to back up, measured when its Backups
// screen opens.
type appSize struct {
	loading bool
	at      time.Time
	bytes   uint64
	ok      bool
}

type appSizeMsg struct {
	project string
	bytes   uint64
	err     error
}

// measureApp adds up an app's folder and volumes, unless that was done a
// little while ago.
func (m *Model) measureApp(project string) tea.Cmd {
	if m.admin == nil || !m.admin.Alive() || project == "" {
		return nil
	}
	if m.appSizes == nil {
		m.appSizes = map[string]appSize{}
	}
	if s := m.appSizes[project]; s.loading || (!s.at.IsZero() && time.Since(s.at) < 10*time.Minute) {
		return nil
	}
	m.appSizes[project] = appSize{loading: true}
	admin := m.admin
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		var out priv.BackupSize
		err := admin.Call(ctx, "backup.size", map[string]string{"project": project}, &out)
		return appSizeMsg{project: project, bytes: out.Bytes, err: err}
	}
}

func (m *Model) appMeasured(msg appSizeMsg) {
	m.appSizes[msg.project] = appSize{at: time.Now(), bytes: msg.bytes, ok: msg.err == nil}
}

// backupsTotal adds up the backups in the folder: of one app, or of all
// when project is "".
func (m *Model) backupsTotal(project string) (n int, bytes uint64) {
	for _, bk := range m.bk.b.List {
		if project == "" || bk.Project == project {
			n++
			bytes += bk.Size
		}
	}
	return n, bytes
}

// schedule says how often the scheduled backups run.
func schedule(cfg config.Backup) string {
	switch cfg.EveryDays {
	case 0, 1:
		return "every night"
	case 7:
		return "once a week"
	}
	return "every " + strconv.Itoa(cfg.EveryDays) + " days"
}

// offServerCost says what copies off the server add up to, for someone
// paying for the space: per copy, per week on the schedule, and whether
// anything ever clears the old ones. per is one backup's size.
func offServerCost(cfg config.Backup, per uint64, scheduled bool) string {
	if per == 0 {
		return ""
	}
	out := "Each copy off the server is about " + human.Bytes(per) + "."
	if scheduled {
		weekly := per * 7 / uint64(max(cfg.EveryDays, 1))
		out = "Each copy off the server is about " + human.Bytes(per) + ": about " + human.Bytes(weekly) + " a week, backed up " + schedule(cfg) + "."
	}
	if cfg.KeepRemote > 0 {
		return out + " opsie keeps the last " + strconv.Itoa(cfg.KeepRemote) + " there, about " + human.Bytes(per*uint64(cfg.KeepRemote)) + " in all."
	}
	return out + " Nothing clears the old ones there, so it keeps growing; set Remote retention in Settings to cap it."
}

type backupsMsg struct {
	b   priv.Backups
	err error
}

// backupDir is where backups go.
func (m *Model) backupDir() string {
	home, _ := os.UserHomeDir()
	if d := strings.TrimSpace(m.env.Config.Backup.Dir); d != "" {
		return config.Expand(d, home)
	}
	return m.env.Paths.Backups
}

func (m *Model) loadBackups(again bool) tea.Cmd {
	s := &m.bk
	if s.loading || (!again && !s.at.IsZero() && time.Since(s.at) < 30*time.Second) {
		return nil
	}
	if m.admin == nil || !m.admin.Alive() {
		m.bk = backupsState{err: "Backups need admin access, which is locked: Docker's volumes belong to root.", at: time.Now()}
		return nil
	}
	s.loading = true
	admin, dir := m.admin, m.backupDir()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var b priv.Backups
		err := admin.Call(ctx, "backup.list", map[string]string{"dir": dir}, &b)
		return backupsMsg{b: b, err: err}
	}
}

func (m *Model) backupsUpdated(msg backupsMsg) {
	m.bk = backupsState{b: msg.b, at: time.Now()}
	if msg.err != nil {
		m.bk.err = msg.err.Error()
	}
}

// unsaved are the apps that aren't backed up.
func (m *Model) unsaved() []health.Unsaved {
	in := m.healthReadings()
	if !in.HaveSaved {
		return nil
	}
	return health.UnsavedApps(in.Facts, in.Nightly, in.Saved, m.now)
}

// unsavedLinks are those of a result about several, each opening its backups.
func (m *Model) unsavedLinks(r health.Result) []link {
	list := m.unsaved()
	if r.ID != health.UnsavedID || len(list) < 2 {
		return nil
	}
	out := make([]link, len(list))
	for i, u := range list {
		out[i] = link{key: "backup:" + u.App, name: u.App, say: u.Say(m.now)}
	}
	return out
}

// keyFile reads the secret keys kept on this server, and their public
// keys.
func (m *Model) keyFile() (secret string, public []string, ok bool) {
	return backup.ReadKeyFile(m.env.Paths.BackupKey())
}

// newBackupKey makes a key pair, adds the secret key to the key file and
// encrypts backups to the public key from now on. Older keys stay in the
// file, so older backups can still be restored.
func (m *Model) newBackupKey() tea.Cmd {
	secret, public, err := backup.NewKey()
	if err == nil {
		err = backup.AppendKey(m.env.Paths.BackupKey(), secret, public, "made")
	}
	if err == nil {
		err = config.Set(m.env.Paths.ConfigFile(), "backup.encrypt_to", public)
	}
	if err != nil {
		return m.setFlash("Couldn't make a key: "+err.Error(), flashError, 6*time.Second)
	}
	cfg, cerr := config.Load(m.env.Paths.ConfigFile())
	m.env.Config, m.env.ConfigErr = cfg, cerr
	m.modal = &modal{key: "backupkey"}
	return m.setFlash("Made a backup key. Save the secret key somewhere safe", flashOK, 6*time.Second)
}

func (m *Model) removeBackupKey() tea.Cmd {
	if err := os.Remove(m.env.Paths.BackupKey()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return m.setFlash("Couldn't remove the key: "+err.Error(), flashError, 6*time.Second)
	}
	m.modal = nil
	return m.setFlash("Removed the secret key from this server", flashOK, 5*time.Second)
}

// encryptionWord says how backups are encrypted, for the Settings row.
func (m *Model) encryptionWord() string {
	if m.env.Config.Backup.EncryptTo == "" {
		return "off"
	}
	if _, pub, ok := m.keyFile(); ok && slices.Contains(pub, m.env.Config.Backup.EncryptTo) {
		return "on · key on this server"
	}
	return "on"
}

// shortKey shows the start and end of a long key.
func shortKey(k string) string {
	if len(k) <= 20 {
		return k
	}
	return k[:9] + "…" + k[len(k)-6:]
}

func (m *Model) encryptionDetail(b *detailBuilder) detail {
	t := m.th
	plain := tea.NewStyle()
	to := m.env.Config.Backup.EncryptTo
	_, pub, haveFile := m.keyFile()
	if to == "" {
		b.text("Backups hold your apps' data, passwords included. Encrypted, only the secret key opens them, so copies kept elsewhere are safe.", plain)
		b.text("With age. Make a key here, or use your own public key.", t.subtle)
		return detail{title: "Backup encryption", headline: headline(t, health.Info, "off", "backups aren't encrypted"), body: b.body, fixes: []health.Fix{
			{Label: "Generate key", Special: "backupkey:new"},
			{Label: "Use own key", Say: "the public half of one you have", Special: "config:set", Args: map[string]string{"key": "backup.encrypt_to"},
				Input: &health.Input{Prompt: "Public key", Arg: "value", Kind: "agepub", Placeholder: "age1…"}},
		}}
	}
	b.text("New backups are encrypted. Without the secret key, nobody can restore them, you included.", plain)
	b.kv("Public key", shortKey(to))
	var fixes []health.Fix
	switch {
	case haveFile && slices.Contains(pub, to):
		b.kv("Secret key", "on this server, in "+tildePath(m.env.Paths.BackupKey()))
		b.text("Restores here use it on their own. Keep a copy elsewhere too, like a password manager: copies off the server need it. Then you can remove it from here, and restores ask for it.", t.subtle)
		fixes = append(fixes, health.Fix{Label: "Show key", Special: "backupkey:show"},
			health.Fix{Label: "Remove key", Special: "backupkey:remove", Danger: true,
				Confirm: "Remove the secret key from this server? Only do this if you've saved it somewhere else: without it, encrypted backups can't be restored. Restores will ask you to paste it."})
	case haveFile:
		b.kv("Secret key", "not on this server")
		b.text("The key file here doesn't have this key, so restoring asks you to paste it.", t.warnText)
	default:
		b.kv("Secret key", "not on this server")
		b.text("Restoring an encrypted backup asks you to paste its secret key.", t.subtle)
	}
	fixes = append(fixes,
		health.Fix{Label: "Replace key", Special: "backupkey:new", Danger: true,
			Confirm: "Make a new key and encrypt backups to it from now on? Backups made before still need the old secret key; it stays in the key file if it's there."},
		health.Fix{Label: "Turn off", Special: "config:unset", Args: map[string]string{"key": "backup.encrypt_to"}, Danger: true,
			Confirm: "Stop encrypting new backups? The ones already made stay encrypted and still need their key."})
	return detail{title: "Backup encryption", headline: headline(t, health.OK, "on", ""), body: b.body, fixes: fixes}
}

func (m *Model) backupKeyDetail(b *detailBuilder) detail {
	t := m.th
	secret, _, ok := m.keyFile()
	if !ok {
		b.text("There's no secret key on this server.", t.subtle)
		return detail{title: "Secret key", body: b.body}
	}
	b.text("Anyone with this key can open your backups; without it, nobody can. Save it in a password manager, or copy "+tildePath(m.env.Paths.BackupKey())+" off the server.", t.warnText)
	var keys []string
	for _, line := range strings.Split(secret, "\n") {
		if strings.HasPrefix(line, "AGE-SECRET-KEY-") {
			keys = append(keys, line)
		}
	}
	for i, k := range keys {
		word := "The key"
		if len(keys) > 1 {
			word = "Older key"
			if i == len(keys)-1 {
				word = "Newest key"
			}
		}
		b.heading(word)
		b.row(t.bold.Render(k))
	}
	b.text("If it wraps, copy all of it: spaces and line breaks are ignored when you paste it back.", t.dim)
	return detail{title: "Secret key", headline: headline(t, health.Info, "keep it safe", ""), body: b.body}
}

// projectBackups are the backups of one app, newest first.
func (m *Model) projectBackups(project string) []priv.BackupInfo {
	var out []priv.BackupInfo
	for _, b := range m.bk.b.List {
		if b.Project == project {
			out = append(out, b)
		}
	}
	return out
}

func (m *Model) backupWhen(at time.Time) string {
	return at.Local().Format("2 Jan 15:04")
}

func (m *Model) backupDetail(project string, b *detailBuilder) detail {
	t := m.th
	plain := tea.NewStyle()
	title := "Backups of " + project
	var containers []priv.Container
	running := 0
	for _, c := range m.facts.Containers {
		if c.Project == project {
			containers = append(containers, c)
			if c.State == "running" {
				running++
			}
		}
	}
	if len(containers) == 0 {
		b.text("This app has no containers anymore.", t.subtle)
	}
	var folder string
	var volumes, skipped []string
	seen := map[string]bool{}
	for _, c := range containers {
		if folder == "" {
			folder = c.WorkingDir
		}
		for _, mt := range c.Mounts {
			switch {
			case mt.Type == "volume" && mt.Name != "" && !seen[mt.Name]:
				seen[mt.Name] = true
				volumes = append(volumes, mt.Name)
			case mt.Type == "bind" && !seen[mt.Source]:
				seen[mt.Source] = true
				if folder != "" && mt.Source != folder && !strings.HasPrefix(mt.Source, folder+"/") {
					skipped = append(skipped, mt.Source)
				}
			}
		}
	}
	b.text("One file: the app's folder and its volumes.", plain)
	if folder != "" {
		b.kv("Folder", tildePath(folder))
	}
	if len(volumes) > 0 {
		b.kv("Volumes", strings.Join(volumes, ", "))
	} else {
		b.kv("Volumes", "none")
	}
	if len(skipped) > 0 {
		b.text("Not backed up, mounted from outside the app's folder: "+strings.Join(skipped, ", ")+".", t.warnText)
	}
	enc := "off" + t.dim.Render(" · turn it on in Settings")
	if to := m.env.Config.Backup.EncryptTo; to != "" {
		enc = "on" + t.dim.Render(" · "+shortKey(to))
	}
	b.kv("Encryption", enc)
	b.kv("Saved in", tildePath(m.backupDir())+t.dim.Render(" · keeps the last "+human.Plural(m.env.Config.Backup.Keep, "backup", "backups")))
	cfg := m.env.Config.Backup
	// What it costs in space, before any backup is made: the app's data
	// now, and what the kept backups add up to.
	var dataNow uint64
	switch s := m.appSizes[project]; {
	case s.loading:
		b.kv("App's data", t.dim.Render("measuring…"))
	case s.ok:
		dataNow = s.bytes
		b.kv("App's data", human.Bytes(s.bytes)+t.dim.Render(" now · a backup is compressed, so usually smaller"))
	}
	count, total := m.backupsTotal(project)
	var per uint64
	if count > 0 {
		per = m.projectBackups(project)[0].Size
		b.kv("Backups here", human.Bytes(total)+t.dim.Render(" · "+human.Plural(count, "backup", "backups")))
	} else if dataNow > 0 {
		per = dataNow
		b.kv("Backups here", "none yet"+t.dim.Render(" · up to "+human.Bytes(dataNow*uint64(cfg.Keep))+" with "+strconv.Itoa(cfg.Keep)+" kept"))
	}
	if offsite.Configured(cfg) {
		b.kv("Copies to", strings.Join(offsite.Where(cfg), ", "))
		if cfg.EncryptTo == "" {
			b.text("Copies leave the server unencrypted. Turn on Encryption in Settings.", t.warnText)
		}
		if cost := offServerCost(cfg, per, slices.Contains(cfg.Nightly, project)); cost != "" {
			b.text(cost, t.subtle)
		}
	} else {
		b.kv("Copies to", "only this server"+t.dim.Render(" · set up copies in Settings"))
	}
	nightlyOn := slices.Contains(cfg.Nightly, project)
	nightly := health.Fix{Label: "Schedule", Say: schedule(cfg) + " at " + cfg.At, Special: "config:add", Args: map[string]string{"key": "backup.nightly", "value": project},
		Done: project + " is backed up " + schedule(cfg) + " at " + cfg.At}
	if nightlyOn {
		word := schedule(cfg) + " · " + cfg.At
		for _, r := range m.watcher.Backups {
			if r.Project != project {
				continue
			}
			if r.OK {
				word += t.dim.Render(" · last " + human.Duration(m.now.Sub(r.At)) + " ago")
			} else {
				word += t.dangerText.Render(" · last one failed")
			}
		}
		b.kv("Scheduled", word)
		if !m.watcher.Running(m.now) {
			b.text("The background checks aren't running, so scheduled backups don't either.", t.warnText)
		}
		nightly = health.Fix{Label: "Unschedule", Say: "the ones there are stay", Special: "config:remove", Args: map[string]string{"key": "backup.nightly", "value": project},
			Done: project + " isn't backed up on a schedule anymore"}
	}

	// Without any backup, making one is what's called for.
	none := !m.bk.at.IsZero() && m.bk.err == "" && count == 0
	var fixes []health.Fix
	if folder != "" {
		args := func(stop string) map[string]string {
			return map[string]string{"project": project, "dir": m.backupDir(), "keep": strconv.Itoa(m.env.Config.Backup.Keep),
				"recipient": m.env.Config.Backup.EncryptTo, "stop": stop, "version": m.env.Version}
		}
		if running > 0 {
			fixes = append(fixes,
				health.Fix{Label: "Back up", Op: "backup.create", Args: args("1"), Danger: true, Wanted: none, Done: "Backed up " + project,
					Confirm: "Stop " + project + " while it's copied, then start it again? Stopping first means databases are saved whole. It's usually down for under a minute; a big app takes longer."},
				health.Fix{Label: "Live backup", Full: "Back up " + project + " without stopping", Op: "backup.create", Args: args(""), Done: "Backed up " + project,
					Confirm: "Back up " + project + " while it keeps running? Its databases may not be saved whole, and need repair after a restore."})
			b.text("In a live backup the app keeps running: a busy database may need repair after a restore.", t.dim)
		} else {
			fixes = append(fixes, health.Fix{Label: "Back up", Op: "backup.create", Args: args(""), Wanted: none, Done: "Backed up " + project})
		}
	}

	if folder != "" {
		fixes = append(fixes, nightly)
	}
	warn := health.Fix{Label: health.NoWarning, Say: "it doesn't need a backup", Special: "config:add", Args: map[string]string{"key": "backup.skip", "value": project}, Done: "opsie won't warn about it"}
	if slices.Contains(cfg.Skip, project) {
		b.text("It doesn't need a backup, you said, so opsie doesn't warn that it has none.", t.subtle)
		warn.Label, warn.Say, warn.Special, warn.Done = health.WarnAgain, "while it isn't backed up", "config:remove", "opsie warns about it again"
		fixes = append(fixes, warn)
	} else if slices.ContainsFunc(m.unsaved(), func(u health.Unsaved) bool { return u.App == project }) {
		fixes = append(fixes, warn)
	}
	s := m.bk
	var links []link
	switch {
	case s.err != "":
		b.text(s.err, t.dangerText)
		if m.admin == nil || !m.admin.Alive() {
			fixes = append([]health.Fix{{Label: "Unlock", Special: "unlock"}}, fixes...)
		}
	case s.at.IsZero():
		b.text("Looking for backups…", t.dim)
	default:
		list := m.projectBackups(project)
		if len(list) == 0 {
			b.text("There's no backup of it yet.", t.subtle)
		}
		for _, bk := range list {
			l := link{key: "bfile:" + bk.Path, name: m.backupWhen(bk.Created), say: human.Bytes(bk.Size)}
			if bk.Encrypted() {
				l.say += " · encrypted"
			}
			links = append(links, l)
		}
		if s.b.Free > 0 {
			b.text(human.Bytes(s.b.Free)+" free where backups go.", t.dim)
		}
		for _, a := range s.b.Aside {
			if a.Project != project {
				continue
			}
			b.text("Set aside by a restore "+human.Duration(m.now.Sub(a.At))+" ago ("+human.Bytes(a.Size)+"):", t.subtle)
			for _, p := range a.Paths {
				b.row("  " + tildePath(p))
			}
			fixes = append(fixes, health.Fix{Label: "Delete old data", Full: "Delete the old data of " + project, Op: "backup.discard", Danger: true,
				Args: map[string]string{"project": project, "dir": m.backupDir()}, Done: "Deleted the set-aside data",
				Confirm: "Delete " + project + "'s data from before the restore (" + human.Bytes(a.Size) + ")? This can't be undone."})
		}
	}
	word := ""
	if len(links) > 0 {
		word = "last " + links[0].name
	} else if none {
		word = "none yet"
	}
	return detail{title: title, headline: headline(t, health.Info, word, ""), body: b.body, fixes: fixes, links: links, linksTitle: "Backups", list: true}
}

func (m *Model) backupFileDetail(path string, b *detailBuilder) detail {
	t := m.th
	var bk priv.BackupInfo
	found := false
	for _, x := range m.bk.b.List {
		if x.Path == path {
			bk, found = x, true
		}
	}
	if !found {
		if m.bk.loading || m.bk.at.IsZero() {
			b.text("Looking for backups…", t.dim)
		} else {
			b.text("This backup isn't there anymore.", t.subtle)
		}
		return detail{title: "Backup", body: b.body}
	}
	b.kv("Made", bk.Created.Local().Format("Mon 2 Jan 2006 15:04")+t.dim.Render(" · "+human.Duration(m.now.Sub(bk.Created))+" ago"))
	b.kv("Size", human.Bytes(bk.Size))
	if bk.Folder != "" {
		b.kv("Folder", tildePath(bk.Folder))
	}
	if len(bk.Volumes) > 0 {
		b.kv("Volumes", strings.Join(bk.Volumes, ", "))
	}
	if !bk.Created.IsZero() && bk.Folder != "" {
		b.kv("App was", map[bool]string{true: "stopped while copied", false: "running while copied"}[bk.Stopped])
	}
	b.kv("File", tildePath(bk.Path))
	args := map[string]string{"project": bk.Project, "file": bk.Path, "dir": m.backupDir(), "apps": m.appsDir()}
	restore := health.Fix{Label: "Restore", Op: "backup.restore", Args: args, Danger: true, Done: "Restored " + bk.Project + " from " + m.backupWhen(bk.Created),
		Confirm: "Replace " + bk.Project + "'s folder and volumes with this backup from " + m.backupWhen(bk.Created) + "? The app stops while it's restored and starts again after. What's there now is set aside, not deleted, so you can go back."}
	if bk.Encrypted() {
		_, pub, have := m.keyFile()
		switch {
		case have && (bk.Recipient == "" || slices.Contains(pub, bk.Recipient)):
			b.kv("Encrypted", "yes · the key is on this server")
			args["keyfile"] = m.env.Paths.BackupKey()
		default:
			b.kv("Encrypted", "yes · "+shortKey(bk.Recipient))
			b.text("Its secret key isn't on this server, so restoring asks you to paste it.", t.subtle)
			restore.Input = &health.Input{Prompt: "Secret key", Arg: "identity", Kind: "agekey", Secret: true, Placeholder: "AGE-SECRET-KEY-1…"}
		}
	} else {
		b.kv("Encrypted", "no")
	}
	if len(bk.Skipped) > 0 {
		b.text("Not in this backup: "+strings.Join(bk.Skipped, ", ")+".", t.warnText)
	}
	check := health.Fix{Label: "Verify", Full: "Verify the backup of " + bk.Project, Op: "backup.verify", Args: map[string]string{"file": bk.Path, "dir": m.backupDir()}}
	if k, ok := args["keyfile"]; ok {
		check.Args["keyfile"] = k
	}
	fixes := []health.Fix{restore, check}
	if offsite.Configured(m.env.Config.Backup) {
		fixes = append(fixes, health.Fix{Label: "Upload", Special: "backupcopy:" + bk.Path})
	}
	fixes = append(fixes, health.Fix{Label: "Delete", Full: "Delete the backup of " + bk.Project, Op: "backup.delete", Args: map[string]string{"file": bk.Path, "dir": m.backupDir()}, Danger: true,
		Done: "Deleted the backup", Confirm: "Delete the backup of " + bk.Project + " from " + m.backupWhen(bk.Created) + "? This can't be undone."})
	return detail{title: "Backup of " + bk.Project, headline: headline(t, health.Info, m.backupWhen(bk.Created), ""), body: b.body, fixes: fixes}
}

type copyDoneMsg struct {
	name string
	err  error
}

// copyOff sends a backup to the off-server destinations. It runs as you,
// with your SSH key.
func (m *Model) copyOff(path string) tea.Cmd {
	b := m.env.Config.Backup
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		return copyDoneMsg{name: filepath.Base(path), err: offsite.CopyWithSidecar(ctx, b, path, "")}
	}
}

func (m *Model) copyDone(msg copyDoneMsg) tea.Cmd {
	if msg.err != nil {
		return m.setFlash(msg.err.Error(), flashError, 10*time.Second)
	}
	return m.setFlash("Copied "+msg.name+" to "+strings.Join(offsite.Where(m.env.Config.Backup), " and "), flashOK, 6*time.Second)
}
