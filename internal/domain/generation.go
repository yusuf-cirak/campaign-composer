package domain

import (
	"errors"
	"fmt"
)

// GenerationKind tells what one AI generation produces.
type GenerationKind string

const (
	RuleGeneration    GenerationKind = "rule"
	ContentGeneration GenerationKind = "content"
	AudienceRevision  GenerationKind = "audience_revision"
	SMSRevision       GenerationKind = "sms_revision"
	EmailRevision     GenerationKind = "email_revision"
)

// WritesRule tells the two call shapes apart: a rule or texts.
func (k GenerationKind) WritesRule() bool { return k == RuleGeneration || k == AudienceRevision }

type GenerationStatus string

const (
	GenerationQueued    GenerationStatus = "queued"
	GenerationRunning   GenerationStatus = "running"
	GenerationSucceeded GenerationStatus = "succeeded"
	GenerationFailed    GenerationStatus = "failed"
)

// GenerationError is why a generation failed.
type GenerationError string

const (
	AIUnavailable     GenerationError = "provider_unavailable"
	AITruncated       GenerationError = "truncated"
	AIRefused         GenerationError = "refused"
	AIInvalidOutput   GenerationError = "invalid_output"
	AIBudgetExhausted GenerationError = "budget_exhausted"
	AIInterrupted     GenerationError = "interrupted"
)

// NeedsNewAnswer tells whether the stored answer itself is the problem. Such an answer must not be
// used again by a retry.
func (e GenerationError) NeedsNewAnswer() bool {
	return e == AITruncated || e == AIRefused || e == AIInvalidOutput
}

// maxRunsPerTry allows one more AI call after a crash.
const maxRunsPerTry = 2

// Generation is one row of ai_calls. Its state changes only through methods.
type Generation struct {
	id          GenerationID
	campaignID  CampaignID
	kind        GenerationKind
	instruction string
	status      GenerationStatus
	runs        int
	retryBase   int
	rawResponse *string
	isCorrected bool
	failure     GenerationError
}

// GenerationState is the stored form of a Generation.
type GenerationState struct {
	ID          GenerationID
	CampaignID  CampaignID
	Kind        GenerationKind
	Instruction string
	Status      GenerationStatus
	Runs        int
	RetryBase   int
	RawResponse *string
	IsCorrected bool // the single correction call of this try was used
	Failure     GenerationError
}

func NewGeneration(id GenerationID, campaign CampaignID, kind GenerationKind, instruction string) Generation {
	return Generation{id: id, campaignID: campaign, kind: kind, instruction: instruction, status: GenerationQueued}
}

func RestoreGeneration(s GenerationState) (Generation, error) {
	if (s.Status == GenerationFailed) != (s.Failure != "") {
		return Generation{}, fmt.Errorf("generation %s: status %s does not fit its failure", s.ID, s.Status)
	}
	if s.RetryBase > s.Runs {
		return Generation{}, fmt.Errorf("generation %s: retry base is ahead of runs", s.ID)
	}
	return Generation{
		id: s.ID, campaignID: s.CampaignID, kind: s.Kind, instruction: s.Instruction, status: s.Status,
		runs: s.Runs, retryBase: s.RetryBase, rawResponse: s.RawResponse,
		isCorrected: s.IsCorrected, failure: s.Failure,
	}, nil
}

func (g Generation) State() GenerationState {
	return GenerationState{
		ID: g.id, CampaignID: g.campaignID, Kind: g.kind, Instruction: g.instruction, Status: g.status,
		Runs: g.runs, RetryBase: g.retryBase, RawResponse: g.rawResponse,
		IsCorrected: g.isCorrected, Failure: g.failure,
	}
}

func (g Generation) ID() GenerationID         { return g.id }
func (g Generation) CampaignID() CampaignID   { return g.campaignID }
func (g Generation) Kind() GenerationKind     { return g.kind }
func (g Generation) Instruction() string      { return g.instruction }
func (g Generation) Status() GenerationStatus { return g.status }
func (g Generation) Runs() int                { return g.runs }
func (g Generation) RetryBase() int           { return g.retryBase }
func (g Generation) RawResponse() *string     { return g.rawResponse }
func (g Generation) Failure() GenerationError { return g.failure }
func (g Generation) IsActive() bool {
	return g.status == GenerationQueued || g.status == GenerationRunning
}

// WasRestarted tells the screen that writing started over after a crash.
func (g Generation) WasRestarted() bool { return g.runs-g.retryBase > 1 }

// ErrNoRunsLeft means both runs of this try were cut off.
var ErrNoRunsLeft = errors.New("domain: no ai runs left")

// StartRun claims the right to call the AI once.
func (g *Generation) StartRun() error {
	if !g.IsActive() {
		return ErrNotEditable
	}
	if g.runs-g.retryBase >= maxRunsPerTry {
		return ErrNoRunsLeft
	}
	g.runs++
	g.status = GenerationRunning
	return nil
}

// StartCorrection claims the only automatic second question about a broken rule. The claim is stored
// before the call, so a crash cannot lead to another one.
func (g *Generation) StartCorrection() bool {
	if g.isCorrected {
		return false
	}
	g.isCorrected = true
	return true
}

// SetAnswer keeps the paid answer before anybody checks it.
func (g *Generation) SetAnswer(raw string) { g.rawResponse = &raw }

func (g *Generation) Succeed() {
	g.status, g.failure = GenerationSucceeded, ""
}

func (g *Generation) Fail(reason GenerationError) {
	g.status, g.failure = GenerationFailed, reason
}

// Retry puts a failed generation back in the queue. seenRun is the run the marketer saw fail, so a
// late click cannot start a second try.
func (g *Generation) Retry(seenRun int) error {
	if g.status != GenerationFailed || g.runs != seenRun {
		return ErrStaleVersion
	}
	if g.failure.NeedsNewAnswer() || g.isCorrected {
		g.rawResponse, g.isCorrected = nil, false
	}
	g.status, g.failure, g.retryBase = GenerationQueued, "", g.runs
	return nil
}
