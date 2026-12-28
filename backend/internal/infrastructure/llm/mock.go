// Package llm holds the two implementations of the AI: the real one and the one of test mode.
package llm

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
)

// Mock answers only the ready-made examples. It looks at the same input as the real AI, so a content
// call has to find its example through the brief.
type Mock struct {
	// Pace is the pause between two pieces, which makes the live text visible.
	Pace time.Duration
}

func (Mock) MostUSD(composer.Call) float64 { return 0 }

func (m Mock) Write(ctx context.Context, call composer.Call, onText func(string)) (composer.Answer, error) {
	answer, err := mockAnswer(call)
	if err != nil {
		return composer.Answer{}, err
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return composer.Answer{}, fmt.Errorf("writing mock answer: %w", err)
	}
	const pieceLength = 24
	for piece := range slices.Chunk([]rune(string(raw)), pieceLength) {
		onText(string(piece))
		select {
		case <-ctx.Done():
			return composer.Answer{}, ctx.Err()
		case <-time.After(m.Pace):
		}
	}
	return composer.Answer{Text: string(raw), Finish: "stop", Usage: composer.Usage{Model: "mock"}}, nil
}

func mockAnswer(call composer.Call) (any, error) {
	example, isFound := composer.Scenario, call.IsScenario
	if !isFound {
		i := slices.IndexFunc(composer.Examples, func(e composer.Example) bool {
			if call.Kind.WritesRule() {
				return e.Prompt == call.Prompt
			}
			return call.Brief != nil && e.Answer.Brief.Offer == call.Brief.Offer
		})
		if i < 0 {
			return nil, &composer.LLMError{Code: domain.AIRefused}
		}
		example = composer.Examples[i]
	}
	switch call.Kind {
	case domain.RuleGeneration:
		return example.Answer, nil
	case domain.AudienceRevision:
		return revisedAudience(example.Answer, call)
	case domain.SMSRevision:
		return composer.ContentAnswer{SMSText: &example.SMS2}, nil
	case domain.EmailRevision:
		return composer.ContentAnswer{Email: &example.Email2}, nil
	default:
		var answer composer.ContentAnswer
		if slices.Contains(call.Channels, domain.SMS) {
			answer.SMSText = &example.SMS
		}
		if slices.Contains(call.Channels, domain.Email) {
			answer.Email = &example.Email
		}
		return answer, nil
	}
}

// revisedAudience adds the condition of the instruction to the current rule, unless it is there.
func revisedAudience(answer composer.RuleAnswer, call composer.Call) (any, error) {
	i := slices.IndexFunc(composer.AudienceInstructions, func(a composer.AudienceInstruction) bool {
		return a.Text == call.Instruction
	})
	if i < 0 || call.Rule == nil {
		return nil, &composer.LLMError{Code: domain.AIRefused}
	}
	added := domain.Rule{All: []domain.Group{{Any: []domain.Condition{composer.AudienceInstructions[i].Condition}}}}
	groups := slices.Clone(call.Rule.All)
	isThere := slices.ContainsFunc(groups, func(g domain.Group) bool {
		return domain.Rule{All: []domain.Group{g}}.Describe() == added.Describe()
	})
	if !isThere {
		groups = append(groups, added.All...)
	}
	answer.Everyone, answer.Rule = false, composer.RuleGroups{All: groups}
	return answer, nil
}
