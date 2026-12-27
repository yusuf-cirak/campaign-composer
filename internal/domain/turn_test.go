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
	pause := Interruption{GrowsBackoff: true}
	for failures, least := range map[int]time.Duration{1: 2 * time.Second, 3: 8 * time.Second, 6: time.Minute, 500: time.Minute} {
		if got := pause.Wait(failures); got < least || got > least+least/4 {
			t.Errorf("%d failures wait %v", failures, got)
		}
	}
	pause.AtLeast = 5 * time.Minute
	if got := pause.Wait(1); got != 5*time.Minute {
		t.Errorf("the provider asked for five minutes, got %v", got)
	}
}
