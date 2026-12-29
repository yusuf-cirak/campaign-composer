package composer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
	"smart-campaign-composer/internal/retry"
)

// GeneratorStore is what the queued AI work needs. Its boolean results mean the same as those of Store.
type GeneratorStore interface {
	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	// Generation also returns the database's time, because the clocks of the workers may differ.
	Generation(ctx context.Context, id domain.GenerationID) (domain.Generation, time.Time, error)

	// SaveProgress stores a running generation and adds what the call has used.
	SaveProgress(ctx context.Context, before, after domain.Generation, spent Spent) (bool, error)
	// ReserveBudget sets money aside for one call, unless the day's total would exceed the limit.
	ReserveBudget(ctx context.Context, usd, dailyLimit float64) (domain.AIBudget, bool, error)
	// FinishGeneration stores the result. next, when present, is queued and keeps the campaign locked.
	FinishGeneration(ctx context.Context, c domain.Campaign, g domain.Generation, next *domain.Generation) (bool, error)

	// OrphanGenerations lists the generations that hold a campaign while no job works for them.
	OrphanGenerations(ctx context.Context) ([]Held, error)
	// EndGenerations stores the end of all of them, or of none when one has changed since it was read.
	EndGenerations(ctx context.Context, held []Held) (bool, error)

	CountAudience(
		ctx context.Context, rule domain.Rule, selected []domain.Channel, includeBlocked bool,
	) (domain.RecipientCounts, error)
}

// Held is a campaign with the generation that locks it.
type Held struct {
	Campaign   domain.Campaign
	Generation domain.Generation
	ReadAt     time.Time
}

// Drafts holds the live text while the AI writes. It only helps: every failure is survivable.
type Drafts interface {
	Append(ctx context.Context, id domain.GenerationID, run int, parts []DraftPart) error
	// Complete stores the whole answer, so it survives a crash before the database write.
	Complete(ctx context.Context, id domain.GenerationID, run int, answer string) error
	// Completed finds the answer of a run newer than after.
	Completed(ctx context.Context, id domain.GenerationID, after, last int) (answer string, isFound bool, err error)
}

// Generator does the queued AI work. It runs in the worker, so a closed tab or a crashed api does not
// stop it.
type Generator struct {
	store  GeneratorStore
	drafts Drafts
	llm    LLM
	// dailyBudget is the most all calls of one day may cost in dollars.
	dailyBudget float64
	log         *zap.Logger
}

func NewGenerator(store GeneratorStore, drafts Drafts, llm LLM, dailyBudget float64, log *zap.Logger) *Generator {
	return &Generator{store: store, drafts: drafts, llm: llm, dailyBudget: dailyBudget, log: log}
}

// errNotOurs means another run or a retry has taken the generation over. Its result counts, not ours.
var errNotOurs = errors.New("composer: generation belongs to another run")

// Generate works on one generation until it has a result. It may be called again after a crash: a stored
// answer is used before the AI is asked once more. Only unfinished work returns an error; a refusal by
// the AI is a result. A positive again asks for another call after that time: the last allowed run may
// still answer, or may have died.
func (w *Generator) Generate(ctx context.Context, id domain.GenerationID) (again time.Duration, err error) {
	g, now, err := w.store.Generation(ctx, id)
	if err != nil {
		return 0, err
	}
	ctx, span := obs.Start(ctx, "composer.generate", obs.Campaign(g.CampaignID()), obs.Generation(id))
	defer func() { obs.End(span, err) }()
	c, err := w.store.Campaign(ctx, g.CampaignID())
	if err != nil {
		return 0, err
	}
	if !g.IsActive() || !c.IsLockedBy(id) {
		return 0, nil
	}
	job := &generation{Generator: w, campaign: c, row: g, readAt: now, deadline: time.Now().Add(callTime)}
	switch err := job.run(ctx); {
	case errors.Is(err, domain.ErrStillRunning):
		again = g.RunLeft(now)
		w.log.Warn("ai run may still answer", obs.Ctx(ctx), zap.Duration("again_in", again))
		return again, nil
	case errors.Is(err, errNotOurs):
		w.log.Warn("late ai result dropped", obs.Ctx(ctx))
		return 0, nil
	default:
		return 0, err
	}
}

