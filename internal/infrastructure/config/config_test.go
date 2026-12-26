package config

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

var workerEnv = []string{"SCC_DATABASE_URL=postgres://x", "SCC_PROVIDER_KEY=k"}

func TestLoad_ReportsEveryProblemAtOnce(t *testing.T) {
	t.Parallel()
	_, err := LoadWorker([]string{
		"SCC_DATABASE_URL=postgres://x", "SCC_AI_DAILY_BUDGET_USD=abc", "SCC_RETRY_WAITS=1m,soon", "SCC_AI_MODELS=x",
	})
	if err == nil {
		t.Fatal("wrong settings were accepted")
	}
	for _, want := range []string{"ai_daily_budget_usd", "retry_waits", "SCC_AI_MODELS", "SCC_PROVIDER_KEY"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}

func TestLoad_EmptyValueKeepsDefault(t *testing.T) {
	t.Parallel()
	c, err := LoadWorker(append(workerEnv, "SCC_AI_DAILY_BUDGET_USD=", "SCC_RETRY_WAITS=1s, 2s", "SCC_CONSENT_TOGGLER=false"))
	if err != nil {
		t.Fatal(err)
	}
	if c.AIDailyBudget != 5 {
		t.Errorf("budget = %v, want the default 5", c.AIDailyBudget)
	}
	if len(c.RetryWaits) != 2 || c.RetryWaits[1] != 2*time.Second {
		t.Errorf("retry waits = %v", c.RetryWaits)
	}
	if c.ConsentToggler {
		t.Error("the consent toggler stayed on")
	}
}

func TestLoadAPI_RejectsWorkerSettings(t *testing.T) {
	t.Parallel()
	_, err := LoadAPI([]string{"SCC_DATABASE_URL=x", "SCC_WEBHOOK_SECRET=s", "SCC_AI_MODEL=m"})
	if err == nil || !strings.Contains(err.Error(), "SCC_AI_MODEL") {
		t.Errorf("err = %v, want unknown SCC_AI_MODEL", err)
	}
}

func TestSecret_NeverPrints(t *testing.T) {
	t.Parallel()
	const hidden = "s3cr3t-value"
	c := Worker{AIKey: NewSecret(hidden)}
	core, logs := observer.New(zapcore.DebugLevel)
	zap.New(core).Info("x", zap.Any("config", c), zap.Stringer("key", c.AIKey), zap.Any("key2", c.AIKey))
	encoder := zapcore.NewJSONEncoder(zapcore.EncoderConfig{})
	line, err := encoder.EncodeEntry(zapcore.Entry{}, logs.All()[0].Context)
	if err != nil {
		t.Fatal(err)
	}
	asJSON, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{
		"zap": line.String(), "json": string(asJSON), "%v": fmt.Sprintf("%v", c), "%+v": fmt.Sprintf("%+v", c),
		"%#v": fmt.Sprintf("%#v", c), "%s": fmt.Sprintf("%s", c.AIKey), "%x": fmt.Sprintf("%x", c.AIKey),
	} {
		if strings.Contains(out, hidden) || strings.Contains(out, fmt.Sprintf("%x", hidden)) {
			t.Errorf("%s shows the secret: %s", name, out)
		}
	}
	if c.AIKey.Reveal() != hidden {
		t.Error("Reveal lost the value")
	}
}
