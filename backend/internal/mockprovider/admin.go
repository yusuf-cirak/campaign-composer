package mockprovider

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strconv"
	"time"
	"uuid"
)

func (s *Server) adminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /admin/scenario", s.setScenario)
	mux.HandleFunc("DELETE /admin/scenario", s.clearScenarios)
	mux.HandleFunc("GET /admin/received", s.received)
	mux.HandleFunc("PUT /admin/plan", s.putPlan)
	mux.HandleFunc("GET /admin/plan", s.getPlan)
	mux.HandleFunc("DELETE /admin/plan", s.deletePlan)
	mux.HandleFunc("POST /admin/plan/release", s.release)
	mux.HandleFunc("GET /admin/campaign/{id}", s.campaign)
	return mux
}

// currentPlan returns the running plan, or nil.
func (s *Server) currentPlan(now time.Time) *plan {
	if p := s.plan.Load(); p != nil && p.isRunning(now) {
		return p
	}
	return nil
}

// putPlan starts a plan. One with the id of the last plan changes nothing, even when that one is over:
// a runner that restarts sends it again.
func (s *Server) putPlan(w http.ResponseWriter, r *http.Request) {
	const maxBody = 1 << 20
	var next planRequest
	err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxBody), &next, json.RejectUnknownMembers(true))
	if err == nil {
		err = next.check()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.changePlan.Lock()
	defer s.changePlan.Unlock()
	if last := s.plan.Load(); last == nil || last.id != next.ID {
		if last != nil {
			last.stop()
		}
		s.plan.Store(newPlan(s.background, next))
	}
	w.WriteHeader(http.StatusNoContent)
}

// deletePlan ends the plan. Its status stays readable.
func (s *Server) deletePlan(w http.ResponseWriter, _ *http.Request) {
	s.changePlan.Lock()
	defer s.changePlan.Unlock()
	if p := s.plan.Load(); p != nil {
		p.stop()
	}
	w.WriteHeader(http.StatusNoContent)
}

type statusAnswer struct {
	BootID          string      `json:"boot_id"`
	WaitingWebhooks int64       `json:"waiting_webhooks"`
	Plan            *planStatus `json:"plan"`
}

func (s *Server) getPlan(w http.ResponseWriter, _ *http.Request) {
	answer := statusAnswer{BootID: s.bootID, WaitingWebhooks: s.waitingWebhooks.Load()}
	if p := s.plan.Load(); p != nil {
		answer.Plan = p.status(time.Now())
	}
	writeJSON(w, http.StatusOK, answer)
}

