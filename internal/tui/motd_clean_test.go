package tui

import "testing"

func TestLoginSummaryCantSteerTheTerminal(t *testing.T) {
	if got := harmless("a\x1b]0;x\x07b\u009b2J\u202ec é\x9b"); got != "a]0;xb2Jc é\uFFFD" {
		t.Errorf("%q", got)
	}
}
