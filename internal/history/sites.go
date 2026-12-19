package history

import (
	"path/filepath"
	"time"

	"github.com/aloglu/opsie/internal/sites"
)

// Visits to the sites are kept for a day, apart from the rest: they come when
// a site is due, not every minute.
const (
	sitesFile = "sites.jsonl"
	// sitesTrimAt is two days of a line every 30 seconds.
	sitesTrimAt = int(48 * time.Hour / (30 * time.Second))
)

// SiteSample is a round of visits, by address: how many milliseconds a site
// took to answer, or why it was down. A site that wasn't due is in neither.
type SiteSample struct {
	At   time.Time          `json:"t"`
	Took map[string]float64 `json:"ms,omitempty"`
	Down map[string]string  `json:"down,omitempty"`
}

// SiteRecorder keeps what visits found.
type SiteRecorder struct {
	file lineFile[SiteSample]
	last map[string]time.Time
}

// Sites records visits in dir.
func Sites(dir string) *SiteRecorder {
	return &SiteRecorder{last: map[string]time.Time{}, file: lineFile[SiteSample]{path: filepath.Join(dir, sitesFile),
		keep: AppsKeep, trimAt: sitesTrimAt, at: func(s *SiteSample) time.Time { return s.At }}}
}

// Add records the visits among the results that are new: between two, the
// checks go on with what the last one found.
func (r *SiteRecorder) Add(results []sites.Result) error {
	s := SiteSample{Took: map[string]float64{}, Down: map[string]string{}}
	for _, v := range results {
		if v.At.IsZero() || !v.At.After(r.last[v.URL]) {
			continue
		}
		r.last[v.URL] = v.At
		if v.At.After(s.At) {
			s.At = v.At
		}
		if v.Up() {
			s.Took[v.URL] = float64(v.Took.Round(100*time.Microsecond).Microseconds()) / 1000
		} else {
			s.Down[v.URL] = v.Problem()
		}
	}
	if s.At.IsZero() {
		return nil
	}
	return r.file.add(s)
}

// ReadSites returns the visits in dir from since on, oldest first.
func ReadSites(dir string, since time.Time) ([]SiteSample, error) {
	return readLines(filepath.Join(dir, sitesFile), since, func(s *SiteSample) time.Time { return s.At })
}
