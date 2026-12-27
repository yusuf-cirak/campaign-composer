package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/provider"
)

type countingInbox struct{ events int }

func (c *countingInbox) StoreEvents(_ context.Context, events []domain.WebhookEvent) (int, error) {
	c.events += len(events)
	return len(events), nil
}

func TestWebhook_BrokenBodiesLeaveNoAddressBehind(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	core, logs := observer.New(zap.DebugLevel)
	log, store := zap.New(core), &countingInbox{}
	app := New(Options{Log: log, WebhookSecret: "secret", Inbox: delivery.NewInbox(store, log)})
	const phone, email = "+905551112233", "biri@example.com"
	for body, want := range map[string]int{
		`[{"to":"` + phone + `","to":"` + email + `"}]`:                               400,
		`[{"to":"` + phone + `",`:                                                     400,
		`{"to":"` + email + `"}`:                                                      400,
		`[{"event_id":"` + email + `","to":"` + phone + `"}]`:                         200,
		`[{"event_id":{"` + phone + `":1},"status":"` + email + `"},"` + phone + `"]`: 200,
	} {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte("secret"))
		mac.Write([]byte(timestamp + "." + body))
		request := httptest.NewRequest(http.MethodPost, "/webhooks/sms", strings.NewReader(body))
		request.Header.Set(provider.TimestampHeader, timestamp)
		request.Header.Set(provider.SignatureHeader, hex.EncodeToString(mac.Sum(nil)))
		status, answer := call(t, app, request)
		if status != want || strings.Contains(answer, "555") || strings.Contains(answer, "@") {
			t.Errorf("%s: %d %s", body, status, answer)
		}
	}
	var seen strings.Builder
	for _, entry := range logs.All() {
		_, _ = fmt.Fprintln(&seen, entry.Message, entry.ContextMap())
	}
	for _, span := range spans.Ended() {
		_, _ = fmt.Fprintln(&seen, span.Name(), span.Attributes(), span.Events(), span.Status())
	}
	if logs.Len() == 0 || len(spans.Ended()) == 0 || store.events != 0 {
		t.Fatalf("%d logs, %d spans, %d events", logs.Len(), len(spans.Ended()), store.events)
	}
	for _, private := range []string{"555111", "biri"} {
		if strings.Contains(seen.String(), private) {
			t.Errorf("%q was logged or traced", private)
		}
	}
}
