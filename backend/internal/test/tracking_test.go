package test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/test/testkit"
)

func (p progress) sum() (n int64) {
	for _, count := range p.Counts {
		n += count
	}
	return n
}

// until reads states until one satisfies check. Every state on the way must account for everybody.
func (s *screen) until(what string, check func(state) bool) state {
	s.Helper()
	deadline := time.Now().Add(3 * testWait)
	for {
		e := s.next()
		if e.name != "state" {
			continue
		}
		got := parse(s, e.data)
		for _, c := range got.Channels {
			if c.Delivery != nil && c.Delivery.sum() != c.Delivery.Target {
				s.Fatalf("%s: %d people in the counts, target %d", c.Channel, c.Delivery.sum(), c.Delivery.Target)
			}
		}
		if check(got) {
			return got
		}
		if time.Now().After(deadline) {
			s.Fatalf("gave up waiting for %s: %+v", what, got)
		}
	}
}

func isCompleted(s state) bool { return s.Status == "completed" }

func TestTracking_ScreenFollowsALargeCampaign(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	v, id := s.trackable(people{domain.SMS: 3000, domain.Email: 5000})
	landline := testkit.Query[string](t, s.db, "SELECT phone FROM customers JOIN deliveries d ON d.customer_id = customers.id WHERE d.channel = 'sms' LIMIT 1")
	s.provider.scenario(domain.SMS, fields{"outcomes": []fields{{"address": landline, "status": "undelivered", "error_code": "30006"}}})
	s.provider.scenario(domain.Email, fields{})
	page := v.watch(id, "")
	s.work()
	unique := page.until("the channels", func(got state) bool { return got.delivery(domain.SMS).Target == 3000 }).Audience.Unique
	states, hadAwaiting, smsEndedFirst := 0, false, false
	last := page.until("the end", func(got state) bool {
		states++
		sms, email := got.delivery(domain.SMS), got.delivery(domain.Email)
		hadAwaiting = hadAwaiting || sms.Counts["awaiting"] > 0 && sms.Counts["delivered"] > 0
		if sms.Status == "completed" && email.Status == "sending" {
			smsEndedFirst = true
			if got.Status != "sending" {
				t.Errorf("the campaign is %s while a channel sends", got.Status)
			}
		}
		if got.Audience.Unique != unique {
			t.Errorf("%d different people, before %d", got.Audience.Unique, unique)
		}
		return isCompleted(got) && email.Counts["awaiting"] == 0
	})
	if states < 50 || !hadAwaiting || !smsEndedFirst {
		t.Errorf("%d states, awaiting %v, sms first %v", states, hadAwaiting, smsEndedFirst)
	}
	for _, channel := range domain.Channels {
		for status, name := range map[string]string{"delivered": "delivered", "failed": "failed", "skipped": "skipped"} {
			inDB := testkit.Query[int64](t, s.db, "SELECT count(*) FROM deliveries WHERE channel = $1 AND status = $2", channel, status)
			if shown := last.delivery(channel).Counts[name]; shown != inDB {
				t.Errorf("%s: %d %s on screen, %d in the database", channel, shown, name, inDB)
			}
		}
	}
	if again := v.watch(id, "").nextState(); toJSON(t, again) != toJSON(t, last) {
		t.Errorf("a new tab shows %+v, want %+v", again, last)
	}
}

// trackable is a launched campaign that belongs to a visitor. Its chains are started.
func (s *stack) trackable(sizes people) (*visitor, string) {
	s.Helper()
	v, id := s.visitor(), s.addCampaign(sizes)
	testkit.Exec(s, s.db, "INSERT INTO ai_calls (id, campaign_id, kind, status, runs) VALUES (uuidv7(), $1, 'content', 'succeeded', 1)", id)
	testkit.Exec(s, s.db, `UPDATE campaigns SET unique_recipient_count = 6200,
		owner_id = (SELECT owner_id FROM campaigns WHERE id = $2::uuid)
		WHERE id = $1::uuid`, id, v.startCampaign())
	s.wake()
	return v, id
}

