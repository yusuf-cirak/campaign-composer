// Package e2e tests the running docker compose setup over HTTP. `make test-e2e` starts it.
package e2e

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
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
