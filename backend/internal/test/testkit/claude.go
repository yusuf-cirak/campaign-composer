package testkit

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// ClaudeReply is one answer of the fake AI provider.
type ClaudeReply struct {
	Status     int // 0 means 200 with a stream
	RetryAfter string
	Text       string
	StopReason string // "end_turn" unless set
	IsCut      bool   // the connection breaks after half of the text
	Error      string // an error event of this type follows the text
	Wait       <-chan struct{}
}

// Tokens reported by every finished fake answer.
const (
	ClaudeInput  = 1000
	ClaudeOutput = 200
)

// Claude is a local server that speaks the streaming protocol of the real one and counts requests.
type Claude struct {
	URL    string
	mu     sync.Mutex
	bodies []string
	keys   []string
}

// NewClaude answers the nth request (from 1) with reply.
func NewClaude(t testing.TB, reply func(n int, body string) ClaudeReply) *Claude {
	t.Helper()
	c := &Claude{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		c.bodies = append(c.bodies, string(raw))
		c.keys = append(c.keys, r.Header.Get("X-Api-Key"))
		n := len(c.bodies)
		c.mu.Unlock()
		reply(n, string(raw)).write(w, r)
	}))
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	c.URL = server.URL
	return c
}

// Requests returns the bodies received so far.
func (c *Claude) Requests() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.bodies...)
}

// Keys returns the keys the requests came with.
func (c *Claude) Keys() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.keys...)
}

func (a ClaudeReply) write(w http.ResponseWriter, r *http.Request) {
	if a.Wait != nil {
		select {
		case <-a.Wait:
		case <-r.Context().Done():
			return
		}
	}
	if a.Status != 0 {
		if a.RetryAfter != "" {
			w.Header().Set("Retry-After", a.RetryAfter)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.Status)
		_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":"secret provider text"}}`, "api_error")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(name, data string) {
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
		w.(http.Flusher).Flush() //nolint:forcetypeassert // the test server always can
	}
	event("message_start", fmt.Sprintf(`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant",`+
		`"model":"fake","content":[],"stop_reason":null,"usage":{"input_tokens":%d,"output_tokens":1}}}`, ClaudeInput))
	event("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
	letters := []rune(a.Text)
	if a.IsCut {
		letters = letters[:len(letters)/2]
	}
	for len(letters) > 0 {
		size := min(20, len(letters))
		piece, _ := json.Marshal(string(letters[:size]))
		letters = letters[size:]
		event("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%s}}`, piece))
	}
	if a.IsCut {
		panic(http.ErrAbortHandler)
	}
	if a.Error != "" {
		event("error", fmt.Sprintf(`{"type":"error","error":{"type":%q,"message":"secret provider text"}}`, a.Error))
		return
	}
	event("content_block_stop", `{"type":"content_block_stop","index":0}`)
	reason := strings.TrimSpace(a.StopReason)
	if reason == "" {
		reason = "end_turn"
	}
	event("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":%d}}`, reason, ClaudeOutput))
	event("message_stop", `{"type":"message_stop"}`)
}
