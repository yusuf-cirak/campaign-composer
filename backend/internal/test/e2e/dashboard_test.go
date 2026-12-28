package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

// grafana sends the panels' own queries to the running Grafana, as the browser does.
type grafana struct {
	*testing.T
	url    string
	panels map[string]json.RawMessage // the targets of a panel, by its title
}

func openDashboard(t *testing.T, uid string) grafana {
	t.Helper()
	g := grafana{T: t, url: os.Getenv("SCC_E2E_GRAFANA"), panels: map[string]json.RawMessage{}}
	status, body := get(t, g.url+"/api/dashboards/uid/"+uid)
	var found struct {
		Dashboard struct {
			Panels []struct {
				Title   string
				Targets json.RawMessage
			}
		}
	}
	if err := json.Unmarshal([]byte(body), &found); err != nil || status != http.StatusOK {
		t.Fatalf("dashboard %s: %d %v", uid, status, err)
	}
	for _, p := range found.Dashboard.Panels {
		g.panels[p.Title] = p.Targets
	}
	return g
}

// rows returns what a panel shows: one map per row, keyed by the column's name.
func (g grafana) rows(panel, campaign string) (rows []map[string]any) {
	g.Helper()
	if g.panels[panel] == nil {
		g.Fatalf("no panel %q", panel)
	}
	targets := strings.ReplaceAll(string(g.panels[panel]), "$campaign", campaign)
	response, err := http.Post(g.url+"/api/ds/query", "application/json",
		strings.NewReader(`{"from":"now-1h","to":"now","queries":`+targets+`}`))
	if err != nil {
		g.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		g.Fatal(err)
	}
	var found struct {
		Results map[string]struct {
			Error  string
			Frames []struct {
				Schema struct{ Fields []struct{ Name string } }
				Data   struct{ Values [][]any }
			}
		}
	}
	if err := json.Unmarshal(body, &found); err != nil || response.StatusCode != http.StatusOK {
		g.Fatalf("panel %q: %d %.300s", panel, response.StatusCode, body)
	}
	for _, result := range found.Results {
		if result.Error != "" {
			g.Fatalf("panel %q: %s", panel, result.Error)
		}
		for _, frame := range result.Frames {
			first := len(rows)
			for column, values := range frame.Data.Values {
				for i, value := range values {
					if column == 0 {
						rows = append(rows, map[string]any{})
					}
					rows[first+i][frame.Schema.Fields[column].Name] = value
				}
			}
		}
	}
	return rows
}

// events returns the names on the timeline, oldest first.
func (g grafana) events(campaign string) (names []string) {
	g.Helper()
	rows := g.rows("Zaman çizelgesi", campaign)
	slices.SortFunc(rows, func(a, b map[string]any) int {
		return strings.Compare(fmt.Sprint(a["tsNs"]), fmt.Sprint(b["tsNs"]))
	})
	for _, row := range rows {
		labels, _ := row["labels"].(map[string]any)
		if labels["campaign_id"] != campaign {
			g.Errorf("a line of another campaign: %v", labels)
		}
		names = append(names, fmt.Sprint(labels["event"]))
	}
	return names
}

func sum(rows []map[string]any, column string) (total int64) {
	for _, row := range rows {
		n, _ := row[column].(float64)
		total += int64(n)
	}
	return total
}

func TestDashboard_TellsWhatHappenedToACampaign(t *testing.T) {
	base := baseURL(t)
	g := openDashboard(t, "scc-campaign")
	system := openDashboard(t, "scc-system")
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Jar: jar, Timeout: 10 * time.Second}
	call := func(method, path, key, body string) (p progress) {
		t.Helper()
		request, err := http.NewRequest(method, base+"/api/campaigns"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Idempotency-Key", key)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s %s: %d", method, path, response.StatusCode)
		}
		if err := json.NewDecoder(response.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ready := func(id string) (p progress) {
		t.Helper()
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
			if p = call(http.MethodGet, "/"+id, "", ""); p.Status == "ready" && p.Generation.Status == "succeeded" {
				return p
			}
		}
		t.Fatalf("campaign %s is %+v", id, p)
		return p
	}
	counted := func(id, status string) (n int64) {
		t.Helper()
		for _, c := range call(http.MethodGet, "/"+id, "", "").Channels {
			if c.Delivery != nil {
				n += c.Delivery.Counts[status]
			}
		}
		return n
	}
	const small, large = 0, 3
	var ids []string
	for _, n := range []int{large, small} { // side by side, so their records mix
		id := domain.NewGenerationID().String()
		call(http.MethodPost, "", id, `{"prompt":`+example(t, base, n)+`}`)
		version, err := json.Marshal(ready(id).Version)
		if err != nil {
			t.Fatal(err)
		}
		call(http.MethodPost, "/"+id+"/launch", "", `{"version":`+string(version)+`}`)
		ids = append(ids, id)
	}
	// Lost results are asked for after minutes, so the test does not wait for the end. It compares while nothing moves.
	for _, id := range ids {
		var batches, results []map[string]any
		var delivered int64
		isEqual := false
		for end := time.Now().Add(4 * time.Minute); !isEqual && time.Now().Before(end); time.Sleep(2 * time.Second) {
			delivered = counted(id, "delivered")
			batches, results = g.rows("Batch'ler", id), g.rows("Sonuçlar", id)
			isEqual = delivered > 0 && counted(id, "sending") == 0 && sum(results, "delivered") == delivered &&
				counted(id, "delivered") == delivered && (id != ids[0] || len(batches) >= 80)
		}
		t.Logf("%d batches, %d accepted, %d delivered", len(batches), sum(batches, "accepted"), delivered)
		if !isEqual {
			t.Errorf("the results show %d delivered messages, the campaign %d", sum(results, "delivered"), delivered)
		}
		if n := sum(batches, "accepted"); n < delivered {
			t.Errorf("the batches show %d accepted people, fewer than the %d reached", n, delivered)
		}
		if calls := g.rows("AI denemeleri", id); len(calls) != 2 {
			t.Errorf("ai attempts: %v", calls)
		}
		want := []string{"created", "rule_ready", "content_ready", "launched", "recipients_prepared"}
		if events := g.events(id); len(events) < len(want) || !slices.Equal(events[:len(want)], want) {
			t.Errorf("events: %v", events)
		}
	}
	for _, panel := range []string{"Kanalın kalan beklemesi", "Üst üste hata"} {
		if len(system.rows(panel, "")) == 0 {
			t.Errorf("panel %q is empty", panel)
		}
	}
	for _, row := range system.rows("Kanal duraklamaları", "") { // none when the provider made no error
		if line := fmt.Sprint(row["Line"]); !strings.Contains(line, "bekleme") || strings.Contains(line, "bekleme ,") {
			t.Errorf("a pause without its numbers: %q", line)
		}
		t.Log(row["Line"])
	}
}
