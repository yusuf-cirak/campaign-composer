package test

import (
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/valkey-io/valkey-go"

	"smart-campaign-composer/internal/test/testkit"
)

// The real binaries start, become ready and leave in time when asked to.
func TestProcess_SIGTERMStopsCleanly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("windows has no SIGTERM")
	}
	db := testkit.NewDB(t, testkit.Seeded)
	cache := testkit.ValkeyAddr(t)
	for name, env := range map[string][]string{
		"api":           {"SCC_DATABASE_URL=" + db.URL, "SCC_VALKEY_ADDR=" + cache, "SCC_WEBHOOK_SECRET=x", "SCC_HTTP_ADDR=127.0.0.1:0"},
		"worker":        {"SCC_DATABASE_URL=" + db.URL, "SCC_VALKEY_ADDR=" + cache, "SCC_PROVIDER_KEY=x", "SCC_CONSENT_TOGGLER=false"},
		"mock-provider": {"SCC_WEBHOOK_SECRET=x", "SCC_PROVIDER_KEY=x", "SCC_HTTP_ADDR=127.0.0.1:0", "SCC_ADMIN_ADDR=127.0.0.1:0"},
		"runner":        {"SCC_DATABASE_URL=" + db.URL, "SCC_RUNS_DIR=" + t.TempDir(), "SCC_HTTP_ADDR=127.0.0.1:0", "SCC_AI_ADDR=127.0.0.1:0"},
		// No container belongs to this project, so the gate opens nothing.
		"gate": {"SCC_COMPOSE_PROJECT=scc-nobody", "SCC_HTTP_ADDR=127.0.0.1:0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			binary := filepath.Join(t.TempDir(), name)
			if out, err := exec.Command("go", "build", "-o", binary, "../../cmd/"+name).CombinedOutput(); err != nil {
				t.Fatalf("building: %v\n%s", err, out)
			}
			addr := freeAddr(t)
			var output strings.Builder
			process := exec.Command(binary)
			process.Env = append([]string{"SCC_INTERNAL_ADDR=" + addr}, env...)
			process.Stdout, process.Stderr = &output, &output
			if err := process.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = process.Process.Kill() })
			testkit.Eventually(t, testWait, name+" to be ready", func() bool {
				response, err := http.Get("http://" + addr + "/readyz")
				if err != nil {
					return false
				}
				_ = response.Body.Close()
				return response.StatusCode == http.StatusOK
			})
			if err := process.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			begin := time.Now()
			if err := process.Wait(); err != nil {
				t.Errorf("exit: %v\n%s", err, output.String())
			}
			if took := time.Since(begin); took > testWait { // a worker that waits for jobs takes 130 seconds
				t.Errorf("an idle process took %v to stop", took)
			}
		})
	}
}

// Uses the server flags of compose.yaml.
func TestValkey_KeepsDataAfterKill(t *testing.T) {
	t.Parallel()
	container, err := testcontainers.GenericContainer(t.Context(), testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "valkey/valkey:9.2.2", ExposedPorts: []string{"6379/tcp"},
			Cmd:        []string{"valkey-server", "--appendonly", "yes", "--appendfsync", "everysec"},
			WaitingFor: wait.ForListeningPort("6379/tcp"),
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	connect := func() valkey.Client {
		addr, err := container.PortEndpoint(t.Context(), "6379/tcp", "")
		if err != nil {
			t.Fatal(err)
		}
		client, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}, ForceSingleClient: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	client := connect()
	if err := client.Do(t.Context(), client.B().Set().Key("old").Value("kept").Build()).Error(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond) // the promise is about data older than one second
	now := time.Duration(0)
	if err := container.Stop(t.Context(), &now); err != nil { // zero grace is SIGKILL
		t.Fatal(err)
	}
	if err := container.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	client = connect()
	if got, err := client.Do(t.Context(), client.B().Get().Key("old").Build()).ToString(); err != nil || got != "kept" {
		t.Errorf("after the kill: %q, %v", got, err)
	}
}
