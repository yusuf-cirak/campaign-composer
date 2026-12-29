package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxPromptLength      = 2000
	MaxInstructionLength = 500
)

// CheckLength accepts texts that are not blank and fit the limit in characters.
func CheckLength(text string, limit int) error {
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) ||
		utf8.RuneCountInString(text) > limit {
		return ErrInvalidRequest
	}
	return nil
}

type CampaignStatus string

const (
	CampaignGenerating CampaignStatus = "generating" // only the first rule call
	CampaignReady      CampaignStatus = "ready"
	CampaignQueued     CampaignStatus = "queued"
	CampaignSending    CampaignStatus = "sending"
	CampaignCompleted  CampaignStatus = "completed"
	CampaignRejected   CampaignStatus = "rejected"
	CampaignFailed     CampaignStatus = "failed"
)

// FailureStage tells where a failed campaign stopped. Only a failed rule call can be tried again.
type FailureStage string

const (
	RuleStage      FailureStage = "rule"
	ExpansionStage FailureStage = "expansion"
)

// BlockedCount is how many matching people have a closed address for one reason.
type BlockedCount struct {
	Reason BlockReason `json:"reason"`
	Count  int64       `json:"count"`
}

// ChannelCount is the audience of one channel. Recipients already respects the "include blocked" switch.
type ChannelCount struct {
	Recipients int64          `json:"recipients"`
	Blocked    []BlockedCount `json:"blocked"`
}

// RecipientCounts is the audience shown while preparing. Unique counts a person of two channels once
// and looks only at the selected channels.
type RecipientCounts struct {
	Channels map[Channel]ChannelCount `json:"channels"`
	Unique   int64                    `json:"unique"`
}

// IsNearlyAll tells that at least nine out of ten of all reachable customers are selected. Consents
// change between two counts, so asking for the same number would let everybody through.
func (c RecipientCounts) IsNearlyAll(all RecipientCounts) bool {
	return c.Unique > 0 && c.Unique*10 >= all.Unique*9
}

// CampaignState is the stored form of a Campaign.
type CampaignState struct {
	ID               CampaignID
	OwnerID          OwnerID
	Prompt           string
	Status           CampaignStatus
	Version          int64
	GenerationID     *GenerationID // the lock: set while an AI generation runs
	Brief            *Brief
	Rule             *Rule
	Unsupported      []string
	UnsupportedAckAt *time.Time
	IncludeBlocked   bool
	Channels         []Channel
	Counts           *RecipientCounts
	RejectionReason  *string
	FailureStage     *FailureStage
	FailureCode      *string
	SMS              *SMSContent
	Email            *EmailContent
	UniqueRecipients *int64 // fixed once the recipients are written
	CreatedAt        time.Time
	LaunchedAt       *time.Time
	ExpandedAt       *time.Time // when the recipients were written
	FinishedAt       *time.Time
}

// CampaignGuard is what the row looked like when it was read. Every write requires it to still hold.
type CampaignGuard struct {
	Version      int64
	Status       CampaignStatus
	GenerationID *GenerationID
}

// Campaign changes only through its methods.
type Campaign struct {
	state CampaignState
	guard CampaignGuard
}

// NewCampaign starts locked by its first generation.
func NewCampaign(id CampaignID, owner OwnerID, prompt string, generation GenerationID) Campaign {
	return Campaign{state: CampaignState{
		ID: id, OwnerID: owner, Prompt: strings.TrimSpace(prompt), Status: CampaignGenerating, Version: 1,
		GenerationID: &generation, Unsupported: []string{}, Channels: []Channel{},
	}}
}

