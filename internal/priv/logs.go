package priv

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LogEntry is a line that something on the server wrote.
type LogEntry struct {
	At time.Time `json:"at"`
	// Of is whose log it's in, as "ctr:<container>" or "unit:<service>", or
	// "" for what's in neither, such as the kernel's.
	Of string `json:"of,omitempty"`
	// Who is what wrote it, or for systemd's lines what they're about.
	Who  string `json:"who"`
	Text string `json:"text"`
	// Priority is how bad it is to who wrote it, from 1 (the worst) to 7 as
	// in syslog, or 0 if that isn't known.
	Priority int `json:"priority,omitempty"`
}

// LogRead is the newest lines of one log, or of every one, oldest first.
type LogRead struct {
	Lines []LogEntry `json:"lines"`
	// More is set when there are older ones that were asked for too.
	More bool `json:"more,omitempty"`
	// Missing says what couldn't be read of them.
	Missing string `json:"missing,omitempty"`
}

const (
	// MaxLogEntries caps what's read of a log, and of all together.
	MaxLogEntries = 20000
	// maxLogText is where a line is cut off.
	maxLogText = 8 << 10
	dockerSock = "/var/run/docker.sock"
)

// opLogsRead reads the last lines of the log in args["of"], or of the
// journal and every container's together, since a moment if there's one.
// All together, args["hide"] are the names, one a line, of those that are
// left out, so that as many lines go further back.
func opLogsRead(ctx context.Context, args map[string]string) (any, error) {
	lines, err := strconv.Atoi(args["lines"])
	if err != nil || lines <= 0 || lines > MaxLogEntries {
		lines = 2000
	}
	var since time.Time
	if s := args["since"]; s != "" {
		if since, err = time.Parse(time.RFC3339Nano, s); err != nil {
			return nil, fmt.Errorf("%q isn't a time", s)
		}
	}
	kind, name, _ := strings.Cut(args["of"], ":")
	switch {
	case kind == "" && name == "":
	case kind == "ctr" && ValidContainer(name):
		list, err := containerLog(ctx, name, lines, since)
		if err != nil {
			return nil, err
		}
		return MergeLogs([][]LogEntry{list}, lines), nil
	case kind == "unit" && ValidUnit(name):
		list, more, err := journal(ctx, name, lines, since)
		if err != nil {
			return nil, err
		}
		out := MergeLogs([][]LogEntry{list}, lines)
		out.More = out.More || more
		return out, nil
	default:
		return nil, fmt.Errorf("%q isn't a log", args["of"])
	}

	var hide []string
	if args["hide"] != "" {
		hide = strings.Split(args["hide"], "\n")
	}
	var (
		logs    [][]LogEntry
		missing []string
		mu      sync.Mutex
		wg      sync.WaitGroup
		full    bool
		from    time.Time
	)
	read := func(what string, get func() ([]LogEntry, error)) {
		wg.Go(func() {
			list, err := get()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				missing = append(missing, what)
				return
			}
			logs = append(logs, list)
		})
	}
	read("the system's", func() ([]LogEntry, error) {
		list, more, err := journal(ctx, "", lines, since)
		if more && len(list) > 0 {
			mu.Lock()
			full, from = true, list[0].At
			mu.Unlock()
		}
		return slices.DeleteFunc(list, func(e LogEntry) bool { return slices.Contains(hide, e.Who) }), err
	})
	names, err := containerNames(ctx)
	if err != nil {
		mu.Lock()
		missing = append(missing, "the containers'")
		mu.Unlock()
	}
	for _, name := range names {
		if slices.Contains(hide, name) {
			continue
		}
		read(name+"'s", func() ([]LogEntry, error) { return containerLog(ctx, name, lines, since) })
	}
	wg.Wait()
	if len(logs) == 0 {
		return nil, errors.New("neither the system's log nor the containers' can be read")
	}
	out := MergeLogs(logs, lines)
	if full {
		// Some of the journal's lines are left out, so it can be at its
		// oldest before it has as many as were asked for.
		out.Lines = slices.DeleteFunc(out.Lines, func(e LogEntry) bool { return e.At.Before(from) })
		out.More = true
	}
	slices.Sort(missing)
	out.Missing = strings.Join(missing, ", ")
	return out, nil
}