// generation is the state of one run of Generate.
type generation struct {
	*Generator
	campaign domain.Campaign
	row      domain.Generation
	readAt   time.Time
	deadline time.Time
	attempts int
}

// callTime is shared by the call and its correction. The job may take 2 minutes, which leaves time to
// store the outcome.
const callTime = 105 * time.Second

func (j *generation) run(ctx context.Context) error {
	if j.posesAsSystem() {
		return j.refuse(ctx)
	}
	failure, err := j.ensureAnswer(ctx)
	if err != nil {
		return err
	}
	if failure == "" {
		failure, err = j.apply(ctx)
		if err != nil {
			return err
		}
	}
	if failure != "" {
		return j.fail(ctx, failure)
	}
	return j.succeed(ctx)
}

func (j *generation) posesAsSystem() bool {
	if j.row.Kind() == domain.RuleGeneration {
		return domain.PosesAsSystem(j.campaign.State().Prompt)
	}
	return domain.PosesAsSystem(j.row.Instruction())
}

// refuse ends the work without a call. The AI cannot be fooled by a text that it never reads.
func (j *generation) refuse(ctx context.Context) error {
	j.log.Warn("request poses as the system", obs.Ctx(ctx))
	if j.row.Kind() != domain.RuleGeneration {
		return j.fail(ctx, domain.AIRefused) // what the campaign had stays
	}
	j.campaign.Reject("İsteğinde sohbet, sistem mesajı veya kod gibi görünen bir bölüm var. " +
		"Kampanyayı yalnızca kendi cümlelerinle anlat.")
	return j.succeed(ctx)
}

// ensureAnswer leaves the raw answer in the row, asking the AI only when no earlier run left one.
func (j *generation) ensureAnswer(ctx context.Context) (domain.GenerationError, error) {
	if j.row.RawResponse() != nil {
		obs.Count(ctx, obs.Recovered, 1, "by", "stored_answer")
		return "", nil
	}
	isAgain := j.row.Runs() > j.row.RetryBase()
	if isAgain {
		answer, isFound, err := j.drafts.Completed(ctx, j.row.ID(), j.row.RetryBase(), j.row.Runs())
		if err != nil {
			j.log.Warn("finished draft not readable", obs.Ctx(ctx), zap.Error(err))
		}
		if isFound {
			j.log.Info("ai answer recovered from draft", obs.Ctx(ctx))
			obs.Count(ctx, obs.Recovered, 1, "by", "stored_answer")
			return "", j.save(ctx, Spent{}, func(g *domain.Generation) { g.SetAnswer(answer) })
		}
	}
	started := j.row
	if err := started.StartRun(j.readAt); errors.Is(err, domain.ErrStillRunning) {
		return "", err
	} else if err != nil {
		return domain.AIInterrupted, nil //nolint:nilerr // the failure code is the result
	}
	if err := j.save(ctx, Spent{}, func(g *domain.Generation) { *g = started }); err != nil {
		return "", err
	}
	if isAgain {
		obs.Count(ctx, obs.Recovered, 1, "by", "another_call")
	}
	return j.ask(ctx, j.call())
}

func (j *generation) save(ctx context.Context, spent Spent, change func(*domain.Generation)) error {
	after := j.row
	change(&after)
	isOurs, err := j.store.SaveProgress(ctx, j.row, after, spent)
	if err != nil {
		return err
	}
	if !isOurs {
		return errNotOurs
	}
	j.row = after
	return nil
}

func (j *generation) call() Call {
	state := j.campaign.State()
	call := Call{
		Kind: j.row.Kind(), Instruction: j.row.Instruction(), Brief: state.Brief,
		IsScenario: state.Prompt == Scenario.Prompt,
	}
	switch call.Kind {
	case domain.RuleGeneration:
		call.Prompt = state.Prompt
	case domain.AudienceRevision:
		call.Prompt, call.Rule = state.Prompt, state.Rule
	case domain.ContentGeneration:
		call.Channels = j.campaign.MissingTexts()
	case domain.SMSRevision:
		call.Channels, call.SMS = []domain.Channel{domain.SMS}, state.SMS
	case domain.EmailRevision:
		call.Channels, call.Email = []domain.Channel{domain.Email}, state.Email
	}
	return call
}

