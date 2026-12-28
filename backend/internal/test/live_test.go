package test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

type event struct {
	name, id, data string
}

// screen is one open live connection.
type screen struct {
	testing.TB
	events chan event
	close  context.CancelFunc
	lastID string
}

func (v *visitor) stream(id, lastID string) (*http.Response, context.CancelFunc) {
	v.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	v.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.base+"/campaigns/"+id+"/events", nil)
	if err != nil {
		v.Fatal(err)
	}
	if lastID != "" {
		request.Header.Set("Last-Event-ID", lastID)
	}
	endless := http.Client{Jar: v.client.Jar}
	response, err := endless.Do(request)
	if err != nil {
		v.Fatal(err)
	}
	return response, cancel
}

func (v *visitor) watch(id, lastID string) *screen {
	v.Helper()
	response, cancel := v.stream(id, lastID)
	if response.StatusCode != http.StatusOK {
		v.Fatalf("the stream answers %d", response.StatusCode)
	}
	s := &screen{TB: v.TB, events: make(chan event, 10_000), close: cancel}
	go func() {
		defer close(s.events)
		defer func() { _ = response.Body.Close() }()
		lines := bufio.NewScanner(response.Body)
		lines.Buffer(nil, 1<<20)
		var e event
		for lines.Scan() {
			field, value, _ := strings.Cut(lines.Text(), ": ")
			switch field {
			case "event":
				e.name = value
			case "id":
				e.id = value
			case "data":
				e.data = value
			case "":
				if e.name != "" {
					s.events <- e
				}
				e = event{}
			}
		}
	}()
	return s
}

func (s *screen) next() event {
	s.Helper()
	select {
	case e, isOpen := <-s.events:
		if !isOpen {
			s.Fatal("the stream ended")
		}
		if e.id != "" {
			s.lastID = e.id
		}
		return e
	case <-time.After(30 * time.Second):
		s.Fatal("no event came")
		return event{}
	}
}

func (s *screen) nextState() state {
	s.Helper()
	e := s.next()
	if e.name != "state" {
		s.Fatalf("got %+v, want a state", e)
	}
	return parse(s, e.data)
}

// draft is what the page keeps of the text being written.
type draft struct {
	run       int
	fields    map[string]string
	restarted bool
	replayed  int // pieces marked as written before
	resets    int
}

// follow applies the events to d, like the page does, until check is true.
func (s *screen) follow(d *draft, what string, check func(state) bool) state {
	s.Helper()
	var last state
	for {
		e := s.next()
		switch e.name {
		case "state":
			last = parse(s, e.data)
		case "draft_reset":
			var reset struct {
				Run       int
				Restarted bool
			}
			s.decode(e.data, &reset)
			*d = draft{run: reset.Run, restarted: reset.Restarted, fields: map[string]string{}, resets: d.resets + 1}
		case "draft":
			var piece struct {
				Run          int
				Field, Delta string
				Replay       bool
			}
			s.decode(e.data, &piece)
			if piece.Run != d.run {
				s.Errorf("a piece of run %d while run %d is shown", piece.Run, d.run)
			}
			d.fields[piece.Field] += piece.Delta
			if piece.Replay {
				d.replayed++
			}
		}
		if check(last) {
			return last
		}
		if last.ID != "" && last.isIdle() && last.Generation.Kind != "rule" {
			s.Fatalf("the generation ended before: %s", what)
		}
	}
}

func (s *screen) decode(data string, to any) {
	s.Helper()
	if err := json.Unmarshal([]byte(data), to, json.MatchCaseInsensitiveNames(true)); err != nil {
		s.Fatalf("%v: %s", err, data)
	}
}

// typingAI writes the texts piece by piece, when the test says so.
type typingAI struct {
	mu     sync.Mutex
	calls  int
	pieces chan string // closing it ends the answer
}

func (*typingAI) MostUSD(composer.Call) float64 { return 0 }

func (a *typingAI) Write(ctx context.Context, call composer.Call, onText func(string)) (composer.Answer, error) {
	if call.Kind.WritesRule() {
		return (&scriptedAI{}).Write(ctx, call, onText)
	}
	a.mu.Lock()
	a.calls++
	a.mu.Unlock()
	var text strings.Builder
	for {
		select {
		case piece, isOpen := <-a.pieces:
			if !isOpen {
				return composer.Answer{Text: text.String()}, nil
			}
			text.WriteString(piece)
			onText(piece)
		case <-time.After(60 * time.Millisecond):
			onText("") // lets the last piece out
		case <-ctx.Done():
			return composer.Answer{}, ctx.Err()
		}
	}
}