// MergeLogs puts the newest lines of several logs in one, oldest first, at
// most so many. A log that has as many as were asked for may have older
// ones, so nothing from before its oldest is there: it would look as if
// that log had been quiet then.
func MergeLogs(logs [][]LogEntry, lines int) LogRead {
	out := LogRead{Lines: []LogEntry{}}
	var from time.Time
	for _, list := range logs {
		if len(list) >= lines && list[0].At.After(from) {
			from = list[0].At
		}
		out.More = out.More || len(list) >= lines
		out.Lines = append(out.Lines, list...)
	}
	out.Lines = slices.DeleteFunc(out.Lines, func(e LogEntry) bool { return e.At.Before(from) })
	slices.SortStableFunc(out.Lines, func(a, b LogEntry) int { return a.At.Compare(b.At) })
	if over := len(out.Lines) - lines; over > 0 {
		out.Lines, out.More = out.Lines[over:], true
	}
	return out
}

// --- the journal ---

// journal reads the last lines of a unit's journal, or of all of it. more
// is set when it has older ones.
func journal(ctx context.Context, unit string, lines int, since time.Time) (list []LogEntry, more bool, err error) {
	args := []string{"--lines", strconv.Itoa(lines), "--output", "json", "--no-pager", "--quiet",
		"--output-fields", "MESSAGE,__REALTIME_TIMESTAMP,PRIORITY,_SYSTEMD_UNIT,_SYSTEMD_USER_UNIT,UNIT,USER_UNIT,SYSLOG_IDENTIFIER,_COMM,CONTAINER_NAME"}
	if unit != "" {
		args = append(args, "--unit", unit)
	}
	if !since.IsZero() {
		args = append(args, "--since", "@"+strconv.FormatInt(since.Unix(), 10))
	}
	out, err := outputBytes(ctx, "journalctl", args...)
	if err != nil {
		return nil, false, err
	}
	return ParseJournal(out, unit), bytes.Count(out, []byte("\n")) >= lines, nil
}

// ownSudo reports whether what sudo wrote is about opsie: that it started its
// helper, or looked whether sudo asks for a password, which it does by
// running true. What the helper changes is in opsie's own log.
func ownSudo(text string) bool {
	_, ran, _ := strings.Cut(text, " ; USER=root ; ")
	_, ran, ok := strings.Cut(ran, "COMMAND=")
	if !ok {
		return false
	}
	return ran == "/usr/bin/true" || ran == "/bin/true" || strings.HasSuffix(ran, "/opsie helper") && !strings.ContainsRune(strings.TrimSuffix(ran, " helper"), ' ')
}

