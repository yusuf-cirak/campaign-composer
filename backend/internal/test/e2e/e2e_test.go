// Package e2e tests the running docker compose setup over HTTP. `make test-e2e` starts it.
package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

func baseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("SCC_E2E_URL")
	if url == "" {
		t.Skip("needs docker compose, run make test-e2e")
	}
	return url
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func TestWeb_ReachesAPIAndServesPages(t *testing.T) {
	url := baseURL(t)
	if status, body := get(t, url+"/api/meta"); status != http.StatusOK || !strings.Contains(body, `"mode":"test"`) {
		t.Errorf("meta: %d %s", status, body)
	}
	if status, body := get(t, url+"/campaigns/x"); status != http.StatusOK || !strings.Contains(body, "<html") {
		t.Errorf("a reloaded campaign page: %d %s", status, body)
	}
	for _, path := range []string{"/webhooks", "/admin/scenario", "/metrics", "/livez"} {
		if status, _ := get(t, url+path); status != http.StatusNotFound {
			t.Errorf("%s is reachable from outside: %d", path, status)
		}
	}
}

// The stream has to pass nginx at once and stay open between two pings.
func TestWeb_LiveStreamPassesThroughNginx(t *testing.T) {
	url := baseURL(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Jar: jar, Timeout: time.Minute}
	id := domain.NewGenerationID().String()
	request, err := http.NewRequest(http.MethodPost, url+"/api/campaigns", strings.NewReader(`{"prompt":`+firstExample(t, url)+`}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Idempotency-Key", id)
	created, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = created.Body.Close()
	if created.StatusCode != http.StatusOK {
		t.Fatalf("creating answers %d", created.StatusCode)
	}
	begin := time.Now()
	stream, err := client.Get(url + "/api/campaigns/" + id + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Body.Close() }()
	seen := map[string]int{}
	lines := bufio.NewScanner(stream.Body)
	lines.Buffer(nil, 1<<20)
	for seen["ping"] < 2 && lines.Scan() {
		if name, isEvent := strings.CutPrefix(lines.Text(), "event: "); isEvent {
			if seen[name]++; name == "state" && seen[name] == 1 && time.Since(begin) > 5*time.Second {
				t.Errorf("the first state took %v", time.Since(begin))
			}
		}
	}
	if seen["ping"] < 2 || seen["state"] < 2 || seen["draft"] < 2 {
		t.Errorf("events after %v: %v, %v", time.Since(begin), seen, lines.Err())
	}
}

// Runs last: it uses up the minute's requests of this address. An invented address header must not help.
func TestWeb_InventedAddressDoesNotPassTheLimit(t *testing.T) {
	url := baseURL(t)
	const more = 40 // the default limit is 30
	for i := range more {
		request, err := http.NewRequest(http.MethodPost, url+"/api/campaigns", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		invented := fmt.Sprintf("203.0.113.%d", i)
		for _, name := range []string{"X-Forwarded-For", "X-Real-IP", "Forwarded"} {
			request.Header.Set(name, invented)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode == http.StatusTooManyRequests {
			if response.Header.Get("Retry-After") == "" {
				t.Error("nginx drops Retry-After")
			}
			return
		}
	}
	t.Errorf("%d requests from one address passed", more)
}

func firstExample(t *testing.T, url string) string { t.Helper(); return example(t, url, 0) }

// example returns the JSON text of a prompt that test mode accepts.
func example(t *testing.T, url string, n int) string {
	t.Helper()
	_, body := get(t, url+"/api/meta")
	var meta struct {
		Prompts []struct {
			Text json.RawMessage `json:"text"`
		} `json:"example_prompts"`
	}
	if err := json.Unmarshal([]byte(body), &meta); err != nil || len(meta.Prompts) <= n {
		t.Fatalf("%v: %s", err, body)
	}
	return string(meta.Prompts[n].Text)
}
