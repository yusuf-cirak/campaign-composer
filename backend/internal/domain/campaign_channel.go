package domain

import (
	"fmt"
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

// CampaignChannel is the sending of one launched campaign on one channel.
type CampaignChannel struct{ state CampaignChannelState }

// NewCampaignChannel starts sending to the target. Without anybody it is complete at once.
func NewCampaignChannel(id CampaignID, channel Channel, target int64, now time.Time) CampaignChannel {
	c := CampaignChannel{state: CampaignChannelState{CampaignID: id, Channel: channel, Status: ChannelSending, Target: target}}
	if target == 0 {
		c.state.Status, c.state.FinishedAt = ChannelCompleted, &now
	}
	return c
}

func RestoreCampaignChannel(s CampaignChannelState) (CampaignChannel, error) {
	c := CampaignChannel{state: s}
	isCancelled := s.Status == ChannelCancelling || s.Status == ChannelCancelled
	if isCancelled != (s.CancelReason != nil) || c.IsOpen() != (s.FinishedAt == nil) {
		return CampaignChannel{}, fmt.Errorf("campaign %s: %s status %s contradicts its fields", s.CampaignID, s.Channel, s.Status)
	}
	return c, nil
}

func (c CampaignChannel) State() CampaignChannelState { return c.state }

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

// Close ends the channel once nothing is left to do and reports whether it did. A sent SMS may still
// come back for a retry; an email may not, and neither may anything on a cancelled channel.
func (c *CampaignChannel) Close(counts []StatusCount, now time.Time) bool {
	if !c.IsOpen() {
		return false
	}
	for _, count := range counts {
		if count.Count == 0 {
			continue
		}
		switch count.Status {
		case Pending, Sending, Unknown:
			return false
		case ProviderSent:
			if c.state.Channel == SMS && c.IsSending() {
				return false
			}
		case Delivered, Failed, Skipped, Unconfirmed:
		}
	}
	c.state.FinishedAt = &now
	if c.IsSending() {
		c.state.Status = ChannelCompleted
	} else {
		c.state.Status = ChannelCancelled
	}
	return true
}
