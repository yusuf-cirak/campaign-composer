package scenario

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"smart-campaign-composer/internal/application/composer"
)

// ServeAI is the free AI of the runs. It speaks Claude's streaming format, so the worker talks to it with
// the client of the live mode.
func (r *Runner) ServeAI(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages", r.answerAI)
	return serve(ctx, r.cfg.AIAddr, mux)
}

func (r *Runner) answerAI(w http.ResponseWriter, request *http.Request) {
	const maxBody = 1 << 20
	raw, err := io.ReadAll(http.MaxBytesReader(w, request.Body, maxBody))
	if err != nil {
		return
	}
	text, err := scenarioAnswer(string(raw))
	if err != nil {
		http.Error(w, "no answer", http.StatusInternalServerError)
		return
	}
	const pace = 40 * time.Millisecond // the screen shows the text while it grows
	_ = streamClaude(request.Context(), w, text, pace)
}

// scenarioAnswer tells the two calls of a campaign apart by the schema they ask for.
func scenarioAnswer(request string) (string, error) {
	var answer any = composer.ContentAnswer{SMSText: &composer.Scenario.SMS, Email: &composer.Scenario.Email}
	if strings.Contains(request, "is_campaign") {
		answer = composer.Scenario.Answer
	}
	raw, err := json.Marshal(answer)
	return string(raw), err
}

// streamClaude writes one finished message.
func streamClaude(ctx context.Context, w http.ResponseWriter, text string, pace time.Duration) error {
	w.Header().Set("Content-Type", "text/event-stream")
	stream := http.NewResponseController(w)
	event := func(name, data string) error {
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
			return err
		}
		return stream.Flush()
	}
	const (
		open = `{"type":"message_start","message":{"id":"msg_scenario","type":"message","role":"assistant",` +
			`"model":"scenario","content":[],"stop_reason":null,"usage":{"input_tokens":1000,"output_tokens":1}}}`
		block = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
		ended = `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":200}}`
	)
	if err := event("message_start", open); err != nil {
		return err
	}
	if err := event("content_block_start", block); err != nil {
		return err
	}
	const size = 20
	for letters := []rune(text); len(letters) > 0; {
		n := min(size, len(letters))
		piece, err := json.Marshal(string(letters[:n]))
		if err != nil {
			return err
		}
		letters = letters[n:]
		data := `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":` + string(piece) + `}}`
		if err := event("content_block_delta", data); err != nil {
			return err
		}
		if err := pause(ctx, pace); err != nil {
			return err
		}
	}
	if err := event("content_block_stop", `{"type":"content_block_stop","index":0}`); err != nil {
		return err
	}
	if err := event("message_delta", ended); err != nil {
		return err
	}
	return event("message_stop", `{"type":"message_stop"}`)
}
