package gate

import (
	"context"
	"encoding/json/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	dockercontainer "github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"

	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/test/testkit"
)

const image = "valkey/valkey:9.2.2" // the other tests use it too, so it is already on the computer

func newProject() string { return "scc-gate-" + uuid.New().String() }

// startService runs a container that looks like one of a Compose project.
func startService(t *testing.T, project, service string) string {
	t.Helper()
	c, err := testcontainers.GenericContainer(t.Context(), testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: image,
			Labels: map[string]string{
				"com.docker.compose.project": project,
				"com.docker.compose.service": service,
				"com.docker.compose.oneoff":  "False",
			},
			ConfigModifier: func(c *dockercontainer.Config) {
				c.Healthcheck = &dockercontainer.HealthConfig{
					Test: []string{"CMD", "valkey-cli", "ping"}, Interval: 200 * time.Millisecond, Retries: 50,
				}
			},
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	return c.GetContainerID()[:idLength]
}

func newGate(t *testing.T, project, socket string) *Gate {
	t.Helper()
	g := New(config.Gate{Project: project}, socket, zaptest.NewLogger(t))
	g.durations = append(g.durations, time.Second)
	return g
}

// run keeps the reopening going until the returned function is called, as a living process would.
func run(t *testing.T, g *Gate) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { _ = g.Reopen(ctx) })
	stop = func() { cancel(); wg.Wait() }
	t.Cleanup(stop)
	return stop
}

func post(g *Gate, path, body string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "http://gate:8070"+path, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	answer := httptest.NewRecorder()
	g.handler().ServeHTTP(answer, request)
	return answer
}

func TestHandler_RefusesOtherHostNames(t *testing.T) {
	t.Parallel()
	g := New(config.Gate{Project: "scc-nobody"}, Socket, zap.NewNop())
	for host, want := range map[string]int{
		"gate:8070": http.StatusOK, "gate": http.StatusOK, "evil.example:8070": http.StatusForbidden,
		"172.18.0.5:8070": http.StatusForbidden, "gate.evil.example:8070": http.StatusForbidden, "": http.StatusForbidden,
	} {
		request := httptest.NewRequest(http.MethodGet, "/status", http.NoBody)
		request.Host = host
		request.Header.Set("Origin", "http://"+host) // a rebound page is on the same origin
		answer := httptest.NewRecorder()
		g.handler().ServeHTTP(answer, request)
		if answer.Code != want {
			t.Errorf("host %q: %d, want %d", host, answer.Code, want)
		}
	}
}

func readStatus(t *testing.T, g *Gate) (statusAnswer, map[string]containerStatus) {
	t.Helper()
	recorder := httptest.NewRecorder()
	g.handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://gate:8070/status", http.NoBody))
	var answer statusAnswer
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %v", recorder.Code, err)
	}
	byID := map[string]containerStatus{}
	for _, c := range answer.Containers {
		byID[c.ID] = c
	}
	return answer, byID
}