// ask calls the AI and stores the paid answer before anybody looks into it.
func (j *generation) ask(ctx context.Context, call Call) (domain.GenerationError, error) {
	reserved, isAffordable, err := j.reserve(ctx, call)
	if err != nil {
		return "", err
	}
	if !isAffordable {
		return domain.AIBudgetExhausted, nil
	}
	draft := newDraftWriter(j.drafts, j.log, j.row.ID(), j.row.Runs())
	onText := func(piece string) { draft.add(ctx, piece) }
	if call.Kind.WritesRule() {
		onText = func(string) {} // the screen shows only texts being written
	}
	answer, err := j.write(ctx, call, onText)
	var failure domain.GenerationError
	var refused *LLMError
	switch {
	case errors.As(err, &refused):
		failure = refused.Code
	case err != nil:
		return "", err
	case answer.Text == "":
		failure = domain.AIInvalidOutput
	default:
		draft.complete(ctx, answer.Text)
	}
	saveErr := j.save(ctx, Spent{Usage: answer.Usage, Budget: reserved.Settled(answer.CostUSD)}, func(g *domain.Generation) {
		if answer.Text != "" {
			g.SetAnswer(answer.Text)
		}
	})
	if saveErr != nil {
		return "", saveErr
	}
	return failure, nil
}

// reserve sets the highest price aside. If this process dies during the call, the money stays set aside
// and counts as spent, because the call may have been paid. The next day starts from zero.
func (j *generation) reserve(ctx context.Context, call Call) (domain.AIBudget, bool, error) {
	most := j.llm.MostUSD(call)
	if most == 0 {
		return domain.AIBudget{}, true, nil
	}
	return j.store.ReserveBudget(ctx, most, j.dailyBudget)
}

// write asks once more when the AI refused to start. A call that started may be paid already, so a
// timeout or a broken answer is never repeated.
func (j *generation) write(ctx context.Context, call Call, onText func(string)) (Answer, error) {
	answer, err := j.attempt(ctx, call, onText)
	var refused *LLMError
	if !errors.As(err, &refused) || !refused.IsTemporary {
		return answer, err
	}
	const shortestWait = time.Second
	wait := retry.WithJitter(max(refused.RetryAfter, shortestWait))
	if time.Until(j.deadline) <= wait {
		return answer, err
	}
	j.log.Info("ai call repeated", obs.Ctx(ctx), zap.Duration("wait", wait))
	select {
	case <-ctx.Done():
		return answer, ctx.Err()
	case <-time.After(wait):
	}
	return j.attempt(ctx, call, onText)
}

// attempt is one call with its own span.
func (j *generation) attempt(ctx context.Context, call Call, onText func(string)) (answer Answer, err error) {
	ctx, span := obs.Start(ctx, "ai.call")
	callCtx, cancel := context.WithDeadline(ctx, j.deadline)
	defer cancel()
	began, firstText := time.Now(), time.Duration(0)
	answer, err = j.llm.Write(callCtx, call, func(piece string) {
		if firstText == 0 {
			firstText = time.Since(began)
		}
		onText(piece)
	})
	if err != nil && callCtx.Err() != nil && ctx.Err() == nil {
		// Too slow is a result. Only a stopped worker leaves the work unfinished.
		err = &LLMError{Code: domain.AIUnavailable}
	}
	j.attempts++
	span.SetAttributes(attribute.String("kind", string(call.Kind)), attribute.Int("attempt", j.attempts),
		attribute.String("model", answer.Model), attribute.String("finish_reason", answer.Finish),
		attribute.Int64("input_tokens", answer.InputTokens), attribute.Int64("output_tokens", answer.OutputTokens),
		attribute.Float64("cost_usd", answer.CostUSD), attribute.Int64("first_text_ms", firstText.Milliseconds()))
	outcome := "answered"
	var refused *LLMError
	switch {
	case errors.As(err, &refused):
		outcome = string(refused.Code)
		obs.Fail(span, outcome)
		span.End()
	case err != nil:
		outcome = "interrupted"
		fallthrough
	default:
		obs.End(span, err)
	}
	labels := []string{"kind", string(call.Kind), "model", answer.Model}
	obs.Count(ctx, obs.AICalls, 1, append(labels, "outcome", outcome)...)
	obs.Count(ctx, obs.AITokens, int(answer.InputTokens), append(labels, "direction", "input")...)
	obs.Count(ctx, obs.AITokens, int(answer.OutputTokens), append(labels, "direction", "output")...)
	obs.AICost.Add(ctx, answer.CostUSD, obs.Labels(labels...))
	return answer, err
}

