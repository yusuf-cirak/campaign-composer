package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"
)

type ChannelStatus string

const (
	ChannelSending    ChannelStatus = "sending"
	ChannelCancelling ChannelStatus = "cancelling" // people still wait to be skipped
	ChannelCancelled  ChannelStatus = "cancelled"
	ChannelCompleted  ChannelStatus = "completed"
)

type CancelReason string

const (
	CancelledByUser   CancelReason = "user"
	CancelledContent  CancelReason = "content_rejected"
	CancelledRejected CancelReason = "request_rejected"
)

// PauseReason is why nothing is sent on a channel for now.
type PauseReason string

const (
	PausedRateLimited PauseReason = "rate_limited"
	PausedUnavailable PauseReason = "unavailable"
	PausedAuth        PauseReason = "auth"
)

// Pause stops a channel for all campaigns.
type Pause struct {
	Reason PauseReason `json:"reason"`
	Until  time.Time   `json:"until"`
}

// CampaignChannelState is the stored form of a CampaignChannel.
type CampaignChannelState struct {
	CampaignID   CampaignID
	Channel      Channel
	Status       ChannelStatus
	Target       int64
	CancelReason *CancelReason
	FinishedAt   *time.Time
}

type counter struct {
	status DeliveryStatus
	reason string
}

// CampaignChannel is the sending of one launched campaign on one channel, with its counters.
type CampaignChannel struct {
	state  CampaignChannelState
	stored ChannelStatus     // empty for a new channel
	counts map[counter]int64 // nil until the counters were read
	moves  map[counter]int64 // what changed since the channel was read
	people int               // whose changes are counted
}

// NewCampaignChannel starts sending to the target. Without anybody it is complete at once.
func NewCampaignChannel(id CampaignID, channel Channel, target int64, now time.Time) CampaignChannel {
	c := CampaignChannel{
		state:  CampaignChannelState{CampaignID: id, Channel: channel, Status: ChannelSending, Target: target},
		counts: map[counter]int64{},
	}
	if target == 0 {
		c.state.Status, c.state.FinishedAt = ChannelCompleted, &now
		return c
	}
	c.count(Pending, "", target)
	c.people = int(target)
	return c
}

func RestoreCampaignChannel(s CampaignChannelState) (CampaignChannel, error) {
	c := CampaignChannel{state: s, stored: s.Status}
	isCancelled := s.Status == ChannelCancelling || s.Status == ChannelCancelled
	if isCancelled != (s.CancelReason != nil) || c.IsOpen() != (s.FinishedAt == nil) {
		return CampaignChannel{}, fmt.Errorf("campaign %s: %s status %s contradicts its fields", s.CampaignID, s.Channel, s.Status)
	}
	return c, nil
}

// ReadCounters takes over the stored counters. A channel can end only after it.
func (c *CampaignChannel) ReadCounters(counts []StatusCount) {
	c.counts = make(map[counter]int64, len(counts))
	for _, n := range counts {
		c.counts[counter{n.Status, n.Reason}] = n.Count
	}
}

// IsCounted tells whether the counters are known.
func (c CampaignChannel) IsCounted() bool { return c.counts != nil }

func (c CampaignChannel) State() CampaignChannelState { return c.state }

// IsChanged tells whether the channel itself, not only its counters, has to be saved.
func (c CampaignChannel) IsChanged() bool { return c.state.Status != c.stored }

func (c *CampaignChannel) count(status DeliveryStatus, reason string, n int64) {
	if c.moves == nil {
		c.moves = map[counter]int64{}
	}
	c.moves[counter{status, reason}] += n
}

