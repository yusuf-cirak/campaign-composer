package mockprovider

import (
	"context"
	"encoding/json/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/config"
)

// running makes a fault that is active now, for so long.
func running(kind, channel string, lasts time.Duration) faultRequest {
	now := time.Now()
	return faultRequest{ID: kind + channel, Kind: kind, Channel: channel, StartsAt: now.Add(-time.Second), EndsAt: now.Add(lasts)}
}

func (f *fixture) plan(id string, lasts time.Duration, faults ...faultRequest) {
	f.t.Helper()
	response, body := f.call("PUT", "/admin/plan", planRequest{ID: id, EndsAt: time.Now().Add(lasts), Faults: faults})
	if response.StatusCode != http.StatusNoContent {
		f.t.Fatalf("plan: %d %s", response.StatusCode, body)
	}
}

func (f *fixture) state() statusAnswer {
	f.t.Helper()
	_, body := f.call("GET", "/admin/plan", nil)
	var s statusAnswer
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		f.t.Fatalf("%v: %s", err, body)
	}
	return s
}

func (f *fixture) fault(id string) faultStatus {
	f.t.Helper()
	for _, one := range f.state().Plan.Faults {
		if one.ID == id {
			return one
		}
	}
	f.t.Fatalf("no fault %s", id)
	return faultStatus{}
}

func (f *fixture) eventually(what string, is func() bool) {
	f.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("waited in vain for %s", what)
		}
	}
}

// sendAsync sends without waiting for the answer. leave cuts the connection.
func (f *fixture) sendAsync(channel string, r sendRequest) (answer <-chan int, leave context.CancelFunc) {
	f.t.Helper()
	ctx, cancel := context.WithCancel(f.t.Context())
	raw, _ := json.Marshal(r)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, f.url+"/v1/"+channel+"/messages", strings.NewReader(string(raw)))
	if err != nil {
		f.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer key")
	status := make(chan int, 1)
	go func() {
		response, err := f.client.Do(request)
		if err != nil {
			status <- 0
			return
		}
		_ = response.Body.Close()
		status <- response.StatusCode
	}()
	return status, cancel
}

func (f *fixture) accepted(campaign string) (list []record) {
	f.t.Helper()
	_, body := f.call("GET", "/admin/campaign/"+campaign, nil)
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		f.t.Fatal(err)
	}
	return list
}

func ofCampaign(n int, campaign string) sendRequest {
	r := batchOf(n, newBatch())
	for i := range r.To {
		r.To[i].Tags["campaign_id"] = campaign
	}
	return r
}

func (f *fixture) sendStatus(channel string, r sendRequest) int {
	f.t.Helper()
	response, _ := f.call("POST", "/v1/"+channel+"/messages", r)
	return response.StatusCode
}

func TestPlan_AnswersTakeTurnsAndEndByThemselves(t *testing.T) {
	t.Parallel()
	f := start(t, func(c *config.MockProvider) { c.RequestErrors, c.RateLimited = 1, 1 })
	const lasts = time.Second
	f.plan("p", 2*lasts, running(rateLimited, "sms", lasts), running(unavailable, "sms", lasts), running(serverError, "sms", lasts))
	var got []int
	for range 6 {
		got = append(got, f.sendStatus("sms", batchOf(1, newBatch())))
	}
	if want := []int{429, 503, 500, 429, 503, 500}; !slices.Equal(got, want) {
		t.Errorf("answers %v, want %v", got, want)
	}
	if got := f.sendStatus("email", batchOf(1, newBatch())); got != http.StatusAccepted {
		t.Errorf("the other channel: %d", got)
	}
	f.eventually("the faults to end", func() bool { return f.fault("rate_limitedsms").EndedAt != nil })
	if got := f.sendStatus("sms", batchOf(1, newBatch())); got != http.StatusAccepted {
		t.Errorf("after the faults: %d, random errors must stay off during a plan", got)
	}
	f.eventually("the plan to end", func() bool { return !f.state().Plan.IsRunning })
	if got := f.sendStatus("sms", batchOf(1, newBatch())); got != http.StatusTooManyRequests {
		t.Errorf("after the plan: %d, the random errors must be back", got)
	}
	var seen []string
	for _, r := range f.state().Plan.Requests {
		seen = append(seen, r.Channel+" "+r.Answer)
		if (r.Answer == rateLimited) != (r.RetryAt != nil && r.RetryAt.After(r.At)) || r.BatchID == "" {
			t.Errorf("%+v", r)
		}
	}
	round := []string{"sms rate_limited", "sms unavailable", "sms server_error"}
	if want := slices.Concat(round, round, []string{"email accepted", "sms accepted"}); !slices.Equal(seen, want) {
		t.Errorf("the plan notes %v, want %v", seen, want)
	}
	one := f.fault("rate_limitedsms")
	if one.Effects != 2 || one.FirstEffectAt == nil || one.StartedAt == nil {
		t.Errorf("%+v", one)
	}
}

