package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/test/testkit"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

func status(t *testing.T, url string) int {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func TestOpen_SurvivesValkeyAndReportsPostgres(t *testing.T) {
	db := testkit.NewDB(t, testkit.Seeded)
	postgres := testkit.NewProxy(t, fmt.Sprintf("%s:%d", db.Config().ConnConfig.Host, db.Config().ConnConfig.Port))
	postgres.Open(t)
	cache := testkit.NewProxy(t, testkit.ValkeyAddr(t)) // closed: Valkey is down at startup

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	shared, err := bootstrap.Open(ctx, "test", config.Base{
		DatabaseURL: config.NewSecret("postgres://postgres:test@" + postgres.Addr + "/" + db.Config().ConnConfig.Database),
		ValkeyAddr:  cache.Addr,
	}, t.Output())
	if err != nil {
		t.Fatalf("the process did not start without valkey: %v", err)
	}
	defer shared.Close()
	addr := freeAddr(t)
	stop, err := bootstrap.StartInternal(ctx, addr, shared.Telemetry.Metrics, shared.Pool.Ping)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	ping := func() error { return shared.Valkey.Do(t.Context(), shared.Valkey.B().Ping().Build()).Error() }
	if ping() == nil {
		t.Fatal("valkey answered although it is down")
	}
	if got := status(t, "http://"+addr+"/readyz"); got != http.StatusOK {
		t.Errorf("readyz without valkey: %d, want 200", got)
	}
	cache.Open(t)
	testkit.Eventually(t, 10*time.Second, "valkey to connect without a restart", func() bool { return ping() == nil })

	postgres.Close()
	if got := status(t, "http://"+addr+"/readyz"); got != http.StatusServiceUnavailable {
		t.Errorf("readyz without postgres: %d, want 503", got)
	}
	if got := status(t, "http://"+addr+"/livez"); got != http.StatusOK {
		t.Errorf("livez without postgres: %d, want 200", got)
	}
	postgres.Open(t)
	testkit.Eventually(t, 10*time.Second, "postgres to be ready again", func() bool {
		return status(t, "http://"+addr+"/readyz") == http.StatusOK
	})
	cancel()
	if got := status(t, "http://"+addr+"/readyz"); got != http.StatusServiceUnavailable {
		t.Errorf("readyz while stopping: %d, want 503", got)
	}
}

func TestRun_OneFailureStopsTheRest(t *testing.T) {
	broken := errors.New("broken")
	isStopped := false
	err := bootstrap.Run(t.Context(),
		func(context.Context) error { return broken },
		func(ctx context.Context) error { <-ctx.Done(); isStopped = true; return nil })
	if !errors.Is(err, broken) || !isStopped {
		t.Errorf("err = %v, other component stopped = %v", err, isStopped)
	}
	if err := bootstrap.Run(t.Context(), func(context.Context) error { return nil }); err == nil {
		t.Error("a component that ends on its own was not reported")
	}
}