// Settle moves the counters by exactly what changed between the two states of the same people.
func (c *CampaignChannel) Settle(before, after []Delivery) error {
	if len(before) != len(after) {
		return fmt.Errorf("campaign %s: %d people became %d", c.state.CampaignID, len(before), len(after))
	}
	for i, old := range before {
		d := after[i]
		if d.ID != old.ID || d.CampaignID != c.state.CampaignID || d.Channel != c.state.Channel {
			return fmt.Errorf("campaign %s: delivery %s does not belong to its %s channel", c.state.CampaignID, d.ID, c.state.Channel)
		}
		c.count(old.Status, old.Reason, -1)
		c.count(d.Status, d.Reason, 1)
	}
	c.people += len(after)
	return nil
}

// SettleAll moves the counters of people who all got the same end. It takes how they were counted before.
func (c *CampaignChannel) SettleAll(before []StatusCount, end Ending) {
	for _, n := range before {
		c.count(n.Status, n.Reason, -n.Count)
		c.count(end.Status, end.Reason, n.Count)
		c.people += int(n.Count)
	}
}

// Settled is the number of people whose changes the counters contain.
func (c CampaignChannel) Settled() int { return c.people }

// Moves lists the counters that changed, always in the same order.
func (c CampaignChannel) Moves() []StatusCount {
	list := make([]StatusCount, 0, len(c.moves))
	for _, key := range slices.SortedFunc(maps.Keys(c.moves), func(a, b counter) int {
		return cmp.Or(cmp.Compare(a.status, b.status), cmp.Compare(a.reason, b.reason))
	}) {
		if n := c.moves[key]; n != 0 {
			list = append(list, StatusCount{Status: key.status, Reason: key.reason, Count: n})
		}
	}
	return list
}

// IsDone tells whether an open channel has nothing left to do. A sent SMS may still come back for a retry;
// an email may not, and neither may anything on a cancelled channel.
func (c CampaignChannel) IsDone() bool {
	if !c.IsOpen() || c.counts == nil {
		return false
	}
	return !slices.ContainsFunc(c.current(), func(n StatusCount) bool {
		switch n.Status {
		case Pending, Sending, Unknown:
			return n.Count > 0
		case ProviderSent:
			return n.Count > 0 && c.state.Channel == SMS && c.IsSending()
		case Delivered, Failed, Skipped, Unconfirmed:
		}
		return false
	})
}

// current are the stored counters with everything that changed since.
func (c CampaignChannel) current() []StatusCount {
	all := maps.Clone(c.counts)
	for key, n := range c.moves {
		all[key] += n
	}
	counts := make([]StatusCount, 0, len(all))
	for key, n := range all {
		counts = append(counts, StatusCount{Status: key.status, Reason: key.reason, Count: n})
	}
	return counts
}

// CloseIfDone ends the channel once nothing is left to do and reports whether it did.
func (c *CampaignChannel) CloseIfDone(now time.Time) bool {
	if !c.IsDone() {
		return false
	}
	c.state.FinishedAt = &now
	if c.IsSending() {
		c.state.Status = ChannelCompleted
	} else {
		c.state.Status = ChannelCancelled
	}
	return true
}

// IsOpen tells whether there is still work to do.
func (c CampaignChannel) IsOpen() bool {
	return c.state.Status == ChannelSending || c.state.Status == ChannelCancelling
}

// IsSending tells whether new messages may leave.
func (c CampaignChannel) IsSending() bool { return c.state.Status == ChannelSending }

// Cancel stops the channel. People already on the way still get their result.
func (c *CampaignChannel) Cancel(reason CancelReason) {
	if c.IsSending() {
		c.state.Status, c.state.CancelReason = ChannelCancelling, &reason
	}
}

// CancelByUser stops the channel for good. Asking again changes nothing, and reports so.
func (c *CampaignChannel) CancelByUser() (isChanged bool, err error) {
	switch c.state.Status {
	case ChannelSending:
		c.Cancel(CancelledByUser)
		return true, nil
	case ChannelCancelling, ChannelCancelled:
		return false, nil
	case ChannelCompleted:
	}
	return false, ErrChannelStateChanged
}
