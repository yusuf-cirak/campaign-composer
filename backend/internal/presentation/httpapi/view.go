package httpapi

import (
	"slices"
	"time"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/domain"
)

type campaignResponse struct {
	ID              domain.CampaignID     `json:"id"`
	Prompt          string                `json:"prompt"`
	Status          domain.CampaignStatus `json:"status"`
	Version         int64                 `json:"version"`
	ServerTime      time.Time             `json:"server_time"`
	RejectionReason *string               `json:"rejection_reason"`
	Failure         *failureResponse      `json:"failure"`
	Generation      *generationResponse   `json:"generation"`
	Audience        *audienceResponse     `json:"audience"`
	Channels        []channelResponse     `json:"channels"`
}

type failureResponse struct {
	Stage domain.FailureStage `json:"stage"`
	Code  string              `json:"code"`
}

type generationResponse struct {
	ID        domain.GenerationID     `json:"id"`
	Kind      domain.GenerationKind   `json:"kind"`
	Status    domain.GenerationStatus `json:"status"`
	Run       int                     `json:"run"`
	Restarted bool                    `json:"restarted"`
	Error     *domain.GenerationError `json:"error"`
}

type audienceResponse struct {
	Description    string   `json:"description"`
	Everyone       bool     `json:"everyone"`
	Unique         int64    `json:"unique_recipients"`
	IncludeBlocked bool     `json:"include_blocked"`
	Unsupported    []string `json:"unsupported"`
	Acknowledged   bool     `json:"unsupported_acknowledged"`
}

type channelResponse struct {
	Channel    domain.Channel    `json:"channel"`
	Enabled    bool              `json:"enabled"`
	Recipients int64             `json:"recipients"`
	Blocked    []blockedResponse `json:"blocked"`
	Content    any               `json:"content"` // smsResponse, emailResponse or null
	Delivery   *deliveryResponse `json:"delivery"`
}

type deliveryResponse struct {
	Status       domain.ChannelStatus `json:"status"`
	Target       int64                `json:"target"`
	Counts       countsResponse       `json:"counts"`
	Reasons      []reasonResponse     `json:"reasons"`
	Wait         *waitResponse        `json:"wait"`
	NextRetryAt  *time.Time           `json:"next_retry_at"`
	CancelReason *domain.CancelReason `json:"cancel_reason"`
}

// countsResponse always adds up to the target.
type countsResponse struct {
	Delivered   int64 `json:"delivered"`
	Awaiting    int64 `json:"awaiting"`
	Pending     int64 `json:"pending"`
	Retry       int64 `json:"retry"`
	Skipped     int64 `json:"skipped"`
	Failed      int64 `json:"failed"`
	Unconfirmed int64 `json:"unconfirmed"`
}

type reasonResponse struct {
	Status domain.DeliveryStatus `json:"status"`
	Reason string                `json:"reason"`
	Count  int64                 `json:"count"`
}

type blockedResponse struct {
	Reason domain.BlockReason `json:"reason"`
	Count  int64              `json:"count"`
}

type waitResponse struct {
	Reason domain.PauseReason `json:"reason"`
	Until  time.Time          `json:"until"`
}

type issueResponse struct {
	Field    string          `json:"field"`
	Code     string          `json:"code"`
	Severity domain.Severity `json:"severity"`
}

type smsResponse struct {
	Text   string          `json:"text"`
	OptOut string          `json:"opt_out_text"`
	Issues []issueResponse `json:"issues"`
}

type emailResponse struct {
	Subject    string          `json:"subject"`
	Heading    string          `json:"heading"`
	Paragraphs []string        `json:"paragraphs"`
	ButtonText string          `json:"button_text"`
	ButtonURL  string          `json:"button_url"`
	OptOut     string          `json:"opt_out_text"`
	Issues     []issueResponse `json:"issues"`
}

