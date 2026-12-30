// Package config reads settings from environment variables over defaults written in code.
package config

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/v2"
)

const (
	prefix   = "SCC_"
	aiKeyEnv = "AI_API_KEY"
)

// Secret prints as [redacted] everywhere. Reveal is the only way to read it.
type Secret struct{ value string }

const redacted = "[redacted]"

func NewSecret(value string) Secret            { return Secret{value: value} }
func (s Secret) Reveal() string                { return s.value }
func (s Secret) IsSet() bool                   { return s.value != "" }
func (Secret) String() string                  { return redacted }
func (Secret) GoString() string                { return redacted }
func (Secret) Format(f fmt.State, _ rune)      { _, _ = f.Write([]byte(redacted)) }
func (Secret) MarshalText() ([]byte, error)    { return []byte(redacted), nil }
func (s *Secret) UnmarshalText(b []byte) error { s.value = string(b); return nil }

// Base holds what api and worker share.
type Base struct {
	DatabaseURL  Secret `koanf:"database_url"`
	ValkeyAddr   string `koanf:"valkey_addr"`
	OTLPEndpoint string `koanf:"otlp_endpoint"`
	InternalAddr string `koanf:"internal_addr"`
	// Content rules must be the same in both processes, since both check texts.
	ButtonURL      string   `koanf:"button_url"`
	AllowedDomains []string `koanf:"allowed_domains"`
}

func baseDefaults() Base {
	return Base{
		ValkeyAddr:     "valkey:6379",
		InternalAddr:   ":9090",
		ButtonURL:      "https://magaza.example/sepet",
		AllowedDomains: []string{"magaza.example"},
	}
}

func (b Base) validate() []error {
	var problems []error
	if !b.DatabaseURL.IsSet() {
		problems = append(problems, errors.New("SCC_DATABASE_URL is required"))
	}
	if b.ValkeyAddr == "" {
		problems = append(problems, errors.New("SCC_VALKEY_ADDR is required"))
	}
	if len(b.AllowedDomains) == 0 {
		problems = append(problems, errors.New("SCC_ALLOWED_DOMAINS needs at least one domain"))
	}
	return problems
}

// API holds the settings of cmd/api.
type API struct {
	Base          `koanf:",squash"`
	HTTPAddr      string `koanf:"http_addr"`
	LiveMode      bool   `koanf:"live_mode"`
	WebhookSecret Secret `koanf:"webhook_secret"`
	// AI requests allowed per minute.
	OwnerRateLimit int `koanf:"owner_rate_limit"`
	IPRateLimit    int `koanf:"ip_rate_limit"`
}

func LoadAPI(environ []string) (API, error) {
	c := API{Base: baseDefaults(), HTTPAddr: ":8080", OwnerRateLimit: 10, IPRateLimit: 30}
	problems := load(environ, &c)
	problems = append(problems, c.validate()...)
	if !c.WebhookSecret.IsSet() {
		problems = append(problems, errors.New("SCC_WEBHOOK_SECRET is required"))
	}
	problems = append(problems, positive("SCC_OWNER_RATE_LIMIT", c.OwnerRateLimit), positive("SCC_IP_RATE_LIMIT", c.IPRateLimit))
	return c, errors.Join(problems...)
}

// Worker holds the settings of cmd/worker.
type Worker struct {
	Base           `koanf:",squash"`
	AIKey          Secret          `koanf:"AI_API_KEY"`
	AIProvider     string          `koanf:"ai_provider"` // package llm knows the choices and the defaults
	AIModel        string          `koanf:"ai_model"`
	AIDailyBudget  float64         `koanf:"ai_daily_budget_usd"`
	ProviderURL    string          `koanf:"provider_url"`
	ProviderKey    Secret          `koanf:"provider_key"`
	RetryWaits     []time.Duration `koanf:"retry_waits"`
	ConsentToggler bool            `koanf:"consent_toggler"`
	// The free AI of scenario runs. Without it their campaigns get the ready answers of test mode.
	ScenarioAIURL string `koanf:"scenario_ai_url"`
}

