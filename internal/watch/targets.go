package watch

import (
	"slices"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/notify"
)

// Watch is what the watcher remembers: what happened, which is the history,
// and what each place alerts go to has been told. They're apart so that one
// that can't be reached is told once it can, while the rest, which heard,
// aren't told again.
type Watch struct {
	State
	Targets map[string]*State `json:"targets,omitempty"`
}

// Alert is a message for one target. Sent is called once it's delivered;
// until then the next round makes it again, from how things are by then.
type Alert struct {
	Target  string
	Message notify.Message
	Sent    func()
}

// Step takes one round of results. msg is what there is to say, whether or
// not there's anyone to say it to, and alerts are what each target hasn't
// heard.
func (w *Watch) Step(results []health.Result, now time.Time, n config.Notify) (msg *notify.Message, alerts []Alert, events []Event) {
	names := notify.Targets(n)
	for name := range w.Targets {
		if !slices.Contains(names, name) {
			delete(w.Targets, name)
		}
	}
	if w.Targets == nil {
		w.Targets = map[string]*State{}
	}
	for _, name := range names {
		was := w.Targets[name]
		if was == nil {
			// One that's new starts from here: what came before isn't news.
			was = w.State.Clone()
			w.Targets[name] = was
		}
		next := was.Clone()
		m, _ := next.Step(results, now, n)
		if m == nil {
			w.Targets[name] = next
			continue
		}
		alerts = append(alerts, Alert{Target: name, Message: *m, Sent: func() { w.Targets[name] = next }})
	}
	msg, events = w.State.Step(results, now, n)
	return msg, alerts, events
}