// view is the state the screen shows. The live stream sends exactly the same.
func (s *server) view(snapshot campaign.Snapshot) campaignResponse {
	state := snapshot.Campaign.State()
	response := campaignResponse{
		ID: state.ID, Prompt: state.Prompt, Status: state.Status, Version: state.Version,
		ServerTime: snapshot.ReadAt, RejectionReason: state.RejectionReason,
	}
	if state.FailureStage != nil && state.FailureCode != nil {
		response.Failure = &failureResponse{Stage: *state.FailureStage, Code: *state.FailureCode}
	}
	if g := snapshot.Generation; g != nil {
		response.Generation = &generationResponse{
			ID: g.ID(), Kind: g.Kind(), Status: g.Status(), Run: g.Runs(), Restarted: g.WasRestarted(),
		}
		if failure := g.Failure(); failure != "" {
			response.Generation.Error = &failure
		}
	}
	if state.Rule == nil || state.Counts == nil {
		return response
	}
	unique := state.Counts.Unique
	if state.UniqueRecipients != nil {
		unique = *state.UniqueRecipients
	}
	response.Audience = &audienceResponse{
		Description: state.Rule.Describe(), Everyone: state.Rule.Everyone, Unique: unique,
		IncludeBlocked: state.IncludeBlocked, Unsupported: state.Unsupported,
		Acknowledged: state.UnsupportedAckAt != nil,
	}
	for _, channel := range domain.Channels {
		count := state.Counts.Channels[channel]
		response.Channels = append(response.Channels, channelResponse{
			Channel: channel, Enabled: slices.Contains(state.Channels, channel),
			Recipients: count.Recipients, Blocked: blocked(count.Blocked), Content: s.content(state, channel),
			Delivery: progress(snapshot.Channels, channel),
		})
	}
	return response
}

func progress(list []campaign.ChannelProgress, channel domain.Channel) *deliveryResponse {
	i := slices.IndexFunc(list, func(p campaign.ChannelProgress) bool { return p.Channel.State().Channel == channel })
	if i < 0 {
		return nil
	}
	state := list[i].Channel.State()
	response := &deliveryResponse{
		Status: state.Status, Target: state.Target, Reasons: []reasonResponse{}, CancelReason: state.CancelReason,
	}
	counts := &response.Counts
	for _, c := range list[i].Counts {
		switch c.Status {
		case domain.Pending:
			if c.Reason == domain.ReasonRetry {
				counts.Retry += c.Count
			} else {
				counts.Pending += c.Count
			}
		case domain.Sending, domain.Unknown, domain.ProviderSent:
			counts.Awaiting += c.Count
		case domain.Delivered:
			counts.Delivered += c.Count
		case domain.Skipped:
			counts.Skipped += c.Count
		case domain.Failed:
			counts.Failed += c.Count
		case domain.Unconfirmed:
			counts.Unconfirmed += c.Count
		}
		if c.Status == domain.Skipped || c.Status == domain.Failed || c.Status == domain.Unconfirmed {
			response.Reasons = append(response.Reasons, reasonResponse(c))
		}
	}
	if state.Status == domain.ChannelSending && counts.Pending+counts.Retry > 0 {
		response.Wait = (*waitResponse)(list[i].Pause)
	}
	if state.Status == domain.ChannelSending && counts.Retry > 0 {
		response.NextRetryAt = list[i].NextRetry
	}
	return response
}

func (s *server) content(state domain.CampaignState, channel domain.Channel) any {
	switch {
	case channel == domain.SMS && state.SMS != nil:
		return smsResponse{
			Text: state.SMS.Text, OptOut: domain.SMSOptOut, Issues: issues(state.SMS.Check(state.Brief, s.Policy)),
		}
	case channel == domain.Email && state.Email != nil:
		e := *state.Email
		return emailResponse{
			Subject: e.Subject, Heading: e.Heading, Paragraphs: e.Paragraphs, ButtonText: e.ButtonText,
			ButtonURL: s.ButtonURL, OptOut: domain.EmailOptOut, Issues: issues(e.Check(state.Brief, s.Policy)),
		}
	default:
		return nil
	}
}

func blocked(list []domain.BlockedCount) []blockedResponse {
	response := make([]blockedResponse, len(list))
	for i, b := range list {
		response[i] = blockedResponse(b) // stops compiling when a field is missing here
	}
	return response
}

func issues(list []domain.Issue) []issueResponse {
	response := make([]issueResponse, len(list))
	for i, issue := range list {
		response[i] = issueResponse(issue)
	}
	return response
}

type summaryResponse struct {
	ID                domain.CampaignID       `json:"id"`
	Prompt            string                  `json:"prompt"`
	Status            domain.CampaignStatus   `json:"status"`
	CreatedAt         time.Time               `json:"created_at"`
	Channels          []channelTargetResponse `json:"channels"`
	FirstAttemptsDone bool                    `json:"first_attempts_done"`
}

type channelTargetResponse struct {
	Channel domain.Channel `json:"channel"`
	Target  *int64         `json:"target"`
}

func summaries(list []campaign.Summary) []summaryResponse {
	response := make([]summaryResponse, 0, len(list))
	for _, item := range list {
		summary := summaryResponse{
			ID: item.ID, Prompt: item.Prompt, Status: item.Status, CreatedAt: item.CreatedAt,
			FirstAttemptsDone: item.FirstAttemptsDone,
		}
		for _, target := range item.Channels {
			summary.Channels = append(summary.Channels, channelTargetResponse(target))
		}
		response = append(response, summary)
	}
	return response
}
