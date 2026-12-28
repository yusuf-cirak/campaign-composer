package domain

import (
	"time"

	"smart-campaign-composer/internal/retry"
)

// SendChainState is the stored form of a SendChain.
type SendChainState struct {
	Channel     Channel
	PauseReason *PauseReason
	PausedUntil *time.Time
	Failures    int // in a row
}

// SendChain is the sending on one channel, shared by all campaigns.
type SendChain struct{ state SendChainState }

func RestoreSendChain(s SendChainState) SendChain { return SendChain{state: s} }

func (c SendChain) State() SendChainState { return c.state }

// Interrupt counts a failure and pauses the chain unless the failure is tolerated. A new pause never
// shortens an old one: isPaused is false when the old one stays.
func (c *SendChain) Interrupt(why Interruption, now time.Time) (wait time.Duration, isPaused bool) {
	c.state.Failures++
	if c.state.Failures <= why.Tolerated {
		return 0, false
	}
	wait = retry.WithJitter(why.Backoff(c.state.Failures))
	until := now.Add(wait)
	if c.state.PausedUntil != nil && !c.state.PausedUntil.Before(until) {
		return wait, false
	}
	c.state.PauseReason, c.state.PausedUntil = &why.Reason, &until
	return wait, true
}

// ChainWork is what waits on a channel.
type ChainWork struct {
	Now       time.Time
	HasFirst  bool       // somebody waits for the first attempt
	NextRetry *time.Time // the earliest second attempt
	NextCheck *time.Time // the earliest question about an unclear message
	// HasStranded tells that people are on the way although no job runs: their run was interrupted.
	HasStranded bool
}

// Next finds when the chain has something to do. People wait for the end of a pause; questions about
// unclear messages and interrupted runs do not.
func (c SendChain) Next(w ChainWork) (at time.Time, isAny bool) {
	consider := func(moment time.Time) {
		if !isAny || moment.Before(at) {
			at, isAny = moment, true
		}
	}
	afterPause := func(moment time.Time) time.Time {
		if c.state.PausedUntil != nil && c.state.PausedUntil.After(moment) {
			return *c.state.PausedUntil
		}
		return moment
	}
	if w.HasFirst {
		consider(afterPause(w.Now))
	}
	if w.NextRetry != nil {
		consider(afterPause(*w.NextRetry))
	}
	if w.NextCheck != nil {
		consider(*w.NextCheck)
	}
	if w.HasStranded {
		consider(w.Now)
	}
	return at, isAny
}