func TestPlan_SamePlanAgainChangesNothing(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Minute, running(landline, "sms", time.Minute))
	f.sendStatus("sms", batchOf(4, newBatch()))
	before := f.fault("landlinesms")
	f.plan("p", time.Hour, running(unavailable, "sms", time.Minute))
	if after := f.fault("landlinesms"); after.Effects != 4 || !after.FirstEffectAt.Equal(*before.FirstEffectAt) {
		t.Errorf("%+v became %+v", before, after)
	}
	f.call("DELETE", "/admin/plan", nil)
	f.plan("p", time.Hour, running(unavailable, "sms", time.Minute))
	if s := f.state(); s.Plan.IsRunning || s.Plan.Faults[0].EndedAt == nil {
		t.Errorf("a deleted plan came back: %+v", s.Plan)
	}
	f.plan("q", time.Hour, running(unavailable, "sms", time.Minute))
	if got := f.sendStatus("sms", batchOf(1, newBatch())); got != http.StatusServiceUnavailable {
		t.Errorf("the next plan: %d", got)
	}
}

func TestPlan_RefusesWhatItCannotDo(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	good := running(unavailable, "sms", time.Minute)
	for name, change := range map[string]func(*planRequest){
		"no id":              func(p *planRequest) { p.ID = "" },
		"no end":             func(p *planRequest) { p.EndsAt = time.Time{} },
		"repeated fault":     func(p *planRequest) { p.Faults = append(p.Faults, good) },
		"unknown kind":       func(p *planRequest) { p.Faults[0].Kind = "x" },
		"wrong channel":      func(p *planRequest) { p.Faults[0].Kind = webhookShuffled },
		"cut off by channel": func(p *planRequest) { p.Faults[0].Kind = unreachable },
		"ends first":         func(p *planRequest) { p.Faults[0].EndsAt = p.Faults[0].StartsAt },
		"outlives the plan":  func(p *planRequest) { p.EndsAt = p.Faults[0].EndsAt.Add(-time.Second) },
	} {
		p := planRequest{ID: "p", EndsAt: time.Now().Add(time.Hour), Faults: []faultRequest{good}}
		change(&p)
		if response, _ := f.call("PUT", "/admin/plan", p); response.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", name, response.StatusCode)
		}
	}
	if f.state().Plan != nil {
		t.Error("a refused plan was stored")
	}
}

func TestPlan_KeepsTheLimit(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Minute)
	first, second := f.sendStatus("sms", batchOf(100, newBatch())), f.sendStatus("sms", batchOf(1, newBatch()))
	if first != http.StatusAccepted || second != http.StatusTooManyRequests {
		t.Errorf("%d, then %d", first, second)
	}
}

