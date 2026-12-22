package health

import (
	"slices"
	"strings"
)

// Effect is how much a fix does to the server. What order the buttons of
// something come in, and the color of those that need one, follow from it:
// no button says so itself.
type Effect int

const (
	// Opens only shows something else, and Checks only reads something
	// again or changes what's shown.
	Opens Effect = iota
	Checks
	// Starts turns on something that's off.
	Starts
	// Changes changes something, with nothing interrupted.
	Changes
	// Interrupts stops something for a while, or can shut somebody out.
	Interrupts
	// Ends stops something until it's started or set up again.
	Ends
	// Destroys can't be undone.
	Destroys
)

// Acts reports whether it does anything to the server.
func (e Effect) Acts() bool { return e >= Starts }

// Group is what an action is for. A card always has them in this order, so
// each is found where it was the last time.
type Group int

const (
	// Look shows something, or reads it again.
	Look Group = iota
	// Job is about an action that was asked for: again, back, go on.
	Job
	// Run starts, stops and restarts.
	Run
	// Change changes what's set up or installed.
	Change
	// Later puts it off.
	Later
)

// does is what something that can be done does: how much, what for, and in
// a few words what comes of it. Those stand beside its name on a card, so
// they're MostSay long at most, and say what the name doesn't.
type does struct {
	effect Effect
	group  Group
	say    string
}

// MostSay is how long what an action says of itself can be: a card has no
// more room beside its name. What's called for has "suggested" beside it as
// well, and so only MostWanted.
const (
	MostSay    = 34
	MostWanted = 24
)

