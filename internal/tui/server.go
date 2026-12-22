package tui

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// The server itself: restarting and shutting it down, and its clock.

// restartDetail restarts the server, now or at a time, or cancels a restart
// that's set. It's the same wherever it opens.
func (m *Model) restartDetail(b *detailBuilder) detail {
	t, f := m.th, m.facts
	plain := tea.NewStyle()
	st, word, why := health.OK, "not needed", ""
	at := f.Scheduled.At
	switch {
	case !at.IsZero() && !f.Scheduled.Off():
		st, word, why = health.Info, "scheduled", at.Local().Format("15:04")
		b.text(m.scheduledSay("restarts"), plain)
	case f.RebootRequired:
		st, word, why = health.Warn, "needed", rebootWhy(f.RebootPackages)
		b.text("Updates were installed that only take effect after a restart.", plain)
	}
	if f.Scheduled.Off() {
		b.text("The server shuts down at "+at.Local().Format("15:04")+". Scheduling a restart replaces that.", plain)
	}
	if m.haveSnap {
		b.kv("Up", human.Duration(m.snap.Host.Uptime)+t.dim.Render(" · since "+m.snap.Host.Boot.Format("2 Jan 15:04")))
		if h := m.snap.Host; h.OS != "" {
			b.kv("System", h.OS)
			b.kv("Kernel", h.Kernel)
		}
		b.kv("Hardware", human.Plural(m.snap.Cores, "core", "cores")+", "+human.Bytes(m.snap.Mem.Total)+" of memory")
	}
	if f.RebootRequired && len(f.RebootPackages) > 0 {
		b.kv("Waiting", strings.Join(f.RebootPackages, ", "))
	}
	b.text("Everyone is disconnected, including this session. Containers set to restart come back with the server.", t.subtle)
	return detail{title: "Restart", headline: headline(t, st, word, why), body: b.body, fixes: health.RestartFixes(f)}
}

// shutdownDetail shuts the server down, now or at a time, or cancels a
// shutdown that's set.
func (m *Model) shutdownDetail(b *detailBuilder) detail {
	t, f := m.th, m.facts
	plain := tea.NewStyle()
	word, why := "not scheduled", ""
	switch at := f.Scheduled.At; {
	case f.Scheduled.Off():
		word, why = "scheduled", at.Local().Format("15:04")
		b.text(m.scheduledSay("shuts down"), plain)
	case !at.IsZero():
		b.text("The server restarts at "+at.Local().Format("15:04")+". Scheduling a shutdown replaces that.", plain)
	}
	b.text("Everyone is disconnected, including this session. "+health.OffForGood, t.subtle)
	return detail{title: "Shut down", headline: headline(t, health.Info, word, why), body: b.body, fixes: health.ShutdownFixes(f)}
}

// scheduledSay is when what's scheduled happens, and what comes before it.
func (m *Model) scheduledSay(what string) string {
	at := m.facts.Scheduled.At
	return "The server " + what + " at " + at.Local().Format("15:04 on Mon 2 Jan") + ", in " + human.Duration(max(at.Sub(m.now), 0)) + ". New logins are refused for the five minutes before."
}

// clockDetail is the server's time: its zone and whether it's kept right.
func (m *Model) clockDetail(b *detailBuilder) detail {
	t, tm := m.th, m.facts.Time
	st, word := health.OK, "synced"
	var fixes []health.Fix
	switch {
	case !tm.Known:
		st, word = health.Unknown, "unknown"
		b.text("timedatectl isn't available, so the clock can't be read or changed here.", t.subtle)
	case !tm.NTP:
		st, word = health.Warn, "sync off"
		b.text("Network time sync is off, so the clock will drift.", tea.NewStyle())
		fixes = append(fixes, health.Fix{Label: "Sync time", Full: "Turn on time sync", Op: "time.ntp-on", Done: "Time sync is on"})
	case !tm.Synced:
		st, word = health.Warn, "not synced"
		b.text("Time sync hasn't reached a time server yet. If this lasts, check outgoing NTP (UDP 123) isn't blocked.", tea.NewStyle())
	}
	b.kv("Now", m.now.Format("Mon 2 Jan 15:04:05"))
	if tm.Timezone != "" {
		b.kv("Time zone", tm.Timezone)
	}
	if tm.Known {
		b.text("Cron jobs, the nightly backups and set restarts follow the time zone.", t.subtle)
		fixes = append(fixes, health.Fix{Label: "Set time zone", Aside: true, Op: "time.zone", Danger: true,
			Confirm: "Change the time zone to {zone}? Cron jobs, the nightly backups and set restarts follow the new time. Logs keep the times they were written with.",
			Done:    "The time zone is {zone}",
			Input:   &health.Input{Prompt: "Time zone", Arg: "zone", Placeholder: "a city, like Istanbul", Kind: "timezone"}})
	}
	return detail{title: "Clock", headline: headline(t, st, word, tm.Timezone), body: b.body, fixes: fixes}
}

