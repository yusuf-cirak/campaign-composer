package domain

import (
	"testing"
	"time"
)

func TestShareTurn_FillsPlacesTheOtherSideLeaves(t *testing.T) {
	t.Parallel()
	ids := func(n int) []DeliveryID {
		list := make([]DeliveryID, n)
		for i := range list {
			list[i] = NewID[deliveryTag]()
		}
		return list
	}
	for _, tt := range []struct{ first, retries, wantFirst, wantRetries int }{
		{100, 100, 90, 10}, {100, 3, 97, 3}, {20, 100, 20, 80}, {0, 100, 0, 100}, {100, 0, 100, 0}, {5, 5, 5, 5}, {0, 0, 0, 0},
	} {
		first, retries := ids(tt.first), ids(tt.retries)
		isFirst := map[DeliveryID]bool{}
		for _, id := range first {
			isFirst[id] = true
		}
		gotFirst, gotRetries := 0, 0
		for _, id := range ShareTurn(first, retries) {
			if isFirst[id] {
				gotFirst++
			} else {
				gotRetries++
			}
		}
		if gotFirst != tt.wantFirst || gotRetries != tt.wantRetries {
			t.Errorf("%d first and %d retries became %d and %d", tt.first, tt.retries, gotFirst, gotRetries)
		}
	}
}

func TestInterruption_BackoffGrowsToAMinute(t *testing.T) {
	t.Parallel()
	pause := Interruption{FirstBackoff: 2 * time.Second}
	for failures, least := range map[int]time.Duration{1: 2 * time.Second, 3: 8 * time.Second, 6: time.Minute, 500: time.Minute} {
		if got := pause.Wait(failures); got < least || got > least+least/4 {
			t.Errorf("%d failures wait %v", failures, got)
		}
	}
	pause.AtLeast = 5 * time.Minute
	if got := pause.Wait(1); got < 5*time.Minute || got > 5*time.Minute+15*time.Second {
		t.Errorf("the provider asked for five minutes, got %v", got)
	}
}

// Every line of the table in D21 that is decided by the answer to the request.
func TestCloseTurn_EveryOutcomeKeepsTheRightToAnAttempt(t *testing.T) {
	t.Parallel()
	const waits, retries, mixed = "pending ", "pending retry", "failed recipient_rejected"
	for name, tt := range map[string]struct {
		outcome Outcome
		first   string // someone never tried before
		second  string // someone tried once
		pause   PauseReason
		atLeast time.Duration
		cancels bool
	}{
		"accepted":             {Outcome{Kind: Accepted}, "provider_sent ", "provider_sent ", "", 0, false},
		"given up by us":       {Outcome{Kind: NotSent}, waits, retries, "", 0, false},
		"limit":                {Outcome{Kind: RateLimited, RetryAfter: 7 * time.Second}, waits, retries, PausedRateLimited, 7 * time.Second, false},
		"limit without a time": {Outcome{Kind: RateLimited}, waits, retries, PausedRateLimited, 5 * time.Second, false},
		"outage":               {Outcome{Kind: Unavailable}, waits, retries, PausedUnavailable, 2 * time.Second, false},
		"outage with a time":   {Outcome{Kind: Unavailable, RetryAfter: 90 * time.Second}, waits, retries, PausedUnavailable, 90 * time.Second, false},
		"wrong key":            {Outcome{Kind: AuthFailed}, waits, retries, PausedAuth, time.Minute, false},
		"unclear refusal":      {Outcome{Kind: Misconfigured}, waits, retries, PausedUnavailable, time.Minute, false},
		"one person refused":   {Outcome{Kind: RecipientInvalid, Refused: []DeliveryID{{1}}}, mixed, retries, "", 0, false},
		"request refused":      {Outcome{Kind: RequestRejected}, "skipped cancelled", "skipped cancelled", "", 0, true},
		"no answer":            {Outcome{Kind: Unanswered}, "unknown ", "unknown ", PausedUnavailable, 10 * time.Second, false},
	} {
		rows := []Delivery{{ID: DeliveryID{1}, Status: Sending}, {ID: DeliveryID{2}, Status: Sending, Attempts: 1}}
		got := CloseTurn(channelIn(t, SMS, ChannelSending), rows, tt.outcome, time.Now())
		for i, want := range []string{tt.first, tt.second} {
			d := got.Rows[i]
			if text := string(d.Status) + " " + d.Reason; text != want {
				t.Errorf("%s: person %d became %q, want %q", name, i, text, want)
			}
			if used := d.Attempts - rows[i].Attempts; (used == 1) != (tt.outcome.Kind == Accepted) {
				t.Errorf("%s: person %d used %d attempts", name, i, used)
			}
		}
		if (got.Cancel != nil) != tt.cancels || (got.Interruption != nil) != (tt.pause != "") {
			t.Errorf("%s: cancel %v, pause %v", name, got.Cancel, got.Interruption)
			continue
		}
		if p := got.Interruption; p != nil && (p.Reason != tt.pause || p.Wait(1) < tt.atLeast || p.Wait(1) > tt.atLeast*5/4) {
			t.Errorf("%s: %s for %v, want %s for %v", name, p.Reason, p.Wait(1), tt.pause, tt.atLeast)
		}
	}
}

// The provider's own time is followed as it is. Only a limit without one grows.
func TestCloseTurn_LimitWithoutATimeGrows(t *testing.T) {
	t.Parallel()
	pause := func(retryAfter time.Duration) Interruption {
		o := Outcome{Kind: RateLimited, RetryAfter: retryAfter}
		return *CloseTurn(channelIn(t, SMS, ChannelSending), nil, o, time.Now()).Interruption
	}
	for failures, want := range map[int]struct{ named, unnamed time.Duration }{
		1: {time.Second, 5 * time.Second}, 2: {time.Second, 10 * time.Second}, 3: {time.Second, 20 * time.Second}, 9: {time.Second, time.Minute},
	} {
		if got := pause(time.Second).Wait(failures); got < want.named || got > want.named*5/4 {
			t.Errorf("failure %d: waits %v, the provider asked for %v", failures, got, want.named)
		}
		if got := pause(0).Wait(failures); got < want.unnamed || got > want.unnamed*5/4 {
			t.Errorf("failure %d: waits %v, want %v", failures, got, want.unnamed)
		}
	}
}
