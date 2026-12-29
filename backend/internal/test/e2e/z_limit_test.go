package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The name of this file makes it run last: it uses up the minute's requests of this address. An invented address header must not help.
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
