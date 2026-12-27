package composer

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
)

// LLM answers one call. onText receives the answer piece by piece while it is written. The answer is
// also returned when an error says it cannot be used, because its tokens were paid.
type LLM interface {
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

type Answer struct {
	Text string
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
