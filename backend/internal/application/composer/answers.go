// Package composer runs everything that may start an AI call: creating a campaign, revising it by
// instruction, writing missing texts and retrying.
package composer

import "smart-campaign-composer/internal/domain"

// RuleAnswer is the output of the rule call. It is untrusted until the use case has checked it.
type RuleAnswer struct {
	IsCampaign      bool             `json:"is_campaign"`
	RejectionReason string           `json:"rejection_reason"`
	Channels        []domain.Channel `json:"channels"`
	Everyone        bool             `json:"everyone"`
	Rule            RuleGroups       `json:"rule"`
	Brief           domain.Brief     `json:"brief"`
	Unsupported     []string         `json:"unsupported_conditions"`
}

type RuleGroups struct {
	All []domain.Group `json:"all"`
}

// ContentAnswer is the output of the content call. A field is missing when it was not asked for.
type ContentAnswer struct {
	SMSText *string              `json:"sms_text,omitzero"`
	Email   *domain.EmailContent `json:"email,omitzero"`
}
