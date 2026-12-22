package ops

import (
	"regexp"
	"strings"
	"testing"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/priv"
)

// Everything that changes the server has words in the history of what was
// done, not the name it has in the code.
func TestEveryActionHasWordsInTheHistory(t *testing.T) {
	args := map[string]string{"unit": "nginx.service", "container": "web", "project": "photos", "action": "stop", "dir": "/srv/photos", "port": "443",
		"proto": "tcp", "file": "/b/photos.tar.gz", "at": "04:00", "zone": "Europe/Oslo", "enabled": "yes", "value": "no", "ip": "203.0.113.9", "signal": "TERM", "pid": "42"}
	code := regexp.MustCompile(`\w+=|<nil>|  `)
	for _, op := range priv.ListOps() {
		if op.Access == priv.AccessRead {
			continue
		}
		got := audit.Describe(audit.Entry{Action: op.Name, Args: args})
		if strings.HasPrefix(got, op.Name) || code.MatchString(got) || len(got) > 70 {
			t.Errorf("%s is %q", op.Name, got)
		}
	}
}
