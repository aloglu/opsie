package priv

import "testing"

func TestDockerSize(t *testing.T) {
	for n, want := range map[uint64]string{0: "0B", 126: "126B", 999: "999B", 1000: "1kB", 68800: "68.8kB", 999700: "1MB", 5830000000: "5.83GB"} {
		if got := dockerSize(n); got != want {
			t.Errorf("%d is %s, not %s", n, got, want)
		}
	}
	if got := memTotal("MemTotal:       16384 kB\nMemFree: 1 kB\n"); got != 16<<20 {
		t.Errorf("memory %d", got)
	}
}