// ParseJournal reads journalctl's JSON. unit is the one it's of, if it's of
// one. Left out are the lines that are in a container's log too, those of
// sudo that only say again that a command it wrote about ran, and those about
// opsie's own way in: see ownSudo.
func ParseJournal(out []byte, unit string) []LogEntry {
	list := make([]LogEntry, 0, bytes.Count(out, []byte{'\n'}))
	unitOf, unitWho := "", ""
	if unit != "" {
		unitOf, unitWho = "unit:"+unit, strings.TrimSuffix(unit, ".service")
	}
	internOf := make(map[string]string, 16)
	internWho := make(map[string]string, 32)
	getOf := func(s string) string {
		if v, ok := internOf[s]; ok {
			return v
		}
		v := "unit:" + s
		internOf[s] = v
		return v
	}
	getWho := func(s string) string {
		if v, ok := internWho[s]; ok {
			return v
		}
		internWho[s] = s
		return s
	}
	for line := range bytes.Lines(out) {
		var e struct {
			Message   json.RawMessage `json:"MESSAGE"`
			Time      string          `json:"__REALTIME_TIMESTAMP"`
			Priority  string          `json:"PRIORITY"`
			Unit      string          `json:"_SYSTEMD_UNIT"`
			UserUnit  string          `json:"_SYSTEMD_USER_UNIT"`
			About     string          `json:"UNIT"`
			AboutUser string          `json:"USER_UNIT"`
			Name      string          `json:"SYSLOG_IDENTIFIER"`
			Comm      string          `json:"_COMM"`
			Container string          `json:"CONTAINER_NAME"`
		}
		if json.Unmarshal(line, &e) != nil || e.Container != "" {
			continue
		}
		text := journalMessage(e.Message)
		if e.Name == "sudo" && (strings.HasPrefix(text, "pam_unix(sudo:session)") || ownSudo(text)) {
			continue
		}
		micros, _ := strconv.ParseInt(e.Time, 10, 64)
		entry := LogEntry{At: time.UnixMicro(micros).UTC()}
		entry.Priority, _ = strconv.Atoi(e.Priority)
		if e.Priority == "0" {
			entry.Priority = 1
		}
		of := cmp.Or(e.About, e.Unit)
		switch {
		case unit != "":
			entry.Of, entry.Who = unitOf, unitWho
		case e.AboutUser != "", e.UserUnit != "":
			entry.Who = strings.TrimSuffix(cmp.Or(e.AboutUser, e.UserUnit), ".service")
			if strings.HasSuffix(entry.Who, ".scope") {
				entry.Who = cmp.Or(e.Name, e.Comm)
			}
			entry.Who = getWho(entry.Who)
		case strings.HasSuffix(of, ".service") && !strings.HasPrefix(of, "user@"):
			entry.Of, entry.Who = getOf(of), getWho(strings.TrimSuffix(of, ".service"))
		default:
			entry.Who = getWho(cmp.Or(e.Name, e.Comm, "system"))
		}
		trimmed := strings.TrimRight(text, "\n")
		if !strings.ContainsRune(trimmed, '\n') {
			entry.Text = cutText(trimmed)
			list = append(list, entry)
			continue
		}
		for part := range strings.SplitSeq(trimmed, "\n") {
			entry.Text = cutText(part)
			list = append(list, entry)
		}
	}
	return list
}

// journalMessage is a message of the journal, which is a list of bytes if
// it isn't valid text.
func journalMessage(raw json.RawMessage) string {
	// Fast path: plain JSON string with no escape sequences.
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' && bytes.IndexByte(raw[1:len(raw)-1], '\\') < 0 {
		return string(raw[1 : len(raw)-1])
	}
	var msg string
	if json.Unmarshal(raw, &msg) == nil {
		return msg
	}
	var nums []int
	if json.Unmarshal(raw, &nums) != nil {
		return ""
	}
	text := make([]byte, 0, len(nums))
	for _, n := range nums {
		text = append(text, byte(n))
	}
	return strings.ToValidUTF8(string(text), "�")
}

func cutText(s string) string {
	if len(s) > maxLogText {
		s = s[:maxLogText] + "…"
	}
	return strings.ToValidUTF8(s, "�")
}

// --- Docker's logs ---

// dockerHTTP asks Docker itself: a `docker logs` for each container takes
// several times as long as all of them do this way.
var dockerHTTP = &http.Client{Transport: &http.Transport{
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", dockerSock)
	},
	MaxIdleConnsPerHost: 4,
	IdleConnTimeout:     30 * time.Second,
}}

func dockerGet(ctx context.Context, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := dockerHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		var said struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&said)
		return nil, errors.New(cmp.Or(said.Message, "Docker answered "+resp.Status))
	}
	return resp.Body, nil
}

// containerNames are those of every container there is, or none if there's
// no Docker.
func containerNames(ctx context.Context) ([]string, error) {
	if _, err := os.Stat(dockerSock); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	list, err := listContainers(ctx, true)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range list {
		if c.name != "" {
			out = append(out, c.name)
		}
	}
	return out, nil
}

// listed is a container as Docker lists it.
type listed struct{ id, name, image, state, status string }

// listContainers asks Docker for the containers that run, or for all.
func listContainers(ctx context.Context, all bool) ([]listed, error) {
	path := "/containers/json"
	if all {
		path += "?all=1"
	}
	body, err := dockerGet(ctx, path)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var list []struct {
		ID     string   `json:"Id"`
		Names  []string `json:"Names"`
		Image  string   `json:"Image"`
		State  string   `json:"State"`
		Status string   `json:"Status"`
	}
	if err := json.NewDecoder(body).Decode(&list); err != nil {
		return nil, err
	}
	out := make([]listed, 0, len(list))
	for _, c := range list {
		l := listed{id: c.ID, image: c.Image, state: c.State, status: c.Status}
		for _, n := range c.Names {
			// A container linked to from another has that name too, with a
			// slash in it.
			if n = strings.TrimPrefix(n, "/"); ValidContainer(n) && !strings.Contains(n, "/") {
				l.name = n
				break
			}
		}
		out = append(out, l)
	}
	return out, nil
}

