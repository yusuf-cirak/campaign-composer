// Package testkit holds the helpers shared by tests that need real services.
package testkit

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
)

const (
	postgresImage = "postgres:18.7-alpine"
	valkeyImage   = "valkey/valkey:9.2.2"
	startTimeout  = 2 * time.Minute
)

// Template names a prepared database that tests copy.
type Template string

const (
	Empty  Template = "tmpl_empty"  // migrated, no customers
	Seeded Template = "tmpl_seeded" // migrated, with the 10,000 demo customers
)

// Every test package runs in its own process, so these are one container per package.
var (
	postgresURL = sync.OnceValues(startPostgres)
	valkeyAddr  = sync.OnceValues(func() (string, error) { return startValkey(context.Background()) })
	templates   = map[Template]func() error{
		Empty:  sync.OnceValue(func() error { return buildTemplate(Empty, nil) }),
		Seeded: sync.OnceValue(func() error { return buildTemplate(Seeded, postgres.Seed) }),
	}
)

func startPostgres() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        postgresImage,
			ExposedPorts: []string{"5432/tcp"},
			Env:          map[string]string{"POSTGRES_PASSWORD": "test"},
			Tmpfs:        map[string]string{"/var/lib/postgresql": "rw"},
			Cmd: []string{
				"postgres", "-c", "fsync=off", "-c", "full_page_writes=off", "-c", "synchronous_commit=off",
				"-c", "max_connections=1000", "-c", "shared_buffers=256MB",
			},
			WaitingFor: wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		},
		Started: true,
	})
	if err != nil {
		return "", fmt.Errorf("starting postgres: %w", err)
	}
	endpoint, err := postgresEndpoint(ctx, container)
	if err != nil {
		return "", fmt.Errorf("finding postgres port: %w", err)
	}
	return "postgres://postgres:test@" + endpoint + "/", nil
}

// postgresEndpoint avoids the published port when the tests run in a container next to Postgres. Docker
// Desktop drops some of the many new connections that go through its port forwarding.
func postgresEndpoint(ctx context.Context, container testcontainers.Container) (string, error) {
	if os.Getenv("TESTCONTAINERS_HOST_OVERRIDE") == "" {
		return container.PortEndpoint(ctx, "5432/tcp", "")
	}
	ip, err := container.ContainerIP(ctx)
	return net.JoinHostPort(ip, "5432"), err
}

func startValkey(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: valkeyImage, ExposedPorts: []string{"6379/tcp"},
			WaitingFor: wait.ForLog("Ready to accept connections"),
		},
		Started: true,
	})
	if err != nil {
		return "", fmt.Errorf("starting valkey: %w", err)
	}
	return container.PortEndpoint(ctx, "6379/tcp", "")
}

func buildTemplate(name Template, seed postgres.Seeder) error {
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	base, err := postgresURL()
	if err != nil {
		return err
	}
	if err := onServer(ctx, "CREATE DATABASE "+string(name)); err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, base+string(name))
	if err != nil {
		return err
	}
	defer pool.Close() // a template cannot be copied while somebody is connected
	if err := postgres.Migrate(ctx, pool, seed); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, "VACUUM ANALYZE"); err != nil {
		return fmt.Errorf("analyzing template: %w", err)
	}
	return nil
}

func onServer(ctx context.Context, sql string) error {
	base, err := postgresURL()
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, base+"postgres")
	if err != nil {
		return fmt.Errorf("connecting to postgres: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, sql); err != nil {
		return fmt.Errorf("running %q: %w", sql, err)
	}
	return nil
}

// DB is one test's own database.
type DB struct {
	*pgxpool.Pool
	URL string
}

// NewDB copies a template. The copy is dropped when the test ends.
func NewDB(t testing.TB, template Template) DB {
	t.Helper()
	if err := templates[template](); err != nil {
		t.Fatal(err)
	}
	name := "test_" + strings.ReplaceAll(domain.NewBatchID().String(), "-", "")
	if err := onServer(t.Context(), "CREATE DATABASE "+name+" TEMPLATE "+string(template)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := onServer(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	base, err := postgresURL()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := postgres.Open(t.Context(), base+name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return DB{Pool: pool, URL: base + name}
}

// BlankDB creates a database without any table.
func BlankDB(t testing.TB) DB {
	t.Helper()
	base, err := postgresURL()
	if err != nil {
		t.Fatal(err)
	}
	name := "blank_" + strings.ReplaceAll(domain.NewBatchID().String(), "-", "")
	if err := onServer(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	pool, err := postgres.Open(t.Context(), base+name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return DB{Pool: pool, URL: base + name}
}

// ValkeyAddr returns the package's shared Valkey. Keys hold UUIDs, so tests do not collide.
func ValkeyAddr(t testing.TB) string {
	t.Helper()
	addr, err := valkeyAddr()
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

// Query reads one value and fails the test on any error.
func Query[T any](t testing.TB, db DB, sql string, args ...any) T {
	t.Helper()
	var value T
	if err := db.QueryRow(context.WithoutCancel(t.Context()), sql, args...).Scan(&value); err != nil {
		t.Fatalf("query %s: %v", sql, err)
	}
	return value
}

// Exec runs one statement and fails the test on any error.
func Exec(t testing.TB, db DB, sql string, args ...any) int64 {
	t.Helper()
	tag, err := db.Exec(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("exec %s: %v", sql, err)
	}
	return tag.RowsAffected()
}

// Eventually polls until check is true. It replaces sleeping for a fixed time.
func Eventually(t testing.TB, within time.Duration, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("gave up after %v waiting for: %s", within, what)
		}
		const interval = 20 * time.Millisecond
		time.Sleep(interval)
	}
}
