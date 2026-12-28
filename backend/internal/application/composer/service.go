// Package composer runs everything that may start an AI call: creating a campaign, revising it by
// instruction, writing missing texts and retrying.
package composer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Store saves each change in one transaction, together with the job that follows from it. The boolean
// results are false when the row is no longer in the state it was read in; then nothing was written.
type Store interface {
	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	Generation(ctx context.Context, id domain.GenerationID) (domain.Generation, time.Time, error)
	LatestGeneration(ctx context.Context, id domain.CampaignID) (domain.Generation, error)

	// CreateCampaign reports false when the ID is taken.
	CreateCampaign(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error)
	SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error)
	StartGeneration(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error)
	RestartGeneration(ctx context.Context, c domain.Campaign, before, after domain.Generation) (bool, error)
}

// Service is every use case that may lead to an AI call.
type Service struct {
	store        Store
	log          *zap.Logger
	examplesOnly bool
}

// New builds the request side. examplesOnly is test mode: only the listed examples may reach the AI.
func New(store Store, log *zap.Logger, examplesOnly bool) *Service {
	return &Service{store: store, log: log, examplesOnly: examplesOnly}
}

// Request names the campaign a marketer changes and the version they saw. Key becomes the ID of the
// generation the request starts.
type Request struct {
	Owner    domain.OwnerID
	Campaign domain.CampaignID
	Key      domain.GenerationID
	Version  int64
}

func (s *Service) revise(ctx context.Context, r Request, kind domain.GenerationKind, instruction string) error {
	if err := domain.CheckLength(instruction, domain.MaxInstructionLength); err != nil {
		return err
	}
	instruction = strings.TrimSpace(instruction)
	return s.start(ctx, r, kind, instruction, func(c *domain.Campaign) (bool, error) {
		state := c.State()
		if (kind == domain.SMSRevision && state.SMS == nil) || (kind == domain.EmailRevision && state.Email == nil) {
			return false, domain.ErrNotEditable // there is no text to change yet
		}
		if s.examplesOnly && !isExampleInstruction(kind, instruction) {
			return false, domain.ErrTestModeExampleOnly
		}
		return true, nil
	})
}

// start is the shared path of every request that queues a generation. prepare checks and changes the
// campaign and tells whether a generation is needed.
func (s *Service) start(
	ctx context.Context, r Request, kind domain.GenerationKind, instruction string,
	prepare func(*domain.Campaign) (bool, error),
) (err error) {
	ctx, span := obs.Start(ctx, "composer.start", obs.Campaign(r.Campaign), obs.Generation(r.Key))
	defer func() { obs.End(span, err) }()

	c, err := s.owned(ctx, r.Owner, r.Campaign)
	if err != nil {
		return err
	}
	// The key comes before the version: a repeated request must find its own result.
	if isKnown, err := s.isStarted(ctx, r, kind); isKnown || err != nil {
		return err
	}
	if err := c.CheckEditable(r.Version); err != nil {
		return err
	}
	needsAI, err := prepare(&c)
	if !needsAI || err != nil {
		return err
	}
	if err := s.checkMode(c); err != nil {
		return err
	}
	c.Lock(r.Key)
	isStarted, err := s.store.StartGeneration(ctx, c, domain.NewGeneration(r.Key, r.Campaign, kind, instruction))
	if isStarted || err != nil {
		return err
	}
	// Somebody was faster. Nothing is written again; the same checks only find the reason.
	if isKnown, err := s.isStarted(ctx, r, kind); isKnown || err != nil {
		return err
	}
	if c, err = s.owned(ctx, r.Owner, r.Campaign); err != nil {
		return err
	}
	if err := c.CheckEditable(r.Version); err != nil {
		return err
	}
	return domain.ErrStaleVersion
}

// isStarted tells whether the key already opened this very generation.
func (s *Service) isStarted(ctx context.Context, r Request, kind domain.GenerationKind) (bool, error) {
	g, _, err := s.store.Generation(ctx, r.Key)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if g.CampaignID() != r.Campaign || g.Kind() != kind {
		return false, domain.ErrInvalidKey
	}
	return true, nil
}

func (s *Service) owned(
	ctx context.Context, owner domain.OwnerID, id domain.CampaignID,
) (domain.Campaign, error) {
	c, err := s.store.Campaign(ctx, id)
	if err != nil {
		return c, err
	}
	if c.OwnerID() != owner {
		return c, domain.ErrNotFound
	}
	return c, nil
}

// checkMode stops AI work on a campaign that test mode has no answers for.
func (s *Service) checkMode(c domain.Campaign) error {
	if _, isExample := FindExample(c.State().Prompt); s.examplesOnly && !isExample {
		return domain.ErrTestModeExampleOnly
	}
	return nil
}

func isExampleInstruction(kind domain.GenerationKind, text string) bool {
	switch kind {
	case domain.AudienceRevision:
		return slices.ContainsFunc(AudienceInstructions, func(a AudienceInstruction) bool { return a.Text == text })
	case domain.SMSRevision:
		return slices.Contains(SMSInstructions, text)
	case domain.EmailRevision:
		return slices.Contains(EmailInstructions, text)
	default:
		return false
	}
}