type cachedInspect struct {
	name, image, state, status string
	raw                        json.RawMessage
	at                         time.Time
}

var (
	inspectMu          sync.Mutex
	inspectCache       = map[string]cachedInspect{}
	dockerEventsOnce   sync.Once
	inspectCacheMaxAge = time.Minute
)

// watchDockerEvents listens on Docker's /events stream and immediately evicts
// any container whose state or metadata changes.
func watchDockerEvents() {
	dockerEventsOnce.Do(func() {
		go func() {
			client := &http.Client{Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, "unix", dockerSock)
				},
			}}
			for {
				req, err := http.NewRequest(http.MethodGet, `http://docker/events?filters=%7B%22type%22%3A%5B%22container%22%5D%7D`, nil)
				if err != nil {
					return
				}
				resp, err := client.Do(req)
				if err != nil {
					time.Sleep(5 * time.Second)
					continue
				}
				dec := json.NewDecoder(resp.Body)
				for {
					var ev struct {
						ID    string `json:"id"`
						Actor struct {
							ID string `json:"ID"`
						} `json:"Actor"`
					}
					if err := dec.Decode(&ev); err != nil {
						break
					}
					id := cmp.Or(ev.ID, ev.Actor.ID)
					if id != "" {
						inspectMu.Lock()
						delete(inspectCache, id)
						inspectMu.Unlock()
					}
				}
				_ = resp.Body.Close()
				time.Sleep(2 * time.Second)
			}
		}()
	})
}

// inspectAll is everything about every container, as `docker inspect` says
// it, in about a third of the time that takes. Containers whose listing
// metadata hasn't changed and that haven't emitted a Docker event are served
// from cache until inspectCacheMaxAge elapses.
func inspectAll(ctx context.Context) ([]byte, error) {
	list, err := listContainers(ctx, true)
	if err != nil {
		return nil, err
	}
	watchDockerEvents()
	now := time.Now()
	rows := make([]json.RawMessage, len(list))
	errs := make([]error, len(list))
	present := make(map[string]struct{}, len(list))
	var fetchIdx []int

	inspectMu.Lock()
	for i, c := range list {
		present[c.id] = struct{}{}
		if cached, ok := inspectCache[c.id]; ok &&
			cached.name == c.name && cached.image == c.image && cached.state == c.state && cached.status == c.status &&
			now.Sub(cached.at) < inspectCacheMaxAge {
			rows[i] = cached.raw
		} else {
			fetchIdx = append(fetchIdx, i)
		}
	}
	for id := range inspectCache {
		if _, ok := present[id]; !ok {
			delete(inspectCache, id)
		}
	}
	inspectMu.Unlock()

	if len(fetchIdx) > 0 {
		var wg sync.WaitGroup
		turn := make(chan struct{}, 4)
		for _, i := range fetchIdx {
			c := list[i]
			wg.Add(1)
			go func() {
				defer wg.Done()
				turn <- struct{}{}
				defer func() { <-turn }()
				body, err := dockerGet(ctx, "/containers/"+url.PathEscape(c.id)+"/json")
				if err != nil {
					if !strings.Contains(err.Error(), "No such container") {
						errs[i] = err
					}
					return
				}
				defer body.Close()
				raw, rerr := io.ReadAll(body)
				rows[i], errs[i] = raw, rerr
				if rerr == nil && len(raw) > 0 {
					inspectMu.Lock()
					inspectCache[c.id] = cachedInspect{
						name: c.name, image: c.image, state: c.state, status: c.status,
						raw: raw, at: now,
					}
					inspectMu.Unlock()
				}
			}()
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return nil, err
		}
	}
	rows = slices.DeleteFunc(rows, func(r json.RawMessage) bool { return len(r) == 0 })
	return json.Marshal(rows)
}

