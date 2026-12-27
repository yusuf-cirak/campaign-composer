package e2e

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"
)

// With the real settings and nobody helping, a crash stops a channel for two minutes at most.
func TestCrash_ChannelsGoOnWithinTwoMinutes(t *testing.T) {
	c := launchLarge(t)
	full := map[string]int64{}
	c.waitFor(time.Minute, "both channels to send", func(p progress) bool {
		for _, channel := range []string{"sms", "email"} {
			full[channel] = max(full[channel], p.waiting(channel))
			if p.waiting(channel) < 0 || p.waiting(channel) == full[channel] {
				return false
			}
		}
		return true
	})
	killWorkers(t)
	killed, before := time.Now(), c.now()
	for _, channel := range []string{"sms", "email"} {
		if before.waiting(channel) == 0 {
			t.Fatalf("nobody waits by %s any more, the crash proves nothing", channel)
		}
	}
	for _, channel := range []string{"sms", "email"} {
		c.waitFor(2*time.Minute-time.Since(killed), channel+" to go on", func(p progress) bool {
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