func TestPlan_HeldBeforeAcceptance(t *testing.T) {
	t.Parallel()
	const id = holdBefore + "sms"
	for name, tt := range map[string]struct {
		lasts    time.Duration
		act      func(f *fixture, leave func())
		hold     string
		accepted int
		answer   int
	}{
		"released": {time.Minute, func(f *fixture, _ func()) {
			if r, _ := f.call("POST", "/admin/plan/release", map[string]string{"fault": id}); r.StatusCode != http.StatusNoContent {
				f.t.Errorf("release: %d", r.StatusCode)
			}
		}, holdReleased, 2, http.StatusAccepted},
		"caller left":  {time.Minute, func(_ *fixture, leave func()) { leave() }, holdDropped, 0, 0},
		"time is over": {500 * time.Millisecond, func(*fixture, func()) {}, holdExpired, 0, 0},
		"plan deleted": {time.Minute, func(f *fixture, _ func()) { f.call("DELETE", "/admin/plan", nil) }, holdExpired, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := start(t, nil)
			f.plan("p", time.Hour, running(holdBefore, "sms", tt.lasts))
			campaign := uuid.New().String()
			request := ofCampaign(2, campaign)
			answer, leave := f.sendAsync("sms", request)
			defer leave()
			f.eventually("the request to be held", func() bool { return f.fault(id).Hold != "" })
			if got := f.fault(id).BatchID; got != request.To[0].Tags["batch_id"] || len(f.accepted(campaign)) != 0 {
				t.Errorf("batch %q is held, %d accepted", got, len(f.accepted(campaign)))
			}
			tt.act(f, leave)
			if got := <-answer; got != tt.answer {
				t.Errorf("answer %d, want %d", got, tt.answer)
			}
			f.eventually("the hold to end", func() bool { return f.fault(id).Hold == tt.hold })
			if got := len(f.accepted(campaign)); got != tt.accepted {
				t.Errorf("%d accepted, want %d", got, tt.accepted)
			}
			if r, _ := f.call("POST", "/admin/plan/release", map[string]string{"fault": id}); r.StatusCode != http.StatusConflict {
				t.Errorf("a second release: %d", r.StatusCode)
			}
			if got := len(f.accepted(campaign)); got != tt.accepted {
				t.Errorf("%d accepted after a late release, want %d", got, tt.accepted)
			}
			if f.state().Plan.WaitingRequests != 0 {
				t.Error("a request still waits")
			}
		})
	}
}

func TestPlan_HeldAfterAcceptance(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Hour, running(holdAfter, "sms", time.Minute))
	campaign := uuid.New().String()
	answer, leave := f.sendAsync("sms", ofCampaign(2, campaign))
	defer leave()
	f.eventually("the acceptance", func() bool { return len(f.accepted(campaign)) == 2 })
	select {
	case got := <-answer:
		t.Fatalf("answered with %d while held", got)
	default:
	}
	if got := f.sendStatus("sms", ofCampaign(1, campaign)); got != http.StatusAccepted {
		t.Errorf("only one request is held, the next got %d", got)
	}
	f.call("POST", "/admin/plan/release", map[string]string{"fault": holdAfter + "sms"})
	if got := <-answer; got != http.StatusAccepted {
		t.Errorf("answer %d", got)
	}
}

func TestPlan_TooLate(t *testing.T) {
	t.Parallel()
	for name, comesAgain := range map[string]bool{"same people again": true, "end of the fault": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := start(t, nil)
			lasts := time.Second
			if comesAgain {
				lasts = time.Minute
			}
			f.plan("p", time.Hour, running(tooLate, "sms", lasts))
			campaign := uuid.New().String()
			request := ofCampaign(2, campaign)
			_, leave := f.sendAsync("sms", request)
			f.eventually("the request", func() bool { return f.state().Plan.WaitingRequests == 1 })
			leave()
			if got := len(f.accepted(campaign)); got != 0 {
				t.Fatalf("%d accepted at once", got)
			}
			if comesAgain {
				_, leaveAgain := f.sendAsync("sms", request)
				defer leaveAgain()
			}
			f.eventually("the late acceptance", func() bool { return len(f.accepted(campaign)) == 2 })
			if want := map[bool]int{true: 1, false: 0}[comesAgain]; f.state().Plan.WaitingRequests != want {
				t.Errorf("%d requests wait, want %d", f.state().Plan.WaitingRequests, want)
			}
		})
	}
}

func TestPlan_PeopleHaveOneFaultEach(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Hour, running(phoneOff, "sms", time.Minute), running(landline, "sms", time.Minute), running(stopReply, "sms", time.Minute))
	campaign := uuid.New().String()
	send := func(from, to int) {
		t.Helper()
		all := ofCampaign(to, campaign)
		all.To = all.To[from:]
		f.eventually("an accepted batch", func() bool { return f.sendStatus("sms", all) == http.StatusAccepted })
	}
	codes := func() map[string]int {
		f.eventually("all results", func() bool {
			return f.state().WaitingWebhooks == 0 && !slices.ContainsFunc(f.accepted(campaign), func(r record) bool { return r.Status == sent })
		})
		count := map[string]int{}
		for _, r := range f.accepted(campaign) {
			count[r.ErrorCode]++
		}
		return count
	}
	send(0, 100)
	send(100, 200)
	if got := codes(); got["30003"] != 100 || got["30006"] != 10 || got["21610"] != 10 || got[""] != 80 {
		t.Errorf("results %v", got)
	}
	send(0, 100)
	if got := codes(); got["30003"] != 150 || got[""] != 130 {
		t.Errorf("results after the first retry %v, half of the phones must be on", got)
	}
}

