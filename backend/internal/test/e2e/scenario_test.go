package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

type scenarioRun struct {
	Status     string  `json:"status"`
	Reason     string  `json:"reason"`
	Result     string  `json:"result"`
	CampaignID *string `json:"campaign_id"`
	Events     []struct {
		Kind    string `json:"kind"`
		Service string `json:"service"`
	} `json:"events"`
	Services []struct {
		Service   string `json:"service"`
		IsRunning bool   `json:"is_running"`
	} `json:"services"`
	Promises []json.RawMessage `json:"promises"`
}

func (r scenarioRun) has(kind string) bool {
	return slices.ContainsFunc(r.Events, func(e struct {
		Kind    string `json:"kind"`
		Service string `json:"service"`
	}) bool {
		return e.Kind == kind
	})
}

// scenarios plays runs as the screen does: through nginx, with the run's live stream.
type scenarios struct {
	*testing.T
	client http.Client
	base   string
}

func openScenarios(t *testing.T) *scenarios {
	t.Helper()
	base := baseURL(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &scenarios{T: t, client: http.Client{Jar: jar}, base: base}
	response, err := s.client.Get(base + "/api/meta") // gives the visitor an identity
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return s
}

func (s *scenarios) begin(body string) (id string) {
	s.Helper()
	id = domain.NewGenerationID().String()
	// The campaigns of the other tests have to end first.
	for end := time.Now().Add(6 * time.Minute); ; time.Sleep(time.Second) {
		response, err := s.client.Post(s.base+"/api/scenario/runs", "application/json", strings.NewReader(`{"id":"`+id+`",`+body+`}`))
		if err != nil {
			s.Fatal(err)
		}
		var refused struct{ Code string }
		_ = json.NewDecoder(response.Body).Decode(&refused)
		_ = response.Body.Close()
		if response.StatusCode == http.StatusOK {
			return id
		}
		if refused.Code != "campaign_active" || time.Now().After(end) {
			s.Fatalf("the run does not start: %d %s", response.StatusCode, refused.Code)
		}
	}
}

// follow reads the live stream to the end of the run and connects again whenever it breaks.
func (s *scenarios) follow(id string, look func(scenarioRun)) (last scenarioRun) {
	s.Helper()
	ctx, cancel := context.WithTimeout(s.Context(), 10*time.Minute)
	defer cancel()
	for ; last.Status == "" || last.Status == "running"; time.Sleep(time.Second) {
		if ctx.Err() != nil {
			s.Fatalf("the run does not end: %+v", last)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/api/scenario/runs/"+id+"/events", nil)
		if err != nil {
			s.Fatal(err)
		}
		response, err := s.client.Do(request)
		if err != nil {
			continue
		}
		lines := bufio.NewScanner(response.Body)
		lines.Buffer(nil, 16<<20)
		isState := false
		for (last.Status == "" || last.Status == "running") && lines.Scan() {
			if name, isEvent := strings.CutPrefix(lines.Text(), "event: "); isEvent {
				isState = name == "state"
			}
			if data, isData := strings.CutPrefix(lines.Text(), "data: "); isData && isState {
				last = scenarioRun{}
				if err := json.Unmarshal([]byte(data), &last); err != nil {
					s.Fatal(err)
				}
				look(last)
			}
		}
		_ = response.Body.Close()
	}
	if last.Status != "finished" || last.Result != "kept" {
		s.Errorf("the run is %s %s %s", last.Status, last.Reason, last.Result)
	}
	for _, p := range last.Promises {
		if !strings.Contains(string(p), `"result":"kept"`) {
			s.Errorf("%s", p)
		}
	}
	return last
}

// Two workers die while the provider refuses SMS, and the runner dies as well.
func TestOutage_DeadWorkersAndRunnerLoseNobody(t *testing.T) {
	s := openScenarios(t)
	const export = 5 * time.Second // longer than the runner takes to send its log to Grafana
	id, began, isKilled := s.begin(`"preset":"death_in_outage"`), time.Now(), false
	var proven time.Time
	run := s.follow(id, func(now scenarioRun) {
		// By now the proof that the worker died in its moment is stored. Without it nobody could tell any more.
		if proven.IsZero() && now.has("job_interrupted") {
			proven = time.Now()
		}
		if !isKilled && !proven.IsZero() && time.Since(proven) > export {
			isKilled = true
			restart(t, "runner")
		}
	})
	if !isKilled {
		t.Error("no worker died")
	}
	t.Logf("ended after %v", time.Since(began).Round(time.Second))
	if run.CampaignID == nil {
		t.Fatal("the run does not name its campaign")
	}
	checkPanels(t, id, *run.CampaignID)
}

func TestScenario_StreamGoesOnWithoutTheAPI(t *testing.T) {
	s := openScenarios(t)
	began, withoutAPI := time.Now(), 0
	s.follow(s.begin(`"faults":[{"id":"api","kind":"api_death","at":5,"seconds":30}]`), func(now scenarioRun) {
		for _, c := range now.Services {
			if c.Service == "api" && !c.IsRunning {
				withoutAPI++
			}
		}
	})
	if withoutAPI < 5 {
		t.Errorf("%d updates came while the api was dead", withoutAPI)
	}
	t.Logf("ended after %v", time.Since(began).Round(time.Second))
}

func TestScenario_BrokenAnswerOfTheAI(t *testing.T) {
	s := openScenarios(t)
	s.follow(s.begin(`"preset":"ai_broken"`), func(scenarioRun) {})
}

// checkPanels reads in Grafana what the run with the dead workers left there.
func checkPanels(t *testing.T, run, campaign string) {
	t.Helper()
	system, page := openDashboard(t, "scc-system"), openDashboard(t, "scc-campaign")
	want := []string{"launched", "fault_started", "service_died", "job_interrupted", "job_rescued", "resumed", "completed", "run_ended"}
	var missing []string
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		events := page.events(campaign)
		missing = slices.DeleteFunc(slices.Clone(want), func(name string) bool { return slices.Contains(events, name) })
		if len(missing) == 0 {
			break
		}
	}
	if len(missing) > 0 {
		t.Errorf("the timeline does not show %v", missing)
	}
	fewest := 3.0
	for _, row := range system.rows("Servisler", "") {
		for name, value := range row {
			if n, isNumber := value.(float64); isNumber && name != "Time" {
				fewest = min(fewest, n)
			}
		}
	}
	if fewest > 1 {
		t.Errorf("the panel of the services never shows fewer than %v containers", fewest)
	}
	if len(page.rows("Kabul edilen (kişi / 5 sn)", campaign)) == 0 {
		t.Error("the chart of the accepted people is empty")
	}
	_, body := get(t, page.url+"/api/annotations?"+url.Values{"tags": {"scenario", "run:" + run}, "limit": {"100"}}.Encode())
	var marks []struct {
		Time, TimeEnd int64
		Text          string
	}
	if err := json.Unmarshal([]byte(body), &marks); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int64{}
	for _, m := range marks {
		if _, isTwice := seen[m.Text]; isTwice && !strings.Contains(m.Text, "yeniden") {
			t.Errorf("%q is drawn twice", m.Text)
		}
		seen[m.Text] = m.TimeEnd - m.Time
	}
	for _, fault := range []string{"SMS: 503, hizmet yok", "Email: worker ölümü"} {
		if long := time.Duration(seen[fault]) * time.Millisecond; long < 50*time.Second || long > 2*time.Minute {
			t.Errorf("%q is drawn with %v", fault, long)
		}
	}
	if _, isDrawn := seen["SMS: gönderim yeniden başladı"]; !isDrawn {
		t.Errorf("the return is not drawn: %v", seen)
	}
}

func TestScenario_ForeignPagesAreRefused(t *testing.T) {
	base := baseURL(t)
	for name, change := range map[string]func(*http.Request){
		"origin": func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"host":   func(r *http.Request) { r.Host = "evil.example"; r.Header.Set("Origin", "http://evil.example") },
	} {
		request, err := http.NewRequest(http.MethodPost, base+"/api/scenario/runs", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		change(request)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("foreign %s: %d", name, response.StatusCode)
		}
	}
}

// restart gives the only container of a service SIGKILL and starts it again. The gate cannot do it: it
// knows only the services of the application. The test image has no docker command.
func restart(t *testing.T, service string) {
	t.Helper()
	docker := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/docker.sock")
		},
	}}
	filters := `{"label":["com.docker.compose.project=` + os.Getenv("SCC_E2E_PROJECT") + `","com.docker.compose.service=` + service + `"]}`
	response, err := docker.Get("http://docker/containers/json?filters=" + url.QueryEscape(filters))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var found []struct{ ID string }
	if err := json.NewDecoder(response.Body).Decode(&found); err != nil || len(found) != 1 {
		t.Fatalf("%d containers, %v", len(found), err)
	}
	for _, action := range []string{"kill", "start"} {
		answer, err := docker.Post("http://docker/containers/"+found[0].ID+"/"+action, "", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		_ = answer.Body.Close()
		if answer.StatusCode != http.StatusNoContent {
			t.Fatalf("%s: %d", action, answer.StatusCode)
		}
	}
}
