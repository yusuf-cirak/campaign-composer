package httpapi

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"
)

func call(t *testing.T, app *fiber.App, r *http.Request) (int, string) {
	t.Helper()
	response, err := app.Test(r)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func TestErrors_AlwaysHaveACodeAndNeverDetails(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	app := New(Options{Log: zap.NewNop()})
	app.Get("/api/broken", func(fiber.Ctx) error { return errors.New("secret detail") })
	app.Get("/api/panic", func(fiber.Ctx) error { panic("secret detail") })
	app.Post("/api/echo", func(c fiber.Ctx) error { return c.SendStatus(http.StatusNoContent) })

	for _, tt := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"unknown path", "GET", "/api/nothing", "", 404, "not_found"},
		{"unknown path outside api", "GET", "/nothing", "", 404, "not_found"},
		{"large body", "POST", "/api/echo", strings.Repeat("x", maxAPIBody+1), 413, "too_large"},
		{"unexpected error", "GET", "/api/broken", "", 500, "internal"},
		{"panic", "GET", "/api/panic", "", 500, "internal"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			request.Header.Set("X-Real-IP", "203.0.113.9")
			request.Header.Set("X-Forwarded-For", "203.0.113.9")
			status, raw := call(t, app, request)
			var body errorBody
			if err := json.Unmarshal([]byte(raw), &body); err != nil {
				t.Fatalf("body %q: %v", raw, err)
			}
			if status != tt.status || body.Code != tt.code {
				t.Errorf("got %d %s, want %d %s", status, raw, tt.status, tt.code)
			}
			if strings.Contains(raw, "secret") {
				t.Errorf("the response leaks the error: %s", raw)
			}
			hasTrace := body.TraceID != "" && strings.Trim(body.TraceID, "0") != ""
			if hasTrace != (tt.status == 500) {
				t.Errorf("trace_id = %q for status %d", body.TraceID, tt.status)
			}
		})
	}
	if len(spans.Ended()) == 0 {
		t.Fatal("no span was recorded")
	}
	for _, span := range spans.Ended() {
		for _, a := range span.Attributes() {
			if strings.Contains(a.Value.String(), "203.0.113.9") || a.Key == "client.address" {
				t.Errorf("span %s carries the client address in %s", span.Name(), a.Key)
			}
		}
	}
}

func TestOrigin_OnlyOwnPagesMayWrite(t *testing.T) {
	app := New(Options{Log: zap.NewNop()})
	app.Post("/api/echo", func(c fiber.Ctx) error { return c.SendStatus(http.StatusNoContent) })
	for _, tt := range []struct {
		host, origin string
		status       int
	}{
		{"localhost:8080", "http://localhost:8080", 204},
		{"127.0.0.1:8080", "http://127.0.0.1:8080", 204},
		{"localhost", "http://localhost", 204},
		{"localhost:8080", "https://evil.example", 403},
		{"localhost:8080", "http://localhost:9999", 403},
		{"localhost:8080", "null", 403},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/echo", nil)
		request.Host = tt.host
		request.Header.Set("Origin", tt.origin)
		if status, body := call(t, app, request); status != tt.status {
			t.Errorf("host %s, origin %s: %d %s, want %d", tt.host, tt.origin, status, body, tt.status)
		}
	}
}

func TestMeta_TellsTheModeAndGivesAnIdentity(t *testing.T) {
	for isLive, want := range map[bool]string{false: `"mode":"test"`, true: `"mode":"live"`} {
		response, err := New(Options{Log: zap.NewNop(), IsLiveMode: isLive}).Test(httptest.NewRequest(http.MethodGet, "/api/meta", nil))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		if !strings.Contains(string(body), want) {
			t.Errorf("got %s, want %s", body, want)
		}
		cookie := strings.ToLower(response.Header.Get("Set-Cookie"))
		if !strings.Contains(cookie, "httponly") || !strings.Contains(cookie, "samesite=strict") {
			t.Errorf("cookie is not protected: %s", cookie)
		}
	}
}