func TestPlan_RefusesTenPeopleOnce(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Hour, running(refusedPeople, "email", time.Minute))
	request := batchOf(20, newBatch())
	response, body := f.call("POST", "/v1/email/messages", request)
	var refused errorBody
	if err := json.Unmarshal([]byte(body), &refused); err != nil || response.StatusCode != http.StatusBadRequest || len(refused.Errors) != 10 {
		t.Fatalf("%d %s", response.StatusCode, body)
	}
	if got := refused.Errors[9].Context; got != "$.to[9].address" {
		t.Errorf("context %q", got)
	}
	if got := f.sendStatus("email", request); got != http.StatusAccepted {
		t.Errorf("the next request: %d", got)
	}
	if got := f.fault("refused_peopleemail").People; len(got) != 10 || got[0] != request.To[0].Tags["delivery_id"] {
		t.Errorf("refused %v", got)
	}
}

func TestPlan_OtherAnswers(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]int{unauthorized: 401, unclearRefusal: 400, refusedCampaign: 400} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := start(t, nil)
			f.plan("p", time.Hour, running(kind, "sms", time.Minute))
			response, body := f.call("POST", "/v1/sms/messages", batchOf(1, newBatch()))
			if response.StatusCode != want {
				t.Errorf("%d", response.StatusCode)
			}
			if isReadable := strings.HasPrefix(body, "{"); isReadable == (kind == unclearRefusal) {
				t.Errorf("body %s", body)
			}
		})
	}
}

func TestPlan_ConnectionLostAfterTheAcceptance(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Hour, running(connectionLost, "sms", time.Minute))
	campaign := uuid.New().String()
	answer, leave := f.sendAsync("sms", ofCampaign(3, campaign))
	defer leave()
	select {
	case status := <-answer:
		if status != 0 {
			t.Errorf("answered with %d", status)
		}
	case <-time.After(5 * time.Second):
		t.Error("the provider did not hang up by itself")
	}
	if got := len(f.accepted(campaign)); got != 3 {
		t.Errorf("%d accepted, want 3", got)
	}
}

func TestPlan_WholeBatches(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.plan("p", time.Hour, running(unknownError, "sms", time.Minute), running(refusedText, "email", time.Minute))
	for channel, want := range map[string][]string{"sms": {"39999", ""}, "email": {"5.7.1", "5.7.1"}} {
		for i, code := range want {
			campaign := uuid.New().String()
			f.sendStatus(channel, ofCampaign(3, campaign))
			f.eventually("the results", func() bool {
				return !slices.ContainsFunc(f.accepted(campaign), func(r record) bool { return r.Status == sent })
			})
			for _, r := range f.accepted(campaign) {
				if r.ErrorCode != code {
					t.Errorf("%s batch %d: code %q, want %q", channel, i, r.ErrorCode, code)
				}
			}
		}
	}
}

func TestPlan_Webhooks(t *testing.T) {
	t.Parallel()
	statuses := func(hooks []hook) (list []string) {
		for _, h := range hooks {
			list = append(list, h.events[0].Status)
		}
		return list
	}
	for name, tt := range map[string]struct {
		kinds []string
		want  []string
	}{
		"usual":                  {nil, []string{delivered}},
		"twice":                  {[]string{webhookDuplicate}, []string{delivered, delivered}},
		"wrong order":            {[]string{webhookShuffled}, []string{delivered, deferred}},
		"wrong order, and twice": {[]string{webhookShuffled, webhookDuplicate}, []string{delivered, delivered, deferred, deferred}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := start(t, nil)
			var faults []faultRequest
			for _, kind := range tt.kinds {
				faults = append(faults, running(kind, "email", time.Minute))
			}
			f.plan("p", time.Hour, faults...)
			f.sendStatus("email", batchOf(1, newBatch()))
			f.eventually("the webhooks", func() bool { return f.state().WaitingWebhooks == 0 && len(f.seen()) >= len(tt.want) })
			if got := statuses(f.seen()); !slices.Equal(got, tt.want) {
				t.Errorf("%v, want %v", got, tt.want)
			}
		})
	}
	t.Run("late", func(t *testing.T) {
		t.Parallel()
		const delay = 20 * time.Millisecond
		f := start(t, func(c *config.MockProvider) { c.WebhookDelay = delay })
		f.plan("p", time.Hour, running(webhookLate, "sms", time.Minute))
		began := time.Now()
		f.sendStatus("sms", batchOf(1, newBatch()))
		if got := f.state().WaitingWebhooks; got != 1 {
			t.Errorf("%d webhooks wait", got)
		}
		if took := f.waitHooks(1)[0].at.Sub(began); took < lateFactor*delay {
			t.Errorf("came after %v", took)
		}
	})
	t.Run("never", func(t *testing.T) {
		t.Parallel()
		f := start(t, nil)
		f.plan("p", time.Hour, running(webhookLost, "sms", time.Minute))
		batch := newBatch()
		f.sendStatus("sms", batchOf(1, batch))
		f.eventually("the result in a query", func() bool {
			_, body := f.call("GET", "/v1/sms/messages?batch_id="+batch, nil)
			return strings.Contains(body, `"delivered"`)
		})
		if n := len(f.seen()); n != 0 {
			t.Errorf("%d webhooks", n)
		}
		if q := f.state().Plan.Questions; len(q) == 0 || q[0].BatchID != batch || q[0].Found != 1 {
			t.Errorf("questions %+v", q)
		}
	})
}

