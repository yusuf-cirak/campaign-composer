package campaign

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Change names the campaign a marketer edits and the version they saw.
type Change struct {
	Owner    domain.OwnerID
	Campaign domain.CampaignID
	Version  int64
}

// EditSMS stores a text written by hand. A text that breaks a content rule is stored too: the screen
// shows its problems and the launch stays closed.
func (s *Service) EditSMS(ctx context.Context, r Change, text domain.SMSContent) error {
	if err := text.CheckSize(); err != nil {
		return err
	}
	return s.edit(ctx, "campaign.edit_sms", r, s.store.SaveCampaign, func(_ context.Context, c *domain.Campaign) error {
		c.SetSMS(text)
		return nil
	})
}

// EditEmail does the same for the email.
func (s *Service) EditEmail(ctx context.Context, r Change, text domain.EmailContent) error {
	if err := text.CheckSize(); err != nil {
		return err
	}
	return s.edit(ctx, "campaign.edit_email", r, s.store.SaveCampaign, func(_ context.Context, c *domain.Campaign) error {
		c.SetEmail(text)
		return nil
	})
}

// SelectChannels opens and closes channels. It never starts an AI call: the marketer asks for a missing
// text separately.
func (s *Service) SelectChannels(ctx context.Context, r Change, channels []domain.Channel) error {
	return s.edit(ctx, "campaign.select_channels", r, s.store.SaveCampaign, func(ctx context.Context, c *domain.Campaign) error {
		if err := c.SetChannels(channels); err != nil {
			return err
		}
		return s.recount(ctx, c)
	})
}

// IncludeBlocked decides whether closed addresses are tried as well.
func (s *Service) IncludeBlocked(ctx context.Context, r Change, include bool) error {
	return s.edit(ctx, "campaign.include_blocked", r, s.store.SaveCampaign, func(ctx context.Context, c *domain.Campaign) error {
		c.SetIncludeBlocked(include)
		return s.recount(ctx, c)
	})
}

func (s *Service) recount(ctx context.Context, c *domain.Campaign) error {
	state := c.State()
	counts, err := s.store.CountAudience(ctx, *state.Rule, state.Channels, state.IncludeBlocked)
	if err != nil {
		return err
	}
	c.SetCounts(counts)
	return nil
}

// Launch hands the campaign over to the workers. It cannot be taken back.
func (s *Service) Launch(ctx context.Context, r Change) error {
	launch := func(ctx context.Context, c domain.Campaign) (bool, error) {
		isSaved, err := s.store.LaunchCampaign(ctx, c)
		if isSaved {
			obs.Event(ctx, s.log, "launched")
		}
		return isSaved, err
	}
	return s.edit(ctx, "campaign.launch", r, launch, func(_ context.Context, c *domain.Campaign) error {
		return c.Launch(time.Now(), s.policy)
	})
}

// edit is the shared path of every change without the AI.
func (s *Service) edit(
	ctx context.Context, name string, r Change,
	save func(context.Context, domain.Campaign) (bool, error), change func(context.Context, *domain.Campaign) error,
) (err error) {
	ctx, span := obs.Start(ctx, name, obs.Campaign(r.Campaign))
	defer func() { obs.End(span, err) }()

	c, err := s.editable(ctx, r)
	if err != nil {
		return err
	}
	if err := change(ctx, &c); err != nil {
		return err
	}
	isSaved, err := save(ctx, c)
	if isSaved || err != nil {
		return err
	}
	// Somebody was faster. Nothing is written again; the same checks only find the reason.
	if _, err := s.editable(ctx, r); err != nil {
		return err
	}
	return domain.ErrStaleVersion
}

func (s *Service) editable(ctx context.Context, r Change) (domain.Campaign, error) {
	c, err := s.store.Campaign(ctx, r.Campaign)
	if err != nil {
		return c, err
	}
	if c.OwnerID() != r.Owner {
		return c, domain.ErrNotFound
	}
	return c, c.CheckEditable(r.Version)
}
