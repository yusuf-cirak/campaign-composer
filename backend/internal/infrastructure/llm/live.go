package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	bifrost "github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// model says where a model is served and what it costs in dollars per million tokens. Prices are those
// for prompts below 100,000 tokens, which ours never reach.
type model struct {
	provider      schemas.ModelProvider
	input, output float64
}

// models is the list of usable models. A model without a known price would look free, so it is refused.
var models = map[string]model{
	"claude-opus-5-6":   {schemas.Anthropic, 4, 20},
	"claude-sonnet-5-6": {schemas.Anthropic, 2, 10},
	"claude-haiku-5-5":  {schemas.Anthropic, 0.10, 0.50},

	// The same models with a key of OpenRouter, under the names it gives them.
	"anthropic/claude-opus-5.6":   {schemas.OpenRouter, 4, 20},
	"anthropic/claude-sonnet-5.6": {schemas.OpenRouter, 2, 10},
	"anthropic/claude-haiku-5.5":  {schemas.OpenRouter, 0.10, 0.50},
	// Free, for trying the live mode without credit. Slow, and OpenRouter limits its requests per day.
	"nvidia/nemotron-3.5-super-vl:free": {schemas.OpenRouter, 0, 0},
}

const (
	// maxOutputTokens includes the thinking, which is billed as output. Answers need about 1,000.
	maxOutputTokens = 8000
	effort          = "medium"
	// schemaOverhead covers what the provider adds to our text to describe the output format.
	schemaOverhead = 3000
	concurrency    = 10
	perMillion     = 1e6
)

// LiveOptions configure the real AI.
type LiveOptions struct {
	Key    string
	Model  string
	Policy domain.ContentPolicy
	// BaseURL replaces the provider's address in tests.
	BaseURL string
	Log     *zap.Logger
}

// Live calls the real AI through Bifrost. Bifrost's own retries are off: the use case decides about them.
type Live struct {
	client *bifrost.Bifrost
	name   string
	model  model
	policy domain.ContentPolicy
	log    *zap.Logger
}

// CheckModel refuses a model whose price is unknown.
func CheckModel(name string) error {
	if _, ok := models[name]; !ok {
		return fmt.Errorf("the price of ai model %q is unknown", name)
	}
	return nil
}

// NewLive fails for a model whose price is unknown.
func NewLive(ctx context.Context, o LiveOptions) (*Live, error) {
	if err := CheckModel(o.Model); err != nil {
		return nil, err
	}
	m := models[o.Model]
	client, err := bifrost.Init(ctx, schemas.BifrostConfig{
		Account: account{key: o.Key, baseURL: o.BaseURL, provider: m.provider}, Logger: silent{}, InitialPoolSize: concurrency,
	})
	if err != nil {
		return nil, fmt.Errorf("starting the ai client: %w", err)
	}
	return &Live{client: client, name: o.Model, model: m, policy: o.Policy, log: o.Log}, nil
}

func (l *Live) Close() { l.client.Shutdown() }

func (l *Live) cost(inputTokens, outputTokens int) float64 {
	return (float64(inputTokens)*l.model.input + float64(outputTokens)*l.model.output) / perMillion
}

// MostUSD assumes one token per byte, which no tokenizer exceeds, and the longest allowed answer.
func (l *Live) MostUSD(call composer.Call) float64 {
	p := l.prompt(call)
	return l.cost(len(p.system)+len(p.user)+len(p.schema)+schemaOverhead, maxOutputTokens)
}

func (l *Live) Write(ctx context.Context, call composer.Call, onText func(string)) (composer.Answer, error) {
	callCtx, cancel := schemas.NewBifrostContextWithCancel(ctx)
	defer cancel()
	stream, failure := l.client.ChatCompletionStreamRequest(callCtx, l.request(l.prompt(call)))
	if failure != nil {
		return l.refused(ctx, failure, l.MostUSD(call))
	}
	defer func() {
		cancel()
		for range stream { // the sender must never wait for a reader that has left
		}
	}()

	// Until the final usage arrives, the call may have cost anything up to the most.
	answer := composer.Answer{Usage: composer.Usage{Model: l.name, CostUSD: l.MostUSD(call)}}
	var text strings.Builder
	var finish string
	for chunk := range stream {
		if chunk.BifrostError != nil {
			l.logFailure(ctx, chunk.BifrostError)
			return answer, &composer.LLMError{Code: domain.AIUnavailable}
		}
		response := chunk.BifrostChatResponse
		if response == nil {
			continue
		}
		for _, choice := range response.Choices {
			if choice.ChatStreamResponseChoice != nil && choice.Delta != nil && choice.Delta.Content != nil {
				text.WriteString(*choice.Delta.Content)
				onText(*choice.Delta.Content)
			}
			if choice.FinishReason != nil {
				finish = *choice.FinishReason
			}
		}
		if u := response.Usage; u != nil && finish != "" {
			answer.InputTokens, answer.OutputTokens = int64(u.PromptTokens), int64(u.CompletionTokens)
			answer.CostUSD = l.cost(u.PromptTokens, u.CompletionTokens)
		}
	}
	answer.Finish = finish
	if err := ctx.Err(); err != nil {
		return answer, err
	}
	if code := finishError(finish); code != "" {
		l.log.Warn("ai answer not usable", obs.Ctx(ctx), zap.String("finish_reason", finish))
		return answer, &composer.LLMError{Code: code}
	}
	answer.Text = text.String()
	return answer, nil
}

