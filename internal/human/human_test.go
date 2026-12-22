package human

import (
	"math"
	"testing"
	"time"
)

func TestBytes(t *testing.T) {
	for n, want := range map[uint64]string{
		0: "0B", 1023: "1023B", 1024: "1.0K", 3482: "3.4K",
		// Never four digits, and no decimals from ten on.
		10239: "10K", 1<<20 - 1: "1.0M", 1<<30 - 1: "1.0G",
		21 << 30: "21G", 1000 << 40: "1000T", math.MaxUint64: "16E",
	} {
		if got := Bytes(n); got != want {
			t.Errorf("%d is %q, not %q", n, got, want)
		}
	}
	// Whatever it is, it has room in a column of five.
	for n := uint64(1); n < 1<<62; n += n/7 + 1 {
		if got := Bytes(n); len(got) > 5 {
			t.Errorf("%d is %q", n, got)
		}
	}
	if got := Rate(-5) + " " + Rate(2048); got != "0B/s 2.0K/s" {
		t.Error(got)
	}
}

func TestDuration(t *testing.T) {
	const day = 24 * time.Hour
	for d, want := range map[time.Duration]string{
		-time.Hour: "0s", 59*time.Second + 900*time.Millisecond: "59s", time.Minute: "1m", 59*time.Minute + 59*time.Second: "59m",
		4*time.Hour + 12*time.Minute: "4h 12m", day - time.Second: "23h 59m", 6*day + 3*time.Hour + 59*time.Minute: "6d 3h",
	} {
		if got := Duration(d); got != want {
			t.Errorf("%v is %q, not %q", d, got, want)
		}
	}
	for d, want := range map[time.Duration]string{180 * time.Millisecond: "180 ms", 4200 * time.Millisecond: "4.2 s", 12 * time.Second: "12 s"} {
		if got := Seconds(d); got != want {
			t.Errorf("a wait of %v is %q, not %q", d, got, want)
		}
	}
}

func TestWords(t *testing.T) {
	for in, want := range map[string]string{"": "", "it didn't": "It didn't", "écoute": "Écoute", "9 left": "9 left"} {
		if got := Capitalize(in); got != want {
			t.Errorf("%q becomes %q", in, got)
		}
	}
	if got := Plural(1, "key", "keys") + ", " + Plural(0, "key", "keys") + ", " + Plural(3, "key", "keys"); got != "1 key, 0 keys, 3 keys" {
		t.Error(got)
	}
}