var typedAnswer = []string{
	`{"sms_text":"Sepetin `, `seni bekliyor: `, `magaza.example","email":{"subject":"Se`, `petin","heading":"Merhaba",`,
	`"paragraphs":["Merhaba {{first_name}}, ürünler\u011f`, ` duruyor.","İkinci 🎉"],"button_text":"Aç"}}`,
}

var typedFields = map[string]string{
	"sms.text": "Sepetin seni bekliyor: magaza.example", "email.subject": "Sepetin", "email.heading": "Merhaba",
	"email.paragraphs.0": "Merhaba {{first_name}}, ürünlerğ duruyor.", "email.paragraphs.1": "İkinci 🎉", "email.button_text": "Aç",
}

func (v *visitor) startCampaign() string {
	v.Helper()
	id := newKey()
	v.post("/campaigns", id, prompt(composer.Examples[0].Prompt), http.StatusOK)
	return id
}

func TestLive_TextArrivesWhileItIsWritten(t *testing.T) {
	t.Parallel()
	ai := &typingAI{pieces: make(chan string)}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	id := v.startCampaign()
	page := v.watch(id, "")
	if first := page.nextState(); first.ID != id {
		t.Fatalf("%+v", first)
	}
	var d draft
	written := ""
	for _, piece := range typedAnswer {
		ai.pieces <- piece
		written += piece
		if piece == typedAnswer[1] {
			got := page.follow(&d, "the first two pieces", func(state) bool { return d.fields["sms.text"] == "Sepetin seni bekliyor: " })
			if got.Generation.Status != "running" || got.Channels[0].Content != nil {
				t.Errorf("the text is not a draft: %+v", got)
			}
		}
	}
	page.follow(&d, "the whole draft", func(state) bool { return maps.Equal(d.fields, typedFields) })
	if d.replayed != 0 || d.resets != 1 || d.restarted {
		t.Errorf("a screen that saw it all got %+v", d)
	}
	close(ai.pieces)
	got := page.follow(&d, "the texts", func(s state) bool { return s.Channels != nil && s.Channels[0].Content != nil })
	if got.Generation.Status != "succeeded" || got.Channels[0].Content["text"] != typedFields["sms.text"] {
		t.Errorf("%+v", got)
	}
	// No piece of a finished generation follows its last state.
	testkit.Exec(t, s.db, "UPDATE campaigns SET version = version + 1")
	if after := page.nextState(); after.Version != got.Version+1 {
		t.Errorf("version %d, want %d", after.Version, got.Version+1)
	}
	// A tab that was closed meanwhile finds the result.
	if late := v.watch(id, page.lastID).nextState(); late.Channels[0].Content == nil {
		t.Errorf("%+v", late)
	}
	if ai.calls != 1 {
		t.Errorf("%d text calls, want 1", ai.calls)
	}
}

func TestLive_ReconnectingContinuesTheDraft(t *testing.T) {
	t.Parallel()
	ai := &typingAI{pieces: make(chan string)}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	id := v.startCampaign()
	var seen draft
	page := v.watch(id, "")
	ai.pieces <- typedAnswer[0]
	page.follow(&seen, "the first piece", func(state) bool { return seen.fields["sms.text"] == "Sepetin " })
	page.close()
	for _, piece := range typedAnswer[1:] {
		ai.pieces <- piece
	}
	whole := func(d *draft) func(state) bool {
		return func(state) bool { return maps.Equal(d.fields, typedFields) }
	}
	// The pieces are stored once a fresh screen has all of them.
	var reloaded draft
	v.watch(id, "").follow(&reloaded, "the whole draft after a reload", whole(&reloaded))
	if reloaded.resets != 1 {
		t.Errorf("%+v", reloaded)
	}
	if page = v.watch(id, page.lastID); page.nextState().Generation.Status != "running" {
		t.Error("the generation ended too early")
	}
	page.follow(&seen, "the rest", whole(&seen))
	if seen.resets != 1 || seen.replayed == 0 {
		t.Errorf("the screen did not continue: %+v", seen)
	}
	for name, lastID := range map[string]string{
		"another generation": newKey() + ".1.1-1",
		"an unknown entry":   page.lastID[:strings.LastIndex(page.lastID, ".")] + ".1-1",
		"nonsense":           "x y",
	} {
		var d draft
		v.watch(id, lastID).follow(&d, name, whole(&d))
		if d.resets != 1 || d.replayed == 0 {
			t.Errorf("%s: %+v, want the whole draft", name, d)
		}
	}
	close(ai.pieces)
	v.settled(id)
	if ai.calls != 1 {
		t.Errorf("%d text calls, want 1", ai.calls)
	}
}