func LoadWorker(environ []string) (Worker, error) {
	c := Worker{
		Base:           baseDefaults(),
		AIDailyBudget:  5,
		ProviderURL:    "http://mock-provider:8090",
		RetryWaits:     []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second},
		ConsentToggler: true,
	}
	problems := load(environ, &c)
	problems = append(problems, c.validate()...)
	if !c.ProviderKey.IsSet() {
		problems = append(problems, errors.New("SCC_PROVIDER_KEY is required"))
	}
	if c.AIDailyBudget <= 0 {
		problems = append(problems, errors.New("SCC_AI_DAILY_BUDGET_USD must be positive"))
	}
	if len(c.RetryWaits) == 0 || slices.ContainsFunc(c.RetryWaits, func(d time.Duration) bool { return d <= 0 }) {
		problems = append(problems, errors.New("SCC_RETRY_WAITS needs positive durations"))
	}
	return c, errors.Join(problems...)
}

// MockProvider holds the settings of cmd/mock-provider. Rates are between 0 and 1.
type MockProvider struct {
	HTTPAddr      string        `koanf:"http_addr"`
	AdminAddr     string        `koanf:"admin_addr"`
	InternalAddr  string        `koanf:"internal_addr"`
	OTLPEndpoint  string        `koanf:"otlp_endpoint"`
	WebhookURL    string        `koanf:"webhook_url"`
	WebhookSecret Secret        `koanf:"webhook_secret"`
	ProviderKey   Secret        `koanf:"provider_key"`
	RequestErrors float64       `koanf:"request_error_rate"`
	RateLimited   float64       `koanf:"rate_limited_rate"`
	PersonErrors  float64       `koanf:"person_error_rate"`
	WebhookFaults float64       `koanf:"webhook_fault_rate"`
	WebhookDelay  time.Duration `koanf:"webhook_delay"`
	// The same seed repeats the same faults.
	RandomSeed uint64 `koanf:"random_seed"`
}

func LoadMockProvider(environ []string) (MockProvider, error) {
	c := MockProvider{
		HTTPAddr:      ":8090",
		AdminAddr:     ":8091",
		InternalAddr:  ":9090",
		WebhookURL:    "http://api:8080/webhooks",
		RequestErrors: 0.02,
		RateLimited:   0.02,
		PersonErrors:  0.08,
		WebhookFaults: 0.05,
		WebhookDelay:  5 * time.Second, // long enough to see on the screen that an accepted message is not delivered yet
	}
	problems := load(environ, &c)
	if !c.WebhookSecret.IsSet() {
		problems = append(problems, errors.New("SCC_WEBHOOK_SECRET is required"))
	}
	if !c.ProviderKey.IsSet() {
		problems = append(problems, errors.New("SCC_PROVIDER_KEY is required"))
	}
	for name, rate := range map[string]float64{
		"SCC_REQUEST_ERROR_RATE": c.RequestErrors, "SCC_RATE_LIMITED_RATE": c.RateLimited,
		"SCC_PERSON_ERROR_RATE": c.PersonErrors, "SCC_WEBHOOK_FAULT_RATE": c.WebhookFaults,
	} {
		if rate < 0 || rate > 1 {
			problems = append(problems, fmt.Errorf("%s must be between 0 and 1", name))
		}
	}
	return c, errors.Join(problems...)
}

// Gate holds the settings of cmd/gate. It exports no telemetry, because its network has no way out.
type Gate struct {
	HTTPAddr     string `koanf:"http_addr"`
	InternalAddr string `koanf:"internal_addr"`
	// Containers of other Compose projects are out of reach.
	Project string `koanf:"compose_project"`
}

func LoadGate(environ []string) (Gate, error) {
	c := Gate{HTTPAddr: ":8070", InternalAddr: ":9090"}
	problems := load(environ, &c)
	if c.Project == "" {
		problems = append(problems, errors.New("SCC_COMPOSE_PROJECT is required"))
	}
	return c, errors.Join(problems...)
}