func TestCampaign_ShowsOnlyItsOwnPeopleWithoutPersonalData(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	campaign := uuid.New().String()
	f.sendStatus("sms", ofCampaign(2, campaign))
	f.sendStatus("sms", ofCampaign(3, uuid.New().String()))
	f.sendStatus("sms", ofCampaign(2, campaign))
	_, body := f.call("GET", "/admin/campaign/"+campaign, nil)
	for _, secret := range []string{"+90555", "Kişi", "Merhaba", "first_name"} {
		if strings.Contains(body, secret) {
			t.Errorf("the answer holds %q", secret)
		}
	}
	list := f.accepted(campaign)
	if len(list) != 4 || list[0].AddressHash != list[2].AddressHash || list[0].AddressHash == list[1].AddressHash {
		t.Errorf("%+v", list)
	}
	if got := f.accepted(uuid.New().String()); len(got) != 0 {
		t.Errorf("an unknown campaign has %d people", len(got))
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

// Nobody listens during "unreachable", so a connection fails before anything is sent.
func TestPlan_UnreachableRefusesConnections(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	cfg := config.MockProvider{
		HTTPAddr: freeAddr(t), AdminAddr: freeAddr(t), WebhookURL: "http://" + freeAddr(t),
		ProviderKey: config.NewSecret("key"), WebhookSecret: config.NewSecret("x"),
	}
	server := New(cfg, zap.NewNop())
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 2)
	go func() { ended <- server.Run(ctx) }()
	go func() { ended <- server.ServeAdmin(ctx) }()
	canConnect := func(addr string) bool {
		connection, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			return false
		}
		_ = connection.Close()
		return true
	}
	f.eventually("both ports", func() bool { return canConnect(cfg.HTTPAddr) && canConnect(cfg.AdminAddr) })
	f.url = "http://" + cfg.HTTPAddr
	if response, _ := f.call("GET", "/admin/plan", nil); response.StatusCode != http.StatusNotFound {
		t.Errorf("the public port serves /admin: %d", response.StatusCode)
	}
	campaign := uuid.New().String()
	if got := f.sendStatus("sms", ofCampaign(2, campaign)); got != http.StatusAccepted {
		t.Fatalf("%d", got)
	}

	f.client.CloseIdleConnections()
	f.url = "http://" + cfg.AdminAddr
	f.plan("p", time.Hour, running(unreachable, "", time.Second))
	f.eventually("refused connections", func() bool { return !canConnect(cfg.HTTPAddr) })
	if _, err := server.postOnce("sms", nil); err == nil || !strings.Contains(err.Error(), "cut off") {
		t.Errorf("a webhook left: %v", err)
	}
	if got := len(f.accepted(campaign)); got != 2 {
		t.Errorf("%d records are left", got)
	}
	f.eventually("the provider to be back", func() bool { return canConnect(cfg.HTTPAddr) })
	if one := f.fault(unreachable); one.EndedAt == nil || time.Now().Before(*one.EndedAt) {
		t.Errorf("back too early: %+v", one)
	}
	stop()
	for range 2 {
		if err := <-ended; err != nil {
			t.Error(err)
		}
	}
}
