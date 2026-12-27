// Package httpapi turns HTTP requests into use case calls.
package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	otelfiber "github.com/gofiber/contrib/v3/otel"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

const (
	maxWebhookBody = 1 << 20
	maxAPIBody     = 64 << 10
	codeKey        = "error_code"
)

// Options are the parts the routes need.
type Options struct {
	Log        *zap.Logger
	IsLiveMode bool
	Composer   *composer.Service
	Reader     *campaign.Reader
	Campaigns  *campaign.Service
	Live       *campaign.Live
	Feed       *composer.Feed
	Canceller  *delivery.Canceller
	Inbox      *delivery.Inbox
	Policy     domain.ContentPolicy
	ButtonURL  string
	// WebhookSecret is the key of the provider's signatures.
	WebhookSecret string
	// Requests per minute that may start an AI call.
	OwnerLimit, IPLimit int
}

type server struct {
	Options
}

// New builds the app. The caller listens and shuts it down.
func New(o Options) *fiber.App {
	s := &server{Options: o}
	app := fiber.New(fiber.Config{
		// Fiber reuses its buffers after the handler returns; our values outlive it.
		Immutable: true,
		BodyLimit: maxWebhookBody,
		JSONEncoder: func(v any) ([]byte, error) {
			return json.Marshal(v)
		},
		JSONDecoder: func(b []byte, v any) error {
			return json.Unmarshal(b, v, json.RejectUnknownMembers(true))
		},
		ErrorHandler: s.handleError,
	})
	app.Use(otelfiber.New(otelfiber.WithClientIP(false)), s.answerErrors, recover.New(recover.Config{
		PanicHandler: func(_ fiber.Ctx, r any) error { return fmt.Errorf("panic: %T", r) },
	}))

	api := app.Group("/api", limitBody, checkOrigin)
	api.Get("/meta", s.meta)
	s.routeCampaigns(api)
	s.routeEdits(api)
	app.Post("/webhooks/:channel", s.webhook)
	return app
}

// Listen serves until ctx ends and then waits for open requests.
func Listen(app *fiber.App, addr string) func(context.Context) error {
	return func(ctx context.Context) error {
		listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("listening on %s: %w", addr, err)
		}
		failed := make(chan error, 1)
		go func() { failed <- app.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true}) }()
		select {
		case err := <-failed:
			return fmt.Errorf("serving http: %w", err)
		case <-ctx.Done():
			const patience = 10 * time.Second
			if err := app.ShutdownWithTimeout(patience); err != nil {
				return fmt.Errorf("stopping http: %w", err)
			}
			return nil
		}
	}
}

// answerErrors turns the error into a response inside the request's span and logs the request once.
func (s *server) answerErrors(c fiber.Ctx) error {
	begin := time.Now()
	if err := c.Next(); err != nil {
		if err := s.handleError(c, err); err != nil {
			return err
		}
	}
	fields := []zap.Field{
		obs.Ctx(c.Context()), zap.String("method", c.Method()), zap.String("route", c.Route().Path),
		zap.Int("status", c.Response().StatusCode()), zap.Duration("took", time.Since(begin)),
	}
	if code, ok := c.Locals(codeKey).(string); ok {
		fields = append(fields, zap.String("code", code))
	}
	s.Log.Info("http request", fields...)
	return nil
}

var statusOf = map[domain.Kind]int{
	domain.Invalid:       fiber.StatusBadRequest,
	domain.NotFound:      fiber.StatusNotFound,
	domain.Conflict:      fiber.StatusConflict,
	domain.Unprocessable: fiber.StatusUnprocessableEntity,
	domain.TooMany:       fiber.StatusTooManyRequests,
}

// codeOf names the errors that Fiber raises on its own.
var codeOf = map[int]string{
	fiber.StatusForbidden:             "forbidden",
	fiber.StatusNotFound:              "not_found",
	fiber.StatusMethodNotAllowed:      "not_found",
	fiber.StatusRequestEntityTooLarge: "too_large",
	fiber.StatusTooManyRequests:       "rate_limited",
}

