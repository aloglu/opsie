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
		return list, err
	})
	names, err := containerNames(ctx)
	if err != nil {
		mu.Lock()
		missing = append(missing, "the containers'")
		mu.Unlock()
	}
	for _, name := range names {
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

// ParseJournal reads journalctl's JSON. unit is the one it's of, if it's of
// one. Left out are the lines that are in a container's log too, and those
// of sudo that only say again that a command it wrote about ran.
func ParseJournal(out []byte, unit string) []LogEntry {
	var list []LogEntry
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
		if e.Name == "sudo" && strings.HasPrefix(text, "pam_unix(sudo:session)") {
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
			entry.Of, entry.Who = "unit:"+unit, strings.TrimSuffix(unit, ".service")
		case e.AboutUser != "", e.UserUnit != "":
			entry.Who = strings.TrimSuffix(cmp.Or(e.AboutUser, e.UserUnit), ".service")
			if strings.HasSuffix(entry.Who, ".scope") {
				entry.Who = cmp.Or(e.Name, e.Comm)
			}
		case strings.HasSuffix(of, ".service") && !strings.HasPrefix(of, "user@"):
			entry.Of, entry.Who = "unit:"+of, strings.TrimSuffix(of, ".service")
		default:
			entry.Who = cmp.Or(e.Name, e.Comm, "system")
		}
		for part := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
			entry.Text = cutText(part)
			list = append(list, entry)
		}
	}
	return list
}

// journalMessage is a message of the journal, which is a list of bytes if
// it isn't valid text.
func journalMessage(raw json.RawMessage) string {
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
type listed struct{ id, name, image string }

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
		ID    string   `json:"Id"`
		Names []string `json:"Names"`
		Image string   `json:"Image"`
	}
	if err := json.NewDecoder(body).Decode(&list); err != nil {
		return nil, err
	}
	out := make([]listed, 0, len(list))
	for _, c := range list {
		l := listed{id: c.ID, image: c.Image}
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

// inspectAll is everything about every container, as `docker inspect` says
// it, in about a third of the time that takes. One that's removed meanwhile is
// left out.
func inspectAll(ctx context.Context) ([]byte, error) {
	list, err := listContainers(ctx, true)
	if err != nil {
		return nil, err
	}
	rows := make([]json.RawMessage, len(list))
	errs := make([]error, len(list))
	var wg sync.WaitGroup
	turn := make(chan struct{}, 4)
	for i, c := range list {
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
			rows[i], errs[i] = io.ReadAll(body)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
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
	add := func(line []byte) {
		ts, text, _ := strings.Cut(strings.TrimRight(string(line), "\r\n"), " ")
		at, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			return
		}
		list = append(list, LogEntry{At: at, Of: "ctr:" + name, Who: name, Text: cutText(text)})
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
	for {
		if _, err := io.ReadFull(r, head[:]); err != nil {
			break
		}
		size := binary.BigEndian.Uint32(head[4:])
		if size > 16<<20 {
			return list, errors.New("Docker's log makes no sense")
		}
		piece := make([]byte, size)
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

func ended(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