// all is everything that can be done: the helper's operations, and the
// specials by how they start. Where it depends on an argument, the name is
// followed by it. Nothing may be missing (TestEveryFixHasAnEffect,
// TestEveryFixSaysWhatComesOfIt).
var all = map[string]does{
	// Specials.
	"logs":             {Opens, Look, "what it wrote"},
	"shell":            {Opens, Look, "a shell inside it"},
	"folder":           {Opens, Look, "a shell in its folder"},
	"open":             {Opens, Look, "its own details"},
	"page":             {Opens, Look, "see it on its own page"},
	"tab":              {Opens, Look, "the page about it"},
	"link":             {Opens, Look, "the setting for it"},
	"explore":          {Opens, Look, "what takes the room"},
	"clean":            {Opens, Look, "what's safe to remove"},
	"backup":           {Opens, Look, "its copies, and making one"},
	"backupkey:show":   {Opens, Look, "the secret key, to keep safe"},
	"mcp:copylink":     {Opens, Look, "to the clipboard"},
	"mcp:addpasskey":   {Changes, Change, "makes a link for your browser"},
	"mcp:droppasskey":  {Ends, Change, "it doesn't work anymore"},
	"mcp:disconnect":   {Ends, Change, "each has to connect again"},
	"span":             {Checks, Look, "what the charts show"},
	"explore!":         {Checks, Look, "reads the sizes once more"},
	"agents:refresh":   {Checks, Look, "reads it all once more"},
	"sites:recheck":    {Checks, Look, "visits it now"},
	"speedtest:run":    {Checks, Look, "uses up to 750 MB of traffic"},
	"speedtest:stop":   {Checks, Look, "nothing is kept"},
	"update:check":     {Checks, Look, "asks GitHub for a newer version"},
	"snooze":           {Checks, Later, "until tomorrow, or it gets worse"},
	"unsnooze":         {Checks, Later, "shows it again now"},
	"notify":           {Checks, Run, "sends it now"},
	"unlock":           {Starts, Run, "asks for your password"},
	"mcp:turnon":       {Starts, Change, "AI agents can connect"},
	"job:retry":        {Starts, Job, "does it again"},
	"job:resume":       {Starts, Job, "goes on with what waits"},
	"config:set":       {Changes, Change, "saved right away"},
	"config:add":       {Changes, Change, "saved right away"},
	"config:name":      {Changes, Change, "what it's called here"},
	"config:pick":      {Changes, Change, "saved right away"},
	"config:unset":     {Changes, Change, "back to how it comes"},
	"motd:on":          {Changes, Change, "each time you log in over SSH"},
	"motd:off":         {Changes, Change, "nothing shows when you log in"},
	"backupkey:new":    {Changes, Change, "a new one, made here"},
	"backupcopy":       {Changes, Change, "a copy to where they go"},
	"move":             {Changes, Change, "from the backups"},
	"quit":             {Interrupts, Run, ""},
	"update":           {Interrupts, Change, "shows what's new first"},
	"move:pack":        {Interrupts, Run, "one after the other"},
	"job:stop":         {Interrupts, Job, "nothing more is started"},
	"job:back":         {Interrupts, Job, "to the images it ran before"},
	"config:remove":    {Ends, Change, "opsie forgets it"},
	"job:drop":         {Ends, Job, "it isn't done"},
	"job:dropheld":     {Ends, Job, "what waits isn't done"},
	"backupkey:remove": {Destroys, Change, "nothing here can open them then"},

	// The helper's operations.
	"backup.verify":                 {Checks, Look, "that all of it can be read"},
	"apt.update":                    {Checks, Look, "asks for newer versions"},
	"unit.start":                    {Starts, Run, "it's off now"},
	"docker.start":                  {Starts, Run, "it's off now"},
	"docker.project action=start":   {Starts, Run, "the ones that are off"},
	"compose.up":                    {Starts, Run, "runs docker compose up"},
	"time.ntp-on":                   {Starts, Change, "from a time server"},
	"apt.auto-on":                   {Starts, Change, "they install themselves"},
	"fail2ban.install":              {Starts, Change, "bans who keeps guessing"},
	"ufw.install":                   {Starts, Change, "the firewall, still off"},
	"service.install":               {Starts, Change, "with history and alerts"},
	"mcp.service-install":           {Starts, Change, "AI agents can connect"},
	"unit.enable":                   {Changes, Change, "starts when the server does"},
	"unit.reload":                   {Changes, Run, "reads its settings again"},
	"unit.reset-failed":             {Changes, Change, "forgets that it failed"},
	"systemd.reexec":                {Changes, Run, "nothing stops for it"},
	"service.refresh":               {Changes, Change, "with this version of opsie"},
	"proc.renice":                   {Changes, Run, "others get the CPU first"},
	"time.zone":                     {Changes, Change, "schedules follow it"},
	"apt.clean":                     {Changes, Change, "packages already installed"},
	"docker.prune mode=safe":        {Changes, Change, "leftovers and the build cache"},
	"docker.log-limit":              {Changes, Change, "for containers made from now on"},
	"backup.create":                 {Changes, Run, "it keeps running meanwhile"},
	"system.reboot-cancel":          {Changes, Run, "the server stays on"},
	"ufw.allow":                     {Changes, Change, "through the firewall"},
	"ufw.deny":                      {Changes, Change, "it can't connect at all"},
	"unit.restart":                  {Interrupts, Run, "off for a moment"},
	"docker.restart":                {Interrupts, Run, "off for a moment"},
	"docker.project":                {Interrupts, Run, "out of service meanwhile"},
	"restart.stale":                 {Interrupts, Run, "each is off for a moment"},
	"compose.update":                {Interrupts, Change, "the newest images"},
	"compose.rollback":              {Interrupts, Change, "to the images it ran before"},
	"compose.bindlocal":             {Interrupts, Change, "only this server reaches it"},
	"compose.mount":                 {Interrupts, Change, "off for a moment"},
	"backup.create stop=1":          {Interrupts, Run, "off while it's copied"},
	"apt.upgrade":                   {Interrupts, Change, "restarts what's updated"},
	"unit.disable":                  {Interrupts, Change, "stays off when the server starts"},
	"system.reboot":                 {Interrupts, Run, "everyone is disconnected"},
	"system.reboot-at":              {Interrupts, Run, "at a time you choose"},
	"ufw.enable":                    {Interrupts, Change, "closes what has no rule"},
	"ssh.passwords":                 {Interrupts, Change, "only SSH keys get in"},
	"ssh.passwords enabled=yes":     {Interrupts, Change, "anyone can try to guess one"},
	"ssh.rootlogin":                 {Interrupts, Change, "root can't log in at all"},
	"ssh.key-add":                   {Interrupts, Change, "who has it can log in"},
	"sudo.passwordless":             {Interrupts, Change, "sudo asks who you are"},
	"sudo.passwordless enabled=yes": {Interrupts, Change, "sudo stops asking"},
	"unit.stop":                     {Ends, Run, "off until you start it"},
	"docker.stop":                   {Ends, Run, "off until you start it"},
	"docker.project action=stop":    {Ends, Run, "off until you start it"},
	"proc.signal":                   {Ends, Run, "most save what they're doing"},
	"session.terminate":             {Ends, Run, "what runs in it stops too"},
	"system.poweroff":               {Ends, Run, "nothing here can start it again"},
	"system.poweroff-at":            {Ends, Run, "at a time you choose"},
	"ufw.disable":                   {Ends, Change, "every open port can be reached"},
	"ufw.delete":                    {Ends, Change, "as if it was never set"},
	"ssh.key-remove":                {Ends, Change, "who has it can't log in"},
	"service.remove":                {Ends, Change, "no history and no alerts"},
	"mcp.service-remove":            {Ends, Change, "agents can't connect"},
	"apt.autoremove":                {Ends, Change, "packages nothing needs"},
	"docker.prune mode=unused":      {Ends, Change, "the ones nothing uses"},
	"proc.signal signal=KILL":       {Destroys, Run, "it can't save anything"},
	"docker.prune":                  {Destroys, Change, "stopped containers go too"},
	"docker.remove":                 {Destroys, Change, "its image and volumes stay"},
	"docker.log-truncate":           {Destroys, Change, "what it wrote so far is gone"},
	"journal.vacuum":                {Destroys, Change, "the oldest go"},
	"backup.restore":                {Destroys, Change, "takes the place of what's there"},
	"backup.delete":                 {Destroys, Change, "this copy only"},
	"backup.discard":                {Destroys, Change, "from before the restore"},
}