type errorBody struct {
	Code    string `json:"code"`
	TraceID string `json:"trace_id,omitzero"`
}

// handleError is the only place that maps errors to HTTP. Unknown errors never show their text.
func (s *server) handleError(c fiber.Ctx, err error) error {
	status, body := fiber.StatusInternalServerError, errorBody{Code: "internal"}
	var known *domain.Error
	var raised *fiber.Error
	switch {
	case errors.As(err, &known) && statusOf[known.Kind] != 0:
		status, body.Code = statusOf[known.Kind], known.Code
	case errors.As(err, &raised) && raised.Code < fiber.StatusInternalServerError:
		status, body.Code = raised.Code, domain.ErrInvalidRequest.Code
		if code, ok := codeOf[raised.Code]; ok {
			body.Code = code
		} else {
			status = fiber.StatusBadRequest
		}
	default:
		body.TraceID = trace.SpanContextFromContext(c.Context()).TraceID().String()
		s.Log.Error("request failed", obs.Ctx(c.Context()), zap.String("route", c.Route().Path), zap.Error(err))
	}
	c.Locals(codeKey, body.Code)
	return c.Status(status).JSON(body)
}

func limitBody(c fiber.Ctx) error {
	if len(c.Body()) > maxAPIBody {
		return fiber.ErrRequestEntityTooLarge
	}
	return c.Next()
}

// checkOrigin stops other sites from using the visitor's cookie. Browsers always send Origin with
// POST and PATCH, so a request without it does not come from a page.
func checkOrigin(c fiber.Ctx) error {
	origin := c.Get(fiber.HeaderOrigin)
	if origin == "" || c.Method() == fiber.MethodGet || c.Method() == fiber.MethodHead {
		return c.Next()
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || !strings.EqualFold(parsed.Host, string(c.Request().Host())) {
		return fiber.ErrForbidden
	}
	return c.Next()
}

const (
	ownerCookie = "scc_owner"
	cookieAge   = 365 * 24 * time.Hour
)

// owner reads the visitor's identity. It reports false when there is none.
func owner(c fiber.Ctx) (domain.OwnerID, bool) {
	var id domain.OwnerID
	if err := id.UnmarshalText([]byte(c.Cookies(ownerCookie))); err != nil {
		return domain.OwnerID{}, false
	}
	return id, true
}

// ensureOwner gives a new visitor an identity.
func ensureOwner(c fiber.Ctx) domain.OwnerID {
	if id, ok := owner(c); ok {
		return id
	}
	id := domain.NewOwnerID()
	c.Cookie(&fiber.Cookie{
		Name: ownerCookie, Value: id.String(), Path: "/", MaxAge: int(cookieAge / time.Second),
		HTTPOnly: true, SameSite: fiber.CookieSameSiteStrictMode,
	})
	return id
}

type metaExample struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type metaInstructions struct {
	Audience []string `json:"audience"`
	SMS      []string `json:"sms"`
	Email    []string `json:"email"`
}

type metaResponse struct {
	Mode         string           `json:"mode"`
	Prompts      []metaExample    `json:"example_prompts"`
	Instructions metaInstructions `json:"example_instructions"`
}

func (s *server) meta(c fiber.Ctx) error {
	ensureOwner(c)
	response := metaResponse{Mode: "test", Instructions: metaInstructions{
		SMS: composer.SMSInstructions, Email: composer.EmailInstructions,
	}}
	if s.IsLiveMode {
		response.Mode = "live"
	}
	for _, e := range composer.Examples {
		response.Prompts = append(response.Prompts, metaExample{Title: e.Title, Text: e.Prompt})
	}
	for _, a := range composer.AudienceInstructions {
		response.Instructions.Audience = append(response.Instructions.Audience, a.Text)
	}
	return c.JSON(response)
}
