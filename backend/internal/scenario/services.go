package scenario

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// service is one of the processes the runner talks to. Any of them may be dead during a run, and a
// connection to a killed container hangs, so every call has a time limit.
type service struct {
	name, base string
	client     *http.Client
}

func newService(name, base string) service {
	const patience = 5 * time.Second
	return service{name: name, base: base, client: &http.Client{Timeout: patience}}
}

// refusal is an answer with an error status.
type refusal struct {
	service string
	status  int
	code    string
}

func (e *refusal) Error() string {
	return fmt.Sprintf("%s answered %d %s", e.service, e.status, e.code)
}

// isRefused tells whether the service refused with one of these codes.
func isRefused(err error, codes ...string) bool {
	var r *refusal
	return errors.As(err, &r) && slices.Contains(codes, r.code)
}

func (s service) call(ctx context.Context, method, path string, header http.Header, body, answer any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("asking %s: %w", s.name, err)
	}
	request, err := http.NewRequestWithContext(ctx, method, s.base+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("asking %s: %w", s.name, err)
	}
	if header != nil {
		request.Header = header
	}
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("asking %s: %w", s.name, err)
	}
	defer func() { _ = response.Body.Close() }()
	const most = 16 << 20 // the provider's list of a whole campaign
	content, err := io.ReadAll(io.LimitReader(response.Body, most))
	if err != nil {
		return fmt.Errorf("asking %s: %w", s.name, err)
	}
	if response.StatusCode >= http.StatusBadRequest {
		var reason struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(content, &reason) // the gate and the provider answer with plain text
		return &refusal{service: s.name, status: response.StatusCode, code: reason.Code}
	}
	if answer == nil {
		return nil
	}
	if err := json.Unmarshal(content, answer); err != nil {
		return fmt.Errorf("reading the answer of %s: %w", s.name, err)
	}
	return nil
}

// ownerCookie is the visitor's identity at the API.
const ownerCookie = "scc_owner"

// asVisitor lets the runner act for the browser that started the run. The value is never stored or logged.
func asVisitor(owner domain.OwnerID, key string) http.Header {
	header := http.Header{}
	header.Set("Cookie", ownerCookie+"="+owner.String())
	if key != "" {
		header.Set("Idempotency-Key", key)
	}
	return header
}

type providerPlan struct {
	ID     string          `json:"id"`
	EndsAt time.Time       `json:"ends_at"`
	Faults []providerFault `json:"faults"`
}

type providerFault struct {
	ID       string    `json:"id"`
	Channel  string    `json:"channel,omitzero"`
	Kind     string    `json:"kind"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

type providerStatus struct {
	BootID          string `json:"boot_id"`
	WaitingWebhooks int    `json:"waiting_webhooks"`
	Plan            *struct {
		ID              string       `json:"id"`
		WaitingRequests int          `json:"waiting_requests"`
		Faults          []faultFacts `json:"faults"`
		Requests        []arrival    `json:"requests"`
		Questions       []question   `json:"questions"`
	} `json:"plan"`
}

// faultFacts is what a fault of the provider really did.
type faultFacts struct {
	ID            string              `json:"id"`
	Kind          string              `json:"kind"`
	StartedAt     *time.Time          `json:"started_at"`
	EndedAt       *time.Time          `json:"ended_at"`
	FirstEffectAt *time.Time          `json:"first_effect_at"`
	Effects       int                 `json:"effects"`
	People        []domain.DeliveryID `json:"people"`
	Batch         string              `json:"batch_id"` // of a held request
	Hold          string              `json:"hold"`
}

const (
	answerAccepted = "accepted"
	answerHeld     = "held"
)

// arrival is a request to send that reached the provider.
type arrival struct {
	Channel domain.Channel `json:"channel"`
	Batch   domain.BatchID `json:"batch_id"`
	At      time.Time      `json:"at"`
	Answer  string         `json:"answer"` // accepted, held or the kind of fault that answered
	RetryAt *time.Time     `json:"retry_at"`
	// RetryAfter is the header that came with it.
	RetryAfter string `json:"retry_after"`
	Count      int    `json:"count"` // of people
	// IsTooFast: the limit of a second refused it, not the plan.
	IsTooFast bool `json:"is_too_fast"`
}

// question is the application asking what became of a batch.
type question struct {
	Channel domain.Channel `json:"channel"`
	Batch   domain.BatchID `json:"batch_id"`
	At      time.Time      `json:"at"`
	Found   int            `json:"found"`
}

type gateStatus struct {
	IsDockerAvailable bool        `json:"is_docker_available"`
	Containers        []container `json:"containers"`
}

type container struct {
	Service   string     `json:"service"`
	ID        string     `json:"id"`
	IsRunning bool       `json:"is_running"`
	IsHealthy bool       `json:"is_healthy"`
	StartedAt *time.Time `json:"started_at"`
	DiedAt    *time.Time `json:"died_at"`
}