// checkRule reads the raw answer. A broken one is a visible step of its own.
func (j *generation) checkRule(ctx context.Context) (ruleResult, error) {
	_, span := obs.Start(ctx, "rule.validate")
	defer span.End()
	result, problem := readRule(*j.row.RawResponse())
	if problem != nil {
		obs.Fail(span, string(domain.AIInvalidOutput))
	}
	return result, problem
}

// apply checks the answer and changes the campaign with it. A broken rule gets one more call, because
// the marketer cannot repair a rule; a broken text is stored and shown.
func (j *generation) apply(ctx context.Context) (domain.GenerationError, error) {
	if !j.row.Kind().WritesRule() {
		return j.applyTexts(), nil
	}
	result, problem := j.checkRule(ctx)
	if problem != nil {
		j.log.Warn("ai rule rejected", obs.Ctx(ctx), zap.String("problem", problem.Error()))
		claimed := j.row
		if !claimed.StartCorrection() {
			return domain.AIInvalidOutput, nil
		}
		if err := j.save(ctx, Spent{}, func(g *domain.Generation) { *g = claimed }); err != nil {
			return "", err
		}
		call := j.call()
		call.Correction = &Correction{Answer: *j.row.RawResponse(), Problem: problem.Error()}
		if failure, err := j.ask(ctx, call); failure != "" || err != nil {
			return failure, err
		}
		if result, problem = j.checkRule(ctx); problem != nil {
			return domain.AIInvalidOutput, nil //nolint:nilerr // the failure code is the result
		}
	}
	return j.applyRule(ctx, result)
}

func (j *generation) applyRule(ctx context.Context, result ruleResult) (domain.GenerationError, error) {
	isRevision := j.row.Kind() == domain.AudienceRevision
	if result.rejection != "" {
		if isRevision {
			return domain.AIRefused, nil // the previous audience stays
		}
		j.campaign.Reject(result.rejection)
		return "", nil
	}
	if !isRevision {
		if err := j.campaign.SetChannels(result.channels); err != nil {
			return "", err // readRule lets only valid channels through
		}
	}
	state := j.campaign.State()
	lost, added := j.changedCities(result.audience.Rule)
	if len(lost) > 0 {
		result.audience.Unsupported = append(result.audience.Unsupported, "yalnızca şu şehirdekiler: "+strings.Join(lost, ", "))
	}
	if len(added) > 0 {
		result.audience.Unsupported = append(result.audience.Unsupported, addedCity+strings.Join(added, ", "))
	}
	countCtx, span := obs.Start(ctx, "audience.count")
	counts, err := j.store.CountAudience(countCtx, result.audience.Rule, state.Channels, state.IncludeBlocked)
	obs.End(span, err)
	if err != nil {
		return "", fmt.Errorf("counting the new audience: %w", err)
	}
	if !result.audience.Rule.Everyone {
		isAll, err := j.selectsNearlyAll(ctx, result.audience.Rule)
		if err != nil {
			return "", err
		}
		if isAll {
			result.audience.Unsupported = append(result.audience.Unsupported,
				"kitleyi daraltan bir koşul (kural neredeyse bütün müşterileri seçiyor)")
		}
	}
	j.campaign.SetAudience(result.audience, counts)
	return "", nil
}

// addedCity starts the warning about cities that nobody asked for.
const addedCity = "istemediğin şehir eklendi: "