func RestoreCampaign(s CampaignState) (Campaign, error) {
	isLaunched := s.Status == CampaignQueued || s.Status == CampaignSending || s.Status == CampaignCompleted
	switch {
	case (s.Status == CampaignFailed) != (s.FailureStage != nil),
		(s.Status == CampaignRejected) != (s.RejectionReason != nil),
		isLaunched && (s.LaunchedAt == nil || s.GenerationID != nil),
		(isLaunched || s.Status == CampaignReady) && (s.Rule == nil || s.Brief == nil || s.Counts == nil),
		s.Status == CampaignGenerating && s.GenerationID == nil:
		return Campaign{}, fmt.Errorf("campaign %s: status %s contradicts its fields", s.ID, s.Status)
	}
	return Campaign{state: s, guard: CampaignGuard{
		Version: s.Version, Status: s.Status, GenerationID: s.GenerationID,
	}}, nil
}

func (c Campaign) State() CampaignState   { return c.state }
func (c Campaign) Guard() CampaignGuard   { return c.guard }
func (c Campaign) ID() CampaignID         { return c.state.ID }
func (c Campaign) OwnerID() OwnerID       { return c.state.OwnerID }
func (c Campaign) Status() CampaignStatus { return c.state.Status }

// IsLockedBy tells whether the generation still owns the campaign. The result of any other one is late.
func (c Campaign) IsLockedBy(id GenerationID) bool {
	return c.state.GenerationID != nil && *c.state.GenerationID == id
}

// CheckEditable is the single rule for every change before the launch. The order matters: the screen
// repeats a change on its own only after a stale version.
func (c Campaign) CheckEditable(version int64) error {
	if err := c.checkOpen(); err != nil {
		return err
	}
	if c.state.Version != version {
		return ErrStaleVersion
	}
	return nil
}

func (c Campaign) checkOpen() error {
	switch c.state.Status {
	case CampaignQueued, CampaignSending, CampaignCompleted:
		return ErrAlreadyLaunched
	case CampaignRejected, CampaignFailed:
		return ErrNotEditable
	case CampaignGenerating, CampaignReady:
	}
	if c.state.GenerationID != nil {
		return ErrGenerationInProgress
	}
	return nil
}

// Lock reserves the campaign for a new generation. Callers check CheckEditable first.
func (c *Campaign) Lock(id GenerationID) { c.state.GenerationID = &id }

// LockForRetry reserves the campaign for a failed generation that starts over.
func (c *Campaign) LockForRetry(id GenerationID) error {
	if c.state.Status == CampaignFailed && *c.state.FailureStage == RuleStage {
		c.state.Status, c.state.FailureStage, c.state.FailureCode = CampaignGenerating, nil, nil
	} else if err := c.checkOpen(); err != nil {
		return err
	}
	c.Lock(id)
	return nil
}

// Audience is the checked result of a rule call.
type Audience struct {
	Rule        Rule
	Brief       Brief
	Unsupported []string
}

// SetAudience replaces the rule. The marketer has to approve unsupported conditions again.
func (c *Campaign) SetAudience(a Audience, counts RecipientCounts) {
	c.state.Status = CampaignReady
	c.state.Rule, c.state.Brief, c.state.Counts = &a.Rule, &a.Brief, &counts
	c.state.Unsupported, c.state.UnsupportedAckAt = a.Unsupported, nil
}

// SetCounts replaces the audience size after a switch changed it.
func (c *Campaign) SetCounts(counts RecipientCounts) { c.state.Counts = &counts }

// SetIncludeBlocked decides whether closed addresses are tried as well.
func (c *Campaign) SetIncludeBlocked(include bool) { c.state.IncludeBlocked = include }

// SetChannels selects the channels. Texts of a closed channel stay. No channel at all is allowed while
// preparing; only the launch needs one.
func (c *Campaign) SetChannels(channels []Channel) error {
	selected := make([]Channel, 0, len(Channels))
	for _, channel := range Channels {
		if slices.Contains(channels, channel) {
			selected = append(selected, channel)
		}
	}
	if len(selected) != len(channels) {
		return ErrInvalidRequest
	}
	c.state.Channels = selected
	return nil
}

// Reject ends a campaign whose prompt does not describe one.
func (c *Campaign) Reject(reason string) {
	c.state.Status, c.state.RejectionReason, c.state.GenerationID = CampaignRejected, &reason, nil
}