func TestLive_KilledWorkerStartsTheTextAgain(t *testing.T) {
	t.Parallel()
	ai := newHeldAI(t)
	ai.partial = func(n int64, kind string) string {
		switch {
		case kind == string(domain.RuleGeneration):
			return ""
		case n == 2:
			return `{"sms_text":"Yarım`
		default:
			return `{"sms_text":"Yeni`
		}
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, noWorker: true})
	stop := s.startWorker(ai)
	v := s.visitor()
	id := v.startCampaign()
	page := v.watch(id, "")
	ai.waitForCall(t)
	ai.answer <- struct{}{}
	ai.waitForCall(t)
	var d draft
	page.follow(&d, "half a text", func(state) bool { return d.fields["sms.text"] == "Yarım" })
	stop()
	s.passTime()

	s.startWorker(ai)
	got := page.follow(&d, "the new text", func(state) bool { return d.fields["sms.text"] == "Yeni" })
	if !d.restarted || d.run != 2 || !got.Generation.Restarted {
		t.Errorf("the screen does not learn about the restart: %+v %+v", d, got.Generation)
	}
	var back draft
	v.watch(id, "").follow(&back, "the new text on a returning screen", func(state) bool { return back.fields["sms.text"] == "Yeni" })
	if !back.restarted {
		t.Errorf("%+v", back)
	}
	ai.answer <- struct{}{}
	page.follow(&d, "the texts", func(s state) bool { return s.Channels != nil && s.Channels[0].Content != nil })
	if n := ai.calls.Load(); n != 3 {
		t.Errorf("%d ai calls, want 3", n)
	}
}

func TestLive_WorksWithoutValkey(t *testing.T) {
	t.Parallel()
	proxy := testkit.NewProxy(t, testkit.ValkeyAddr(t))
	proxy.Open(t)
	ai := &typingAI{pieces: make(chan string)}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai, cache: proxy.Addr})
	v := s.visitor()
	id := v.startCampaign()
	page := v.watch(id, "")
	ai.pieces <- typedAnswer[0]
	var d draft
	page.follow(&d, "the first piece", func(state) bool { return d.fields["sms.text"] != "" })
	proxy.Close()
	for _, piece := range typedAnswer[1:] {
		ai.pieces <- piece
	}
	close(ai.pieces)
	page.follow(&d, "the texts", func(s state) bool { return s.Channels != nil && s.Channels[0].Content != nil })
	if again := v.watch(id, "").nextState(); again.Channels[1].Content == nil {
		t.Errorf("%+v", again)
	}
}

func TestLive_StreamsPerOwnerAreLimited(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Empty, noWorker: true})
	v := s.visitor()
	id := v.startCampaign()
	var pages []*screen
	for range 20 {
		page := v.watch(id, "")
		page.nextState()
		pages = append(pages, page)
	}
	if response, _ := v.stream(id, ""); response.StatusCode != http.StatusTooManyRequests {
		t.Errorf("stream 21 answers %d", response.StatusCode)
	}
	other := s.visitor()
	if response, _ := other.stream(id, ""); response.StatusCode != http.StatusNotFound {
		t.Errorf("another visitor's stream answers %d", response.StatusCode)
	}
	pages[0].close()
	testkit.Eventually(t, 10*time.Second, "a closed stream to make room", func() bool {
		response, cancel := v.stream(id, "")
		defer cancel()
		return response.StatusCode == http.StatusOK
	})
}

func TestCrash_FinishedAnswerIsRecoveredFromValkey(t *testing.T) {
	t.Parallel()
	ai := newHeldAI(t)
	s := newStack(t, stackOptions{template: testkit.Empty, noWorker: true})
	stop := s.startWorker(ai)
	v := s.visitor()
	id := v.startCampaign()
	ai.waitForCall(t)
	lock, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.Background()) }()
	if _, err := lock.Exec(t.Context(), "SELECT 1 FROM ai_calls WHERE campaign_id = $1 FOR UPDATE", id); err != nil {
		t.Fatal(err)
	}
	ai.answer <- struct{}{}
	s.waitForBlocked()
	stop()
	if err := lock.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if testkit.Query[bool](t, s.db, "SELECT raw_response IS NOT NULL FROM ai_calls") {
		t.Fatal("the answer reached Postgres, so this proves nothing")
	}
	s.passTime()
	s.startWorker(ai)
	if got := v.settled(id); got.Status != "ready" || got.Generation.Run != 1 {
		t.Errorf("%+v", got)
	}
	if n := ai.calls.Load(); n != 1 {
		t.Errorf("%d ai calls, want 1", n)
	}
}

