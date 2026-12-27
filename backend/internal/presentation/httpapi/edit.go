package httpapi

import (
	"context"

	"github.com/gofiber/fiber/v3"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/domain"
)

// Pointers tell a missing field from an empty one: every field is required.
type smsRequest struct {
	Version int64   `json:"version"`
	Text    *string `json:"text"`
}

type emailRequest struct {
	Version    int64    `json:"version"`
	Subject    *string  `json:"subject"`
	Heading    *string  `json:"heading"`
	Paragraphs []string `json:"paragraphs"`
	ButtonText *string  `json:"button_text"`
}

type channelsRequest struct {
	Version  int64            `json:"version"`
	Channels []domain.Channel `json:"channels"`
}

type audienceRequest struct {
	Version        int64 `json:"version"`
	IncludeBlocked *bool `json:"include_blocked"`
}

func (s *server) routeEdits(api fiber.Router) {
	api.Patch("/campaigns/:id/content/:channel", s.editText)
	api.Patch("/campaigns/:id/channels", s.selectChannels)
	api.Patch("/campaigns/:id/audience", s.includeBlocked)
	api.Post("/campaigns/:id/launch", s.launch)
	api.Post("/campaigns/:id/channels/:channel/cancel", s.cancelChannel)
}

// edit runs a change of the campaign in the address and answers with the new state.
func (s *server) edit(c fiber.Ctx, version int64, run func(context.Context, campaign.Change) error) error {
	visitor, id, err := target(c)
	if err != nil {
		return err
	}
	if err := run(c.Context(), campaign.Change{Owner: visitor, Campaign: id, Version: version}); err != nil {
		return err
	}
	return s.answer(c, visitor, id)
}

func (s *server) editText(c fiber.Ctx) error {
	channel, err := domain.ParseChannel(c.Params("channel"))
	if err != nil {
		return err
	}
	if channel == domain.SMS {
		return s.editSMS(c)
	}
	return s.editEmail(c)
}

func (s *server) editSMS(c fiber.Ctx) error {
	body, err := decode[smsRequest](c)
	if err != nil {
		return err
	}
	if body.Text == nil {
		return domain.ErrInvalidRequest
	}
	return s.edit(c, body.Version, func(ctx context.Context, r campaign.Change) error {
		return s.Campaigns.EditSMS(ctx, r, domain.SMSContent{Text: *body.Text})
	})
}

func (s *server) editEmail(c fiber.Ctx) error {
	body, err := decode[emailRequest](c)
	if err != nil {
		return err
	}
	if body.Subject == nil || body.Heading == nil || body.Paragraphs == nil || body.ButtonText == nil {
		return domain.ErrInvalidRequest
	}
	return s.edit(c, body.Version, func(ctx context.Context, r campaign.Change) error {
		return s.Campaigns.EditEmail(ctx, r, domain.EmailContent{
			Subject: *body.Subject, Heading: *body.Heading, Paragraphs: body.Paragraphs, ButtonText: *body.ButtonText,
		})
	})
}

func (s *server) selectChannels(c fiber.Ctx) error {
	body, err := decode[channelsRequest](c)
	if err != nil {
		return err
	}
	if body.Channels == nil {
		return domain.ErrInvalidRequest
	}
	return s.edit(c, body.Version, func(ctx context.Context, r campaign.Change) error {
		return s.Campaigns.SelectChannels(ctx, r, body.Channels)
	})
}

func (s *server) includeBlocked(c fiber.Ctx) error {
	body, err := decode[audienceRequest](c)
	if err != nil {
		return err
	}
	if body.IncludeBlocked == nil {
		return domain.ErrInvalidRequest
	}
	return s.edit(c, body.Version, func(ctx context.Context, r campaign.Change) error {
		return s.Campaigns.IncludeBlocked(ctx, r, *body.IncludeBlocked)
	})
}

func (s *server) launch(c fiber.Ctx) error {
	body, err := decode[versionRequest](c)
	if err != nil {
		return err
	}
	return s.edit(c, body.Version, s.Campaigns.Launch)
}

type cancelRequest struct{}

// cancelChannel needs no version: whatever changed meanwhile, stopping is still what the marketer wants.
func (s *server) cancelChannel(c fiber.Ctx) error {
	channel, err := domain.ParseChannel(c.Params("channel"))
	if err != nil {
		return err
	}
	if _, err := decode[cancelRequest](c); err != nil {
		return err
	}
	visitor, id, err := target(c)
	if err != nil {
		return err
	}
	if err := s.Canceller.CancelChannel(c.Context(), visitor, id, channel); err != nil {
		return err
	}
	return s.answer(c, visitor, id)
}