func finishError(reason string) domain.GenerationError {
	switch reason {
	case string(schemas.BifrostFinishReasonStop):
		return ""
	case string(schemas.BifrostFinishReasonLength), "model_context_window_exceeded":
		return domain.AITruncated
	case "refusal", "content_filter":
		return domain.AIRefused
	case "": // the connection broke before the end
		return domain.AIUnavailable
	default: // such as schema_enforcement_failed
		return domain.AIInvalidOutput
	}
}

// refused handles a call that ended before any text. Only an answer with an error status is certainly
// free; after a timeout or a lost connection the provider may still have worked.
func (l *Live) refused(ctx context.Context, failure *schemas.BifrostError, most float64) (composer.Answer, error) {
	if err := ctx.Err(); err != nil {
		return composer.Answer{Usage: composer.Usage{Model: l.name, CostUSD: most}}, err
	}
	l.logFailure(ctx, failure)
	result := &composer.LLMError{Code: domain.AIUnavailable}
	if !hasAnswered(failure) {
		return composer.Answer{Usage: composer.Usage{Model: l.name, CostUSD: most}}, result
	}
	const tooMany, serverError = 429, 500
	result.IsTemporary = *failure.StatusCode == tooMany || *failure.StatusCode >= serverError
	result.RetryAfter = time.Duration(failure.ExtraFields.RetryAfter) * time.Millisecond
	return composer.Answer{Usage: composer.Usage{Model: l.name}}, result
}

// hasAnswered tells a status sent by the provider from one that Bifrost made up for a dead connection.
func hasAnswered(failure *schemas.BifrostError) bool {
	return failure.StatusCode != nil && !failure.IsBifrostError && (failure.Error == nil || failure.Error.Error == nil) &&
		errorType(failure) != schemas.RequestTimedOut
}

func errorType(failure *schemas.BifrostError) string {
	if failure.Error == nil || failure.Error.Type == nil {
		return ""
	}
	return *failure.Error.Type
}

// logFailure leaves the provider's message out, because it may repeat the prompt.
func (l *Live) logFailure(ctx context.Context, failure *schemas.BifrostError) {
	status := 0
	if failure.StatusCode != nil {
		status = *failure.StatusCode
	}
	l.log.Warn("ai call failed", obs.Ctx(ctx), zap.Int("status", status), zap.String("type", errorType(failure)))
}

func (l *Live) request(p prompt) *schemas.BifrostChatRequest {
	message := func(role schemas.ChatMessageRole, text string) schemas.ChatMessage {
		return schemas.ChatMessage{Role: role, Content: &schemas.ChatMessageContent{ContentStr: &text}}
	}
	var format any = json.RawMessage(`{"type":"json_schema","json_schema":{"name":"answer","strict":true,"schema":` + p.schema + `}}`)
	return &schemas.BifrostChatRequest{
		Provider: l.model.provider, Model: l.name,
		Input: []schemas.ChatMessage{
			message(schemas.ChatMessageRoleSystem, p.system), message(schemas.ChatMessageRoleUser, p.user),
		},
		Params: &schemas.ChatParameters{
			MaxCompletionTokens: new(maxOutputTokens), ResponseFormat: &format,
			Reasoning: &schemas.ChatReasoning{Effort: new(effort)},
		},
	}
}

// account hands Bifrost the one provider and key we use.
type account struct {
	key, baseURL string
	provider     schemas.ModelProvider
}

func (a account) GetConfiguredProviders() ([]schemas.ModelProvider, error) {
	return []schemas.ModelProvider{a.provider}, nil
}

func (a account) GetKeysForProvider(context.Context, schemas.ModelProvider) ([]schemas.Key, error) {
	return []schemas.Key{{
		ID: "default", Name: "default", Value: schemas.SecretVar{Val: a.key}, Models: schemas.WhiteList{"*"}, Weight: 1,
	}}, nil
}

func (a account) GetConfigForProvider(schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	const timeoutSeconds = 120 // longer than the use case waits
	return &schemas.ProviderConfig{
		NetworkConfig: schemas.NetworkConfig{
			BaseURL: a.baseURL, AllowPrivateNetwork: a.baseURL != "", MaxRetries: 0,
			DefaultRequestTimeoutInSeconds: timeoutSeconds, StreamIdleTimeoutInSeconds: timeoutSeconds,
		},
		ConcurrencyAndBufferSize: schemas.ConcurrencyAndBufferSize{Concurrency: concurrency, BufferSize: concurrency},
	}, nil
}

// silent drops Bifrost's own log lines: they may hold parts of the prompt.
type silent struct{}

func (silent) Debug(string, ...any)                   {}
func (silent) Info(string, ...any)                    {}
func (silent) Warn(string, ...any)                    {}
func (silent) Error(string, ...any)                   {}
func (silent) Fatal(string, ...any)                   {}
func (silent) SetLevel(schemas.LogLevel)              {}
func (silent) SetOutputType(schemas.LoggerOutputType) {}
func (silent) LogHTTPRequest(schemas.LogLevel, string) schemas.LogEventBuilder {
	return schemas.NoopLogEvent
}
