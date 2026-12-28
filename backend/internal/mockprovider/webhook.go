package mockprovider

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"go.uber.org/zap"
)

// reportLater posts the results of one batch. Second results, such as a delivery after a deferral,
// travel in a second post.
func (s *Server) reportLater(c *channel, messages []*message, fates [][]outcome, plan webhookPlan) {
	var posts [][]event
	for i, m := range messages {
		for step, o := range fates[i] {
			if len(posts) == step {
				posts = append(posts, nil)
			}
			posts[step] = append(posts[step], s.newEvent(m, o))
		}
	}
	delay := time.Duration(plan.DelayMS) * time.Millisecond
	if !plan.Drop {
		s.waitingWebhooks.Add(int64(len(posts)))
	}
	s.reports.Go(func() {
		for step := range posts {
			if !s.sleep(delay) {
				return
			}
			for i, m := range messages {
				if step < len(fates[i]) {
					c.report(m, fates[i][step])
				}
			}
			if !plan.Shuffle && !plan.Drop {
				s.post(c, posts[step], plan.Duplicate)
			}
		}
		if plan.Shuffle && !plan.Drop {
			for step := len(posts) - 1; step >= 0; step-- {
				s.post(c, posts[step], plan.Duplicate)
			}
		}
	})
}

func (s *Server) newEvent(m *message, o outcome) event {
	e := event{EventID: uuid.New().String(), OccurredAt: time.Now().UTC(), Status: o.status, To: m.Address, Tags: m.Tags}
	if o.code != "" {
		e.ErrorCode = &o.code
	}
	return e
}

func (s *Server) post(c *channel, events []event, isTwice bool) {
	defer s.waitingWebhooks.Add(-1)
	body, err := json.Marshal(events)
	if err != nil {
		s.log.Error("encoding webhook", zap.Error(err))
		return
	}
	s.deliver(c, body)
	if isTwice {
		s.deliver(c, body)
	}
}

// deliver posts one body. Like Twilio and SendGrid, only email webhooks are tried again.
func (s *Server) deliver(c *channel, body []byte) {
	const attempts, firstWait = 6, 500 * time.Millisecond
	wait := firstWait
	for attempt := range attempts {
		if attempt > 0 {
			if !s.sleep(wait) {
				return
			}
			wait *= 2
		}
		status, err := s.postOnce(c.name, body)
		if err == nil && status < http.StatusInternalServerError {
			return
		}
		s.log.Warn("webhook was not accepted", zap.String("channel", c.name), zap.Int("status", status), zap.Error(err))
		if c.name == "sms" {
			return
		}
	}
}

func (s *Server) postOnce(channel string, body []byte) (int, error) {
	if s.isUnreachable() {
		return 0, errors.New("the provider is cut off")
	}
	ctx, cancel := context.WithTimeout(s.background, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.WebhookURL+"/"+channel, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("building webhook: %w", err)
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(timestampHeader, timestamp)
	request.Header.Set(signatureHeader, sign(s.cfg.WebhookSecret.Reveal(), timestamp, body))
	response, err := s.client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("posting webhook: %w", err)
	}
	_ = response.Body.Close()
	return response.StatusCode, nil
}

func (s *Server) sleep(d time.Duration) bool {
	select {
	case <-time.After(d):
		return s.background.Err() == nil
	case <-s.background.Done():
		return false
	}
}
