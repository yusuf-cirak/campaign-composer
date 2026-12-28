package llm

import (
	"context"

	"smart-campaign-composer/internal/application/composer"
)

// Router sends the calls of a scenario run to the run's own AI and all others to the usual one.
type Router struct{ Usual, Scenario composer.LLM }

func (r Router) pick(call composer.Call) composer.LLM {
	if call.IsScenario {
		return r.Scenario
	}
	return r.Usual
}

func (r Router) MostUSD(call composer.Call) float64 { return r.pick(call).MostUSD(call) }

func (r Router) Write(ctx context.Context, call composer.Call, onText func(string)) (composer.Answer, error) {
	return r.pick(call).Write(ctx, call, onText)
}