func TestContent_FailureLeavesTheAudienceAndOneRetryOpen(t *testing.T) {
	t.Parallel()
	good := toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS, Email: &composer.Examples[0].Email})
	var isGood bool // changed only while nothing runs
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		switch {
		case call.Kind.WritesRule():
			return toJSON(t, composer.Examples[0].Answer), nil
		case isGood:
			return good, nil
		default:
			return `{"sms_text": 1}`, nil
		}
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	got := v.create(composer.Examples[0].Prompt)
	if got.Status != "ready" || got.Audience.Unique == 0 || got.Generation.Error == nil || *got.Generation.Error != "invalid_output" {
		t.Fatalf("%+v", got)
	}
	retry := "/campaigns/" + got.ID + "/generations/" + got.Generation.ID + "/retry"
	retryAll := func(run int) (opened int) {
		replies := make([]reply, 20)
		var wg sync.WaitGroup
		for i := range replies {
			wg.Go(func() { replies[i] = v.send(http.MethodPost, retry, "", map[string]int{"run": run}) })
		}
		wg.Wait()
		for _, r := range replies {
			switch {
			case r.status == http.StatusOK:
				opened++
			case r.status != http.StatusConflict:
				t.Errorf("%+v", r)
			}
		}
		return opened
	}
	if n := retryAll(1); n != 1 {
		t.Errorf("%d of 20 retries started work, want 1", n)
	}
	if got = v.settled(got.ID); got.Generation.Status != "failed" || got.Generation.Run != 2 || len(ai.kinds()) != 3 {
		t.Fatalf("after %d calls: %+v; the stored answer must not be used again", len(ai.kinds()), got.Generation)
	}
	if n := retryAll(1); n != 0 { // a click that was meant for the first failure arrives late
		t.Errorf("%d late retries started work", n)
	}
	if n := len(ai.kinds()); n != 3 {
		t.Errorf("%d ai calls, want 3", n)
	}
	isGood = true
	if n := retryAll(2); n != 1 {
		t.Errorf("%d of 20 retries started work, want 1", n)
	}
	if got = v.settled(got.ID); got.Generation.Status != "succeeded" || got.Generation.Restarted || got.Channels[0].Content == nil {
		t.Errorf("%+v", got)
	}
}

// A clock that jumps back gives a later generation an earlier time.
func TestGeneration_NewestIsShownWhenTheClockJumpsBack(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Seeded})
	v := s.visitor()
	draft := v.create(composer.Examples[0].Prompt)
	testkit.Exec(t, s.db, "UPDATE ai_calls SET created_at = created_at + interval '1 hour' WHERE campaign_id = $1", draft.ID)
	key := newKey()
	v.post("/campaigns/"+draft.ID+"/content/sms/revise", key,
		fields{"version": draft.Version, "instruction": composer.SMSInstructions[0]}, http.StatusOK)
	if got := v.settled(draft.ID).Generation; got.ID != key {
		t.Errorf("the screen shows %+v instead of the revision", got)
	}
}

func TestContent_ChannelWithoutPeopleGetsNoText(t *testing.T) {
	t.Parallel()
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		if call.Kind.WritesRule() {
			return toJSON(t, composer.Examples[0].Answer), nil
		}
		if len(call.Channels) != 1 || call.Channels[0] != domain.Email || call.Prompt != "" || call.Brief == nil {
			return "", errors.New("wrong call")
		}
		return toJSON(t, composer.ContentAnswer{Email: &composer.Examples[0].Email}), nil
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = false WHERE channel = 'sms'")
	got := s.visitor().create(composer.Examples[0].Prompt)
	if got.Channels[0].Content != nil || got.Channels[1].Content == nil || got.Generation.Error != nil {
		t.Errorf("%+v", got)
	}
}

func TestContent_BrokenTextIsKeptWithItsReasons(t *testing.T) {
	t.Parallel()
	sms, email := "Yüzde 40 indirim", composer.Examples[0].Email
	email.Subject = strings.Repeat("ş", 81)
	email.Paragraphs = []string{"Merhaba {{phone}}, bak: evil.example/sepet"}
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		if call.Kind.WritesRule() {
			return toJSON(t, composer.Examples[0].Answer), nil
		}
		return toJSON(t, composer.ContentAnswer{SMSText: &sms, Email: &email}), nil
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	got := s.visitor().create(composer.Examples[0].Prompt)
	if got.Status != "ready" || got.Generation.Status != "succeeded" || got.Channels[1].Content["subject"] != email.Subject {
		t.Fatalf("%+v", got)
	}
	shown := toJSON(t, got.Channels)
	for _, want := range []string{"discount_changed", "too_long", "unknown_variable", "link_not_allowed", domain.SMSOptOut} {
		if !strings.Contains(shown, want) {
			t.Errorf("the cards do not show %s: %s", want, shown)
		}
	}
	if len(ai.kinds()) != 2 {
		t.Errorf("%d ai calls: a broken text must not be written again", len(ai.kinds()))
	}
}