// changedCities compares the new rule with what the marketer asked for: the cities it no longer holds
// people to, and those nobody named. A revision is compared with the rule it changes, so a city dropped
// on purpose is asked about once; a warning that nobody has accepted stays until its city is back.
func (j *generation) changedCities(rule domain.Rule) (lost, added []string) {
	state := j.campaign.State()
	words := state.Prompt + "\n" + j.row.Instruction()
	var before []string
	if state.Rule != nil {
		before = state.Rule.Cities(words)
	}
	wanted := before
	if j.row.Kind() == domain.RuleGeneration || j.campaign.NeedsAcknowledgement() {
		var unwanted []string
		wanted = slices.Concat(before, domain.CitiesIn(state.Prompt))
		for _, warning := range state.Unsupported {
			if strings.HasPrefix(warning, addedCity) {
				unwanted = append(unwanted, domain.CitiesIn(warning)...)
			} else {
				wanted = append(wanted, domain.CitiesIn(warning)...)
			}
		}
		before, wanted = without(before, unwanted), without(wanted, unwanted)
	}
	kept, known := rule.Cities(words), slices.Concat(before, domain.CitiesIn(words))
	return without(wanted, kept), without(kept, known)
}

// without lists each text of a that b does not have, once.
func without(a, b []string) []string {
	var rest []string
	for _, text := range a {
		if !slices.Contains(b, text) && !slices.Contains(rest, text) {
			rest = append(rest, text)
		}
	}
	return rest
}

// selectsNearlyAll catches "women or men". It looks at every channel and address, because the marketer
// may change the selection later without another AI answer.
func (j *generation) selectsNearlyAll(ctx context.Context, rule domain.Rule) (bool, error) {
	selected, err := j.store.CountAudience(ctx, rule, domain.Channels[:], true)
	if err != nil {
		return false, fmt.Errorf("counting the rule on all channels: %w", err)
	}
	all, err := j.store.CountAudience(ctx, domain.Rule{Everyone: true}, domain.Channels[:], true)
	if err != nil {
		return false, fmt.Errorf("counting everybody: %w", err)
	}
	return selected.IsNearlyAll(all), nil
}

func (j *generation) applyTexts() domain.GenerationError {
	call := j.call()
	answer, problem := readTexts(*j.row.RawResponse(), call.Channels)
	if problem != nil {
		return domain.AIInvalidOutput
	}
	for _, channel := range call.Channels {
		if channel == domain.SMS {
			j.campaign.SetSMS(domain.SMSContent{Text: *answer.SMSText})
		} else {
			j.campaign.SetEmail(*answer.Email)
		}
	}
	return ""
}

func (j *generation) fail(ctx context.Context, failure domain.GenerationError) error {
	j.row.Fail(failure)
	j.campaign.Unlock(failure)
	if err := j.finish(ctx, nil); err != nil {
		return err
	}
	j.event(ctx, "generation_failed", zap.String("code", string(failure)))
	return nil
}

func (j *generation) succeed(ctx context.Context) error {
	j.row.Succeed()
	event := "content_ready"
	var next *domain.Generation
	switch {
	case j.campaign.Status() == domain.CampaignRejected:
		event = "rejected"
	case j.row.Kind().WritesRule():
		event = "rule_ready"
		if len(j.campaign.MissingTexts()) > 0 {
			g := domain.NewGeneration(domain.NewGenerationID(), j.campaign.ID(), domain.ContentGeneration, "")
			next = &g
			j.campaign.Lock(g.ID())
			break
		}
		j.campaign.Unlock("")
	default:
		j.campaign.Unlock("")
	}
	if err := j.finish(ctx, next); err != nil {
		return err
	}
	j.event(ctx, event)
	return nil
}

func (j *generation) finish(ctx context.Context, next *domain.Generation) error {
	isOurs, err := j.store.FinishGeneration(ctx, j.campaign, j.row, next)
	if err == nil && !isOurs {
		return errNotOurs
	}
	return err
}

func (j *generation) event(ctx context.Context, name string, fields ...zap.Field) {
	obs.Event(ctx, j.log, name, append(fields, zap.String("kind", string(j.row.Kind())))...)
}
