package term

import "time"

// SpinnerTickMsg advances a Spinner by one frame.
type SpinnerTickMsg struct{}

var miniDotFrames = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Spinner is a tiny inline spinner replacing charm.land/bubbles/v2/spinner.
type Spinner struct {
	frame int
}

// NewSpinner creates a MiniDot spinner.
func NewSpinner() Spinner { return Spinner{} }

// Tick schedules the next spinner frame.
func (s Spinner) Tick() Msg {
	time.Sleep(time.Second / 12)
	return SpinnerTickMsg{}
}

// Update advances the spinner frame and returns the next tick command.
func (s Spinner) Update(msg Msg) (Spinner, Cmd) {
	if _, ok := msg.(SpinnerTickMsg); ok {
		s.frame = (s.frame + 1) % len(miniDotFrames)
		return s, s.Tick
	}
	return s, nil
}

// View returns the current spinner glyph.
func (s Spinner) View() string { return miniDotFrames[s.frame] }
