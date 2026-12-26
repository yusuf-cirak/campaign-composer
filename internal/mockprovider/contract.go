package mockprovider

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// These types are written by hand on purpose. Sharing them with the application would hide a contract
// mistake on both sides at once (D59).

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
	Tags      map[string]string `json:"tags"`
}

type accepted struct {
	OperationID string `json:"operationId"`
}

type errorBody struct {
	Errors []requestError `json:"errors"`
}

type requestError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Context string `json:"context"`
}

type queryResponse struct {
	Messages   []messageStatus `json:"messages"`
	Pagination pagination      `json:"pagination"`
}

type messageStatus struct {
	Tags      map[string]string `json:"tags"`
	Status    string            `json:"status"`
	ErrorCode *string           `json:"error_code"`
}

type pagination struct {
	Next *string `json:"next"`
}

type event struct {
	EventID    string            `json:"event_id"`
	OccurredAt time.Time         `json:"occurred_at"`
	Status     string            `json:"status"`
	ErrorCode  *string           `json:"error_code"`
	To         string            `json:"to"`
	Tags       map[string]string `json:"tags"`
}

const (
	timestampHeader = "X-Provider-Timestamp"
	signatureHeader = "X-Provider-Signature"
)

func sign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// scenario replaces the random behavior of one channel.
type scenario struct {
	Channel   string             `json:"channel"`
	Responses []scenarioResponse `json:"responses,omitzero"`
	Outcomes  []scenarioOutcome  `json:"outcomes,omitzero"`
	Queries   struct {
		MaxPageSize int                `json:"max_page_size,omitzero"`
		Responses   []scenarioResponse `json:"responses,omitzero"`
	} `json:"queries,omitzero"`
	Webhooks webhookPlan `json:"webhooks,omitzero"`
}

// scenarioResponse answers one request. 202 and 200 mean normal behavior.
type scenarioResponse struct {
	Status     int    `json:"status"`
	RetryAfter string `json:"retry_after,omitzero"`
	Body       string `json:"body,omitzero"`
	// NoReply accepts the request and leaves the caller waiting.
	NoReply bool `json:"no_reply,omitzero"`
}

type scenarioOutcome struct {
	Address   string `json:"address,omitzero"` // empty means everybody
	Status    string `json:"status,omitzero"`  // derived from the code when empty
	ErrorCode string `json:"error_code,omitzero"`
	Times     int    `json:"times,omitzero"` // zero means always
}

type webhookPlan struct {
	DelayMS   int  `json:"delay_ms,omitzero"`
	Duplicate bool `json:"duplicate,omitzero"`
	Shuffle   bool `json:"shuffle,omitzero"`
	Drop      bool `json:"drop,omitzero"`
}

// received is one message as the person would see it, for tests.
type received struct {
	Channel    string            `json:"channel"`
	Address    string            `json:"address"`
	Subject    string            `json:"subject,omitzero"`
	Text       string            `json:"text"`
	Tags       map[string]string `json:"tags"`
	Status     string            `json:"status"`
	AcceptedAt time.Time         `json:"accepted_at"`
}
