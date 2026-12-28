package llm

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	bifrost "github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// price is in dollars per million tokens, for prompts below 100,000 tokens, which ours never exceed.
type price struct{ input, output float64 }

// provider is a service that answers with the models listed here.
type provider struct {
	name         schemas.ModelProvider
	baseURL      string
	defaultModel string
	models       map[string]price
}

// defaultProvider is used when the settings name none.
const defaultProvider = "anthropic"

// providers are the choices of SCC_AI_PROVIDER. Their models carry the names the provider gives them.
// A model without a known price would look free, so it is refused.
var providers = map[string]provider{
	defaultProvider: {
		name: schemas.Anthropic, baseURL: "https://api.anthropic.com", defaultModel: "claude-opus-5-6",
		models: map[string]price{
			"claude-opus-5-6":   {4, 20},
			"claude-sonnet-5-6": {2, 10},
			"claude-haiku-5-5":  {0.10, 0.50},
		},
	},
	"openai": {
		name: schemas.OpenAI, baseURL: "https://api.openai.com", defaultModel: "gpt-6.2-sol",
		// OpenAI may bill input as a cache write, at 1.25 times the usual price. The budget counts that much.
		models: map[string]price{
			"gpt-6.3-astra": {10, 40},
			"gpt-6.2-sol":   {2.50, 10},
			"gpt-6-luna":    {0.125, 0.50},
		},
	},
	// Speaks OpenAI's format. The address is Singapore's: only keys made there work, and only they have free tokens.
	"qwencloud": {
		name: schemas.OpenAI, baseURL: "https://ap-southeast-1.maas.qwencloudapi.com/compatible-mode", defaultModel: "qwen4-max",
		models: map[string]price{
			"qwen4-max":     {1.50, 4.50},
			"qwen3.8-max":   {2, 6},
			"qwen3.8-flash": {0.15, 0.47},
		},
	},
	"openrouter": {
		name: schemas.OpenRouter, baseURL: "https://openrouter.ai/api", defaultModel: "anthropic/claude-opus-5.6",
		models: map[string]price{
			"anthropic/claude-opus-5.6":   {4, 20},
			"anthropic/claude-sonnet-5.6": {2, 10},
			"anthropic/claude-haiku-5.5":  {0.10, 0.50},
			// Free, for trying the live mode without credit. Slow, and OpenRouter limits its requests per day.
			"nvidia/nemotron-3.5-super-vl:free": {0, 0},
		},
	},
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
	Key      string
	Provider string // empty means defaultProvider
	Model    string // empty means the provider's default
	Policy   domain.ContentPolicy
	// TestURL replaces the provider's address in tests.
	TestURL string
	Log     *zap.Logger
}

// Live calls the real AI through Bifrost. Bifrost's own retries are off: the use case decides about them.
type Live struct {
	client   *bifrost.Bifrost
	provider schemas.ModelProvider
	model    string
	price    price
	policy   domain.ContentPolicy
	log      *zap.Logger
}

// scenarioModel is what the calls of a scenario run are recorded under.
const scenarioModel = "scenario"

// NewScenario builds the client of a scenario run's own AI. It speaks Claude's format, so a run tests
// the client of the live mode, but it is free. The key is invented: the real one never leaves for there.
func NewScenario(ctx context.Context, url string, policy domain.ContentPolicy, log *zap.Logger) (*Live, error) {
	return connect(ctx, provider{name: schemas.Anthropic, baseURL: url}, scenarioModel, account{
		key: "scenario-run", provider: schemas.Anthropic, baseURL: url, isTest: true,
	}, policy, log)
}

// CheckModel refuses an unknown provider and a model whose price is unknown.
func CheckModel(providerName, model string) error {
	_, _, err := choose(providerName, model)
	return err
}

// choose fills in what the settings leave empty.
func choose(providerName, model string) (provider, string, error) {
	providerName = cmp.Or(providerName, defaultProvider)
	p, ok := providers[providerName]
	if !ok {
		return provider{}, "", fmt.Errorf("ai provider %q is unknown, use one of: %s", providerName, names(providers))
	}
	model = cmp.Or(model, p.defaultModel)
	if _, ok := p.models[model]; !ok {
		return provider{}, "", fmt.Errorf("the price of ai model %q at %s is unknown, use one of: %s",
			model, providerName, names(p.models))
	}
	return p, model, nil
}

func names[V any](m map[string]V) string {
	return strings.Join(slices.Sorted(maps.Keys(m)), ", ")
}

// NewLive fails for the settings that CheckModel refuses.
func NewLive(ctx context.Context, o LiveOptions) (*Live, error) {
	p, model, err := choose(o.Provider, o.Model)
	if err != nil {
		return nil, err
	}
	return connect(ctx, p, model, account{
		key: o.Key, provider: p.name, baseURL: cmp.Or(o.TestURL, p.baseURL), isTest: o.TestURL != "",
	}, o.Policy, o.Log)
}

func connect(
	ctx context.Context, p provider, model string, a account, policy domain.ContentPolicy, log *zap.Logger,
) (*Live, error) {
	client, err := bifrost.Init(ctx, schemas.BifrostConfig{Account: a, Logger: silent{}, InitialPoolSize: concurrency})
	if err != nil {
		return nil, fmt.Errorf("starting the ai client: %w", err)
	}
	return &Live{client: client, provider: p.name, model: model, price: p.models[model], policy: policy, log: log}, nil
}

// Model is the model in use, after the defaults.
func (l *Live) Model() string { return l.model }

func (l *Live) Close() { l.client.Shutdown() }

func (l *Live) cost(inputTokens, outputTokens int) float64 {
	return (float64(inputTokens)*l.price.input + float64(outputTokens)*l.price.output) / perMillion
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
	answer := composer.Answer{Usage: composer.Usage{Model: l.model, CostUSD: l.MostUSD(call)}}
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
		return composer.Answer{Usage: composer.Usage{Model: l.model, CostUSD: most}}, err
	}
	l.logFailure(ctx, failure)
	result := &composer.LLMError{Code: domain.AIUnavailable}
	if !hasAnswered(failure) {
		return composer.Answer{Usage: composer.Usage{Model: l.model, CostUSD: most}}, result
	}
	const tooMany, serverError = 429, 500
	result.IsTemporary = *failure.StatusCode == tooMany || *failure.StatusCode >= serverError
	result.RetryAfter = time.Duration(failure.ExtraFields.RetryAfter) * time.Millisecond
	return composer.Answer{Usage: composer.Usage{Model: l.model}}, result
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
		Provider: l.provider, Model: l.model,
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
	isTest       bool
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
			BaseURL: a.baseURL, AllowPrivateNetwork: a.isTest, MaxRetries: 0,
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