func TestKill_AcceptsOnlyTheList(t *testing.T) {
	t.Parallel()
	project, other := newProject(), newProject()
	worker := startService(t, project, "worker")
	startService(t, project, "mock-provider")
	foreign := startService(t, other, "worker")
	g := newGate(t, project, Socket)
	for name, tt := range map[string]struct {
		body string
		want int
	}{
		"service that is not listed":      {`{"service":"mock-provider","count":1,"seconds":30}`, 422},
		"unknown service":                 {`{"service":"web/../worker","count":1,"seconds":30}`, 422},
		"time that is not listed":         {`{"service":"worker","count":1,"seconds":31}`, 422},
		"no time":                         {`{"service":"worker","count":1}`, 422},
		"no target":                       {`{"service":"worker","seconds":30}`, 422},
		"negative count":                  {`{"service":"worker","count":-1,"seconds":30}`, 422},
		"count and worker":                {`{"service":"worker","count":1,"worker":"` + worker + `_2026","seconds":30}`, 422},
		"worker name for another service": {`{"service":"api","worker":"` + worker + `_2026","seconds":30}`, 422},
		"worker of another project":       {`{"service":"worker","worker":"` + foreign + `_2026","seconds":30}`, 422},
		"part of a worker name":           {`{"service":"worker","worker":"` + worker[:6] + `","seconds":30}`, 422},
		"container id":                    {`{"service":"worker","container":"` + worker + `","seconds":30}`, 400},
		"more than there are":             {`{"service":"worker","count":2,"seconds":30}`, 409},
	} {
		if got := post(g, "/kill", tt.body).Code; got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
	if got := post(g, "/kill", `{"service":"worker","count":1,"seconds":30}`, "Sec-Fetch-Site", "cross-site").Code; got != http.StatusForbidden {
		t.Errorf("request of a web page: %d, want 403", got)
	}
	for id, c := range both(t, g, newGate(t, other, Socket)) {
		if !c.IsRunning || !c.DiedAt.IsZero() {
			t.Errorf("%s (%s) was killed", id, c.Service)
		}
	}
}

func both(t *testing.T, gates ...*Gate) map[string]containerStatus {
	t.Helper()
	all := map[string]containerStatus{}
	for _, g := range gates {
		_, containers := readStatus(t, g)
		for id, c := range containers {
			all[id] = c
		}
	}
	return all
}

func TestKill_OpensAgainWithoutTheCaller(t *testing.T) {
	t.Parallel()
	project, other := newProject(), newProject()
	named, second := startService(t, project, "worker"), startService(t, project, "worker")
	foreign := startService(t, other, "worker")
	g, foreignGate := newGate(t, project, Socket), newGate(t, other, Socket)
	run(t, g)
	begin := time.Now()
	answer := post(g, "/kill", `{"service":"worker","worker":"`+named+`_2026_12_29T10_00_00_000001","seconds":1}`)
	if answer.Code != http.StatusOK || !strings.Contains(answer.Body.String(), named) {
		t.Fatalf("%d %s", answer.Code, answer.Body)
	}
	if _, containers := readStatus(t, g); containers[named].IsRunning || containers[named].IsHealthy {
		t.Error("the killed worker still runs")
	}
	testkit.Eventually(t, 20*time.Second, "the worker to be healthy again", func() bool {
		_, containers := readStatus(t, g)
		return containers[named].IsHealthy
	})
	all := both(t, g, foreignGate)
	// Docker's clock may differ a little from the clock of this process.
	const drift = 2 * time.Second
	c := all[named]
	if c.DiedAt.Before(begin.Add(-drift)) || c.StartedAt.Sub(c.DiedAt) < 900*time.Millisecond {
		t.Errorf("died at %v and started at %v, want one second between them", c.DiedAt, c.StartedAt)
	}
	for _, id := range []string{second, foreign} {
		if !all[id].IsRunning || !all[id].DiedAt.IsZero() {
			t.Errorf("%s was killed too", id)
		}
	}
}

func TestReopen_NewGateOpensWhatTheOldOneLeft(t *testing.T) {
	t.Parallel()
	project := newProject()
	api := startService(t, project, "api")
	old := newGate(t, project, Socket)
	stop := run(t, old)
	if got := post(old, "/kill", `{"service":"api","count":1,"seconds":300}`); got.Code != http.StatusOK {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	stop()
	next := newGate(t, project, Socket)
	if _, containers := readStatus(t, next); containers[api].IsRunning {
		t.Fatal("api was not closed, the test proves nothing")
	}
	run(t, next)
	testkit.Eventually(t, 20*time.Second, "api to run again", func() bool {
		_, containers := readStatus(t, next)
		return containers[api].IsRunning
	})
}

// The runner stops a run early: everything opens now, not when its time is over.
func TestOpen_DoesNotWaitForTheTime(t *testing.T) {
	t.Parallel()
	project := newProject()
	id := startService(t, project, "valkey")
	g := newGate(t, project, Socket)
	if got := post(g, "/kill", `{"service":"valkey","count":1,"seconds":300}`); got.Code != http.StatusOK {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	// Reopen's first turn must not mistake this kill for one of an earlier gate.
	if err := g.reopen(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, containers := readStatus(t, g); containers[id].IsRunning {
		t.Fatal("valkey opened before its time")
	}
	if got := post(g, "/open", ""); got.Code != http.StatusNoContent {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	if _, containers := readStatus(t, g); !containers[id].IsRunning {
		t.Error("valkey stayed closed")
	}
}

func TestKill_TwoAtOnceTakeDifferentContainers(t *testing.T) {
	t.Parallel()
	project := newProject()
	startService(t, project, "worker")
	startService(t, project, "worker")
	g := newGate(t, project, Socket)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if got := post(g, "/kill", `{"service":"worker","count":1,"seconds":300}`); got.Code != http.StatusOK {
				t.Errorf("%d %s", got.Code, got.Body)
			}
		})
	}
	wg.Wait()
	_, containers := readStatus(t, g)
	for id, c := range containers {
		if c.IsRunning {
			t.Errorf("%s still runs", id)
		}
	}
}

// Docker kills the container, but its answer never arrives.
func TestKill_LostAnswerStillOpensAgain(t *testing.T) {
	t.Parallel()
	project := newProject()
	id := startService(t, project, "postgres")
	g := newGate(t, project, dockerThatLosesKillAnswers(t))
	run(t, g)
	if got := post(g, "/kill", `{"service":"postgres","count":1,"seconds":1}`); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d %s, want 503", got.Code, got.Body)
	}
	testkit.Eventually(t, 20*time.Second, "postgres to run again", func() bool {
		_, containers := readStatus(t, g)
		return containers[id].IsRunning && !containers[id].DiedAt.IsZero()
	})
}

func dockerThatLosesKillAnswers(t *testing.T) (socket string) {
	t.Helper()
	target, err := url.Parse("http://docker")
	if err != nil {
		t.Fatal(err)
	}
	docker := httputil.NewSingleHostReverseProxy(target)
	docker.Transport = newDocker(Socket, "").client.Transport
	socket = filepath.Join(t.TempDir(), "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/kill") {
			docker.ServeHTTP(w, r)
			return
		}
		docker.ServeHTTP(httptest.NewRecorder(), r)
		panic(http.ErrAbortHandler)
	}))
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	return socket
}

func TestGate_WorksWithoutASocket(t *testing.T) {
	t.Parallel()
	g := newGate(t, newProject(), filepath.Join(t.TempDir(), "nothing.sock"))
	run(t, g)
	if answer, _ := readStatus(t, g); answer.IsDockerAvailable {
		t.Error("docker is reported as available")
	}
	if got := post(g, "/kill", `{"service":"worker","count":1,"seconds":30}`).Code; got != http.StatusServiceUnavailable {
		t.Errorf("kill: %d, want 503", got)
	}
}