func TestTracking_FiveTabsShareOneRead(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.pause(domain.SMS)
	_, id := s.trackable(people{domain.SMS: 5})
	store := &countingStore{DB: s.store()}
	found, err := store.Snapshot(t.Context(), campaignID(t, id))
	if err != nil {
		t.Fatal(err)
	}
	owner := found.Campaign.OwnerID()
	live := campaign.NewLive(store, s.log, campaign.DefaultLiveTimings)
	store.reads.Store(0)
	begin := time.Now()
	var tabs []*campaign.Watcher
	for range 5 {
		tab, err := live.Watch(t.Context(), owner, found.Campaign.ID())
		if err != nil {
			t.Fatal(err)
		}
		tabs = append(tabs, tab)
	}
	for n := range 3 {
		changed := time.Now()
		testkit.Exec(t, s.db, "UPDATE campaigns SET version = version + 1")
		for i, tab := range tabs {
			select {
			case <-tab.Changed():
			case <-time.After(testWait):
				t.Fatalf("tab %d missed change %d", i, n)
			}
		}
		if took := time.Since(changed); took > 2*time.Second {
			t.Errorf("a change is shown after %v", took)
		}
	}
	if reads, most := store.reads.Load(), int64(time.Since(begin)/time.Second)+2; reads > most {
		t.Errorf("%d reads for five tabs in %v", reads, time.Since(begin))
	}
	for _, tab := range tabs {
		tab.Close()
	}
	before := store.reads.Load()
	time.Sleep(1500 * time.Millisecond) // nothing to wait for: the point is that nothing happens
	if after := store.reads.Load(); after > before+1 {
		t.Errorf("%d reads while nobody watches", after-before)
	}
}

func TestTracking_ScreenLearnsThatTheDatabaseIsGone(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.pause(domain.SMS)
	v, id := s.trackable(people{domain.SMS: 5})
	proxy := testkit.NewProxy(t, s.dbURL().Host)
	proxy.Open(t)
	through := s.dbURL()
	through.Host = proxy.Addr
	v.base = "http://" + startAPI(t, through.String(), s.options) + "/api"
	page := v.watch(id, "")
	page.nextState()
	proxy.Close()
	for ended := false; !ended; {
		select {
		case _, isOpen := <-page.events:
			ended = !isOpen
		case <-time.After(testWait):
			t.Fatal("the stream stays open without a database")
		}
	}
	if response, _ := v.stream(id, ""); response.StatusCode < http.StatusInternalServerError {
		t.Errorf("a new stream answers %d", response.StatusCode)
	}
	proxy.Open(t)
	testkit.Exec(t, s.db, "UPDATE campaigns SET version = version + 1")
	testkit.Eventually(t, testWait, "the stream to come back", func() bool {
		response, cancel := v.stream(id, "")
		defer cancel()
		return response.StatusCode == http.StatusOK
	})
	if got := v.watch(id, "").nextState(); got.Version != v.campaign(id).Version {
		t.Errorf("the new stream begins with version %d", got.Version)
	}
}

func TestTracking_ClientThatDoesNotReadIsDropped(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.pause(domain.SMS)
	v, id := s.trackable(people{domain.SMS: 5})
	// Large states fill the buffers between the two ends quickly.
	testkit.Exec(t, s.db, "UPDATE campaigns SET unsupported = jsonb_build_array(repeat('x', 1000000))")
	connection, err := net.Dial("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	base, err := url.Parse(v.base)
	if err != nil {
		t.Fatal(err)
	}
	var cookies []string
	for _, c := range v.client.Jar.Cookies(base) {
		cookies = append(cookies, c.Name+"="+c.Value)
	}
	if _, err := io.WriteString(connection, "GET /api/campaigns/"+id+"/events HTTP/1.1\r\nHost: "+s.addr+
		"\r\nCookie: "+strings.Join(cookies, "; ")+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	// The stuck stream holds one of the twenty places.
	reader := v.watch(id, "")
	reader.nextState()
	for range 18 {
		page := v.watch(id, "")
		go func() {
			for range page.events { // keeps reading
			}
		}()
	}
	testkit.Eventually(t, testWait, "all places to be taken", func() bool {
		response, cancel := v.stream(id, "")
		defer cancel()
		return response.StatusCode == http.StatusTooManyRequests
	})
	begin, slowest, isFree := time.Now(), time.Duration(0), false
	for !isFree && time.Since(begin) < testWait {
		changed := time.Now()
		version := testkit.Query[int64](t, s.db, "UPDATE campaigns SET version = version + 1 RETURNING version")
		reader.until("the change", func(got state) bool { return got.Version >= version })
		slowest = max(slowest, time.Since(changed))
		response, cancel := v.stream(id, "")
		isFree = response.StatusCode == http.StatusOK
		cancel()
	}
	if !isFree || slowest > 2*time.Second {
		t.Errorf("dropped %v after %v, the slowest update of another tab took %v", isFree, time.Since(begin), slowest)
	}
}

// countingStore is the real database that counts how often a campaign is read.
type countingStore struct {
	*postgres.DB
	reads atomic.Int64
}

func (c *countingStore) Snapshot(ctx context.Context, id domain.CampaignID) (campaign.Snapshot, error) {
	c.reads.Add(1)
	return c.DB.Snapshot(ctx, id)
}
