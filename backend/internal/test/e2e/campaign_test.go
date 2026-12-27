package e2e

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strconv"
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
		Channel  string    `json:"channel"`
		Delivery *delivery `json:"delivery"`
	} `json:"channels"`
}

type delivery struct {
	Status string           `json:"status"`
	Target int64            `json:"target"`
	Counts map[string]int64 `json:"counts"`
	Wait   *struct {
		Reason string `json:"reason"`
	} `json:"wait"`
}

// delivery is empty before the channel starts.
func (p progress) delivery(channel string) delivery {
	for _, c := range p.Channels {
		if c.Channel == channel && c.Delivery != nil {
			return *c.Delivery
		}
	}
	return delivery{}
}

// waiting is how many people of a channel had no message yet. It is -1 before the channel starts.
func (p progress) waiting(channel string) int64 {
	if d := p.delivery(channel); d.Status != "" {
		return d.Counts["pending"]
	}
	return -1
}

// campaign is one campaign of a new visitor.
type campaign struct {
	*testing.T
	client http.Client
	url    string
	id     string
}

// launchLarge starts sending to thousands of people by both channels, half a minute of work.
func launchLarge(t *testing.T) *campaign {
	t.Helper()
	const large = 3
	base := baseURL(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &campaign{
		T: t, client: http.Client{Jar: jar, Timeout: 10 * time.Second},
		url: base + "/api/campaigns", id: domain.NewGenerationID().String(),
	}
	c.call(http.MethodPost, "", `{"prompt":`+example(t, base, large)+`}`)
	c.waitFor(time.Minute, "the draft", func(p progress) bool { return p.Status == "ready" && p.Generation.Status == "succeeded" })
	c.call(http.MethodPost, "/"+c.id+"/launch", `{"version":`+strconv.FormatInt(c.now().Version, 10)+`}`)
	return c
}

func (c *campaign) now() progress { c.Helper(); return c.call(http.MethodGet, "/"+c.id, "") }

func (c *campaign) call(method, path, body string) (p progress) {
	c.Helper()
	request, err := http.NewRequest(method, c.url+path, strings.NewReader(body))
	if err != nil {
		c.Fatal(err)
	}
	request.Header.Set("Idempotency-Key", c.id)
	response, err := c.client.Do(request)
	if err != nil {
		c.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		c.Fatalf("%s %s: %d", method, path, response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&p); err != nil {
		c.Fatal(err)
	}
	return p
}

func (c *campaign) waitFor(within time.Duration, what string, check func(progress) bool) {
	c.Helper()
	for end := time.Now().Add(within); ; time.Sleep(250 * time.Millisecond) {
		p := c.now()
		if check(p) {
			return
		}
		if time.Now().After(end) {
			c.Fatalf("gave up after %v waiting for %s: %+v", within, what, p)
		}
	}
}
