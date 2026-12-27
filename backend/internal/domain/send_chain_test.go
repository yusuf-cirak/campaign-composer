package domain

import (
	"testing"
	"time"
)

func TestSendChain_NewPauseNeverShortensAnOldOne(t *testing.T) {
	t.Parallel()
	now := time.Now()
	for name, tt := range map[string]struct {
		old      *time.Time
		isPaused bool
		want     time.Time
	}{
		"no pause":           {nil, true, now.Add(5 * time.Second)},
		"a pause that ended": {new(now.Add(-time.Second)), true, now.Add(5 * time.Second)},
		"a shorter pause":    {new(now.Add(time.Second)), true, now.Add(5 * time.Second)},
		"a longer pause":     {new(now.Add(time.Minute)), false, now.Add(time.Minute)},
	} {
		c := RestoreSendChain(SendChainState{PausedUntil: tt.old, Failures: 2})
		_, isPaused := c.Interrupt(Interruption{Reason: PausedRateLimited, AtLeast: 5 * time.Second}, now)
		if s := c.State(); isPaused != tt.isPaused || !s.PausedUntil.Equal(tt.want) || s.Failures != 3 {
			t.Errorf("%s: paused %v, %+v", name, isPaused, s)
		}
	}
}

func TestSendChain_Next(t *testing.T) {
	t.Parallel()
	now := time.Now()
	pause, soon, later := now.Add(time.Minute), now.Add(10*time.Second), now.Add(5*time.Minute)
	for name, tt := range map[string]struct {
		pausedUntil *time.Time
		work        ChainWork
		want        time.Time // zero for nothing to do
	}{
		"nobody":                       {nil, ChainWork{}, time.Time{}},
		"a first message":              {nil, ChainWork{HasFirst: true, NextRetry: &later}, now},
		"a first message in a pause":   {&pause, ChainWork{HasFirst: true}, pause},
		"a retry during the pause":     {&pause, ChainWork{NextRetry: &soon}, pause},
		"a retry after the pause":      {&pause, ChainWork{NextRetry: &later}, later},
		"a question ignores the pause": {&pause, ChainWork{HasFirst: true, NextCheck: &soon}, soon},
		"a stranded run is due now":    {&pause, ChainWork{HasFirst: true, HasStranded: true}, now},
	} {
		tt.work.Now = now
		at, isAny := RestoreSendChain(SendChainState{PausedUntil: tt.pausedUntil}).Next(tt.work)
		if isAny == tt.want.IsZero() || !at.Equal(tt.want) {
			t.Errorf("%s: %v %v, want %v", name, at, isAny, tt.want)
		}
	}
}
