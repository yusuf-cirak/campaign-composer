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
	Generation(ctx context.Context, id domain.GenerationID) (domain.Generation, error)
	LatestGeneration(ctx context.Context, id domain.CampaignID) (domain.Generation, error)

	// CreateCampaign reports false when the ID is taken.
	CreateCampaign(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error)
	SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error)
	StartGeneration(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error)
	RestartGeneration(ctx context.Context, c domain.Campaign, before, after domain.Generation) (bool, error)

	// SaveProgress stores a running generation and adds what the call has used.
	SaveProgress(ctx context.Context, before, after domain.Generation, spent Spent) (bool, error)
	// ReserveBudget sets money aside for one call, unless the day's total would exceed the limit.
	ReserveBudget(ctx context.Context, usd, dailyLimit float64) (Reservation, bool, error)
	// FinishGeneration stores the result. next, when present, is queued and keeps the campaign locked.
	FinishGeneration(ctx context.Context, c domain.Campaign, g domain.Generation, next *domain.Generation) (bool, error)

	// OrphanGenerations lists the generations that hold a campaign while no job works for them.
	OrphanGenerations(ctx context.Context) ([]domain.GenerationID, error)

	CountAudience(
		ctx context.Context, rule domain.Rule, selected []domain.Channel, includeBlocked bool,
	) (domain.RecipientCounts, error)
}

// Drafts holds the live text while the AI writes. It only helps: every failure is survivable.
type Drafts interface {
	Append(ctx context.Context, id domain.GenerationID, run int, parts []DraftPart) error
	// Complete stores the whole answer, so it survives a crash before the database write.
	Complete(ctx context.Context, id domain.GenerationID, run int, answer string) error
	// Completed finds the answer of a run newer than after.
	Completed(ctx context.Context, id domain.GenerationID, after, last int) (answer string, isFound bool, err error)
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

// Create opens a campaign. Its ID is the caller's idempotency key, so a repeated request finds the same
// campaign and starts nothing.
func (s *Service) Create(ctx context.Context, owner domain.OwnerID, id domain.CampaignID, prompt string) (err error) {
	ctx, span := obs.Start(ctx, "composer.create", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	if err := domain.CheckLength(prompt, domain.MaxPromptLength); err != nil {
		return err
	}
	if isKnown, err := s.isCreated(ctx, owner, id); isKnown || err != nil {
		return err
	}
	if _, isExample := FindExample(prompt); s.examplesOnly && !isExample {
		return domain.ErrTestModeExampleOnly
	}
	g := domain.NewGeneration(domain.NewGenerationID(), id, domain.RuleGeneration, "")
	isNew, err := s.store.CreateCampaign(ctx, domain.NewCampaign(id, owner, prompt, g.ID()), g)
	if err != nil {
		return err
	}
	if !isNew {
		_, err := s.isCreated(ctx, owner, id)
		return err
	}
	s.event(ctx, "created")
	return nil
}

func (s *Service) isCreated(ctx context.Context, owner domain.OwnerID, id domain.CampaignID) (bool, error) {
	c, err := s.store.Campaign(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if c.OwnerID() != owner {
		return false, domain.ErrInvalidKey
	}
	return true, nil
}

// Request names the campaign a marketer changes and the version they saw. Key becomes the ID of the
// generation the request starts.
type Request struct {
	Owner    domain.OwnerID
	Campaign domain.CampaignID
	Key      domain.GenerationID
	Version  int64
}

// ReviseAudience runs the rule call again with the current rule and an instruction.
func (s *Service) ReviseAudience(ctx context.Context, r Request, instruction string) error {
	return s.revise(ctx, r, domain.AudienceRevision, instruction)
}

// ReviseText rewrites the text of one channel.
func (s *Service) ReviseText(ctx context.Context, r Request, channel domain.Channel, instruction string) error {
	kind := domain.SMSRevision
	if channel == domain.Email {
		kind = domain.EmailRevision
	}
	return s.revise(ctx, r, kind, instruction)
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

// GenerateTexts writes all missing texts in one call. With nothing to write it changes nothing.
func (s *Service) GenerateTexts(ctx context.Context, r Request) error {
	return s.start(ctx, r, domain.ContentGeneration, "", func(c *domain.Campaign) (bool, error) {
		return len(c.MissingTexts()) > 0, nil
	})
}

// Acknowledge accepts the conditions that were left out. The texts have waited for this.
func (s *Service) Acknowledge(ctx context.Context, r Request) error {
	return s.start(ctx, r, domain.ContentGeneration, "", func(c *domain.Campaign) (bool, error) {
		if !c.NeedsAcknowledgement() {
			return false, nil
		}
		c.AcknowledgeUnsupported(time.Now())
		if len(c.MissingTexts()) > 0 {
			return true, nil
		}
		isSaved, err := s.store.SaveCampaign(ctx, *c)
		if err == nil && !isSaved {
			err = domain.ErrStaleVersion
		}
		return false, err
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
	g, err := s.store.Generation(ctx, r.Key)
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

// Retry queues the latest generation again if it failed. seenRun is the run the marketer saw fail.
func (s *Service) Retry(
	ctx context.Context, owner domain.OwnerID, campaign domain.CampaignID, id domain.GenerationID, seenRun int,
) (err error) {
	ctx, span := obs.Start(ctx, "composer.retry", obs.Campaign(campaign), obs.Generation(id))
	defer func() { obs.End(span, err) }()

	c, before, after, err := s.prepareRetry(ctx, owner, campaign, id, seenRun)
	if err != nil {
		return err
	}
	if err := s.checkMode(c); err != nil {
		return err
	}
	isStarted, err := s.store.RestartGeneration(ctx, c, before, after)
	if isStarted || err != nil {
		return err
	}
	if _, _, _, err := s.prepareRetry(ctx, owner, campaign, id, seenRun); err != nil {
		return err
	}
	return domain.ErrStaleVersion
}

func (s *Service) prepareRetry(
	ctx context.Context, owner domain.OwnerID, campaign domain.CampaignID, id domain.GenerationID, seenRun int,
) (c domain.Campaign, before, after domain.Generation, err error) {
	if c, err = s.owned(ctx, owner, campaign); err != nil {
		return c, before, after, err
	}
	if before, err = s.store.LatestGeneration(ctx, campaign); err != nil {
		return c, before, after, err
	}
	if err = c.LockForRetry(id); err != nil {
		return c, before, after, err
	}
	if before.ID() != id {
		return c, before, after, domain.ErrStaleVersion // a newer generation has replaced this one
	}
	after = before
	return c, before, after, after.Retry(seenRun)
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

// event writes one line of the campaign's story.
func (s *Service) event(ctx context.Context, name string, fields ...zap.Field) {
	s.log.Info("campaign event", append([]zap.Field{obs.Ctx(ctx), zap.String("event", name)}, fields...)...)
}
