package composer

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
)

// LLM answers one call. onText receives the answer piece by piece while it is written. The answer is
// also returned with an error, because its tokens may have been paid. A price nobody knows, such as that
// of a call cut off in the middle, is reported as the highest one.
type LLM interface {
	// MostUSD is the highest price a call can have. It is set aside before the call.
	MostUSD(call Call) float64
	Write(ctx context.Context, call Call, onText func(piece string)) (Answer, error)
}

// Call is everything the AI may see. It has no customer data, and content calls have no Prompt: they
// know the campaign only through the checked brief.
type Call struct {
	Kind        domain.GenerationKind
	Prompt      string
	Instruction string
	Rule        *domain.Rule
	Brief       *domain.Brief
	Channels    []domain.Channel // the texts to write
	SMS         *domain.SMSContent
	Email       *domain.EmailContent
	Correction  *Correction
}

// Correction asks for a better answer after an invalid one.
type Correction struct {
	Answer  string
	Problem string
}

// Usage is what calls have cost.
type Usage struct {
	Model        string
	InputTokens  int64
	OutputTokens int64
	CostUSD      float64
}

// Reservation is money set aside for one call on one day of the budget.
type Reservation struct {
	Day time.Time
	USD float64
}

// Spent is what a call has used, and the reservation its real price replaces.
type Spent struct {
	Usage
	Reservation
}

type Answer struct {
	Text string
	// Finish is why the AI stopped, in its own words.
	Finish string
	Usage
}

// LLMError is a call that gave no usable answer.
type LLMError struct {
	Code domain.GenerationError
	// IsTemporary marks a refusal to start, such as 429 or 503. Repeating it cannot pay twice.
	IsTemporary bool
	RetryAfter  time.Duration
}

func (e *LLMError) Error() string { return "ai call: " + string(e.Code) }