// release lets a held request go on. 409 means that it does not wait any more.
func (s *Server) release(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Fault string `json:"fault"`
	}
	if err := json.UnmarshalRead(r.Body, &body, json.RejectUnknownMembers(true)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if p := s.plan.Load(); p == nil || !p.releaseHold(body.Fault) {
		http.Error(w, "no request waits for this fault", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// record is an accepted person without personal data.
type record struct {
	Channel     string    `json:"channel"`
	DeliveryID  string    `json:"delivery_id"`
	BatchID     string    `json:"batch_id"`
	AddressHash string    `json:"address_hash"`
	Status      string    `json:"status"`
	ErrorCode   string    `json:"error_code"`
	AcceptedAt  time.Time `json:"accepted_at"`
}

func (s *Server) campaign(w http.ResponseWriter, r *http.Request) {
	list := []record{}
	for _, name := range bothChannels {
		list = append(list, s.channels[name].records(r.PathValue("id"), s.hashAddress)...)
	}
	writeJSON(w, http.StatusOK, list)
}

// hashAddress makes equal addresses recognizable. A plain hash of a phone number could be reversed by
// trying them all, so the key is random and never leaves the process.
func (s *Server) hashAddress(address string) string {
	mac := hmac.New(sha256.New, []byte(s.hashKey))
	mac.Write([]byte(address))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *channel) records(campaign string, hash func(string) string) (list []record) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.order {
		if m.Tags["campaign_id"] != campaign {
			continue
		}
		list = append(list, record{
			Channel: c.name, DeliveryID: m.Tags["delivery_id"], BatchID: m.Tags["batch_id"],
			AddressHash: hash(m.Address), Status: m.Status, ErrorCode: m.errorCode, AcceptedAt: m.AcceptedAt,
		})
	}
	return list
}

// sendPlanned answers a request while a plan runs.
func (s *Server) sendPlanned(w http.ResponseWriter, r *http.Request, c *channel, request sendRequest, p *plan) {
	for _, old := range p.takeLate(c.name, request.To) {
		s.accept(c, old)
	}
	now := time.Now()
	came := arrival{Channel: c.name, BatchID: request.To[0].Tags["batch_id"], At: now, Count: len(request.To)}
	kind, refused := p.nextAnswer(c.name, request.To, now)
	if kind == rateLimited || (kind == "" || kind == noReply || kind == connectionLost || kind == tooLate) && !c.allow(len(request.To), now) {
		wait := c.retryAfter(now)
		came.Answer, came.RetryAt, came.IsTooFast = rateLimited, new(retryTime(wait, now)), kind != rateLimited
		came.RetryAfter = wait
		p.arrived(came)
		respond(w, scenarioResponse{Status: http.StatusTooManyRequests, RetryAfter: wait})
		return
	}
	came.Answer = cmp.Or(kind, answerAccepted)
	held := (*fault)(nil)
	if kind == "" {
		if held = p.startHold(r.Context(), c.name, came.BatchID, now); held != nil {
			came.Answer = answerHeld
		}
	}
	p.arrived(came)
	switch kind {
	case unavailable:
		respond(w, scenarioResponse{Status: http.StatusServiceUnavailable})
		return
	case serverError:
		respond(w, scenarioResponse{Status: http.StatusInternalServerError})
		return
	case unauthorized:
		respond(w, scenarioResponse{Status: http.StatusUnauthorized})
		return
	case unclearRefusal:
		respond(w, scenarioResponse{Status: http.StatusBadRequest, Body: "<html><body>Bad Request</body></html>"})
		return
	case refusedCampaign:
		refuse(w, http.StatusBadRequest, 21620, "The content is not allowed")
		return
	case refusedPeople:
		var body errorBody
		for _, i := range refused {
			body.Errors = append(body.Errors, requestError{
				Code: 21211, Message: "Invalid address", Context: fmt.Sprintf("$.to[%d].address", i),
			})
		}
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	switch kind {
	case noReply:
		s.acceptSilently(c, request)
		s.leaveWaiting(r.Context())
	case connectionLost:
		s.acceptSilently(c, request)
		panic(http.ErrAbortHandler)
	case tooLate:
		s.acceptLate(c, request, p, now)
		s.leaveWaiting(r.Context())
	}
	if held != nil {
		s.hold(w, c, request, p, held)
		return
	}
	s.accept(c, request)
	writeAccepted(w)
}

// retryTime is the moment that a Retry-After header names.
func retryTime(header string, now time.Time) time.Time {
	if at, err := http.ParseTime(header); err == nil {
		return at
	}
	seconds, _ := strconv.Atoi(header)
	return now.Add(time.Duration(seconds) * time.Second)
}

// hold keeps the caller waiting before or after the acceptance.
func (s *Server) hold(w http.ResponseWriter, c *channel, request sendRequest, p *plan, held *fault) {
	if held.Kind == holdAfter {
		s.acceptSilently(c, request)
		p.waitHold(held)
		writeAccepted(w)
		return
	}
	if p.waitHold(held) != holdReleased {
		panic(http.ErrAbortHandler) // closes the connection, nobody was accepted
	}
	s.accept(c, request)
	writeAccepted(w)
}

// acceptLate accepts the request when the same people come again, or else when the fault ends.
func (s *Server) acceptLate(c *channel, request sendRequest, p *plan, now time.Time) {
	l, end := p.keepLate(c.name, request, now)
	s.reports.Go(func() {
		select {
		case <-l.taken:
			return
		case <-time.After(time.Until(end)):
		case <-p.over.Done():
		}
		if s.background.Err() != nil {
			return
		}
		for _, old := range p.removeLate(func(other *lateRequest) bool { return other == l }) {
			s.accept(c, old)
		}
	})
}

// leaveWaiting never answers.
func (s *Server) leaveWaiting(caller context.Context) {
	select {
	case <-caller.Done():
	case <-s.background.Done():
	}
	panic(http.ErrAbortHandler) // closes the connection without an answer
}

func writeAccepted(w http.ResponseWriter) {
	writeJSON(w, http.StatusAccepted, accepted{OperationID: uuid.New().String()})
}
