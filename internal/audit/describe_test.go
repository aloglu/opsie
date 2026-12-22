package audit

import "testing"

// An update reads as what was done: the dashboard does it in two halves, an
// AI agent in one go.
func TestDescribeUpdate(t *testing.T) {
	for want, args := range map[string]map[string]string{
		"Updated photos":               {"mode": "pull"},
		"Rebuilt photos":               {"mode": "build"},
		"Recreated photos":             {"mode": "recreate"},
		"Pulled new images for photos": {"mode": "pull", "stage": "fetch"},
		"Built new images for photos":  {"mode": "build", "stage": "fetch"},
	} {
		args["project"] = "photos"
		if got := Describe(Entry{Action: "compose.update", Args: args}); got != want {
			t.Errorf("%v is %q, not %q", args, got, want)
		}
	}
	if got := Describe(Entry{Action: "compose.update", Args: map[string]string{"project": "photos", "mode": "build", "stage": "start"}}); got != "Recreated photos" {
		t.Errorf("starting it is %q", got)
	}
	if got := Describe(Entry{Action: "compose.rollback", Args: map[string]string{"project": "photos"}}); got != "Rolled back photos" {
		t.Errorf("rolling back is %q", got)
	}
	// What opsie did by itself says so.
	if got := Describe(Entry{Action: "compose.update", By: Schedule, Args: map[string]string{"project": "photos", "mode": "pull"}}); got != "Updated photos on schedule" {
		t.Errorf("on schedule it's %q", got)
	}
	if got := Describe(Entry{Action: "compose.rollback", By: Schedule, Args: map[string]string{"project": "photos"}}); got != "Rolled back photos, as its update didn't work" {
		t.Errorf("on schedule, rolling back is %q", got)
	}
}
