package e2e

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

type progress struct {
	Status     string `json:"status"`
	Version    int64  `json:"version"`
	Generation struct {
		Status string `json:"status"`
	} `json:"generation"`
	Channels []struct {
		Channel  string `json:"channel"`
		Delivery *struct {
			Status string           `json:"status"`
			Counts map[string]int64 `json:"counts"`
		} `json:"delivery"`
	} `json:"channels"`
}

// waiting is how many people of a channel had no message yet. It is -1 before the channel starts.
func (p progress) waiting(channel string) int64 {
	for _, c := range p.Channels {
		if c.Channel == channel && c.Delivery != nil {
			return c.Delivery.Counts["pending"]
		}
	}
	return -1
}

// With the real settings and nobody helping, a crash stops a channel for two minutes at most.
func TestCrash_ChannelsGoOnWithinTwoMinutes(t *testing.T) {
	base := baseURL(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Jar: jar, Timeout: 10 * time.Second}
	id := domain.NewGenerationID().String()
	path := base + "/api/campaigns/" + id
	call := func(method, target, body string) (p progress) {
		t.Helper()
		request, err := http.NewRequest(method, target, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Idempotency-Key", id)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s %s: %d", method, target, response.StatusCode)
		}
		if err := json.NewDecoder(response.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	waitFor := func(within time.Duration, what string, check func(progress) bool) {
		t.Helper()
		for end := time.Now().Add(within); ; time.Sleep(250 * time.Millisecond) {
			p := call(http.MethodGet, path, "")
			if check(p) {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("gave up after %v waiting for %s: %+v", within, what, p)
			}
		}
	}
	const large = 3 // thousands of people by both channels, half a minute of sending
	call(http.MethodPost, base+"/api/campaigns", `{"prompt":`+example(t, base, large)+`}`)
	waitFor(time.Minute, "the draft", func(p progress) bool { return p.Status == "ready" && p.Generation.Status == "succeeded" })
	version, err := json.Marshal(call(http.MethodGet, path, "").Version)
	if err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, path+"/launch", `{"version":`+string(version)+`}`)
	full := map[string]int64{}
	waitFor(time.Minute, "both channels to send", func(p progress) bool {
		for _, channel := range []string{"sms", "email"} {
			full[channel] = max(full[channel], p.waiting(channel))
			if p.waiting(channel) < 0 || p.waiting(channel) == full[channel] {
				return false
			}
		}
		return true
	})
	killWorkers(t)
	killed, before := time.Now(), call(http.MethodGet, path, "")
	for _, channel := range []string{"sms", "email"} {
		if before.waiting(channel) == 0 {
			t.Fatalf("nobody waits by %s any more, the crash proves nothing", channel)
		}
	}
	for _, channel := range []string{"sms", "email"} {
		waitFor(2*time.Minute-time.Since(killed), channel+" to go on", func(p progress) bool {
			return p.waiting(channel) < before.waiting(channel)
		})
		t.Logf("%s went on after %v", channel, time.Since(killed).Round(time.Second))
	}
}

// killWorkers gives every worker SIGKILL and starts it again. It talks to Docker directly because the
// test image has no docker command.
func killWorkers(t *testing.T) {
	t.Helper()
	docker := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/docker.sock")
		},
	}}
	filters := `{"label":["com.docker.compose.project=` + os.Getenv("SCC_E2E_PROJECT") + `","com.docker.compose.service=worker"]}`
	response, err := docker.Get("http://docker/containers/json?filters=" + url.QueryEscape(filters))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var workers []struct{ ID string }
	if err := json.NewDecoder(response.Body).Decode(&workers); err != nil || len(workers) != 3 {
		t.Fatalf("%d workers, %v", len(workers), err)
	}
	for _, action := range []string{"kill", "start"} {
		for _, w := range workers {
			answer, err := docker.Post("http://docker/containers/"+w.ID+"/"+action, "", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			_ = answer.Body.Close()
			if answer.StatusCode != http.StatusNoContent {
				t.Fatalf("%s: %d", action, answer.StatusCode)
			}
		}
	}
}