func containerLog(ctx context.Context, name string, lines int, since time.Time) ([]LogEntry, error) {
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "timestamps": {"1"}, "tail": {strconv.Itoa(lines)}}
	if !since.IsZero() {
		q.Set("since", strconv.FormatInt(since.Unix(), 10))
	}
	body, err := dockerGet(ctx, "/containers/"+url.PathEscape(name)+"/logs?"+q.Encode())
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return ParseContainerLog(body, name)
}

// ParseContainerLog reads what Docker sends of a container's log, each line
// with its time. Unless the container has a terminal, what it wrote comes
// in pieces, each with a head of eight bytes: which stream it's of, and how
// long it is.
func ParseContainerLog(in io.Reader, name string) ([]LogEntry, error) {
	r := bufio.NewReaderSize(in, 64<<10)
	var list []LogEntry
	of := "ctr:" + name
	add := func(line []byte) {
		for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
			line = line[:len(line)-1]
		}
		sp := bytes.IndexByte(line, ' ')
		var tsB, textB []byte
		if sp >= 0 {
			tsB, textB = line[:sp], line[sp+1:]
		} else {
			tsB = line
		}
		at, ok := parseDockerTimestamp(tsB)
		if !ok {
			var err error
			if at, err = time.Parse(time.RFC3339Nano, string(tsB)); err != nil {
				return
			}
		}
		list = append(list, LogEntry{At: at, Of: of, Who: name, Text: cutText(string(textB))})
	}
	if first, err := r.Peek(1); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	} else if first[0] > 2 { // a terminal's: the line starts right away
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 0 {
				add(line)
			}
			if err != nil {
				return list, ended(err)
			}
		}
	}
	var head [8]byte
	var piece []byte
	for {
		if _, err := io.ReadFull(r, head[:]); err != nil {
			break
		}
		size := int(binary.BigEndian.Uint32(head[4:]))
		if size > 16<<20 {
			return list, errors.New("Docker's log makes no sense")
		}
		if cap(piece) < size {
			piece = make([]byte, size)
		} else {
			piece = piece[:size]
		}
		if _, err := io.ReadFull(r, piece); err != nil {
			break
		}
		for line := range bytes.Lines(piece) {
			add(line)
		}
	}
	// What was written to both streams at once can be out of order.
	slices.SortStableFunc(list, func(a, b LogEntry) int { return a.At.Compare(b.At) })
	return list, nil
}

// parseDockerTimestamp parses Docker's UTC RFC3339Nano timestamp
// ("2026-12-20T04:00:00.123456789Z") without allocating or running time.Parse.
func parseDockerTimestamp(b []byte) (time.Time, bool) {
	if len(b) < 20 || b[4] != '-' || b[7] != '-' || b[10] != 'T' || b[13] != ':' || b[16] != ':' || b[len(b)-1] != 'Z' {
		return time.Time{}, false
	}
	d2 := func(i int) (int, bool) {
		a, c := b[i]-'0', b[i+1]-'0'
		if a > 9 || c > 9 {
			return 0, false
		}
		return int(a)*10 + int(c), true
	}
	y1, ok1 := d2(0)
	y2, ok2 := d2(2)
	mon, ok3 := d2(5)
	day, ok4 := d2(8)
	hr, ok5 := d2(11)
	mn, ok6 := d2(14)
	sec, ok7 := d2(17)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) ||
		mon < 1 || mon > 12 || day < 1 || day > 31 || hr > 23 || mn > 59 || sec > 59 {
		return time.Time{}, false
	}
	nsec := 0
	if len(b) > 20 {
		if b[19] != '.' || len(b) == 21 {
			return time.Time{}, false
		}
		mult := 100_000_000
		for _, ch := range b[20 : len(b)-1] {
			if ch < '0' || ch > '9' {
				return time.Time{}, false
			}
			if mult > 0 {
				nsec += int(ch-'0') * mult
				mult /= 10
			}
		}
	}
	year := y1*100 + y2
	y := year
	if mon <= 2 {
		y--
	}
	era := y / 400
	yoe := y - era*400
	mAdj := mon - 3
	if mon <= 2 {
		mAdj = mon + 9
	}
	doy := (153*mAdj+2)/5 + day - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	days := int64(era*146097 + doe - 719468)
	secUnix := days*86400 + int64(hr*3600+mn*60+sec)
	return time.Unix(secUnix, int64(nsec)).UTC(), true
}

func ended(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
