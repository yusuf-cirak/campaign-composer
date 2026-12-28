package retry

import (
	"testing"
	"time"
)

func TestBackoff_DoublesUpToTheLongest(t *testing.T) {
	t.Parallel()
	for failures, want := range map[int]time.Duration{
		0: 5 * time.Second, 1: 5 * time.Second, 2: 10 * time.Second, 3: 20 * time.Second, 5: time.Minute, 1 << 30: time.Minute,
	} {
		if got := Backoff(5*time.Second, time.Minute, failures); got != want {
			t.Errorf("%d failures wait %v, want %v", failures, got, want)
		}
	}
	if got := Backoff(0, time.Minute, 9); got != 0 {
		t.Errorf("no first wait became %v", got)
	}
}

func TestWithJitter_NeverShortensAWait(t *testing.T) {
	t.Parallel()
	for wait, most := range map[time.Duration]time.Duration{
		0: 0, time.Nanosecond: time.Nanosecond, 20 * time.Second: 25 * time.Second, time.Hour: time.Hour + 15*time.Second,
	} {
		seen := map[time.Duration]bool{}
		for range 1000 {
			got := WithJitter(wait)
			if got < wait || got > most {
				t.Fatalf("%v became %v, want at most %v", wait, got, most)
			}
			seen[got] = true
		}
		if most > wait && len(seen) < 2 {
			t.Errorf("%v always stays the same", wait)
		}
	}
}
