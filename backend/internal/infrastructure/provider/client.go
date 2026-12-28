// Package provider speaks HTTP with the SMS and email provider.
package provider

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
)

const (
	timeout     = 10 * time.Second
	maxResponse = 1 << 20
	// longestRetryAfter keeps a senseless answer from stopping a channel for ever.
	longestRetryAfter = 24 * time.Hour
)

// Client never sends a request twice: it follows no redirect, and a fresh connection per request leaves
// net/http no reason to repeat one.
type Client struct {
	http *http.Client
	url  string
	key  string
}

func NewClient(url, key string) *Client {
	transport := &http.Transport{DisableKeepAlives: true}
	return &Client{
		url: strings.TrimRight(url, "/"), key: key,
		http: &http.Client{
			Transport:     otelhttp.NewTransport(transport),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type sendRequest struct {
	Content content     `json:"content"`
	To      []recipient `json:"to"`
}

type content struct {
	Text    string `json:"text,omitzero"`
	Subject string `json:"subject,omitzero"`
	HTML    string `json:"html,omitzero"`
}

type recipient struct {
	Address   string            `json:"address"`
	Variables map[string]string `json:"variables"`
	Tags      tags              `json:"tags"`
}

type tags struct {
	DeliveryID string `json:"delivery_id"`
	BatchID    string `json:"batch_id"`
	CampaignID string `json:"campaign_id"`
}

// encode writes m the way the provider expects it.
func encode(m delivery.Message) ([]byte, error) {
	request := sendRequest{
		Content: content{Text: m.Text, Subject: m.Subject, HTML: m.HTML}, To: make([]recipient, len(m.To)),
	}
	for i, p := range m.To {
		request.To[i] = recipient{
			Address: p.Address, Variables: p.Variables,
			Tags: tags{DeliveryID: p.Delivery.String(), BatchID: m.Batch.String(), CampaignID: m.Campaign.String()},
		}
	}
	return json.Marshal(request)
}

// Send implements delivery.Provider.
func (c *Client) Send(ctx context.Context, m delivery.Message) domain.Outcome {
	notSent := domain.Outcome{Kind: domain.NotSent}
	body, err := encode(m)
	if err != nil {
		return notSent
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var isConnected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { isConnected.Store(true) },
	})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/v1/"+string(m.Channel)+"/messages", bytes.NewReader(body))
	if err != nil {
		return notSent
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.key)
	response, err := c.http.Do(request)
	if err != nil {
		// The error may name an address, so it goes no further than its class.
		if isConnected.Load() {
			return domain.Outcome{Kind: domain.Unanswered}
		}
		return domain.Outcome{Kind: domain.Unavailable}
	}
	defer func() { _ = response.Body.Close() }()
	return classify(response, m)
}

// classify gives an answer its meaning. Whatever is not certain counts as unanswered.
func classify(r *http.Response, m delivery.Message) domain.Outcome {
	switch status := r.StatusCode; {
	case status == http.StatusAccepted:
		var accepted struct {
			OperationID string `json:"operationId"`
		}
		// An unreadable body does not undo the acceptance.
		_ = json.UnmarshalRead(io.LimitReader(r.Body, maxResponse), &accepted)
		return domain.Outcome{Kind: domain.Accepted, OperationID: accepted.OperationID}
	case status == http.StatusTooManyRequests:
		return domain.Outcome{Kind: domain.RateLimited, RetryAfter: retryAfter(r.Header.Get("Retry-After"), time.Now())}
	case status == http.StatusServiceUnavailable:
		return domain.Outcome{Kind: domain.Unavailable, RetryAfter: retryAfter(r.Header.Get("Retry-After"), time.Now())}
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		return domain.Outcome{Kind: domain.AuthFailed}
	case status == http.StatusBadRequest:
		return refusal(r.Body, m)
	case status == http.StatusRequestTimeout:
		return domain.Outcome{Kind: domain.Unanswered}
	case status >= http.StatusMultipleChoices && status < http.StatusInternalServerError:
		return domain.Outcome{Kind: domain.Misconfigured}
	default:
		return domain.Outcome{Kind: domain.Unanswered}
	}
}

// personPattern reads the position from "$.to[17].address".
var personPattern = regexp.MustCompile(`^\$\.to\[(\d+)\]`)

// refusal reads a 400. Only the provider's own error format proves that the request itself is wrong.
func refusal(body io.Reader, m delivery.Message) domain.Outcome {
	var answer struct {
		Errors []struct {
			Code    int    `json:"code"`
			Context string `json:"context"`
		} `json:"errors"`
	}
	err := json.UnmarshalRead(io.LimitReader(body, maxResponse), &answer)
	if err != nil || len(answer.Errors) == 0 {
		return domain.Outcome{Kind: domain.Misconfigured}
	}
	outcome := domain.Outcome{Kind: domain.RecipientInvalid}
	for _, e := range answer.Errors {
		if e.Code == 0 {
			return domain.Outcome{Kind: domain.Misconfigured}
		}
		match := personPattern.FindStringSubmatch(e.Context)
		if match == nil {
			outcome.Kind = domain.RequestRejected
			continue
		}
		position, err := strconv.Atoi(match[1])
		if err != nil || position >= len(m.To) {
			return domain.Outcome{Kind: domain.Misconfigured}
		}
		outcome.Refused = append(outcome.Refused, m.To[position].Delivery)
	}
	if outcome.Kind == domain.RequestRejected {
		outcome.Refused = nil
	}
	return outcome
}

// retryAfter reads seconds or an HTTP date. Anything unusable, a past date included, is zero.
func retryAfter(value string, now time.Time) time.Duration {
	wait := time.Duration(0)
	if seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32); err == nil {
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = at.Sub(now)
	}
	return min(max(wait, 0), longestRetryAfter)
}
