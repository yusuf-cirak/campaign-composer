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
	Channel    domain.Channel        `json:"channel"`
	Enabled    bool                  `json:"enabled"`
	Recipients int64                 `json:"recipients"`
	Blocked    []domain.BlockedCount `json:"blocked"`
	Content    any                   `json:"content"` // smsResponse, emailResponse or null
	Delivery   any                   `json:"delivery"`
}

type smsResponse struct {
	domain.SMSContent
	OptOut string         `json:"opt_out_text"`
	Issues []domain.Issue `json:"issues"`
}

type emailResponse struct {
	domain.EmailContent
	ButtonURL string         `json:"button_url"`
	OptOut    string         `json:"opt_out_text"`
	Issues    []domain.Issue `json:"issues"`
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
			Recipients: count.Recipients, Blocked: count.Blocked, Content: s.content(state, channel),
		})
	}
	return response
}

func (s *server) content(state domain.CampaignState, channel domain.Channel) any {
	switch {
	case channel == domain.SMS && state.SMS != nil:
		return smsResponse{
			SMSContent: *state.SMS, OptOut: domain.SMSOptOut, Issues: state.SMS.Check(state.Brief, s.Policy),
		}
	case channel == domain.Email && state.Email != nil:
		return emailResponse{
			EmailContent: *state.Email, ButtonURL: s.ButtonURL, OptOut: domain.EmailOptOut,
			Issues: state.Email.Check(state.Brief, s.Policy),
		}
	default:
		return nil
	}
}

type summaryResponse struct {
	ID        domain.CampaignID       `json:"id"`
	Prompt    string                  `json:"prompt"`
	Status    domain.CampaignStatus   `json:"status"`
	CreatedAt time.Time               `json:"created_at"`
	Channels  []channelTargetResponse `json:"channels"`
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
		}
		for _, target := range item.Channels {
			summary.Channels = append(summary.Channels, channelTargetResponse(target))
		}
		response = append(response, summary)
	}
	return response
}