// whatDoes looks up a fix. known is false for one that isn't in the list.
func whatDoes(f Fix) (d does, known bool) {
	if f.Op != "" {
		for k, v := range f.Args {
			if d, ok := all[f.Op+" "+k+"="+v]; ok {
				return d, true
			}
		}
		d, known = all[f.Op]
		return d, known
	}
	for name := f.Special; name != ""; {
		if d, ok := all[name]; ok {
			return d, true
		}
		i := strings.LastIndexByte(name, ':')
		if i < 0 {
			break
		}
		name = name[:i]
	}
	return does{}, false
}

// EffectOf is what a fix does. known is false for one that isn't in the
// list, which is then taken to be one to be careful with.
func EffectOf(f Fix) (e Effect, known bool) {
	d, known := whatDoes(f)
	switch {
	case !known:
		return Interrupts, false
	case f.Op == "" && f.Danger:
		// It asks first, so there's something to lose.
		return max(d.effect, Interrupts), true
	}
	return d.effect, true
}

// GroupOf is what a fix is for.
func GroupOf(f Fix) Group {
	if d, known := whatDoes(f); known {
		return d.group
	}
	return Change
}

// Saying is what comes of a fix, in a few words: its own, or else what's
// always true of it.
func Saying(f Fix) string {
	if f.Say != "" || f.Special == "config:set" && f.Input == nil {
		return f.Say // an option can speak for itself
	}
	d, _ := whatDoes(f)
	return d.say
}

// Arrange puts what can be done about something in order: by what it's for,
// and there from what only shows something to what can't be undone. What's
// alike stays in the order it was given. So an action is where it was the
// last time, whatever state the thing is in; what's called for is marked
// (Wanted), and doesn't move.
//
// wrong is whether it isn't as it should be. The one thing that's called
// for is then, unless one says so itself, what starts it, or else the first
// that does something and neither ends nor destroys anything, or else what
// it offers first. Where nothing's wrong, it's only what starts something
// that's off. One that's Aside never is.
func Arrange(list []Fix, wrong bool) []Fix {
	out := slices.Clone(list)
	effect := func(f Fix) Effect {
		if f.Aside {
			return Opens
		}
		e, _ := EffectOf(f)
		return e
	}
	if !slices.ContainsFunc(out, func(f Fix) bool { return f.Wanted }) {
		i := slices.IndexFunc(out, func(f Fix) bool { return effect(f) == Starts })
		if i < 0 && wrong {
			i = slices.IndexFunc(out, func(f Fix) bool { e := effect(f); return e.Acts() && e < Ends })
			if i < 0 && len(out) > 0 && effect(out[0]) == Opens && !out[0].Aside {
				i = 0
			}
		}
		if i >= 0 {
			out[i].Wanted = true
		}
	}
	slices.SortStableFunc(out, func(a, b Fix) int {
		if n := int(GroupOf(a) - GroupOf(b)); n != 0 {
			return n
		}
		return int(place(a) - place(b))
	})
	return out
}

// place is where a fix comes among those for the same. It's by its effect,
// with these exceptions: the options of a setting stay in their own order,
// also when one of them asks first, and of what shows something its log is
// first and other pages are last.
func place(f Fix) Effect {
	e, _ := EffectOf(f)
	switch {
	case f.Special == "config:set":
		return Changes
	case f.Special == "logs":
		return Opens - 1
	case f.Leaves():
		return Checks + 1
	}
	return e
}

// Leaves reports whether a fix goes to another page.
func (f Fix) Leaves() bool { return f.Page() != "" }

// Page is the page a fix goes to, or "" if it stays where it is.
func (f Fix) Page() string {
	kind, rest, _ := strings.Cut(f.Special, ":")
	page, _, more := strings.Cut(rest, ":")
	if kind == "page" || kind == "tab" || kind == "open" && more {
		return strings.ToLower(page)
	}
	return ""
}