// restartAllDetail restarts every service waiting for it that can be,
// and says which are left for doing on their own.
func (m *Model) restartAllDetail(b *detailBuilder) detail {
	t := m.th
	var now, alone, ways, reboot []string
	for _, st := range m.facts.Stale {
		name := strings.TrimSuffix(st.Unit, ".service")
		switch priv.StaleWay(st.Unit) {
		case "restart", "reexec":
			now = append(now, name)
		case "alone":
			alone = append(alone, name)
		case "link":
			ways = append(ways, name)
		default:
			reboot = append(reboot, name)
		}
	}
	b.text("These still run code an update replaced. Restarting them, one after another, loads the new versions.", tea.NewStyle())
	b.text(strings.Join(now, ", "), t.subtle)
	if len(alone) > 0 {
		b.text(strings.Join(alone, ", ")+" "+map[bool]string{true: "is", false: "are"}[len(alone) == 1]+" left out: restarting it stops every container for a moment, so it's done on its own.", t.subtle)
	}
	if len(ways) > 0 {
		b.text(strings.Join(ways, ", ")+" "+map[bool]string{true: "is", false: "are"}[len(ways) == 1]+" left out: connections to the server can go through "+map[bool]string{true: "it", false: "them"}[len(ways) == 1]+", maybe yours, so "+map[bool]string{true: "it's", false: "each is"}[len(ways) == 1]+" restarted on its own.", t.subtle)
	}
	if len(reboot) > 0 {
		b.text(strings.Join(reboot, ", ")+" only "+map[bool]string{true: "updates", false: "update"}[len(reboot) == 1]+" with a restart of the server.", t.subtle)
	}
	var links []link
	for _, st := range m.facts.Stale {
		links = append(links, link{key: "stale:" + st.Unit, name: strings.TrimSuffix(st.Unit, ".service"), say: human.Plural(len(st.Libs), "library", "libraries")})
	}
	return detail{list: true, title: "Restart services", body: b.body, fixes: health.RestartAllFix(m.facts), links: links, linksTitle: "Services"}
}

// zones are the time zones the system knows. They're kept once they've
// been read, but a read that failed is tried again the next time.
var zones = func() func() []string {
	var mu sync.Mutex
	var list []string
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		if len(list) == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			list, _ = priv.Zones(ctx)
		}
		return list
	}
}()

// mainZones are the zones tzdata lists as zones in their own right, not
// old names kept for another (Asia/Istanbul for Europe/Istanbul).
var mainZones = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	data, err := os.ReadFile("/usr/share/zoneinfo/zone1970.tab")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) >= 3 && !strings.HasPrefix(line, "#") {
			out[f[2]] = true
		}
	}
	return out
})

// findZone is the zone a typed name means: the name itself in any case,
// or the one zone whose city it is, like istanbul or new york. Several
// that fit are listed instead.
func findZone(typed string, known []string) (zone string, could []string) {
	want := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(typed), " ", "_"))
	for _, z := range known {
		if strings.ToLower(z) == want {
			return z, nil
		}
	}
	for _, z := range known {
		if city := z[strings.LastIndex(z, "/")+1:]; strings.ToLower(city) == want {
			could = append(could, z)
		}
	}
	if len(could) > 1 {
		// Old names for the same place give way to the zone itself.
		var main []string
		for _, z := range could {
			if mainZones()[z] {
				main = append(main, z)
			}
		}
		if len(main) > 0 {
			could = main
		}
	}
	if len(could) == 1 {
		return could[0], nil
	}
	slices.Sort(could)
	return "", could
}

// checkZone describes a typed time zone, or says what's wrong with it.
func checkZone(value string) (note, problem string) {
	known := zones()
	if len(known) == 0 {
		return "", "Couldn't read the time zones this server knows. Try again in a moment."
	}
	zone, could := findZone(value, known)
	if zone == "" {
		if len(could) > 0 {
			return "", "That's " + strings.Join(could, " or ") + ": type the whole name."
		}
		return "", "No time zone is called that. Try a city, like Istanbul or New York."
	}
	note = zone
	if loc, err := time.LoadLocation(zone); err == nil {
		note += ", " + time.Now().In(loc).Format("15:04") + " there now"
	}
	return note, ""
}