// Runner holds the settings of cmd/runner.
type Runner struct {
	HTTPAddr     string `koanf:"http_addr"`
	AIAddr       string `koanf:"ai_addr"` // the free AI of the runs, for the worker only
	InternalAddr string `koanf:"internal_addr"`
	OTLPEndpoint string `koanf:"otlp_endpoint"`
	DatabaseURL  Secret `koanf:"database_url"`
	APIURL       string `koanf:"api_url"`
	ProviderURL  string `koanf:"provider_admin_url"`
	GateURL      string `koanf:"gate_url"`
	GrafanaURL   string `koanf:"grafana_url"`
	GrafanaPort  int    `koanf:"grafana_port"` // on the visitor's computer
	RunsDir      string `koanf:"runs_dir"`
	// SettleTime is how long after its last fault a run may take. Then the missing proof counts against it.
	SettleTime time.Duration `koanf:"settle_time"`
}

func LoadRunner(environ []string) (Runner, error) {
	c := Runner{
		HTTPAddr: ":8080", AIAddr: ":8060", InternalAddr: ":9090", APIURL: "http://api:8080",
		ProviderURL: "http://mock-provider:8091", GateURL: "http://gate:8070", GrafanaURL: "http://otel-lgtm:3000", GrafanaPort: 3300, RunsDir: "/runs",
		SettleTime: 8 * time.Minute,
	}
	problems := load(environ, &c)
	if !c.DatabaseURL.IsSet() {
		problems = append(problems, errors.New("SCC_DATABASE_URL is required"))
	}
	return c, errors.Join(problems...)
}

func positive(name string, n int) error {
	if n <= 0 {
		return fmt.Errorf("%s must be positive", name)
	}
	return nil
}

// load writes the environment over the defaults already in target and returns every problem.
func load(environ []string, target any) []error {
	k := koanf.New(".")
	provider := env.Provider(".", env.Opt{
		EnvironFunc: func() []string { return environ },
		TransformFunc: func(name, value string) (string, any) {
			switch {
			case value == "":
				return "", nil // an empty value means "not set"
			case name == aiKeyEnv:
				return aiKeyEnv, value
			case strings.HasPrefix(name, prefix):
				return strings.ToLower(strings.TrimPrefix(name, prefix)), value
			default:
				return "", nil
			}
		},
	})
	if err := k.Load(provider, nil); err != nil {
		return []error{fmt.Errorf("reading environment: %w", err)}
	}

	err := k.UnmarshalWithConf("", target, koanf.UnmarshalConf{DecoderConfig: &mapstructure.DecoderConfig{
		Result:           target,
		TagName:          "koanf",
		WeaklyTypedInput: true,
		MatchName:        func(key, field string) bool { return key == field },
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			trimmedList,
			mapstructure.StringToTimeDurationHookFunc(),
			mapstructure.TextUnmarshallerHookFunc(),
		),
	}})
	var problems []error
	if err != nil {
		problems = append(problems, fmt.Errorf("wrong setting value: %w", err))
	}
	known := settingNames(reflect.TypeOf(target).Elem())
	for _, key := range k.Keys() {
		// Only the worker reads the AI key, but it may be exported in the shell of the others.
		if key != aiKeyEnv && !slices.Contains(known, key) {
			problems = append(problems, fmt.Errorf("unknown setting %s%s", prefix, strings.ToUpper(key)))
		}
	}
	return problems
}

func settingNames(t reflect.Type) []string {
	var names []string
	for field := range t.Fields() {
		if field.Anonymous {
			names = append(names, settingNames(field.Type)...)
			continue
		}
		names = append(names, field.Tag.Get("koanf"))
	}
	return names
}

func trimmedList(from, to reflect.Type, data any) (any, error) {
	text, ok := data.(string)
	if !ok || from.Kind() != reflect.String || to.Kind() != reflect.Slice {
		return data, nil
	}
	parts := strings.Split(text, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts, nil
}
