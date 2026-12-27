package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// The clock of a virtual machine may jump by seconds. A jump forward opens the next slot too early, so the
// provider refuses the request. Everybody must still get the message, and only once.
func TestClock_JumpsLoseAndRepeatNobody(t *testing.T) {
	baseURL(t)
	provider := os.Getenv("SCC_E2E_PROVIDER")
	admin := func(method, path, body string) *http.Response {
		t.Helper()
		request, err := http.NewRequest(method, provider+"/admin/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode >= http.StatusBadRequest {
			t.Fatalf("%s %s: %d", method, path, response.StatusCode)
		}
		return response
	}
	// An empty scenario ends the random errors. Only the provider's real limit refuses a request now.
	for _, channel := range []string{"sms", "email"} {
		_ = admin(http.MethodPost, "scenario", `{"channel":"`+channel+`"}`).Body.Close()
	}
	t.Cleanup(func() { _ = admin(http.MethodDelete, "scenario", "").Body.Close() })
	db, err := pgx.Connect(t.Context(), os.Getenv("SCC_E2E_DATABASE"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(t.Context()) }()
	// jump moves the stored times the other way. To the application this is a jump of the clock, and no
	// other program on the computer notices it.
	jump := func(by time.Duration) {
		t.Helper()
		if _, err := db.Exec(t.Context(), `WITH slots AS (UPDATE channel_state
				SET next_send_at = next_send_at - $1::interval, paused_until = paused_until - $1::interval)
			UPDATE river.river_job SET scheduled_at = scheduled_at - $1::interval WHERE state = 'scheduled'`, by); err != nil {
			t.Fatal(err)
		}
	}

	c := launchLarge(t)
	c.waitFor(time.Minute, "both channels to send", func(p progress) bool {
		return p.delivery("sms").Counts["delivered"] > 0 && p.delivery("email").Counts["delivered"] > 0
	})
	const size = 3 * time.Second // as measured on Docker Desktop
	refused := map[string]bool{}
	c.waitFor(30*time.Second, "a refused request on both channels", func(p progress) bool {
		for _, channel := range []string{"sms", "email"} {
			if wait := p.delivery(channel).Wait; wait != nil && wait.Reason == "rate_limited" {
				refused[channel] = true
			}
		}
		if len(refused) < 2 {
			jump(size)
		}
		return len(refused) == 2
	})
	jump(-size)
	for _, channel := range []string{"sms", "email"} {
		if c.now().waiting(channel) <= 0 {
			t.Fatalf("nobody waits by %s any more, the jumps prove nothing", channel)
		}
	}
	c.waitFor(3*time.Minute, "the end", func(p progress) bool { return p.Status == "completed" })

	response := admin(http.MethodGet, "received", "")
	defer func() { _ = response.Body.Close() }()
	var messages []struct {
		Channel string            `json:"channel"`
		Tags    map[string]string `json:"tags"`
	}
	if err := json.NewDecoder(response.Body).Decode(&messages); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(t.Context(), "SELECT id::text FROM deliveries WHERE campaign_id = $1", c.id)
	if err != nil {
		t.Fatal(err)
	}
	people, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	got, times := map[string]int64{}, map[string]int{}
	for _, id := range people {
		times[id] = 0
	}
	for _, m := range messages {
		id := m.Tags["delivery_id"]
		if _, isOurs := times[id]; !isOurs {
			continue
		}
		if got[m.Channel]++; times[id] == 1 {
			t.Errorf("%s was sent twice", id)
		}
		times[id]++
	}
	for _, channel := range []string{"sms", "email"} {
		d := c.now().delivery(channel)
		t.Logf("%s: %d people, %v", channel, d.Target, d.Counts)
		// Somebody may withdraw consent meanwhile.
		if d.Counts["delivered"] != got[channel] || d.Counts["delivered"]+d.Counts["skipped"] != d.Target {
			t.Errorf("%s: the provider accepted %d people, the campaign shows %+v", channel, got[channel], d)
		}
	}
}
