package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// Not parallel: the tracer provider belongs to the whole process.
func TestSend_SpansCarryNoAddressOfARefusal(t *testing.T) {
	spans, before := tracetest.NewSpanRecorder(), otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	defer otel.SetTracerProvider(before)
	const phone, email = "+905551112233", "biri@example.com"
	sms, _ := messages(t)
	for _, body := range []string{
		`{"errors": [{"code": 1, "message": "` + phone + `", "context": "$.to[0].address"}]}`,
		`{"errors": [{"code": "` + email + `", "message": "` + phone, "<html>" + email,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(body))
		}))
		if text := fmt.Sprintf("%+v", NewClient(server.URL, "key").Send(t.Context(), sms)); strings.Contains(text, "555") || strings.Contains(text, "@") {
			t.Errorf("the outcome carries an address: %s", text)
		}
		server.Close()
	}
	if len(spans.Ended()) == 0 {
		t.Fatal("no spans")
	}
	for _, span := range spans.Ended() {
		if text := fmt.Sprint(span.Name(), span.Attributes(), span.Events(), span.Status()); strings.Contains(text, "555111") || strings.Contains(text, "biri") {
			t.Errorf("a span carries an address: %s", text)
		}
	}
}