// Unlock ends the generation. Without a rule there is nothing to show, so the campaign fails with it;
// otherwise the previous rule and texts stay.
func (c *Campaign) Unlock(failure GenerationError) {
	c.state.GenerationID = nil
	if c.state.Status == CampaignGenerating {
		stage, code := RuleStage, string(failure)
		c.state.Status, c.state.FailureStage, c.state.FailureCode = CampaignFailed, &stage, &code
	}
}

// NeedsAcknowledgement tells that conditions were left out or that the rule selects every customer, and
// nobody has accepted that yet. "Everybody" is the worst a fooled AI can answer, so it never counts as
// wanted before the marketer says so.
func (c Campaign) NeedsAcknowledgement() bool {
	isEveryone := c.state.Rule != nil && c.state.Rule.Everyone
	return (len(c.state.Unsupported) > 0 || isEveryone) && c.state.UnsupportedAckAt == nil
}

func (c *Campaign) AcknowledgeUnsupported(now time.Time) { c.state.UnsupportedAckAt = &now }

// Recipients is the prepared audience size of one channel.
func (c Campaign) Recipients(channel Channel) int64 {
	if c.state.Counts == nil {
		return 0
	}
	return c.state.Counts.Channels[channel].Recipients
}

// Launch closes the campaign for changes. Callers check CheckEditable first.
func (c *Campaign) Launch(now time.Time, policy ContentPolicy) error {
	if len(c.state.Channels) == 0 || c.NeedsAcknowledgement() {
		return ErrNotLaunchable
	}
	for _, channel := range c.state.Channels {
		if c.Recipients(channel) == 0 || !c.hasText(channel) || HasErrors(c.issues(channel, policy)) {
			return ErrNotLaunchable
		}
	}
	c.state.Status, c.state.LaunchedAt = CampaignQueued, &now
	return nil
}

func (c Campaign) issues(channel Channel, policy ContentPolicy) []Issue {
	if channel == SMS {
		return c.state.SMS.Check(c.state.Brief, policy)
	}
	return c.state.Email.Check(c.state.Brief, policy)
}

// StartSending follows the preparation. A campaign that reaches nobody any more is complete at once.
func (c *Campaign) StartSending(unique int64, channels []CampaignChannel, now time.Time) {
	c.state.Status, c.state.UniqueRecipients, c.state.ExpandedAt = CampaignSending, &unique, &now
	c.CompleteIfDone(channels, now)
}

// CompleteIfDone ends a campaign once all its channels are closed and reports whether it did.
func (c *Campaign) CompleteIfDone(channels []CampaignChannel, now time.Time) bool {
	if slices.ContainsFunc(channels, CampaignChannel.IsOpen) {
		return false
	}
	c.state.Status, c.state.FinishedAt = CampaignCompleted, &now
	return true
}

// FailExpansion ends a campaign whose recipients could not be written. It cannot be tried again.
func (c *Campaign) FailExpansion() {
	stage, code := ExpansionStage, "expansion_failed"
	c.state.Status, c.state.FailureStage, c.state.FailureCode = CampaignFailed, &stage, &code
}

func (c Campaign) hasText(channel Channel) bool {
	if channel == SMS {
		return c.state.SMS != nil
	}
	return c.state.Email != nil
}

// MissingTexts lists the channels an AI call should write for. It is empty while the audience is not
// settled, so no call is paid for a campaign that may be dropped.
func (c Campaign) MissingTexts() []Channel {
	if c.state.Status != CampaignReady || c.NeedsAcknowledgement() {
		return nil
	}
	var missing []Channel
	for _, channel := range c.state.Channels {
		if c.Recipients(channel) > 0 && !c.hasText(channel) {
			missing = append(missing, channel)
		}
	}
	return missing
}

func (c *Campaign) SetSMS(text SMSContent)     { c.state.SMS = &text }
func (c *Campaign) SetEmail(text EmailContent) { c.state.Email = &text }
